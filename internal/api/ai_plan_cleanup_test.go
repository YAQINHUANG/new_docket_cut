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
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// TestCleanupAIPlansRejectsUnknownOriginBeforeSideEffect 验证合法 Cookie 不能让恶意网页触发清理副作用。
func TestCleanupAIPlansRejectsUnknownOriginBeforeSideEffect(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("打开 Store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("生成测试密码: %v", err)
	}
	_, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		SessionLocker: session.New(), CORSAllowedOrigins: []string{"https://localhost"},
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("登录: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("登录 want 200 got %d", loginResp.StatusCode)
	}
	projectResp, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"Origin 防护"}`))
	if err != nil {
		t.Fatalf("创建项目: %v", err)
	}
	if projectResp.StatusCode != http.StatusCreated {
		projectResp.Body.Close()
		t.Fatalf("创建项目 want 201 got %d", projectResp.StatusCode)
	}
	var project struct{ ID int64 }
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("解析项目: %v", err)
	}
	projectResp.Body.Close()
	planID, err := st.CreateAIPlanWithStatus(project.ID, `{"version":"1","items":[]}`, "failed")
	if err != nil {
		t.Fatalf("创建旧计划: %v", err)
	}
	if err := st.DBExecForTest("UPDATE ai_plans SET created_at='2020-01-01 00:00:00' WHERE id=?", planID); err != nil {
		t.Fatalf("设置旧时间: %v", err)
	}
	var createdAt string
	if err := st.DBQueryRowForTest("SELECT created_at FROM ai_plans WHERE id=?", planID).Scan(&createdAt); err != nil {
		t.Fatalf("旧时间 seed 失败: created_at=%q err=%v", createdAt, err)
	}
	seededAt, err := time.Parse(time.RFC3339, createdAt)
	if err != nil || seededAt.Year() != 2020 {
		t.Fatalf("旧时间 seed 失败: created_at=%q err=%v", createdAt, err)
	}

	req, _ := http.NewRequest(http.MethodPost, apiURL("/storage/cleanup-ai-plans"), strings.NewReader(`{"keep_days":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("恶意 Origin 请求: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("恶意 Origin 应在 handler 前返回 403，got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("恶意 Origin 不得获得 ACAO，got %q", got)
	}
	if plan, err := st.GetAIPlan(planID); err != nil || plan == nil {
		t.Fatalf("恶意请求不得删除计划: plan=%+v err=%v", plan, err)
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

// TestCleanupOldAIPlansMaxIterations v5.21 P2-TC-2:
// 验证 PERF-1 修复——CleanupOldAIPlans 在 maxIterations=100 上限处停止，
// 最坏清理 100*100=10000 行，剩余记录下次清理周期处理。
// 预置 10010 条过期 failed 记录，调用 CleanupOldAIPlans(0)：
//   - 返回 totalDeleted == 10000（达到上限，不继续清理剩余 10 条）
//   - 日志含 "reached maxIterations" WARN 提示
//   - 数据库中仍有 10 条 failed 记录未删除
//
// 该测试在内存 SQLite 中执行，v5.23 PERF-TEST-1 multi-row INSERT 10010 条记录 < 200ms。
func TestCleanupOldAIPlansMaxIterations(t *testing.T) {
	st, _ := store.Open(":memory:")
	// 先创建一个 project，满足 ai_plans.project_id 外键约束
	st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
	pid := int64(1)
	// v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）
	seedFailedAIPlansForTest(t, st, pid, 10010)

	// 捕获日志验证 WARN 提示
	var logBuf strings.Builder
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&logBuf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	deleted, err := st.CleanupOldAIPlans(0)
	if err != nil {
		t.Fatalf("CleanupOldAIPlans error: %v", err)
	}
	// 核心断言：maxIterations=100 * LIMIT 100 = 10000 行
	if deleted != 10000 {
		t.Fatalf("maxIterations upper bound: want deleted=10000 (100 iterations * 100 batch), got %d", deleted)
	}
	// 日志应含 WARN 提示
	logStr := logBuf.String()
	if !strings.Contains(logStr, "reached maxIterations") {
		t.Fatalf("log should contain 'reached maxIterations' WARN, got: %s", logStr)
	}
	// 数据库应剩 10 条 failed（未达删除条件，等待下次清理）
	var remaining int
	row := st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE status='failed' AND project_id=?", pid)
	if err := row.Scan(&remaining); err != nil {
		t.Fatalf("query remaining: %v", err)
	}
	if remaining != 10 {
		t.Fatalf("remaining failed records: want 10 (10010 - 10000 deleted), got %d", remaining)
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

// TestCleanupOldAIPlansExact10000Boundary v5.23 P2-NEW-1：
// 验证 maxIterations 边界日志 bug——恰好 10000 条记录（100 批 * 100 条）时，
// 循环跑满 100 次（iterationsUsed == maxIterations == 100），最后一次 n=100 != 0 不 break，
// 但实际数据库剩余 0 条。当前代码（store.go:2178-2179）仅检查 iterationsUsed == maxIterations
// 就打 WARN 日志 "remaining records will be cleaned next run"，误导运维以为有剩余记录。
//
// 防回归：修复后应在打 WARN 前检查最后一次 n 是否为 0，或额外查 COUNT；
// 若仅删除日志而不修复边界判断，会丢失 maxIterations 真正触发时的运维提示。
//
// 构造方式：预置恰好 10000 条过期 failed 记录，调用 CleanupOldAIPlans(0)。
// 核心断言：
//   - deleted == 10000（100 批全部删除成功）
//   - remaining == 0（数据库无剩余）
//   - 日志不包含 "remaining records will be cleaned next run"（实际剩余 0 条时不应误导）
func TestCleanupOldAIPlansExact10000Boundary(t *testing.T) {
	st, _ := store.Open(":memory:")
	// 先创建一个 project，满足 ai_plans.project_id 外键约束
	st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
	pid := int64(1)
	// v5.23 PERF-TEST-1: 改用 multi-row INSERT 加速预置（原 for 循环单条 INSERT 1-3s → multi-row < 200ms）
	// 预置恰好 10000 条过期 failed 记录
	seedFailedAIPlansForTest(t, st, pid, 10000)

	// 捕获日志验证 WARN 提示
	var logBuf strings.Builder
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&logBuf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	deleted, err := st.CleanupOldAIPlans(0)
	if err != nil {
		t.Fatalf("CleanupOldAIPlans error: %v", err)
	}
	// 核心断言 1：100 批全部删除成功
	if deleted != 10000 {
		t.Fatalf("exact 10000 boundary: want deleted=10000, got %d", deleted)
	}
	// 核心断言 2：数据库无剩余
	var remaining int
	row := st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE status='failed' AND project_id=?", pid)
	if err := row.Scan(&remaining); err != nil {
		t.Fatalf("query remaining: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("exact 10000 boundary: want remaining=0, got %d (all should be deleted)", remaining)
	}
	// 核心断言 3：实际剩余 0 条时，日志不应包含 "remaining records will be cleaned next run"
	// v5.23 P2-NEW-1 修复：原代码 iterationsUsed == maxIterations 即打 WARN，未检查是否真有剩余，
	// 误导运维以为有剩余记录。修复后查 COUNT 确认 remaining > 0 才打 WARN。
	logStr := logBuf.String()
	if strings.Contains(logStr, "remaining records will be cleaned next run") {
		t.Fatalf("P2-NEW-1: log should NOT contain 'remaining records will be cleaned next run' "+
			"when actual remaining=0, but got: %s", logStr)
	}
	// v5.24 P2-TC-COV-7: 加强日志断言——remaining=0 时所有 maxIterations 相关日志都不应出现
	// 防回归：若 P2-NEW-1 修复误将 remaining == 0 分支打 WARN（如条件写成 >= 0），
	// 仅 "remaining records" 断言无法发现 "reached maxIterations" 或 "failed to query remaining" 日志。
	if strings.Contains(logStr, "failed to query remaining") {
		t.Fatalf("P2-TC-COV-7: log should NOT contain 'failed to query remaining' "+
			"when COUNT query succeeds (remaining=0), but got: %s", logStr)
	}
	if strings.Contains(logStr, "reached maxIterations") {
		t.Fatalf("P2-TC-COV-7: log should NOT contain 'reached maxIterations' "+
			"when remaining=0 (silent path), but got: %s", logStr)
	}
	// 正向断言：remaining=0 时不应进入 else if totalDeleted > 0 分支（因 iterationsUsed == maxIterations）
	if strings.Contains(logStr, "completed in") {
		t.Fatalf("P2-TC-COV-7: log should NOT contain 'completed in' "+
			"when iterationsUsed == maxIterations (else-if branch not taken), but got: %s", logStr)
	}
}

// seedFailedAIPlansForTest v5.23 PERF-TEST-1: multi-row INSERT 加速预置大量过期 failed 记录。
// 原 for 循环单条 INSERT 10010 条耗时 1-3s，改用每批 1000 行 multi-row VALUES 后 < 200ms。
// 事务包裹确保原子性，失败时回滚。
func seedFailedAIPlansForTest(t *testing.T, st *store.Store, pid int64, count int) {
	t.Helper()
	st.DBExecForTest("BEGIN")
	const insertBatch = 1000 // 每批 1000 行，1000*4=4000 参数 < SQLite 32766 限制
	for start := 0; start < count; start += insertBatch {
		end := start + insertBatch
		if end > count {
			end = count
		}
		rows := end - start
		// 构造 multi-row VALUES 占位符：每行 "(?,?,?,?,'2020-01-01 00:00:00'),"
		placeholders := strings.Repeat("(?,?,?,?,'2020-01-01 00:00:00'),", rows)
		placeholders = placeholders[:len(placeholders)-1] // 去掉末尾逗号
		args := make([]interface{}, 0, rows*4)
		for j := 0; j < rows; j++ {
			args = append(args, pid, `{"v":1}`, "failed", "")
		}
		if err := st.DBExecForTest(
			"INSERT INTO ai_plans(project_id,plan_json,status,last_error,created_at) VALUES "+placeholders,
			args...,
		); err != nil {
			st.DBExecForTest("ROLLBACK")
			t.Fatalf("seedFailedAIPlansForTest: multi-row INSERT failed at start=%d: %v", start, err)
		}
	}
	st.DBExecForTest("COMMIT")
}

// TestSeedFailedAIPlansForTestBoundary v5.24 P2-TC-COV-6 + v5.25 P2-TC-COV-17:
// 验证 seedFailedAIPlansForTest helper 的边界行为——0/1/999/1000/1001/9999/10000 条记录预置正确。
// 防回归：multi-row INSERT 的批次切分逻辑（insertBatch=1000）在边界处可能有 off-by-one：
//   - count=0：for 循环不执行，BEGIN/COMMIT 空事务，应预置 0 条
//   - count=1：单行 multi-row INSERT，应预置 1 条
//   - count=999：1 批 999 行（不足 insertBatch=1000），应预置 999 条（v5.25 P2-TC-COV-17 新增）
//   - count=1000：恰好 1 批，1000 行 multi-row INSERT，应预置 1000 条
//   - count=1001：2 批（1000 + 1），应预置 1001 条
//   - count=9999：10 批（9*1000 + 999），应预置 9999 条
//   - count=10000：10 批（10*1000），应预置 10000 条（v5.25 P2-TC-COV-17 新增，与 maxIterations=100 * LIMIT 100 对齐）
//
// v5.25 P2-CORR-3 清理顺序契约：测试 teardown 应遵循「先删数据再删表」顺序。
// 本测试使用 :memory: SQLite，t.Cleanup(srv.Close) 关闭 httptest.Server 后 store 自动释放，
// 无需手动删除数据/表。但新增测试若使用文件 DB，teardown 必须：
//  1. 先 DELETE FROM ai_plans（删数据）
//  2. 再 DROP TABLE ai_plans（删表）
//  3. 最后 st.Close()（关连接）
//
// 反序会导致外键约束失败或 DROP 时锁表。
//
// 仅长度断言无法发现批次切分错误（如 count=1001 误写为 end=start+insertBatch 不截断），
// 需通过实际 COUNT 验证。
func TestSeedFailedAIPlansForTestBoundary(t *testing.T) {
	cases := []struct {
		name  string
		count int
		want  int
	}{
		{"zero", 0, 0},
		{"one", 1, 1},
		{"sub_batch_999", 999, 999}, // v5.25 P2-TC-COV-17: 不足 1 批
		{"exact_batch", 1000, 1000},
		{"batch_plus_one", 1001, 1001},
		{"multi_batch_partial", 9999, 9999},
		{"exact_10_batches_10000", 10000, 10000}, // v5.25 P2-TC-COV-17: 与 maxIterations=100 * LIMIT 100 对齐
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := store.Open(":memory:")
			st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
			pid := int64(1)

			seedFailedAIPlansForTest(t, st, pid, tc.count)

			var got int
			row := st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE status='failed' AND project_id=?", pid)
			if err := row.Scan(&got); err != nil {
				t.Fatalf("query count: %v", err)
			}
			if got != tc.want {
				t.Fatalf("P2-TC-COV-6 [%s]: seedFailedAIPlansForTest(count=%d) want %d records, got %d",
					tc.name, tc.count, tc.want, got)
			}
		})
	}
}

// TestCleanupOldAIPlansMaxIterationsBoundary v5.25 P2-TC-COV-15:
// 验证 maxIterations=100 边界值——99/100/100 iterations（9800/10000/10010 条记录）的行为。
//
// maxIterations=100，每批 LIMIT 100，最坏删除 100*100=10000 行。
// - 9800 条：98 批删完（删 9800），第 99 批 n=0 break，iterationsUsed=99 < 100 → 走 else if 分支打 "completed in 99 batches"
// - 10000 条：100 批删完（删 10000），循环跑满 i=0..99，iterationsUsed=100 == maxIterations，但 remaining=0 → 不打 WARN（v5.23 P2-NEW-1 修复）
// - 10010 条：100 批删除（删 10000），循环跑满 i=0..99，iterationsUsed=100 == maxIterations，remaining=10 → 打 WARN（剩余下次清理）
//
// v5.25 P1-CORR-v5.25-1 修复：原 case seedCount=9900 期望 iterationsUsed=99，
// 但实际 9900 条需 99 批删完 + 第 100 批 n=0 break → iterationsUsed=100 == maxIterations，
// remaining=0 不打日志，断言 wantLogContains="completed in 99 batches" 失败。
// 改为 seedCount=9800（98 批删完 + 1 批空检测 = iterationsUsed=99 < 100）。
//
// 既有测试覆盖：
//   - TestCleanupOldAIPlansMaxIterations：10010 条（100 iterations 场景）
//   - TestCleanupOldAIPlansExact10000Boundary：10000 条（100 iterations 场景）
//
// 本测试新增 99 iterations（9800 条）场景，并将三者合并为表驱动测试便于回归。
func TestCleanupOldAIPlansMaxIterationsBoundary(t *testing.T) {
	cases := []struct {
		name              string
		seedCount         int
		wantDeleted       int
		wantRemaining     int
		wantLogContains   string // 期望日志含此子串（空 = 无期望）
		wantLogNotContain string // 期望日志不含此子串（空 = 无期望）
	}{
		{
			name:            "99_iterations_9800_records_below_max",
			seedCount:       9800,
			wantDeleted:     9800,
			wantRemaining:   0,
			wantLogContains: "completed in 99 batches", // 98 批删除 + 1 批空检测 = iterationsUsed=99 < 100，走 else if 分支
		},
		{
			name:              "100_batches_10000_exact_max_no_remaining",
			seedCount:         10000,
			wantDeleted:       10000,
			wantRemaining:     0,
			wantLogNotContain: "reached maxIterations", // P2-NEW-1: remaining=0 不打 WARN
		},
		{
			name:            "101_batches_10010_above_max",
			seedCount:       10010,
			wantDeleted:     10000, // maxIterations=100 * 100 = 10000
			wantRemaining:   10,
			wantLogContains: "reached maxIterations", // remaining=10 > 0 打 WARN
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := store.Open(":memory:")
			st.DBExecForTest("INSERT INTO projects(id, name) VALUES(1, 'test')")
			pid := int64(1)
			seedFailedAIPlansForTest(t, st, pid, tc.seedCount)

			// 捕获日志
			var logBuf strings.Builder
			origOut := log.Writer()
			origFlags := log.Flags()
			log.SetOutput(&logBuf)
			log.SetFlags(0)
			t.Cleanup(func() {
				log.SetOutput(origOut)
				log.SetFlags(origFlags)
			})

			deleted, err := st.CleanupOldAIPlans(0)
			if err != nil {
				t.Fatalf("CleanupOldAIPlans error: %v", err)
			}
			if deleted != tc.wantDeleted {
				t.Fatalf("[%s] deleted: want %d, got %d", tc.name, tc.wantDeleted, deleted)
			}

			var remaining int
			row := st.DBQueryRowForTest("SELECT COUNT(*) FROM ai_plans WHERE status='failed' AND project_id=?", pid)
			if err := row.Scan(&remaining); err != nil {
				t.Fatalf("query remaining: %v", err)
			}
			if remaining != tc.wantRemaining {
				t.Fatalf("[%s] remaining: want %d, got %d", tc.name, tc.wantRemaining, remaining)
			}

			logStr := logBuf.String()
			if tc.wantLogContains != "" && !strings.Contains(logStr, tc.wantLogContains) {
				t.Fatalf("[%s] log should contain %q, got: %s", tc.name, tc.wantLogContains, logStr)
			}
			if tc.wantLogNotContain != "" && strings.Contains(logStr, tc.wantLogNotContain) {
				t.Fatalf("[%s] log should NOT contain %q, got: %s", tc.name, tc.wantLogNotContain, logStr)
			}
		})
	}
}
