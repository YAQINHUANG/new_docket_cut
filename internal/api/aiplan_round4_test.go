package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

// TestResolvePlanClipPrefersClipID 单元测试 resolvePlanClip：clip_id 优先于 clip_index，
// 且在传入随 split/delete 改变的 tcs 上仍能稳定命中（无 intra-apply 漂移）。
func TestResolvePlanClipPrefersClipID(t *testing.T) {
	tcs := []timeline.TClip{
		{ID: 10, In: 0, Out: 100},
		{ID: 20, In: 0, Out: 100},
		{ID: 30, In: 0, Out: 100},
	}
	// 优先按 clip_id 命中
	if c, idx, ok := resolvePlanClip(tcs, 20, 99); !ok || c.ID != 20 || idx != 1 {
		t.Fatalf("clip_id 20: got (%d,%d,%v) want (20,1,true)", c.ID, idx, ok)
	}
	// clip_id 为 0 时回退到 clip_index
	if c, idx, ok := resolvePlanClip(tcs, 0, 2); !ok || c.ID != 30 || idx != 2 {
		t.Fatalf("clip_index 2: got (%d,%d,%v) want (30,2,true)", c.ID, idx, ok)
	}
	// clip_id 不存在 → 未命中（即便 clip_index 也越界）
	if _, _, ok := resolvePlanClip(tcs, 999, -1); ok {
		t.Fatalf("missing clip_id should not resolve")
	}
	// clip_index 越界 → 未命中
	if _, _, ok := resolvePlanClip(tcs, 0, 5); ok {
		t.Fatalf("out-of-range clip_index should not resolve")
	}
	// 模拟 split 后数组长度变化：新 tcs 中 clip_id=20 仍在，下标已变
	newTcs, _ := timeline.Split(tcs, 20, 50)
	if c, idx, ok := resolvePlanClip(newTcs, 20, 1); !ok || c.ID != 20 || idx < 0 || idx >= len(newTcs) {
		t.Fatalf("after split, clip_id 20 should still resolve: got (%d,%d,%v)", c.ID, idx, ok)
	}
}

// TestApplyAIPlanNoIndexDrift 集成测试 F2：构造一个会触发索引漂移的计划，
// 用稳定 clip_id 引用，验证 split 后后续 item 仍命中正确片段（而非被漂移的下标命中）。
//
// 场景：项目 3 个片段 c0/c1/c2。计划：
//   1) split clip_id=c0（at_sec 中段）→ 在 c0 位置产生新片段，原 c1 下标从 1 变为 2
//   2) speed clip_id=c1, speed=2.0
// 旧实现用 clip_index：第 2 项若写 clip_index=1，split 后下标 1 已是新分段，speed 会错挂。
// 本测试用 clip_id 引用，断言最终 c1.Speed==2.0 且未被漂移影响。
func TestApplyAIPlanNoIndexDrift(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	c0, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30) // 10s @30fps
	c1, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 150, 30) // 5s
	c2, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 150, 30) // 5s

	// 计划：split c0 中段（at_sec=5s → offset=5*30*1=150 帧，落在 (0,300) 内），
	// 随后对 c1 设 speed=2.0。两项均用 clip_id 引用。
	planJSON := fmt.Sprintf(`{"version":"1","items":[`+
		`{"action":"split","clip_id":%d,"at_sec":5},`+
		`{"action":"speed","clip_id":%d,"speed":2.0}`+
		`]}`, c0.ID, c1.ID)
	planID, err := st.CreateAIPlan(proj.ID, planJSON)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, planID), "")
	if r.StatusCode != http.StatusOK && r.StatusCode != http.StatusMultiStatus {
		t.Fatalf("apply want 200/207 got %d", r.StatusCode)
	}

	final, _ := st.ListClips(proj.ID)
	byID := make(map[int64]store.Clip)
	for _, c := range final {
		byID[c.ID] = c
	}
	// c1 应获得 speed=2.0（稳定 ID 命中，未受 split 下标漂移影响）
	if got := byID[c1.ID].Speed; got != 2.0 {
		t.Fatalf("clip c1 speed = %v, want 2.0 (index drift under split)", got)
	}
	// c2 不应被误改（speed 保持默认 1.0）
	if got := byID[c2.ID].Speed; got != 1.0 {
		t.Fatalf("clip c2 speed = %v, want 1.0 (wrong clip modified by drift)", got)
	}
	// c0 应被 split（原 10s 片段被拆成两段，c0 自身 OutFrame 缩短）
	if got := byID[c0.ID].OutFrame; got >= 300 {
		t.Fatalf("clip c0 not split: OutFrame=%d want <300", got)
	}
}

// TestApplyAIPlanClipDeletedSkipped 集成测试 F2 跨会话漂移：
// 计划引用一个已被删除的 clip_id，应用时应被跳过（skip）而非越界崩溃。
func TestApplyAIPlanClipDeletedSkipped(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	c0, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	// 引用一个不存在的 clip_id（模拟生成计划后该片段被删除/重排的跨会话漂移场景）。
	ghostID := c0.ID + 999

	planJSON := fmt.Sprintf(`{"version":"1","items":[{"action":"speed","clip_id":%d,"speed":2.0}]}`, ghostID)
	planID, _ := st.CreateAIPlan(proj.ID, planJSON)
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, planID), "")
	if r.StatusCode != http.StatusMultiStatus && r.StatusCode != http.StatusOK {
		t.Fatalf("apply want 200/207 got %d", r.StatusCode)
	}
	// 计划应整体被跳过（无 clips 被修改），且不应 panic/越界。
	final, _ := st.ListClips(proj.ID)
	for _, c := range final {
		if c.Speed != 1.0 {
			t.Fatalf("clip %d speed=%v, want 1.0 (ghost plan must not modify clips)", c.ID, c.Speed)
		}
	}
}
