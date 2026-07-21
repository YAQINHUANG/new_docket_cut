package api

// v5.21 PERF-4: 轻量状态轮询端点 GET /api/projects/:id/ai-plans/:planId/status 测试。
//
// 端点契约：
//   - 鉴权：requireAuth 中间件拦截未登录 401
//   - 响应：200 + { status: string, last_error?: string }（不含 plan_json，< 100 字节）
//   - Cache-Control: no-store, no-cache, must-revalidate
//   - 项目归属校验：plan 不属于当前用户项目 → 404
//   - pending/failed 状态返回 last_error（failed 时非空）
//
// 本测试覆盖：
//   - 端到端：预置 generating + failed 记录，GET /status 验证响应只含 status + last_error
//   - 未登录 401
//   - 不存在 planId 404
//   - 响应不含 plan_json 字段

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/store"
)

// TestGetAIPlanStatusLightweightEndpoint v5.21 PERF-4:
// 验证 GET /api/projects/:id/ai-plans/:planId/status 仅返回 status + last_error，不含 plan_json。
func TestGetAIPlanStatusLightweightEndpoint(t *testing.T) {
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
	get := func(p string) *http.Response {
		r, _ := client.Get(apiURL(p))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 预置 generating + failed 记录
	genID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1,"items":[]}`, "generating")
	failedID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1,"items":[]}`, "failed")
	_ = st.UpdateAIPlanResult(failedID, "", "failed", "DeepSeek 401 unauthorized")

	// GET /status on generating
	r := get("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(genID, 10) + "/status")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("generating status want 200 got %d", r.StatusCode)
	}
	var raw map[string]json.RawMessage
	json.NewDecoder(r.Body).Decode(&raw)
	r.Body.Close()
	if s, ok := raw["plan_json"]; ok {
		t.Errorf("generating status response should NOT contain plan_json, got: %s", string(s))
	}
	if string(raw["status"]) != `"generating"` {
		t.Errorf("status want \"generating\", got %s", string(raw["status"]))
	}

	// GET /status on failed
	r = get("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(failedID, 10) + "/status")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("failed status want 200 got %d", r.StatusCode)
	}
	json.NewDecoder(r.Body).Decode(&raw)
	r.Body.Close()
	if string(raw["status"]) != `"failed"` {
		t.Errorf("status want \"failed\", got %s", string(raw["status"]))
	}
	if string(raw["last_error"]) == "" || !strings.Contains(string(raw["last_error"]), "DeepSeek 401") {
		t.Errorf("last_error want contains 'DeepSeek 401', got %s", string(raw["last_error"]))
	}
	if _, ok := raw["plan_json"]; ok {
		t.Errorf("failed status response should NOT contain plan_json")
	}

	// 验证 Cache-Control 头
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control want contains 'no-store', got %q", cc)
	}
}

// TestGetAIPlanStatusLightweightEndpointUnauth v5.21 PERF-4:
// 未登录 GET /status 应返回 401。
func TestGetAIPlanStatusLightweightEndpointUnauth(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	srv := newTestServerWithStoreDeps(t, st, hash)
	unauthClient := &http.Client{}
	r, _ := unauthClient.Get(srv.URL + "/api/projects/1/ai-plans/1/status")
	if r == nil {
		t.Fatal("response is nil")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth GET /status want 401 got %d", r.StatusCode)
	}
}

// TestGetAIPlanStatusLightweightEndpointNotFound v5.21 PERF-4:
// 不存在 planId 返回 404。
func TestGetAIPlanStatusLightweightEndpointNotFound(t *testing.T) {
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

	r, _ := client.Get(apiURL("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/999999/status"))
	defer r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("not found plan want 404 got %d", r.StatusCode)
	}
}
