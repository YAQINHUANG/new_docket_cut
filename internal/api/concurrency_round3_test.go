package api

import (
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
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
