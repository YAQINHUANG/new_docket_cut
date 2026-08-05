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
	"io"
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

// TestGetAIPlanStatusLightweightRedactsLastError 验证 AI 失败详情不会泄露本机路径或内部 URL。
func TestGetAIPlanStatusLightweightRedactsLastError(t *testing.T) {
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
	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	if loginResp == nil {
		t.Fatal("login response is nil")
	}
	loginResp.Body.Close()
	var proj struct{ ID int64 }
	projectResp := post("/projects", `{"name":"P"}`)
	if projectResp == nil {
		t.Fatal("project response is nil")
	}
	if err := json.NewDecoder(projectResp.Body).Decode(&proj); err != nil {
		projectResp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	projectResp.Body.Close()
	failedID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1,"items":[]}`, "failed")
	_ = st.UpdateAIPlanResult(failedID, "", "failed", `open /srv/media/video.mp4 via https://nas.internal:8443/api: permission denied`)

	resp, err := client.Get(apiURL("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(failedID, 10) + "/status"))
	if err != nil {
		t.Fatalf("GET /status: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		LastError string `json:"last_error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if strings.Contains(body.LastError, "/srv/media/video.mp4") || strings.Contains(body.LastError, "https://nas.internal:8443") {
		t.Fatalf("last_error leaked sensitive location: %q", body.LastError)
	}
	if !strings.Contains(body.LastError, "permission denied") {
		t.Fatalf("last_error lost useful error detail: %q", body.LastError)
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

	r, err := client.Get(apiURL("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/999999/status"))
	if err != nil {
		t.Fatalf("GET /ai-plans/:pid/status error: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("not found plan want 404 got %d", r.StatusCode)
	}
}

// TestGetAIPlanStatusLightweightResponseSize v5.21 P2-TC-1：
// 验证 PERF-4 轻量端点响应体字节数 < 600 字节。
// last_error 截断至 500 字符后，最坏响应体 = {"status":"failed","last_error":"<500 chars>"}
// ≈ 15 (status) + 500 (last_error) + 引号/分隔符 ≈ 520 字节，上限 600 容错。
// 防回归：若端点误返回完整 plan_json（4-20KB），断言失败。
func TestGetAIPlanStatusLightweightResponseSize(t *testing.T) {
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

	// 构造 last_error = 500 字符的 failed 记录（最坏场景）
	longError := strings.Repeat("E", 500)
	failedID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1,"items":[]}`, "failed")
	_ = st.UpdateAIPlanResult(failedID, "", "failed", longError)

	r := get("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(failedID, 10) + "/status")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("status want 200 got %d", r.StatusCode)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()

	// 核心断言：响应体 < 600 字节（验证轻量性）
	if len(body) >= 600 {
		t.Fatalf("P2-TC-1: lightweight response too large: got %d bytes, want < 600 (body=%s)",
			len(body), string(body))
	}

	// 验证关键字段存在
	var resp map[string]json.RawMessage
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("invalid JSON: %v (body=%s)", err, string(body))
	}
	if _, ok := resp["plan_json"]; ok {
		t.Errorf("P2-TC-1: response should NOT contain plan_json")
	}
	if string(resp["status"]) != `"failed"` {
		t.Errorf("status want \"failed\", got %s", string(resp["status"]))
	}
}

// TestRefreshSessionLockSkippedForUnauthorizedProject v5.21 P2-7：
// 验证 refreshSessionLock 在 projectBelongsToUser 校验失败时不被调用。
// 防回归：若 refreshSessionLock 在 projectBelongsToUser 之前调用，未授权用户可续期他人会话锁。
func TestRefreshSessionLockSkippedForUnauthorizedProject(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	// 使用 fakeSessionLocker 捕获 Refresh 调用
	fakeLocker := &fakeSessionLocker{}
	srv := newTestServerWithStoreDepsAndLocker(t, st, hash, fakeLocker)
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
	// 预置一条 plan
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1,"items":[]}`, "pending")

	// 用另一个项目 ID（不存在）访问 status 端点，应返回 404
	r := get("/projects/999999/ai-plans/" + strconv.FormatInt(planID, 10) + "/status")
	defer r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("unauthorized project want 404 got %d", r.StatusCode)
	}

	// 核心断言：refreshSessionLock 不应被调用（projectBelongsToUser 失败时直接 return）
	if fakeLocker.refreshCount > 0 {
		t.Fatalf("P2-7: refreshSessionLock should NOT be called for unauthorized project, but Refresh was invoked %d times (pid=999999)",
			fakeLocker.refreshCount)
	}
}
