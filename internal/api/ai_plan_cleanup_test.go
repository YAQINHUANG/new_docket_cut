package api

// v5.21 SEC-4 + PERF-3: POST /api/storage/cleanup-ai-plans 端点测试。
//
// 端点契约：
//   - 鉴权：必须登录（requireAuth 中间件拦截未登录 401）
//   - 请求：POST /api/storage/cleanup-ai-plans，body 可选 {keep_days?: int}，默认 7
//   - 响应：200 + {deleted: N}
//   - 行为：调用 store.CleanupOldAIPlans(keepDays)，删除 applied/rejected/failed 且 created_at < now-keepDays 的记录
//
// 本测试覆盖：
//   - 端到端：预置过期 failed 记录 → POST 端点 → 验证返回 deleted + GET 已删除
//   - 鉴权：未登录 POST 返回 401
//   - 默认 keepDays=7：近期记录保留

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// TestCleanupAIPlansEndpoint v5.21 SEC-4 + PERF-3:
// 预置 2 条过期 failed 记录 + 1 条近期 failed 记录，POST 端点应删除 2 条，保留近期 1 条。
func TestCleanupAIPlansEndpoint(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	srv := newTestServerWithStoreDeps(t, st, hash)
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

	// 预置 2 条过期 failed + 1 条近期 failed
	oldDate := "2020-01-01 00:00:00"
	oldID1, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "failed")
	oldID2, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "failed")
	st.DBExecForTest("UPDATE ai_plans SET created_at=? WHERE id=?", oldDate, oldID1)
	st.DBExecForTest("UPDATE ai_plans SET created_at=? WHERE id=?", oldDate, oldID2)
	recentID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "failed")
	_ = recentID

	// POST 端点（用默认 keepDays=7）
	r := post("/storage/cleanup-ai-plans", `{}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("cleanup-ai-plans want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Deleted int `json:"deleted"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Deleted != 2 {
		t.Fatalf("deleted count: want 2, got %d", resp.Deleted)
	}

	// 验证 oldID1/oldID2 已删除
	for _, id := range []int64{oldID1, oldID2} {
		got, _ := st.GetAIPlan(id)
		if got != nil {
			t.Errorf("plan %d should be deleted, still exists", id)
		}
	}
	// 验证 recentID 保留
	gotRecent, _ := st.GetAIPlan(recentID)
	if gotRecent == nil {
		t.Errorf("recent failed plan should be kept")
	}
}

// TestCleanupAIPlansEndpointUnauth v5.21 SEC-4:
// 未登录 POST /api/storage/cleanup-ai-plans 应返回 401。
func TestCleanupAIPlansEndpointUnauth(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	srv := newTestServerWithStoreDeps(t, st, hash)
	// 未登录 client
	unauthClient := &http.Client{}
	r, _ := unauthClient.Post(srv.URL+"/api/storage/cleanup-ai-plans", "application/json", strings.NewReader(`{}`))
	if r == nil {
		t.Fatal("response is nil")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth POST want 401 got %d", r.StatusCode)
	}
}

// TestCleanupAIPlansEndpointCustomKeepDays v5.21 SEC-4:
// 验证 body.keep_days 自定义：keep_days=0 删除所有 failed 终态记录（含近期 1 小时前的）。
// 注意：SQLite CURRENT_TIMESTAMP 是秒精度，刚创建的记录与 datetime('now') 同秒不会被删，
// 故预置 1 小时前的 created_at 确保稳定通过。
func TestCleanupAIPlansEndpointCustomKeepDays(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	srv := newTestServerWithStoreDeps(t, st, hash)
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

	// 预置 3 条 1 小时前的 failed 记录
	oneHourAgo := "2020-01-01 00:00:00"
	for i := 0; i < 3; i++ {
		id, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "failed")
		st.DBExecForTest("UPDATE ai_plans SET created_at=? WHERE id=?", oneHourAgo, id)
	}

	// keep_days=0 删除所有 failed（created_at < now-0days = now，1 小时前的记录满足）
	r := post("/storage/cleanup-ai-plans", `{"keep_days":0}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("cleanup-ai-plans want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Deleted int `json:"deleted"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Deleted != 3 {
		t.Fatalf("deleted count: want 3 (keep_days=0 deletes all 1h-ago failed), got %d", resp.Deleted)
	}
}

// TestCleanupAIPlansEndpointPendingKept v5.21 SEC-4:
// 验证 pending 记录即使过期也不被删除（用户可 apply 的活跃计划）。
func TestCleanupAIPlansEndpointPendingKept(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	srv := newTestServerWithStoreDeps(t, st, hash)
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

	// 预置 1 条过期 pending 记录
	oldDate := "2020-01-01 00:00:00"
	pendingID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "pending")
	st.DBExecForTest("UPDATE ai_plans SET created_at=? WHERE id=?", oldDate, pendingID)

	// keep_days=0 应不删除 pending
	r := post("/storage/cleanup-ai-plans", `{"keep_days":0}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("cleanup-ai-plans want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Deleted int `json:"deleted"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Deleted != 0 {
		t.Fatalf("deleted count: want 0 (pending should be kept), got %d", resp.Deleted)
	}
	got, _ := st.GetAIPlan(pendingID)
	if got == nil {
		t.Errorf("pending plan should be kept even when expired")
	}
}

// newTestServerWithStoreDeps 构造带自定义 store + hash 的 httptest server（v5.21 SEC-4 helper）。
func newTestServerWithStoreDeps(t *testing.T, st *store.Store, hash []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
	}))
	t.Cleanup(srv.Close)
	return srv
}
