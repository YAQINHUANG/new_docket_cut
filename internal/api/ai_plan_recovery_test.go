package api

// v5.20 P2-Perf-1 启动期恢复 ai_plans 'generating' 记录的 API 级集成测试。
//
// 背景进程崩溃时若有活跃的 'generating' 记录（对应 goroutine 已死），
// cmd/server/main.go 启动期会调用 store.RecoverStaleGeneratingPlans() 将其升级为 'failed'，
// 让前端轮询 GET /ai-plans/:pid 时拿到 'failed' + last_error，展示「重试」按钮。
//
// 本测试模拟「崩溃前有 1 条 generating 记录」场景，验证：
//   - 调用 RecoverStaleGeneratingPlans 后，记录升级为 'failed'
//   - 通过 GET /api/projects/:id/ai-plans/:pid 可观测到 'failed' 状态
//   - last_error 含「程序异常中断」提示文案
//
// 注意：store 层单元测试在 internal/store/store_test.go 已覆盖 RecoverStaleGeneratingPlans 行为，
// 本测试关注 API 端可观测性（GET 端点能看到恢复后的状态）。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"videoeditor/internal/store"
)

// TestRecoverStaleGeneratingPlansObservableViaAPI v5.20 P2-Perf-1（DRIFT-5 修复）：
// 模拟启动期恢复流程：预置 'generating' 记录 → 调用 RecoverStaleGeneratingPlans →
// 通过 GET /api/projects/:id/ai-plans/:pid 验证状态变为 'failed' + last_error 非空。
// 防回归：若 cmd/server/main.go 漏掉 RecoverStaleGeneratingPlans 调用，
// 残留 'generating' 记录会让前端轮询永不进入终态，UX 卡死在「生成中...」。
func TestRecoverStaleGeneratingPlansObservableViaAPI(t *testing.T) {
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

	// 预置 1 条 'generating' 记录（模拟崩溃前活跃 goroutine）
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")

	// 模拟启动期恢复：调用 store 方法（cmd/server/main.go 启动期会调用一次）
	n, err := st.RecoverStaleGeneratingPlans()
	if err != nil {
		t.Fatalf("RecoverStaleGeneratingPlans: %v", err)
	}
	if n != 1 {
		t.Fatalf("recovered count: want 1, got %d", n)
	}

	// 通过 GET 端点验证状态已升级为 'failed'（端到端可观测性）
	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, planID)))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET want 200 got %d", r.StatusCode)
	}
	var plan store.AIPlan
	json.NewDecoder(r.Body).Decode(&plan)
	if plan.Status != "failed" {
		t.Fatalf("after recovery: status want failed, got %s", plan.Status)
	}
	if plan.LastError == "" {
		t.Fatal("last_error should not be empty after recovery")
	}
	if !strings.Contains(plan.LastError, "程序异常中断") {
		t.Fatalf("last_error should contain '程序异常中断', got: %s", plan.LastError)
	}
}

// TestRecoverStaleGeneratingPlansIdempotentViaAPI v5.20 P2-Perf-1：
// 验证连续调用 RecoverStaleGeneratingPlans 幂等——第二次调用应返回 0（已无 'generating' 记录）。
// 防回归：若恢复逻辑误用 INSERT 而非 UPDATE，连续调用会产生重复 'failed' 记录。
func TestRecoverStaleGeneratingPlansIdempotentViaAPI(t *testing.T) {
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

	// 预置 2 条 'generating' 记录
	st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")
	st.CreateAIPlanWithStatus(proj.ID, "{}", "generating")

	// 第一次调用：恢复 2 条
	n1, _ := st.RecoverStaleGeneratingPlans()
	if n1 != 2 {
		t.Fatalf("first call: want 2 recovered, got %d", n1)
	}

	// 第二次调用：应返回 0（无 'generating' 残留）
	n2, _ := st.RecoverStaleGeneratingPlans()
	if n2 != 0 {
		t.Fatalf("second call: want 0 (idempotent), got %d", n2)
	}

	// 验证 GET /ai-plans 列表能看到 2 条 'failed' 记录
	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans", proj.ID)))
	if r.StatusCode != 200 {
		t.Fatalf("list want 200 got %d", r.StatusCode)
	}
	var listResp struct {
		Plans []store.AIPlan `json:"plans"`
	}
	json.NewDecoder(r.Body).Decode(&listResp)
	if len(listResp.Plans) != 2 {
		t.Fatalf("want 2 plans, got %d", len(listResp.Plans))
	}
	for _, p := range listResp.Plans {
		if p.Status != "failed" {
			t.Errorf("plan %d: status want failed, got %s", p.ID, p.Status)
		}
	}
}
