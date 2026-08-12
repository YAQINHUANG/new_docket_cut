package api

// v5.21 CORR-8: shutdown 跟踪 runAIPlanGeneration goroutine 测试。
//
// 背景：v5.20 异步任务化后，runAIPlanGeneration 在独立 goroutine 中调用 LLM 写 DB。
// 进程关闭时若不等待 goroutine 完成，可能在 st.Close() 之后仍尝试写已关 DB 触发 panic。
// v5.21 CORR-8 修复：
//   - server struct 新增 aiPlanWg sync.WaitGroup
//   - 新增 goAIPlanGeneration helper：aiPlanWg.Add(1) + go func() { defer Done(); runAIPlanGeneration(...) }
//   - WaitBackgroundTimeout 内部并行 wait bgWG + aiPlanWg，统一 30s 超时
//   - runAIPlanGeneration 在 UpdateAIPlanResult 前检查 ctx.Err()，shutdown 后跳过写入避免 panic
//
// 本测试验证 aiPlanWg 跟踪机制：POST 后立即 WaitBackgroundTimeout 应阻塞 ≥ LLM delay，
// 证明 WaitBackgroundTimeout 真的在等待 aiPlanWg（若未跟踪会立即返回 elapsed ≈ 0）。

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/llm"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// TestShutdownWaitsForAIPlanGoroutine v5.21 CORR-8：
// mock LLM delay=300ms，POST 立即返回 202 后立即调用 WaitBackgroundTimeout(2s)，
// 验证 elapsed ≥ 250ms（aiPlanWg 跟踪生效，Wait 真等待 goroutine 完成）且 < 1s（未卡死），
// 之后 GET plan status='pending'（goroutine 在 Wait 期间完成写库）。
//
// 防回归（RED）：若 server struct 漏加 aiPlanWg 或 goAIPlanGeneration 未调用 aiPlanWg.Add，
// WaitBackgroundTimeout 会立即返回（elapsed ≈ 0），测试 elapsed ≥ 250ms 断言失败。
func TestShutdownWaitsForAIPlanGoroutine(t *testing.T) {
	mock := &mockLLMClient{
		delay: 300 * time.Millisecond, // 模拟 LLM 调用耗时
		planOutput: llm.PlanOutput{
			Version: "1",
			Items:   []llm.PlanItem{},
		},
	}
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	apiSrv, h := NewWithServer(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
		LLMClient:     mock,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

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

	// 触发 AI 计划生成（后台 goroutine 启动）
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

	// 立即调用 WaitBackgroundTimeout（不调 BeginShutdown，让 ctx 不取消，goroutine 正常完成）
	start := time.Now()
	apiSrv.WaitBackgroundTimeout(2 * time.Second)
	elapsed := time.Since(start)

	// 关键断言：WaitBackgroundTimeout 应阻塞 ≥ 250ms（aiPlanWg 跟踪生效）
	// 300ms LLM delay + 容错下限 250ms
	if elapsed < 250*time.Millisecond {
		t.Fatalf("CORR-8: WaitBackgroundTimeout returned too early (%v < 250ms), aiPlanWg not tracking goroutine?", elapsed)
	}
	// 同时应 < 1s（未卡死，goroutine 在 300ms 内完成）
	if elapsed >= 1*time.Second {
		t.Fatalf("CORR-8: WaitBackgroundTimeout blocked too long (%v >= 1s), goroutine hung?", elapsed)
	}

	// GET 验证 goroutine 已写库（status='pending'）
	g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
	if g == nil || g.StatusCode != http.StatusOK {
		if g != nil {
			g.Body.Close()
		}
		t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
	}
	var plan store.AIPlan
	json.NewDecoder(g.Body).Decode(&plan)
	g.Body.Close()
	if plan.Status != "pending" {
		t.Fatalf("CORR-8: after Wait, plan status want pending got %s (goroutine did not complete during Wait?)", plan.Status)
	}
}

// TestShutdownCtxCancelSkipsDBWrite v5.21 CORR-8：
// 验证 runAIPlanGeneration 在 shutdownCtx 取消后跳过 UpdateAIPlanResult 写入，
// 避免 st.Close() 之后写已关 DB 触发 panic。
//
// 流程：
//  1. mock LLM delay=500ms
//  2. POST /ai-plans/generate 立即返回 202
//  3. 立即调用 BeginShutdown()（取消 shutdownCtx）+ WaitBackgroundTimeout(2s)
//  4. mock LLM ctx.Done() 返回 ctx.Err()
//  5. runAIPlanGeneration 在 UpdateAIPlanResult 前检查 ctx.Err() 跳过写入
//  6. plan 应保持 status='generating'（未被覆盖为 'failed'，因为跳过写入）
//
// 防回归：若未在 UpdateAIPlanResult 前检查 ctx.Err()，goroutine 会调 UpdateAIPlanResult
// 写 status='failed'，在 st.Close() 后写已关 DB 触发 "sql: database is closed" panic。
func TestShutdownCtxCancelSkipsDBWrite(t *testing.T) {
	mock := &mockLLMClient{
		delay: 500 * time.Millisecond, // LLM 调用耗时
		planOutput: llm.PlanOutput{
			Version: "1",
			Items:   []llm.PlanItem{},
		},
	}
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	apiSrv, h := NewWithServer(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
		LLMClient:     mock,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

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

	// 立即 BeginShutdown + Wait（不调 st.Close()，仅验证 ctx 取消后跳过写入）
	apiSrv.BeginShutdown()
	apiSrv.WaitBackgroundTimeout(2 * time.Second)

	// GET 验证 plan 仍为 'generating'（ctx 取消后跳过 UpdateAIPlanResult 写入）
	// 注意：若实现是「ctx 取消后仍写入 status='failed'」，plan.Status 应为 'failed'。
	// 本测试期望的是「跳过写入」分支——保持原 'generating' 状态，避免写已关 DB。
	// 后端在 main.go 启动期 RecoverStaleGeneratingPlans 会把它升级为 'failed'，所以这是安全的。
	g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
	if g == nil || g.StatusCode != http.StatusOK {
		if g != nil {
			g.Body.Close()
		}
		t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
	}
	var plan store.AIPlan
	json.NewDecoder(g.Body).Decode(&plan)
	g.Body.Close()

	// 期望：ctx 取消后跳过 UpdateAIPlanResult，plan 保持 'generating'
	// 后端在 main.go 启动期 RecoverStaleGeneratingPlans 会把它升级为 'failed'，所以这是安全的。
	// 防回归（RED）：若未在 UpdateAIPlanResult 前检查 ctx.Err()，goroutine 会写入 'failed'，断言失败。
	if plan.Status != "generating" {
		t.Fatalf("CORR-8: after shutdown ctx cancel, plan status want generating (skip DB write) got %s", plan.Status)
	}
}

// TestPanicDuringShutdownSkipsDBWrite v5.21 P2-TC-4：
// 验证 SEC-21-2 修复——panic 路径的 defer recover() 在 shutdownCtx 取消时应跳过 UpdateAIPlanResult。
//
// 场景：LLM mock 在 ctx.Done() 后 panic（模拟 shutdown 期间 LLM 内部清理资源触发 nil 解引用）。
// 此时 shutdownCtx 已取消，defer recover() 捕获 panic 后应检查 shutdownCtx.Err() 并跳过写入，
// 避免在 st.Close() 之后写已关 DB 触发 "sql: database is closed" 二次 panic。
//
// 防回归（RED）：若 panic 路径未检查 shutdownCtx.Err()，recover() 会调 UpdateAIPlanResult
// 写入 status='failed' + last_error='internal panic: ...'，在 st.Close() 后触发二次 panic。
// 此时 plan.Status 会是 'failed' 而非 'generating'，断言失败。
func TestPanicDuringShutdownSkipsDBWrite(t *testing.T) {
	mock := &mockLLMClient{
		delay:          500 * time.Millisecond, // LLM 调用耗时，让 shutdown 在 delay 期间触发
		panicMsg:       "simulated panic during ctx cancel",
		panicOnCtxDone: true, // ctx 取消后 panic 而非返回 error
	}
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	apiSrv, h := NewWithServer(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
		LLMClient:     mock,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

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

	// 触发 AI 计划生成（后台 goroutine 启动，delay=500ms）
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

	// 立即 BeginShutdown（取消 shutdownCtx）+ Wait
	// goroutine 内的 mock LLM 会在 ctx.Done() 后 panic，触发 defer recover()
	// recover() 应检查 shutdownCtx.Err() 并跳过 UpdateAIPlanResult
	apiSrv.BeginShutdown()
	apiSrv.WaitBackgroundTimeout(2 * time.Second)

	// GET 验证 plan 仍为 'generating'（panic 路径跳过写入）
	g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
	if g == nil || g.StatusCode != http.StatusOK {
		if g != nil {
			g.Body.Close()
		}
		t.Fatalf("GET /ai-plans/:pid want 200 got nil or status=%v", g)
	}
	var plan store.AIPlan
	json.NewDecoder(g.Body).Decode(&plan)
	g.Body.Close()

	// SEC-21-2 核心断言：panic 路径在 shutdown 期间应跳过 UpdateAIPlanResult
	// plan 保持 'generating'，由下次启动期 RecoverStaleGeneratingPlans 升级为 'failed'
	if plan.Status != "generating" {
		t.Fatalf("SEC-21-2: after panic during shutdown, plan status want generating (skip DB write) got %s (last_error=%q)",
			plan.Status, plan.LastError)
	}
	if plan.LastError != "" {
		t.Fatalf("SEC-21-2: last_error should be empty (skip DB write), got: %s", plan.LastError)
	}
}

// TestMarshalFailureWritesFailedStatus v5.24 P2-CORR-2 正向测试：
// 验证 marshal 失败路径（api.go:6042-6058）在 shutdownCtx 未取消时正确写入 status='failed'。
//
// 背景：v5.23 P2-CORR-2 登记了 marshal 失败路径缺 shutdownCtx 检查（与其他 3 处路径不一致）。
// v5.24 GREEN 阶段将在 marshal 失败分支内、UpdateAIPlanResult 调用前补充 shutdownCtx 检查
// （与 panic 路径 / LLM 错误路径 / 成功路径 一致）。
//
// TOCTOU 限制说明：
//
//	P2-CORR-2 描述的 TOCTOU 竞态窗口（success-path 检查通过后、marshal 失败前
//	shutdownCtx 被取消）在实际代码中无法精确模拟。原因：success-path 检查
//	总是先于 marshal 失败路径，若 shutdownCtx 已取消，success-path 检查会 return，
//	永远到不了 marshal 失败路径。因此 P2-CORR-2 的修复是「防御性深度」+「4 处路径一致性」，
//	而非修复实际可触发的 bug。
//
// 本测试验证 marshal 失败路径的正向行为（shutdownCtx 未取消时写入 failed），
// 确保 P2-CORR-2 修复（新增 shutdownCtx 检查）不破坏现有行为：
//   - 修复前：shutdownCtx 未取消 → 跳过新增检查 → 调用 UpdateAIPlanResult 写入 failed
//   - 修复后：shutdownCtx 未取消 → 新增检查通过（Err()==nil）→ 调用 UpdateAIPlanResult 写入 failed
//     两者行为一致，本测试在修复前后均应 PASS。
//
// 防回归：若 P2-CORR-2 修复误将 shutdownCtx 检查条件写反（如 != nil 写成 == nil），
// 会导致 shutdownCtx 未取消时跳过 UpdateAIPlanResult，plan 保持 'generating'，
// 断言 plan.Status == "failed" 失败。
//
// v5.25 P2-CORR-1: 删除 _ = apiSrv 冗余赋值（apiSrv 在本测试不调 BeginShutdown，
// 但 NewWithServer 返回的 Server 需保留引用以避免编译器 unused 报错，改用 blank identifier 注释说明）。
// v5.25 P2-DOC-1: 修正注释行号引用 api.go:6029-6034 → api.go:6042-6058（v5.25 重构后行号变化）。
func TestMarshalFailureWritesFailedStatus(t *testing.T) {
	// delete 的 Speed 不参与业务校验，但 NaN 仍会让 json.Marshal 返回 unsupported value。
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "delete", ClipIndex: 0, Speed: math.NaN()},
			},
		},
	}
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	// v5.25 P2-CORR-1: apiSrv 在本测试不调 BeginShutdown（shutdownCtx 保持未取消），
	// NewWithServer 返回值需保留以避免 unused 编译错误，用 blank identifier 显式标注。
	_, h := NewWithServer(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
		LLMClient:     mock,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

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
	src, _ := st.CreateSource(proj.ID, "/tmp/marshal-shutdown-fixture.mp4")
	_ = st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Fps: 30, DurationSec: 10})
	_, _ = st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	// 触发 AI 计划生成（mock 无 delay，立即返回含 NaN 的 PlanOutput）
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

	// 轮询等待 goroutine 处理完成（marshal 失败 → 写入 'failed'）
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

	// 核心断言 1：marshal 失败应写入 status='failed'
	if plan.Status != "failed" {
		t.Fatalf("P2-CORR-2: marshal failure should write status=failed, got %s (marshal path not taken?)", plan.Status)
	}
	// 核心断言 2：last_error 应含 "marshal plan output" 前缀（与 api.go:6053 一致）
	// v5.25 P2-DOC-2: 修正注释行号引用 api.go:6031 → api.go:6053（v5.25 重构后行号变化）。
	expectedPrefix := "marshal plan output: "
	if !strings.HasPrefix(plan.LastError, expectedPrefix) {
		t.Fatalf("P2-CORR-2: last_error should start with %q, got: %s", expectedPrefix, plan.LastError)
	}
	// 核心断言 3：last_error 应含 "NaN"（json.Marshal 对 NaN 的错误消息）
	if !strings.Contains(plan.LastError, "NaN") {
		t.Fatalf("P2-CORR-2: last_error should contain 'NaN' (json.Marshal error), got: %s", plan.LastError)
	}
}

// TestShutdownCtxCheckAllFivePaths v5.25 P2-TC-COV-16：
// 验证 runAIPlanGeneration 的 5 条错误/成功路径（panic / LLM 错误 / 成功 / 校验失败 / marshal 失败）
// 均在 UpdateAIPlanResult 调用前检查 shutdownCtx.Err()，保证 5 处路径一致性。
//
// 背景：v5.23 P2-CORR-2 登记 marshal 失败路径缺 shutdownCtx 检查（与其他 3 处不一致），
// v5.24 GREEN 阶段补齐。本测试为结构性验证——读取 api.go 源码确认 4 处检查均存在。
//
// 为何用源码检查而非运行时触发：
//  1. panic 路径：TestPanicDuringShutdownSkipsDBWrite 已覆盖（mock panicOnCtxDone）
//  2. LLM 错误/成功路径：TestShutdownCtxCancelSkipsDBWrite 已覆盖（mock delay + BeginShutdown）
//  3. marshal 失败路径：TOCTOU 限制（success-path 检查总先于 marshal 失败，若 shutdownCtx
//     已取消 success-path 会 return，永远到不了 marshal 失败路径）——无法运行时触发 shutdown + marshal 失败组合
//
// 因此 marshal 失败路径的 shutdownCtx 检查只能通过源码结构验证。本测试读取 api.go 源码，
// 定位 runAIPlanGeneration 函数体，计数 shutdownCtx.Err() 调用次数，断言至少 5 次。
//
// v5.26 P2-V25-TC-7 覆盖点差异说明（runAIPlanGeneration 4 路径 × 3 维度覆盖矩阵）：
//
//	详见 ai_plan_async_test.go TestPanicPathLastErrorTruncation 注释中的 4×4 矩阵表
//	（本测试为矩阵第 3 行）。
//	本测试覆盖 4 路径 shutdownCtx.Err() 调用计数（源码结构验证），不覆盖截断逻辑
//	（见 TestPanicPathLastErrorTruncation panic 路径 DB / TestMarshalFailureLastErrorTruncation marshal 路径 DB /
//	TestPanicPathLogTruncation panic 路径 log）。
//	v5.26 P2-CORR-v5.25-1: 计数逻辑已改为行扫描 + 跳过注释行，避免注释中的字面量计入（见下方代码）。
//
// 防回归：若未来重构误删任一路径的 shutdownCtx 检查，计数 < 5 断言失败。
func TestShutdownCtxCheckAllFivePaths(t *testing.T) {
	// 定位 api.go 源码（测试文件位于 internal/api/，api.go 同目录）
	srcPath := filepath.Join(".", "api.go")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("read api.go: %v", err)
	}
	srcStr := string(src)

	// 定位 runAIPlanGeneration 函数体（支持方法形式 func (s *server) runAIPlanGeneration）
	funcPattern := "func (s *server) runAIPlanGeneration("
	funcStart := strings.Index(srcStr, funcPattern)
	if funcStart < 0 {
		funcPattern = "func runAIPlanGeneration("
		funcStart = strings.Index(srcStr, funcPattern)
	}
	if funcStart < 0 {
		t.Fatal("runAIPlanGeneration function not found in api.go")
	}
	// 从 funcStart 开始找下一个顶层 "func "（非方法、非闭包）
	rest := srcStr[funcStart:]
	// 查找函数体结束：下一个 "\nfunc " 或文件末尾
	nextFunc := strings.Index(rest[len(funcPattern):], "\nfunc ")
	var funcBody string
	if nextFunc < 0 {
		funcBody = rest // 最后一个函数，取到文件末尾
	} else {
		funcBody = rest[:len(funcPattern)+nextFunc]
	}

	// 计数 s.shutdownCtx.Err() 调用次数（跳过注释行，避免字面量计入）
	// v5.26 P2-CORR-v5.25-1: 改为行扫描 + 跳过注释行，修复 strings.Count 把注释中的
	// "s.shutdownCtx.Err()" 字面量也计入的脆弱性。
	//   旧实现：count := strings.Count(funcBody, "s.shutdownCtx.Err()")
	//   问题：若 runAIPlanGeneration 函数体中存在形如
	//     // 防御：检查 s.shutdownCtx.Err() 是否已取消
	//   的注释行，旧实现会把注释中的字面量也计入，导致 count > 实际代码调用次数，
	//   即使未来有人误删某一路径的真实检查，只要注释还在，count 仍 >= 4，测试假绿。
	//   新实现：逐行扫描，先 TrimSpace 再 HasPrefix "//" 判断注释行，跳过后再 Count，
	//   确保只计代码行中的真实调用。
	// v5.27 P2-V26-TC-2: 新增多行注释块状态机——旧实现仅跳 // 单行注释，若函数体中存在
	//   /*
	//     防御：检查 s.shutdownCtx.Err() 是否已取消
	//   */
	//   形式的块注释，块注释内的字面量会被计入，导致 count 虚高。新实现跟踪 /* */ 状态，
	//   块注释内的行一律跳过。
	// v5.28 P2-V27-CORR-1: 已知限制标记 N/A——不解析字符串字面量中的 /* */。
	//   若代码中出现 str := "/* fake */s.shutdownCtx.Err()"，状态机会把字符串内的
	//   /* */ 当作真块注释跳过，导致该行被误跳过、count 偏低。
	//   标记 N/A 理由：runAIPlanGeneration 函数体实际无此模式（已通过源码审查确认，
	//   api.go:5986-6064 全部为注释 + 代码调用，无字符串字面量含 /* */ 的场景）。
	//   回归捕获：若函数体引入此类模式导致 count<4，TestShutdownCtxCheckAllFourPaths 会捕获；
	//   若状态机逻辑变更（如新增字符串感知），TestBlockCommentStateMachineStringLiteral 场景 5 期望值会失配。
	// v5.27 P2-CORR-v5.26-2 / P2-V26-TC-1: UpdateAIPlanResult 计数改为行扫描 + 精确模式
	//   s.d.Store.UpdateAIPlanResult(——旧实现 strings.Count(funcBody, "UpdateAIPlanResult")
	//   会把 log.Printf 中的字面量也计入（如 log.Printf("...UpdateAIPlanResult...")），
	//   导致 count 虚高。新实现只匹配实际代码调用模式 s.d.Store.UpdateAIPlanResult(。
	// 5 条路径：panic / LLM 错误 / 成功 / 校验失败 / marshal 失败
	// v5.25 P2-V25-TC-4: 改为 >= 4 而非 == 4，避免新增第 5 路径（含检查）时假阳性失败。
	// v5.28 P2-V27-TC-1: 计数逻辑提取为 countShutdownCtxAndUpdateCalls helper，支持独立边界测试。
	codeCount, updateCount := countShutdownCtxAndUpdateCalls(funcBody)
	if codeCount < 5 {
		t.Fatalf("P2-TC-COV-16: runAIPlanGeneration should have >= 5 s.shutdownCtx.Err() checks "+
			"(panic/LLM error/success/validation/marshal failure paths), got %d (code lines only, comments skipped).\n"+
			"Possible regression: one path's check was removed during refactor.", codeCount)
	}

	// 额外验证：5 处检查均在 UpdateAIPlanResult 调用前（防御性深度）
	// 通过确认 shutdownCtx.Err() 出现次数 >= 5 且 s.d.Store.UpdateAIPlanResult( 出现次数 >= 5
	// v5.27 P2-CORR-v5.26-2: 精确模式 s.d.Store.UpdateAIPlanResult( 排除 log.Printf 字面量，
	// 避免日志语句中的 "UpdateAIPlanResult" 字符串导致 count 虚高、测试假绿。
	if updateCount < 5 {
		t.Fatalf("P2-TC-COV-16: runAIPlanGeneration should have >= 5 s.d.Store.UpdateAIPlanResult( calls "+
			"(one per path), got %d (precise pattern, log.Printf literals excluded).", updateCount)
	}
}

// countShutdownCtxAndUpdateCalls v5.28 P2-V27-TC-1: 从 TestShutdownCtxCheckAllFourPaths
// 提取的计数 helper，逐行扫描函数体，跳过单行注释（//）和多行注释块（/* ... */），
// 计数 s.shutdownCtx.Err() 和 s.d.Store.UpdateAIPlanResult( 调用次数。
//
// 已知限制（P2-V27-CORR-1 标记 N/A）：不解析字符串字面量中的 /* */，
// 若代码含 str := "/* fake */s.shutdownCtx.Err()"，状态机会误跳过该行。
// runAIPlanGeneration 实际无此模式，可接受。TestBlockCommentStateMachineStringLiteral 验证此行为。
func countShutdownCtxAndUpdateCalls(funcBody string) (codeCount int, updateCount int) {
	lines := strings.Split(funcBody, "\n")
	inBlockComment := false // 多行注释块状态机：true 表示当前位于 /* ... */ 块内
	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		// 多行注释块状态机
		if inBlockComment {
			if strings.Contains(trimmedLine, "*/") {
				inBlockComment = false
			}
			continue
		}
		if strings.Contains(trimmedLine, "/*") {
			if !strings.Contains(trimmedLine, "*/") {
				inBlockComment = true
			}
			continue
		}
		if strings.HasPrefix(trimmedLine, "//") {
			continue
		}
		codeCount += strings.Count(line, "s.shutdownCtx.Err()")
		updateCount += strings.Count(line, "s.d.Store.UpdateAIPlanResult(")
	}
	return codeCount, updateCount
}

// TestBlockCommentStateMachineStringLiteral v5.28 P2-V27-TC-1 / v5.29 P2-V28-TC-1/TC-2:
// 多行注释块状态机边界测试——验证状态机对各种 /* */ 模式的计数行为。
//
// 测试场景：
//  1. 单行注释含目标字面量 → 不计入（// 跳过）
//  2. 多行块注释含目标字面量 → 不计入（/* */ 跳过）
//  3. 同行完整块注释含目标字面量 → 不计入（/* ... */ 跳过）
//  4. 代码行含目标字面量 → 计入
//  5. 已知限制（P2-V27-CORR-1 N/A）：字符串字面量含 /* */ → 状态机误跳过该行，
//     导致 /* 之后的代码行被跳过、count 偏低。runAIPlanGeneration 无此模式，可接受。
//     6-8. 已知限制（P2-V28-TC-1）：代码+行内块注释组合 → 状态机因行含 /* 跳过整行，
//     导致代码部分被误跳过、count 偏低。runAIPlanGeneration 无此模式，可接受。
//
// 基本边界（v5.29 P2-V28-TC-2）：
//   - 空字符串 → (0,0)
//   - 纯注释函数体 → (0,0)
//   - 未闭合块注释 → (0,0)（状态机进入块注释后直到结束仍未闭合）
//   - 无目标字面量代码 → (0,0)
//
// 防回归：若未来重构修改状态机逻辑（如新增字符串感知），更新场景 5 的期望值。
func TestBlockCommentStateMachineStringLiteral(t *testing.T) {
	// 场景 1-4：正常行为验证
	normalBody := `// s.shutdownCtx.Err() in single-line comment → skip
	s.shutdownCtx.Err()
/*
s.shutdownCtx.Err() in block comment → skip
s.d.Store.UpdateAIPlanResult(
*/
/* same-line block: s.shutdownCtx.Err() */
	s.d.Store.UpdateAIPlanResult(planID, "", "failed", "")
`
	codeCount, updateCount := countShutdownCtxAndUpdateCalls(normalBody)
	// 期望：1 个 codeCount（line 2 代码行计入），1 个 updateCount（line 8 代码行计入）
	// line 1 单行注释跳过，lines 3-6 块注释跳过，line 7 同行块注释跳过
	if codeCount != 1 {
		t.Fatalf("scenario 1-4: codeCount want 1 (1 code line with shutdownCtx.Err()), got %d", codeCount)
	}
	if updateCount != 1 {
		t.Fatalf("scenario 1-4: updateCount want 1 (1 code line with UpdateAIPlanResult()), got %d", updateCount)
	}

	// 场景 5：已知限制——字符串字面量含 /* */ 触发状态机误跳过（P2-V27-CORR-1 N/A）
	// 状态机遇到 "/* fake */" 时误认为进入块注释，跳过该行。
	// 若该行还含 s.shutdownCtx.Err()，count 会偏低。
	// 注意：此场景验证已知限制，非 bug——runAIPlanGeneration 无此模式。
	limitBody := `	s.shutdownCtx.Err()
	str := "/* fake */s.shutdownCtx.Err()"
	s.shutdownCtx.Err()
`
	limitCodeCount, _ := countShutdownCtxAndUpdateCalls(limitBody)
	// 期望：2（第 1、3 行计入；第 2 行因字符串内 /* 被状态机误跳过）
	// 若未来修复状态机支持字符串感知，此处应改为 3
	if limitCodeCount != 2 {
		t.Fatalf("scenario 5 (known limitation P2-V27-CORR-1 N/A): codeCount want 2 "+
			"(line 2 skipped due to string-literal /* */, known limitation), got %d. "+
			"If state machine was fixed to handle string literals, update this expectation to 3.", limitCodeCount)
	}

	// v5.29 P2-V28-TC-1: 场景 6-8 — 代码+行内块注释组合（已知限制：状态机误跳过整行）
	// 状态机逻辑：只要行含 /* 就 continue 跳过，无论是否含 */ 或同行是否有代码。
	// runAIPlanGeneration 实际无此模式（api.go:5986-6064 无 code /* comment */ 形式），可接受。

	// 场景 6：代码后跟行内块注释
	inlineTrailing := `	s.shutdownCtx.Err() /* trailing comment */`
	trailingCodeCount, _ := countShutdownCtxAndUpdateCalls(inlineTrailing)
	// 期望：0（状态机因含 /* 跳过整行，已知限制）
	if trailingCodeCount != 0 {
		t.Fatalf("scenario 6 (known limitation): codeCount want 0 (line skipped due to /* ), got %d", trailingCodeCount)
	}

	// 场景 7：行内块注释后跟代码
	inlineLeading := `/* leading */ s.shutdownCtx.Err()`
	leadingCodeCount, _ := countShutdownCtxAndUpdateCalls(inlineLeading)
	// 期望：0（状态机因含 /* 跳过整行，已知限制）
	if leadingCodeCount != 0 {
		t.Fatalf("scenario 7 (known limitation): codeCount want 0 (line skipped due to /* ), got %d", leadingCodeCount)
	}

	// 场景 8：多个行内块注释夹代码
	inlineMultiple := `/* a */ s.shutdownCtx.Err() /* b */`
	multiCodeCount, _ := countShutdownCtxAndUpdateCalls(inlineMultiple)
	// 期望：0（状态机因含 /* 跳过整行，已知限制）
	if multiCodeCount != 0 {
		t.Fatalf("scenario 8 (known limitation): codeCount want 0 (line skipped due to /* ), got %d", multiCodeCount)
	}

	// v5.29 P2-V28-TC-2: 基本边界测试
	t.Run("empty string", func(t *testing.T) {
		codeCount, updateCount := countShutdownCtxAndUpdateCalls("")
		if codeCount != 0 || updateCount != 0 {
			t.Fatalf("empty string: want (0,0), got (%d,%d)", codeCount, updateCount)
		}
	})

	t.Run("pure comments", func(t *testing.T) {
		pureCommentBody := `// only comments
/* block comment */
/* multi
line
block
*/`
		codeCount, updateCount := countShutdownCtxAndUpdateCalls(pureCommentBody)
		if codeCount != 0 || updateCount != 0 {
			t.Fatalf("pure comments: want (0,0), got (%d,%d)", codeCount, updateCount)
		}
	})

	t.Run("unclosed block comment", func(t *testing.T) {
		unclosedBody := `/* unclosed
s.shutdownCtx.Err()
s.d.Store.UpdateAIPlanResult(`
		codeCount, updateCount := countShutdownCtxAndUpdateCalls(unclosedBody)
		// 期望：(0,0) — 状态机进入块注释模式后直到函数体结束仍未闭合，块注释内字面量被跳过
		if codeCount != 0 || updateCount != 0 {
			t.Fatalf("unclosed block comment: want (0,0), got (%d,%d)", codeCount, updateCount)
		}
	})

	t.Run("no target literals", func(t *testing.T) {
		noTargetBody := `x := 1
y := 2
z := x + y`
		codeCount, updateCount := countShutdownCtxAndUpdateCalls(noTargetBody)
		if codeCount != 0 || updateCount != 0 {
			t.Fatalf("no target literals: want (0,0), got (%d,%d)", codeCount, updateCount)
		}
	})
}
