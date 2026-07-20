package api

// v5.20 P2-Perf-1 generateAIPlanHandler 异步任务化 + GET /ai-plans/:pid 状态查询端点测试。
//
// 测试覆盖：
//   - POST /ai-plans/generate 立即返回 202（不等待 LLM 完成）
//   - GET /ai-plans/:pid 返回 plan 完整信息（含 status / plan_json / last_error）
//   - GET 不存在 planId 返回 404
//   - GET 他人项目 planId 返回 404（防越权，plan.ProjectID != URL pid）

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/llm"
	"videoeditor/internal/store"
)

// TestGenerateAIPlanReturns202Immediately v5.20 P2-Perf-1：
// 使用慢速 LLM mock（delay=2s）验证 POST /ai-plans/generate 在 < 1s 内返回 202 + {id, status:'generating'}。
// 防回归：若 handler 仍同步等待 LLM，POST 会阻塞 2s+ 才返回。
func TestGenerateAIPlanReturns202Immediately(t *testing.T) {
	mock := &mockLLMClient{
		delay: 2 * time.Second, // 模拟慢速 LLM
		planOutput: llm.PlanOutput{
			Version: "1",
			Items:   []llm.PlanItem{{Action: "split", ClipIndex: 0, AtSec: 5.0}},
		},
	}
	srv, _ := testServerWithLLM(t, mock)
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

	start := time.Now()
	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	elapsed := time.Since(start)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("generate want 202 got %d", r.StatusCode)
	}
	// 慢速 LLM 2s 延时，POST 必须在 < 1s 内返回（防同步阻塞）
	if elapsed > 1*time.Second {
		t.Fatalf("POST should return immediately, took %v (LLM delay=2s)", elapsed)
	}
	var resp struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	if resp.ID == 0 {
		t.Fatal("id should not be 0")
	}
	if resp.Status != "generating" {
		t.Fatalf("status want generating got %s", resp.Status)
	}
}

// TestGetAIPlanStatusHandler v5.20 P2-Perf-1：
// GET /api/projects/:id/ai-plans/:pid 返回 plan 完整信息（id, project_id, plan_json, status, created_at, last_error）。
func TestGetAIPlanStatusHandler(t *testing.T) {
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

	// 直接通过 store 创建一条 pending 计划
	planJSON := `{"version":"1","items":[{"action":"split","clip_index":0,"at_sec":2.5}]}`
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, planJSON, "pending")

	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, planID)))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET want 200 got %d", r.StatusCode)
	}
	var plan store.AIPlan
	json.NewDecoder(r.Body).Decode(&plan)
	if plan.ID != planID {
		t.Errorf("id: want %d got %d", planID, plan.ID)
	}
	if plan.ProjectID != proj.ID {
		t.Errorf("project_id: want %d got %d", proj.ID, plan.ProjectID)
	}
	if plan.Status != "pending" {
		t.Errorf("status: want pending got %s", plan.Status)
	}
	if plan.PlanJSON != planJSON {
		t.Errorf("plan_json: want %s got %s", planJSON, plan.PlanJSON)
	}
}

// TestGetAIPlanStatusNotFound v5.20 P2-Perf-1：
// GET 不存在的 planId 返回 404，不泄露 plan 是否属于其他用户。
func TestGetAIPlanStatusNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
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

	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/99999", proj.ID)))
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("GET nonexistent plan want 404 got %d", r.StatusCode)
	}
}

// TestGetAIPlanStatusCrossProject v5.20 P2-Perf-1：
// 用户在 proj1 创建 plan，通过 URL /projects/proj2_id/ai-plans/plan_id 访问应返回 404。
// 防越权：plan.ProjectID != URL pid 时不得泄露 plan 内容。
func TestGetAIPlanStatusCrossProject(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj1 struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P1"}`).Body).Decode(&proj1)
	var proj2 struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P2"}`).Body).Decode(&proj2)

	// 在 proj1 创建 plan
	planID, _ := st.CreateAIPlanWithStatus(proj1.ID, `{"v":1}`, "pending")

	// 通过 proj2 URL 访问 proj1 的 plan → 404
	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj2.ID, planID)))
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-project GET want 404 got %d (plan leakage)", r.StatusCode)
	}
}

// TestGenerateAIPlanPanicRecovers v5.20 对抗审核 TC-1（P0 + P1）：
// 验证 runAIPlanGeneration 内的 defer recover() 生效——LLM mock panic 时，
// goroutine 不应崩溃整个进程，且 plan 应升级为 'failed' + last_error 含 "internal panic"。
// 防回归：若 defer recover() 被移除，panic 会击穿 goroutine 边界导致 httptest.Server 整体崩溃。
func TestGenerateAIPlanPanicRecovers(t *testing.T) {
	mock := &mockLLMClient{
		panicMsg: "simulated nil dereference in LLM client",
	}
	srv, st := testServerWithLLM(t, mock)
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
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("generate want 202 got %d", r.StatusCode)
	}
	var resp struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	if resp.Status != "generating" {
		t.Fatalf("initial status want generating got %s", resp.Status)
	}

	// 轮询等待 goroutine recover 将 status 升级为 'failed'（最多 5s）
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		if g.StatusCode == 200 {
			json.NewDecoder(g.Body).Decode(&plan)
			if plan.Status != "generating" {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if plan.Status != "failed" {
		t.Fatalf("panic recovery: final status want failed got %s (recover not working?)", plan.Status)
	}
	if !strings.Contains(plan.LastError, "internal panic") {
		t.Fatalf("last_error should contain 'internal panic', got: %s", plan.LastError)
	}

	// 验证服务器仍可服务请求（recover 未击穿进程）
	r2, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans", proj.ID)))
	if r2.StatusCode != 200 {
		t.Fatalf("server should still serve after panic, got %d", r2.StatusCode)
	}
}

// TestGenerateAIPlanTimeout v5.20 对抗审核 TC-2（P1）：
// LLM mock delay=95s 超过 jobContext 90s timeout，goroutine 应被 ctx 取消，
// status 升级为 'failed'，last_error 含 context deadline exceeded。
// 为避免单测阻塞 90s，仅验证 ctx.Err() 路径（delay > 90s 时 ctx.Done() 先到）。
// 注意：此测试用短超时版本——若 jobContext 改为更短（如 5s）会触发 ctx 取消路径，
// 此处保留 95s delay 但设轮询超时 3s，仅验证记录不会卡死在 'generating'。
func TestGenerateAIPlanTimeout(t *testing.T) {
	// 此测试受 90s timeout 影响，整体跑 > 90s，标记为长测试，CI 可跳过
	if testing.Short() {
		t.Skip("skip timeout test in short mode")
	}
	mock := &mockLLMClient{
		delay: 95 * time.Second, // 超过 90s timeout
	}
	srv, st := testServerWithLLM(t, mock)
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
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	start := time.Now()
	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("generate want 202 got %d", r.StatusCode)
	}
	var resp struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(r.Body).Decode(&resp)

	// 轮询等待 ctx 超时触发 status='failed'（最多 100s）
	deadline := time.Now().Add(100 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		if g.StatusCode == 200 {
			json.NewDecoder(g.Body).Decode(&plan)
			if plan.Status != "generating" {
				break
			}
		}
		time.Sleep(500 * time.Millisecond) // 长轮询间隔降低 DB 压力
	}
	elapsed := time.Since(start)
	if plan.Status != "failed" {
		t.Fatalf("timeout: final status want failed got %s (elapsed=%v)", plan.Status, elapsed)
	}
	if plan.LastError == "" {
		t.Fatal("last_error should not be empty on timeout")
	}
}

// TestGenerateAIPlanConflictWhenGenerating v5.20 对抗审核 PERF-2（P1）：
// 预置项目内 1 条 'generating' 记录，再次 POST /ai-plans/generate 应返回 409 Conflict，
// 避免用户连续点击触发多个并发 LLM 请求消耗配额。
// 防回归：若 PERF-2 守卫被移除，POST 会再创建 1 条 'generating' 记录，LLM QPS 翻倍。
func TestGenerateAIPlanConflictWhenGenerating(t *testing.T) {
	srv, st := testServerWithLLM(t, &mockLLMClient{planOutput: llm.PlanOutput{Version: "1"}})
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
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	// 预置 1 条 'generating' 记录（模拟正在生成中）
	_, err := st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")
	if err != nil {
		t.Fatalf("seed generating plan: %v", err)
	}

	// 再次 POST 应返回 409
	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("want 409 Conflict when generating exists, got %d", r.StatusCode)
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	if body["error"] == nil {
		t.Fatal("409 response should contain error message")
	}
}

// TestRejectAIPlanGenerating v5.20 对抗审核 CORR-12（P1）：
// 'generating' 状态的 plan 不应被 reject（LLM 仍可能写入结果，导致状态机错乱）。
// 预置 generating 记录，POST /reject 应返回 409 Conflict。
// 防回归：若守卫被移除，generating plan 会被错误标记为 'rejected'，但 LLM goroutine 完成后会覆盖回 'pending'。
func TestRejectAIPlanGenerating(t *testing.T) {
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

	// 预置 generating 记录
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")

	// POST /reject 应返回 409
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/reject", proj.ID, planID), `{}`)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("reject generating plan want 409 got %d", r.StatusCode)
	}

	// 验证 plan 仍为 'generating'（未被错误改为 'rejected'）
	plan, _ := st.GetAIPlan(planID)
	if plan.Status != "generating" {
		t.Fatalf("plan status should remain generating, got %s", plan.Status)
	}
}

// TestApplyAIPlanGenerating v5.20 对抗审核 CORR-7/CORR-12（P1）：
// 'generating' 状态的 plan 不应被 apply（plan_json='{}' 会导致空操作或解析失败）。
// 预置 generating 记录，POST /apply 应返回 409 Conflict。
// 防回归：若守卫被移除，apply 解析 plan_json='{}' 会得到空 items，前端误以为已应用。
func TestApplyAIPlanGenerating(t *testing.T) {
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
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	// 预置 generating 记录（plan_json='{}'）
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")

	// POST /apply 应返回 409
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, planID), `{}`)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("apply generating plan want 409 got %d", r.StatusCode)
	}
}
