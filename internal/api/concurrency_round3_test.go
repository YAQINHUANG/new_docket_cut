package api

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

// TestEditWithHistoryConcurrentNoLostUpdate 验证 F4-conc 并发安全：
// 同项目并发多次 editWithHistory（各自把不同片段的 speed 设为唯一值），
// 串行化后所有修改应全部保留；若 read→transform→write 临界区未被串行化，
// 并发请求会读到相同片段列表、各自写回，最后一次写覆盖前一次，导致部分修改丢失。
//
// 该测试应在 `go test -race` 下运行以同时捕获数据竞争。
func TestEditWithHistoryConcurrentNoLostUpdate(t *testing.T) {
	gin.SetMode(gin.TestMode)

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	proj, err := st.CreateProject("concurrent")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := st.CreateSource(proj.ID, "/fake/1.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")

	const N = 16
	ids := make([]int64, N)
	for i := 0; i < N; i++ {
		cl, err := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)
		if err != nil {
			t.Fatalf("append clip %d: %v", i, err)
		}
		ids[i] = cl.ID
	}

	// SessionLocker 置 nil：editWithHistory 入口 refreshSessionLock 会提前返回，
	// 不会触碰 gin.Context 的 cookie，便于在单测中直接调用。
	s := &server{
		d:          Deps{Store: st, FPS: 30, SessionLocker: nil},
		exports:    map[int64]*expState{},
		loginFails: make(map[string]*loginFailInfo),
	}
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	var wg sync.WaitGroup
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := ids[i]
			want := float64(i + 1)
			_, e := s.editWithHistory(ctx, proj.ID, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
				for k := range tcs {
					if tcs[k].ID == target {
						tcs[k].Speed = want
					}
				}
				return tcs, nil
			})
			if e != nil {
				t.Errorf("editWithHistory goroutine %d error: %v", i, e)
			}
		}(i)
	}
	wg.Wait()

	final, err := st.ListClips(proj.ID)
	if err != nil {
		t.Fatalf("list clips: %v", err)
	}
	byID := make(map[int64]float64, len(final))
	for _, c := range final {
		byID[c.ID] = c.Speed
	}
	for i := 0; i < N; i++ {
		if got := byID[ids[i]]; got != float64(i+1) {
			t.Errorf("clip %d speed = %v, want %v (lost update under concurrency — F4-conc not serialized)", ids[i], got, float64(i+1))
		}
	}
}

// TestKeyframeConcurrentDeleteUpdateTOCTOU 验证 v3.8 P2-6：并发 deleteKeyframe + updateKeyframe
// 不应导致静默 0 行更新。update 的 GetKeyframe 移入 WithLock 内，确保若 delete 先执行，
// update 检测到 keyframe 不存在并返回 404，而非用陈旧读取值执行 0 行 UPDATE 后误返回 200。
//
// 该测试应在 `go test -race` 下运行以同时捕获数据竞争。
func TestKeyframeConcurrentDeleteUpdateTOCTOU(t *testing.T) {
	gin.SetMode(gin.TestMode)

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	proj, err := st.CreateProject("toctou")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := st.CreateSource(proj.ID, "/fake/1.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	clip, err := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)
	if err != nil {
		t.Fatalf("append clip: %v", err)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	_, handler := newServerWithRoutes(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	doReq := func(method, path, body string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(path), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}

	// 登录获取 session cookie
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	const N = 50
	var got404, got200 int
	var wg sync.WaitGroup

	for i := 0; i < N; i++ {
		// 每轮创建新 keyframe，避免上一轮的 delete 残留影响
		kf, err := st.AddKeyframe(clip.ID, "brightness", 1.0, 0.5, "linear")
		if err != nil {
			t.Fatalf("iter %d: add keyframe: %v", i, err)
		}

		wg.Add(2)
		var updateStatus int

		// goroutine A: update keyframe
		go func(kid int64) {
			defer wg.Done()
			r := doReq("PATCH", fmt.Sprintf("/projects/%d/keyframes/%d", proj.ID, kid), `{"value":0.8}`)
			updateStatus = r.StatusCode
		}(kf.ID)

		// goroutine B: delete keyframe
		go func(kid int64) {
			defer wg.Done()
			doReq("DELETE", fmt.Sprintf("/projects/%d/keyframes/%d", proj.ID, kid), "")
		}(kf.ID)

		wg.Wait()

		// update 应返回 200（先于 delete 执行）或 404（delete 先执行），
		// 不应是 500 或其他错误，更不应静默 0 行更新后返回 200。
		switch updateStatus {
		case http.StatusOK:
			got200++
		case http.StatusNotFound:
			got404++
		default:
			t.Errorf("iter %d: update status %d, want 200 or 404 (silent 0-row update or error)", i, updateStatus)
		}
	}

	// 至少应出现一次 404，证明 TOCTOU 修复生效（delete 先执行时 update 检测到 keyframe 不存在）
	if got404 == 0 {
		t.Errorf("expected at least one 404 from update (TOCTOU race), got 0 — test may not be exercising the race")
	}
	if got200 == 0 {
		t.Errorf("expected at least one 200 from update (update wins race), got 0")
	}
	t.Logf("TOCTOU race results: %d update-200 (update wins), %d update-404 (delete wins)", got200, got404)
}
