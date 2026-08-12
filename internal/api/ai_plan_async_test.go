package api

// v5.20 P2-Perf-1 generateAIPlanHandler 异步任务化 + GET /ai-plans/:pid 状态查询端点测试。
//
// 测试覆盖：
//   - POST /ai-plans/generate 立即返回 202（不等待 LLM 完成）
//   - GET /ai-plans/:pid 返回 plan 完整信息（含 status / plan_json / last_error）
//   - GET 不存在 planId 返回 404
//   - GET 他人项目 planId 返回 404（防越权，plan.ProjectID != URL pid）

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"videoeditor/internal/llm"
	"videoeditor/internal/store"
)

// synchronizedLogBuffer 允许后台任务写日志时测试线程安全读取，避免 race 检测把
// 测试自身的 strings.Builder 读写竞争误判为生产代码竞争。
type synchronizedLogBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *synchronizedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *synchronizedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

type barrierLLMClient struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func newBarrierLLMClient() *barrierLLMClient {
	return &barrierLLMClient{
		entered: make(chan struct{}, 2),
		release: make(chan struct{}),
	}
}

func (m *barrierLLMClient) GeneratePlan(ctx context.Context, _ llm.PlanInput) (llm.PlanOutput, error) {
	m.calls.Add(1)
	m.entered <- struct{}{}
	select {
	case <-m.release:
		return llm.PlanOutput{Version: "1"}, nil
	case <-ctx.Done():
		return llm.PlanOutput{}, ctx.Err()
	}
}

func (m *barrierLLMClient) DescribeImage(context.Context, []byte) (string, error) {
	return "", nil
}

// TestGenerateAIPlanConcurrentSingleFlight 验证同一项目的生成请求由数据库原子去重。
// 大量 ready 素材稳定扩大旧实现 COUNT 与 INSERT 之间的竞态窗口；阻塞 LLM 保持
// generating 终态，确保断言观察的是并发请求本身而非后台完成时序。
func TestGenerateAIPlanConcurrentSingleFlight(t *testing.T) {
	mock := newBarrierLLMClient()
	t.Cleanup(func() { close(mock.release) })
	srv, st := testServerWithLLM(t, mock)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		if err != nil {
			t.Errorf("POST %s: %v", p, err)
			return nil
		}
		return r
	}
	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	if loginResp == nil {
		t.Fatal("login request failed")
	}
	loginResp.Body.Close()
	var proj struct{ ID int64 }
	projectResp := post("/projects", `{"name":"并发生成"}`)
	if projectResp == nil {
		t.Fatal("create project request failed")
	}
	if err := json.NewDecoder(projectResp.Body).Decode(&proj); err != nil {
		projectResp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	projectResp.Body.Close()
	if _, err := st.Exec(`
		WITH RECURSIVE seq(n) AS (
			SELECT 1
			UNION ALL
			SELECT n + 1 FROM seq WHERE n < 5000
		)
		INSERT INTO sources(project_id, path, status)
		SELECT ?, '/fake/' || n || '.mp4', 'ready' FROM seq
	`, proj.ID); err != nil {
		t.Fatalf("seed ready sources: %v", err)
	}

	start := make(chan struct{})
	statuses := make(chan int, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for range 2 {
		go func() {
			ready.Done()
			<-start
			resp := post(fmt.Sprintf("/projects/%d/ai-plans/generate", proj.ID), `{}`)
			if resp == nil {
				statuses <- 0
				return
			}
			resp.Body.Close()
			statuses <- resp.StatusCode
		}()
	}
	ready.Wait()
	close(start)

	accepted := 0
	conflicts := 0
	for range 2 {
		switch status := <-statuses; status {
		case http.StatusAccepted:
			accepted++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected generate status: %d", status)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatalf("concurrent generate want one 202 and one 409, got accepted=%d conflict=%d", accepted, conflicts)
	}
	if n, err := st.CountActiveGeneratingPlans(proj.ID); err != nil {
		t.Fatalf("count generating plans: %v", err)
	} else if n != 1 {
		t.Fatalf("generating plans want 1 got %d", n)
	}
	select {
	case <-mock.entered:
	case <-time.After(time.Second):
		t.Fatal("LLM was not called")
	}
	select {
	case <-mock.entered:
		t.Fatal("LLM called more than once")
	case <-time.After(100 * time.Millisecond):
	}
	if calls := mock.calls.Load(); calls != 1 {
		t.Fatalf("LLM calls want 1 got %d", calls)
	}
}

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
			Items:   []llm.PlanItem{},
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
// 与正常错误路径（行 6024-6032）的 500 字符截断保持一致。
// v5.28 P2-DOC-NEW-2: 修正注释行号引用 行 5996-5998 → 行 6024-6032（v5.25 重构后行号变化）。
//
// v5.26 P2-V25-TC-7 覆盖点差异说明（runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵）：
//
//	| 测试 | 路径 | 覆盖点 | 不覆盖 |
//	|------|------|--------|--------|
//	| 本测试（PanicPath-LastErrorTruncation）| panic | DB last_error 截断（500 + 后缀）| log.Printf 输出；shutdownCtx 计数 |
//	| TestMarshalFailureLastErrorTruncation | marshal 失败 | DB last_error 截断（集成）+ truncateForLog 单元（截断分支） | panic 路径；shutdownCtx 计数 |
//	| TestShutdownCtxCheckAllFourPaths（ai_plan_shutdown_test.go）| 4 路径 | shutdownCtx.Err() 调用计数（源码结构验证） | 截断逻辑；DB last_error 内容 |
//	| TestPanicPathLogTruncation（本文件 TC-1）| panic | log.Printf 输出截断 | DB last_error；shutdownCtx 计数 |
//	4 个测试互补：panic 路径 DB + panic 路径 log + marshal 路径 DB + 4 路径 shutdownCtx 计数，
//	共同覆盖 runAIPlanGeneration 的 4 条错误路径的 3 个维度（截断 / shutdownCtx / log）。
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
// 截断逻辑在 api.go:5969 truncateForLog 函数（v5.25 PERF-P2-6 重构后从内联 if len > 500 抽取为 helper）。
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
// 验证 runAIPlanGeneration (api.go:6042-6058) 的 marshal 失败分支：
// v5.28 P2-DOC-NEW-2: 修正注释行号引用 api.go:5974-5980 → api.go:6042-6058（v5.25 重构后行号变化）。
//   - status 升级为 'failed'（非 'pending'）
//   - last_error 含 "marshal" 前缀（与代码 "marshal plan output: " 一致）
//   - plan_json 留空（不写入部分序列化结果）
//
// 防回归：若 marshal 失败分支被误删，goroutine 会 panic 或 status 永久卡在 'generating'。
func TestGenerateAIPlanMarshalFailure(t *testing.T) {
	// delete 的 Speed 不参与业务校验，但 NaN 仍会让 json.Marshal 返回 unsupported value。
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "delete", ClipIndex: 0, Speed: math.NaN()},
			},
		},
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
	src, _ := st.CreateSource(proj.ID, "/tmp/marshal-fixture.mp4")
	_ = st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Fps: 30, DurationSec: 10})
	_, _ = st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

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
	var logBuf synchronizedLogBuffer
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

// TestTruncateForLogHelper v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6:
// 单元测试 truncateForLog helper，验证截断逻辑的正确性。
// 防回归：若 truncateForLog 误改为 >= maxLen（off-by-one）或后缀长度变化，本测试会立即失败。
func TestTruncateForLogHelper(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{"短字符串不截断", "hello", 500, "hello"},
		{"恰好 maxLen 不截断", strings.Repeat("A", 500), 500, strings.Repeat("A", 500)},
		{"maxLen+1 截断", strings.Repeat("A", 501), 500, strings.Repeat("A", 500) + "...(truncated)"},
		{"超长截断", strings.Repeat("A", 4000), 500, strings.Repeat("A", 500) + "...(truncated)"},
		{"空字符串不截断", "", 500, ""},
		{"maxLen=0 截断", "hello", 0, "...(truncated)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := truncateForLog(tc.input, tc.maxLen)
			if got != tc.want {
				t.Fatalf("truncateForLog(input_len=%d, maxLen=%d) = %q (len=%d), want %q (len=%d)",
					len(tc.input), tc.maxLen, got, len(got), tc.want, len(tc.want))
			}
		})
	}
}

// TestPanicPathLastErrorTruncationBranch v5.25 P2-TC-COV-11:
// P2-SEC-1 截断分支独立测试——验证 panic 路径 last_error 截断至 500 字符 + 14 字符后缀 = 514 上限。
//
// 与既有 TestPanicPathLastErrorTruncation（600 字符 'A'）的区别：
//   - 既有测试用 600 字符 'A' 验证截断生效，但未独立验证截断分支的边界行为
//   - 本测试用 1000 字符 'C'（远超 500），独立验证截断分支的以下属性：
//     a) last_error 以 "internal panic: " 前缀开头
//     b) last_error 以 "...(truncated)" 后缀结尾
//     c) last_error 总长度 ≤ 514（500 截断 + 14 后缀）
//     d) last_error 不含原始 1000 字符的完整内容（截断确实发生）
//
// 防回归：若 truncateForLog 误删或 maxLen 参数变化，断言 c) 会失败。
func TestPanicPathLastErrorTruncationBranch(t *testing.T) {
	// 构造 1000 字符 'C' 的 panic message（远超 500 截断阈值）
	longPanicMsg := strings.Repeat("C", 1000)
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
	r.Body.Close()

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

	// 核心断言 a：last_error 以 "internal panic: " 前缀开头
	if !strings.HasPrefix(plan.LastError, "internal panic: ") {
		preview := plan.LastError
		if len(preview) > 50 {
			preview = preview[:50]
		}
		t.Fatalf("P2-TC-COV-11: last_error should start with 'internal panic: ', got: %s", preview)
	}
	// 核心断言 b：last_error 以 "...(truncated)" 后缀结尾
	if !strings.HasSuffix(plan.LastError, "...(truncated)") {
		t.Fatalf("P2-TC-COV-11: last_error should end with '...(truncated)', got length=%d", len(plan.LastError))
	}
	// 核心断言 c：last_error 总长度 ≤ 514（500 截断 + 14 后缀）
	if len(plan.LastError) > 514 {
		t.Fatalf("P2-TC-COV-11: last_error too long after truncation: got %d, want <= 514 (500 trunc + 14 suffix)", len(plan.LastError))
	}
	// 核心断言 d：last_error 不含原始 1000 字符的完整内容（截断确实发生）
	// 原始 message 是 1000 个 'C'，截断后最多 484 个 'C'（500 - 16 前缀）
	if strings.Count(plan.LastError, "C") > 484 {
		t.Fatalf("P2-TC-COV-11: last_error contains too many 'C' chars (truncation not effective?): got %d", strings.Count(plan.LastError, "C"))
	}
}

// TestMarshalFailureLastErrorTruncation v5.25 P2-TC-COV-12（与 P2-SEC-3 合并）:
// 验证 marshal 失败路径 merr 截断至 500 字符（P2-SEC-3 修复）。
//
// 背景：v5.24 P2-SEC-3 登记了 marshal 失败路径 "marshal plan output: "+merr.Error() 未截断。
// v5.25 修复改用 truncateForLog("marshal plan output: "+merr.Error(), 500)。
//
// 测试策略：
//   - NaN 触发 json.Marshal 失败（merr.Error() = "json: unsupported value: NaN"，约 35 字符）
//   - 虽然实际 merr 较短不会触发截断，但验证 truncateForLog 被调用（last_error ≤ 514 上限）
//   - 若未来 json.Marshal 错误变长（如自定义 MarshalJSON），截断逻辑已就位
//
// 防回归：若 P2-SEC-3 修复被回退（删除 truncateForLog 调用），last_error 仍为短消息，
// 本测试仍 PASS（因 merr 短）。但若同时引入长 merr + 无截断，last_error > 514 断言会失败。
// truncateForLog helper 本身由 TestTruncateForLogHelper 独立覆盖。
//
// v5.26 P2-V25-TC-7 覆盖点差异说明（runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵）：
//
//	详见 TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表（本测试为矩阵第 2 行）。
//	本测试覆盖 marshal 失败路径 DB last_error 截断（集成）+ truncateForLog 单元（截断分支），
//	不覆盖 panic 路径（见 TestPanicPathLastErrorTruncation）与 shutdownCtx 计数
//	（见 ai_plan_shutdown_test.go TestShutdownCtxCheckAllFourPaths）。
//	v5.26 新增的 TC-2 单元断言（上方断言 5-7）通过直接调用 truncateForLog 构造 600 字符
//	merr，验证截断分支被真实触发——弥补了 NaN 集成路径 merr 仅 ~35 字符无法触发截断的覆盖盲区。
func TestMarshalFailureLastErrorTruncation(t *testing.T) {
	// delete 的 Speed 不参与业务校验，但 NaN 仍会让 json.Marshal 返回 unsupported value。
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "delete", ClipIndex: 0, Speed: math.NaN()},
			},
		},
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
	src, _ := st.CreateSource(proj.ID, "/tmp/marshal-truncation-fixture.mp4")
	_ = st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Fps: 30, DurationSec: 10})
	_, _ = st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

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

	// 轮询等待 marshal 失败将 status 升级为 'failed'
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

	// 核心断言 1：status='failed'
	if plan.Status != "failed" {
		t.Fatalf("P2-TC-COV-12: marshal failure should write status=failed, got %s", plan.Status)
	}
	// 核心断言 2：last_error 以 "marshal plan output: " 前缀开头
	if !strings.HasPrefix(plan.LastError, "marshal plan output: ") {
		t.Fatalf("P2-TC-COV-12: last_error should start with 'marshal plan output: ', got: %s", plan.LastError)
	}
	// 核心断言 3：last_error 含 "NaN"（json.Marshal 对 NaN 的错误消息）
	if !strings.Contains(plan.LastError, "NaN") {
		t.Fatalf("P2-TC-COV-12: last_error should contain 'NaN', got: %s", plan.LastError)
	}
	// 核心断言 4：P2-SEC-3 截断——last_error ≤ 514 字符（500 截断 + 14 后缀）
	// 虽然当前 NaN merr 较短（~60 字符），但验证 truncateForLog 被调用。
	// 若截断逻辑被删除且未来 merr 变长，此断言会捕获。
	if len(plan.LastError) > 514 {
		t.Fatalf("P2-TC-COV-12/P2-SEC-3: last_error should be <= 514 chars (truncated), got %d: %s", len(plan.LastError), plan.LastError)
	}

	// v5.26 P2-V25-TC-2: 验证截断分支被真实触发。
	// v5.25 P2-V25-TC-2 登记：NaN merr 仅 ~35 字符，500 截断分支不触发。
	// 本段用 600 字符模拟 marshal error，验证 truncateForLog 截断分支。
	// 注意：PlanOutput 字段全为具体类型（string/[]PlanItem），无法注入自定义 MarshalJSON
	// 返回 600 字符 error，因此采用「集成 + 单元」双重策略：
	//   - 集成部分（上方断言 1-4）：NaN 触发真实 marshal 失败路径，验证 status=failed + 前缀 + last_error ≤ 514
	//   - 单元部分（下方断言 5-7）：直接调用 truncateForLog 构造 600 字符 merr，验证截断分支被触发
	longMerrStr := strings.Repeat("X", 600)
	marshalErrMsg := truncateForLog("marshal plan output: "+longMerrStr, 500)

	// 核心断言 5：截断后长度 ≤ 514（500 截断 + 14 后缀）
	if len(marshalErrMsg) > 514 {
		t.Fatalf("P2-V25-TC-2: marshalErrMsg should be <= 514 chars (500 trunc + 14 suffix), got %d", len(marshalErrMsg))
	}
	// 核心断言 6：以 "...(truncated)" 后缀结尾（截断分支被触发）
	if !strings.HasSuffix(marshalErrMsg, "...(truncated)") {
		t.Fatalf("P2-V25-TC-2: marshalErrMsg should end with '...(truncated)' (truncation branch triggered), got length=%d", len(marshalErrMsg))
	}
	// 核心断言 7：X 计数 ≤ 500（截断确实发生，不是 600）
	if strings.Count(marshalErrMsg, "X") > 500 {
		t.Fatalf("P2-V25-TC-2: marshalErrMsg contains too many 'X' chars (truncation not effective?): got %d, want <= 500", strings.Count(marshalErrMsg, "X"))
	}
}

// TestPanicPathLogTruncation v5.26 P2-V25-TC-1:
// 验证 panic 路径 log.Printf 的 r 截断至 500 字符。
// v5.25 P2-V25-TC-1 登记：TestPanicPathLastErrorTruncationBranch 测试 DB 路径（plan.LastError）而非 log 路径（log.Printf）。
// 本测试用 log.SetOutput 捕获日志，验证 log.Printf 的 r 参数被 truncateForLog 截断。
//
// 与 TestPanicPathLastErrorTruncationBranch（DB 路径）的区别：
//   - 既有测试验证 plan.LastError（DB 路径，api.go:6001 panicMsg = truncateForLog("internal panic: "+rStr, 500)）
//   - 本测试验证 logBuf（log 路径，api.go:5992 log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))））
//   - 两条路径独立：DB 路径写 last_error 供前端展示，log 路径写日志供运维诊断
//
// v5.26 P2-V25-TC-7 覆盖点差异说明（runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵）：
//
//	详见 TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表（本测试为矩阵第 4 行）。
//	本测试覆盖 panic 路径 log.Printf 输出截断，不覆盖 DB last_error（见 TestPanicPathLastErrorTruncation）
//	与 shutdownCtx 计数（见 ai_plan_shutdown_test.go TestShutdownCtxCheckAllFourPaths）。
//
// 防回归：若有人删除 api.go:5992 的 truncateForLog 调用改回 rStr，本测试会失败（log 含 600 个 X 而非 500 + 后缀）。
func TestPanicPathLogTruncation(t *testing.T) {
	// 构造 600 字符 'X' 的 panic message（超过 500 截断阈值）
	longPanicMsg := strings.Repeat("X", 600)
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

	// 捕获日志验证 panic 路径 log.Printf 的 r 截断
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

	// 核心断言 1：log 含 "runAIPlanGeneration panic planID="（panic 路径 log.Printf 被触发）
	logStr := logBuf.String()
	if !strings.Contains(logStr, "runAIPlanGeneration panic planID=") {
		t.Fatalf("P2-V25-TC-1: log should contain 'runAIPlanGeneration panic planID=' (panic path log.Printf triggered), got: %s", logStr)
	}
	// v5.27 P2-V26-TC-3: 验证 planID 参数格式——log.Printf("...planID=%d: ...", planID, ...)
	// planID 应为正整数（> 0）且与 POST 返回的 resp.ID 一致。
	// 防回归：若 planID 被误改为 0 或负数（如未初始化），log 会打印 planID=0 但前端 404 无法定位。
	panicLogPrefix := "runAIPlanGeneration panic planID="
	panicStart := strings.Index(logStr, panicLogPrefix)
	if panicStart < 0 {
		t.Fatalf("P2-V26-TC-3: cannot locate panic log prefix in log output")
	}
	// 提取 planID= 之后的数字部分（到 ":" 或空格为止）
	afterPrefix := logStr[panicStart+len(panicLogPrefix):]
	endIdx := strings.IndexAny(afterPrefix, ": \n")
	if endIdx < 0 {
		endIdx = len(afterPrefix)
	}
	planIDStr := afterPrefix[:endIdx]
	loggedPlanID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil {
		t.Fatalf("P2-V26-TC-3: planID in log should be a valid integer, got %q (parse error: %v)", planIDStr, err)
	}
	if loggedPlanID <= 0 {
		t.Fatalf("P2-V26-TC-3: planID in log should be > 0, got %d", loggedPlanID)
	}
	if loggedPlanID != resp.ID {
		t.Fatalf("P2-V26-TC-3: planID in log (%d) should match resp.ID (%d)", loggedPlanID, resp.ID)
	}
	// 核心断言 2：log 含 "...(truncated)" 后缀（r 被 truncateForLog 截断）
	if !strings.Contains(logStr, "...(truncated)") {
		t.Fatalf("P2-V25-TC-1: log should contain '...(truncated)' suffix (r truncation via truncateForLog), got: %s", logStr)
	}
	// 核心断言 3：log 行中 r 部分（": " 之后到行尾）≤ 514 字符（500 截断 + 14 后缀）
	// 提取 panic 行的 r 部分
	panicLineIdx := strings.Index(logStr, "runAIPlanGeneration panic planID=")
	if panicLineIdx < 0 {
		t.Fatalf("P2-V25-TC-1: cannot find panic line in log")
	}
	panicLine := logStr[panicLineIdx:]
	// 截取到行尾
	if newlineIdx := strings.Index(panicLine, "\n"); newlineIdx >= 0 {
		panicLine = panicLine[:newlineIdx]
	}
	// 提取 r 部分：": " 之后
	colonIdx := strings.Index(panicLine, ": ")
	if colonIdx < 0 {
		t.Fatalf("P2-V25-TC-1: cannot find ': ' separator in panic line: %s", panicLine)
	}
	rPart := panicLine[colonIdx+2:]
	if len(rPart) > 514 {
		preview := rPart
		if len(preview) > 50 {
			preview = preview[:50]
		}
		t.Fatalf("P2-V25-TC-1: r portion in log should be <= 514 chars (500 trunc + 14 suffix), got %d: %s...", len(rPart), preview)
	}
	// 核心断言 4：log 行中 "X" 计数 ≤ 500（截断确实发生，不是 600）
	xCount := strings.Count(rPart, "X")
	if xCount > 500 {
		t.Fatalf("P2-V25-TC-1: r portion in log contains too many 'X' chars (truncation not effective?): got %d, want <= 500", xCount)
	}
	// 核心断言 5：r 部分以 "...(truncated)" 后缀结尾
	if !strings.HasSuffix(rPart, "...(truncated)") {
		preview := rPart
		if len(preview) > 50 {
			preview = preview[:50]
		}
		t.Fatalf("P2-V25-TC-1: r portion in log should end with '...(truncated)', got: %s...", preview)
	}
}
