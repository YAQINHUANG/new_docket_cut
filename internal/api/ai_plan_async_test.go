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
	"log"
	"math"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/llm"
	"videoeditor/internal/store"
)

// TestGenerateAIPlanReturns202Immediately v5.20 P2-Perf-1 + v5.21 TC-11 扩展：
// 使用慢速 LLM mock（delay=2s）验证 POST /ai-plans/generate 在 < 1s 内返回 202 + {id, status:'generating'}。
// 防回归：若 handler 仍同步等待 LLM，POST 会阻塞 2s+ 才返回。
//
// v5.21 TC-11 扩展：末尾追加轮询 GET 验证 final status='pending' + plan_json 含 items 数组，
// 模拟「mock LLM 立即返回成功」场景，确保 goroutine 完成 LLM 调用后正确写入 plan_json 与 status='pending'。
// 防回归：若 runAIPlanGeneration 漏写 status='pending' 升级或 plan_json 序列化失败被静默吞掉，
// 前端会卡在 'generating' 永不进入可 apply 终态。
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

	// v5.21 TC-11: 末尾追加轮询验证 final status='pending' + plan_json 含 items。
	// delay=2s + 容错 → 轮询超时设 5s，覆盖 goroutine 写 DB 的时间窗口。
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		// v5.21 TC-7: 强断言避免静默跳过
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if plan.Status != "pending" {
		t.Fatalf("TC-11: final status want pending got %s (goroutine did not write 'pending'?)", plan.Status)
	}
	if plan.PlanJSON == "" {
		t.Fatal("TC-11: plan_json should not be empty on success (marshal missing?)")
	}
	if !strings.Contains(plan.PlanJSON, "items") {
		t.Fatalf("TC-11: plan_json should contain 'items' array, got: %s", plan.PlanJSON)
	}
	if plan.LastError != "" {
		t.Errorf("TC-11: last_error should be empty on success, got: %s", plan.LastError)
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
		// v5.21 TC-7: 强断言避免静默跳过
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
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

// TestPanicPathLastErrorTruncation v5.21 P2-TC-3：
// 验证 SEC-21-1 修复——panic 路径 last_error 应截断至 500 字符 + "...(truncated)" 后缀。
// 防回归：若 panic 路径截断逻辑被移除，> 500 字符的 panic message 会原样写入 DB，
// 可能撑爆 last_error 列（理论无上限，4MB LLM 响应体 + stack trace 风险）。
// 与正常错误路径（行 5996-5998）的 500 字符截断保持一致。
func TestPanicPathLastErrorTruncation(t *testing.T) {
	// 构造 > 500 字符的 panic message（600 字符的 'A' 字符串）
	longPanicMsg := strings.Repeat("A", 600)
	mock := &mockLLMClient{
		panicMsg: longPanicMsg,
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

	// 轮询等待 goroutine recover 将 status 升级为 'failed'（最多 5s）
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if plan.Status != "failed" {
		t.Fatalf("panic recovery: final status want failed got %s", plan.Status)
	}
	// SEC-21-1 核心断言：last_error 应截断至 500 字符 + "...(truncated)" = 514 字符
	// 前缀 "internal panic: " (16 字符) + 截断后的 message (484 字符) = 500 字符
	// v5.23 PERF-P2-2: 修正注释——前缀实际 16 字符（非 15），截断作用于 panicMsg 整体（含前缀）
	expectedPrefix := "internal panic: "
	if !strings.HasPrefix(plan.LastError, expectedPrefix) {
		t.Fatalf("last_error should start with %q, got: %s", expectedPrefix, plan.LastError)
	}
	if !strings.HasSuffix(plan.LastError, "...(truncated)") {
		t.Fatalf("last_error should end with '...(truncated)', got length=%d", len(plan.LastError))
	}
	// 总长度限制：截断 panicMsg(500，含前缀 16 + message 484) + 后缀(14) = 514 字符
	// v5.24 P2-TC-COV-5: 加强断言——从宽松 529 改为严格 514（实际最坏情况）
	// 原宽松 529 来自历史估算误差，实际 500 截断 + 14 后缀 = 514 是数学上限。
	// 若截断逻辑误改为 > 500 不截断或后缀长度变化，514 断言会立即失败。
	if len(plan.LastError) >= len(longPanicMsg) {
		t.Fatalf("last_error should be truncated, got length=%d (>= original %d)",
			len(plan.LastError), len(longPanicMsg))
	}
	if len(plan.LastError) > 514 {
		t.Fatalf("P2-TC-COV-5: last_error too long after truncation: got %d, want <= 514 (500 trunc + 14 suffix)", len(plan.LastError))
	}
}

// TestPanicPathLastErrorTruncationBoundary500 v5.23 P2-TC-22-1：
// 验证 SEC-21-1 截断逻辑边界——panicMsg（含 "internal panic: " 前缀）恰好 = 500 字符时不截断。
// 防回归：若截断条件误改为 >= 500（off-by-one），500 字符 message 会被错误截断，
// 但当前 600 字符测试不会发现（仍满足 > 500 触发截断）。
// 截断逻辑在 api.go:5985-5986: if len(panicMsg) > 500（严格大于）。
// 注意："internal panic: " 是 16 字符（i-n-t-e-r-n-a-l-空格-p-a-n-i-c-:-空格），非 15 字符。
func TestPanicPathLastErrorTruncationBoundary500(t *testing.T) {
	// 构造 panicMsg 使含前缀 "internal panic: "（16 字符）后恰 = 500 字符
	// 即 panic 原始 message = 500 - 16 = 484 字符
	boundaryMsg := strings.Repeat("B", 484)
	mock := &mockLLMClient{
		panicMsg: boundaryMsg,
	}
	srv, st := testServerWithLLM(t, mock)
	_ = st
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

	// 轮询等待 goroutine recover 将 status 升级为 'failed'（最多 5s）
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if plan.Status != "failed" {
		t.Fatalf("panic recovery: final status want failed got %s", plan.Status)
	}
	// 核心断言：恰 500 字符时不截断，last_error 应 = "internal panic: " + 484 'B' = 500 字符
	expectedPrefix := "internal panic: "
	if !strings.HasPrefix(plan.LastError, expectedPrefix) {
		t.Fatalf("last_error should start with %q, got: %s", expectedPrefix, plan.LastError)
	}
	// 不应含截断后缀
	if strings.HasSuffix(plan.LastError, "...(truncated)") {
		t.Fatalf("last_error should NOT be truncated at boundary=500, but got '...(truncated)' suffix, length=%d", len(plan.LastError))
	}
	// 总长度应恰 = 500（prefix 16 + message 484）
	if len(plan.LastError) != 500 {
		t.Fatalf("last_error at boundary=500: want length=500 (prefix 16 + msg 484), got %d", len(plan.LastError))
	}
	// v5.24 P2-TC-COV-9: 加 message 内容全等断言，防止前缀/后缀正确但中间内容错误
	// 防回归：若 panicMsg 构造被误改为 Repeat("B", 485) 或前缀拼接顺序错乱，
	// 仅长度断言无法发现，需全等比较。
	expectedMsg := "internal panic: " + strings.Repeat("B", 484)
	if plan.LastError != expectedMsg {
		t.Fatalf("P2-TC-COV-9: last_error should equal 'internal panic: ' + 484 'B' (500 chars), got len=%d: %s",
			len(plan.LastError), plan.LastError)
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
		// v5.21 TC-7: 强断言避免静默跳过
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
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

// TestGenerateAIPlanMarshalFailure v5.21 TC-9：
// 注入 mockLLMClient 返回含 NaN 的 PlanOutput（json.Marshal 对 NaN/Inf 返回 "unsupported value" error），
// 验证 runAIPlanGeneration (api.go:5974-5980) 的 marshal 失败分支：
//   - status 升级为 'failed'（非 'pending'）
//   - last_error 含 "marshal" 前缀（与代码 "marshal plan output: " 一致）
//   - plan_json 留空（不写入部分序列化结果）
//
// 防回归：若 marshal 失败分支被误删，goroutine 会 panic 或 status 永久卡在 'generating'。
func TestGenerateAIPlanMarshalFailure(t *testing.T) {
	// NaN 让 json.Marshal 返回 "json: unsupported value: NaN" 错误
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "split", AtSec: math.NaN()},
			},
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

	// 触发 AI 计划生成
	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("generate want 202 got %d", r.StatusCode)
	}
	var resp struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Status != "generating" {
		t.Fatalf("initial status want generating got %s", resp.Status)
	}

	// 轮询等待 marshal 失败分支将 status 升级为 'failed'
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		// v5.21 TC-7: 强断言避免静默跳过
		if g == nil || g.StatusCode != http.StatusOK {
			if g != nil {
				g.Body.Close()
			}
			t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
		}
		json.NewDecoder(g.Body).Decode(&plan)
		g.Body.Close()
		if plan.Status != "generating" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if plan.Status != "failed" {
		t.Fatalf("marshal failure: final status want failed got %s (marshal branch not triggered?)", plan.Status)
	}
	if !strings.Contains(plan.LastError, "marshal") {
		t.Fatalf("last_error should contain 'marshal', got: %s", plan.LastError)
	}
	if plan.PlanJSON != "" {
		t.Errorf("plan_json should be empty on marshal failure, got: %s", plan.PlanJSON)
	}
}

// TestGetAIPlanStatusUnauth v5.21 TC-10：
// 未登录（无 session cookie）直接 GET /api/projects/:id/ai-plans/:pid 应返回 401 Unauthorized。
// 防回归：若 requireAuth 中间件被误从 authed 组移除，未登录用户可读到他人 plan 内容（敏感：含 LLM 生成策略）。
// 注意：本测试不调 /login，使用全新 http.Client（无 cookiejar），模拟外部攻击者直接访问端点。
func TestGetAIPlanStatusUnauth(t *testing.T) {
	srv, st := testServerWithStore(t)
	// 登录态 client 仅用于预置数据（创建 project + plan），不参与 401 断言
	jar, _ := cookiejar.New(nil)
	authedClient := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	authedClient.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	presp, _ := authedClient.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(presp.Body).Decode(&proj)
	presp.Body.Close()
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "pending")

	// 未登录 client：无 jar，无 cookie，直接 GET 端点
	unauthClient := &http.Client{}
	r, _ := unauthClient.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, planID)))
	if r == nil {
		t.Fatal("response is nil")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth GET want 401 got %d (requireAuth missing or bypassed?)", r.StatusCode)
	}
}

// TestPanicPathUpdateAIPlanResultErrorLogged v5.24 P2-TC-COV-2:
// 验证 panic 路径 UpdateAIPlanResult 失败时，日志含 "UpdateAIPlanResult failed after panic"。
// 防回归：若 P2-NEW-2 修复被回退（删除 if uerr != nil 分支），本测试应失败。
//
// 测试策略：
//  1. mockLLMClient 设 delay=100ms + panicMsg，让 goroutine 进入 defer recover() 路径
//  2. POST /ai-plans/generate 返回 202 后立即关闭 st（不调 BeginShutdown，保持 shutdownCtx 不取消）
//  3. goroutine 等 100ms 后 panic，defer recover() 检查 shutdownCtx.Err() == nil（未取消）
//  4. 调用 UpdateAIPlanResult → 失败（db 已关，sql.ErrConnDone）
//  5. log.Printf 输出 "UpdateAIPlanResult failed after panic"
//
// 注意：仅关闭 st 不调 BeginShutdown，确保 shutdownCtx.Err() == nil，让代码进入
// UpdateAIPlanResult 调用路径（而非 shutdown skip 路径）。
func TestPanicPathUpdateAIPlanResultErrorLogged(t *testing.T) {
	mock := &mockLLMClient{
		delay:    100 * time.Millisecond, // 让主线程有时间关闭 st
		panicMsg: "test panic for uerr coverage",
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

	// 捕获日志验证 "UpdateAIPlanResult failed after panic"
	var logBuf strings.Builder
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&logBuf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	r := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("generate want 202 got %d", r.StatusCode)
	}
	var resp struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()

	// 立即关闭 st（不调 BeginShutdown，保持 shutdownCtx 不取消）
	// 让 mock 100ms delay 后 panic，进入 defer recover() 路径
	// shutdownCtx 未取消，调用 UpdateAIPlanResult 失败（db 已关，sql.ErrConnDone）
	st.Close()

	// 等待 goroutine 完成轮询日志（最多 3s）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(logBuf.String(), "UpdateAIPlanResult failed after panic") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	logStr := logBuf.String()
	// 核心断言 1：日志应含 "UpdateAIPlanResult failed after panic"（P2-NEW-2 修复的 uerr 分支）
	if !strings.Contains(logStr, "UpdateAIPlanResult failed after panic") {
		t.Fatalf("P2-TC-COV-2: log should contain 'UpdateAIPlanResult failed after panic', got: %s", logStr)
	}
	// 核心断言 2：日志应含 planID（uerr 分支 log.Printf 格式串含 planID=%d）
	if !strings.Contains(logStr, "planID=") {
		t.Fatalf("P2-TC-COV-2: log should contain 'planID=', got: %s", logStr)
	}
	// 核心断言 3：panic 日志应含 panic 消息（P2-SEC-1 截断后保留前 500 字符）
	if !strings.Contains(logStr, "test panic for uerr coverage") {
		t.Fatalf("P2-TC-COV-2: log should contain panic message 'test panic for uerr coverage', got: %s", logStr)
	}
	// 核心断言 4：不应触发 shutdownCtx skip 路径（未调 BeginShutdown）
	if strings.Contains(logStr, "panic during shutdown") {
		t.Fatalf("P2-TC-COV-2: log should NOT contain 'panic during shutdown' (shutdownCtx not canceled), got: %s", logStr)
	}
}
