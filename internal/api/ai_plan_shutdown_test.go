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
			Items:   []llm.PlanItem{{Action: "split", ClipIndex: 0, AtSec: 5.0}},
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
			Items:   []llm.PlanItem{{Action: "split", ClipIndex: 0, AtSec: 5.0}},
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
		delay:           500 * time.Millisecond, // LLM 调用耗时，让 shutdown 在 delay 期间触发
		panicMsg:        "simulated panic during ctx cancel",
		panicOnCtxDone:  true, // ctx 取消后 panic 而非返回 error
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
// 验证 marshal 失败路径（api.go:6029-6034）在 shutdownCtx 未取消时正确写入 status='failed'。
//
// 背景：v5.23 P2-CORR-2 登记了 marshal 失败路径缺 shutdownCtx 检查（与其他 3 处路径不一致）。
// v5.24 GREEN 阶段将在 marshal 失败分支内、UpdateAIPlanResult 调用前补充 shutdownCtx 检查
// （与 panic 路径 5978-5981 / LLM 错误路径 6004-6007 / 成功路径 6024-6027 一致）。
//
// TOCTOU 限制说明：
//  P2-CORR-2 描述的 TOCTOU 竞态窗口（success-path 检查 6024-6027 通过后、marshal 失败前
//  shutdownCtx 被取消）在实际代码中无法精确模拟。原因：success-path 检查（6024-6027）
//  总是先于 marshal 失败路径（6029-6034），若 shutdownCtx 已取消，success-path 检查会 return，
//  永远到不了 marshal 失败路径。因此 P2-CORR-2 的修复是「防御性深度」+「4 处路径一致性」，
//  而非修复实际可触发的 bug。
//
// 本测试验证 marshal 失败路径的正向行为（shutdownCtx 未取消时写入 failed），
// 确保 P2-CORR-2 修复（新增 shutdownCtx 检查）不破坏现有行为：
//   - 修复前：shutdownCtx 未取消 → 跳过新增检查 → 调用 UpdateAIPlanResult 写入 failed
//   - 修复后：shutdownCtx 未取消 → 新增检查通过（Err()==nil）→ 调用 UpdateAIPlanResult 写入 failed
//   两者行为一致，本测试在修复前后均应 PASS。
//
// 防回归：若 P2-CORR-2 修复误将 shutdownCtx 检查条件写反（如 != nil 写成 == nil），
// 会导致 shutdownCtx 未取消时跳过 UpdateAIPlanResult，plan 保持 'generating'，
// 断言 plan.Status == "failed" 失败。
func TestMarshalFailureWritesFailedStatus(t *testing.T) {
	// NaN 让 json.Marshal 返回 "json: unsupported value: NaN" 错误
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "split", AtSec: math.NaN()},
			},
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
	_ = apiSrv // 防止 unused（本测试不调 BeginShutdown，shutdownCtx 保持未取消）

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
	// 核心断言 2：last_error 应含 "marshal plan output" 前缀（与 api.go:6031 一致）
	expectedPrefix := "marshal plan output: "
	if !strings.HasPrefix(plan.LastError, expectedPrefix) {
		t.Fatalf("P2-CORR-2: last_error should start with %q, got: %s", expectedPrefix, plan.LastError)
	}
	// 核心断言 3：last_error 应含 "NaN"（json.Marshal 对 NaN 的错误消息）
	if !strings.Contains(plan.LastError, "NaN") {
		t.Fatalf("P2-CORR-2: last_error should contain 'NaN' (json.Marshal error), got: %s", plan.LastError)
	}
}
