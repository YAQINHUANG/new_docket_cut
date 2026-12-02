package api

// v5.15 P-07: 导出任务取消与失败恢复 MVP 单元测试
//
// 覆盖范围：
//   - POST /api/exports/:eid/cancel 端点（无活跃导出返回 409、活跃导出返回 200、幂等重复调用）
//   - classifyExportErr 错误分类函数（cancelled/timeout/oom/codec/io/probe/unknown）
//   - RecoverStaleStatus 升级（running → failed interrupted + finished_at）
//   - exportStatus 从 DB 恢复终态（含 error_code/error_message/retry_count/export_id 字段）
//   - cancelExportByID 幂等性（重复 close 不 panic）
//   - 自动取消旧导出（参见 TestExportConflictWhileRunning in api_test.go）

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// exportV515TestServer 构造带 v5.15 export 测试所需配置的服务器，返回 server 实例与 httptest.Server。
func exportV515TestServer(t *testing.T, deps Deps) (*server, *httptest.Server) {
	t.Helper()
	s, h := newServerWithRoutes(deps)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return s, srv
}

// loginAndCreateProject 登录并创建项目，返回 project_id。
func loginAndCreateProject(t *testing.T, srv *httptest.Server) int64 {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	r, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P1"}`))
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	defer r.Body.Close()
	var proj struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&proj); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	return proj.ID
}

// TestExportCancelNoExportInProgress v5.15 P-07: 无活跃导出时调用 cancel 端点返回 409。
// 模拟场景：导出已完成（或从未开始），cancel map 中无此 eid 条目。
func TestExportCancelNoExportInProgress(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	// 创建一个 export 记录（但未启动 goroutine，cancel map 中无条目）
	rec, err := st.CreateExport(pid, "", `{}`, "done")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Post(apiURL(fmt.Sprintf("/exports/%d/cancel", rec.ID)), "application/json", nil)
	if err != nil {
		t.Fatalf("POST /exports/%d/cancel error: %v", rec.ID, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("want 409 (no export in progress), got %d", resp.StatusCode)
	}
}

// TestExportCancelIdempotent v5.15 P-07: 重复调用 cancelExportByID 幂等不 panic。
// 验证 select-default 防止 close 已关闭 channel panic 的实现正确性。
func TestExportCancelIdempotent(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := exportV515TestServer(t, deps)

	const eid = int64(42)
	// 预置 cancel channel 模拟活跃导出
	ch := make(chan struct{})
	s.exportMu.Lock()
	s.exportCancelChs[eid] = ch
	s.exportMu.Unlock()

	// 第一次取消：应返回 true 并 close channel
	if !s.cancelExportByID(eid, "user") {
		t.Errorf("first cancelExportByID(%d) = false, want true", eid)
	}
	// 验证 channel 已关闭
	select {
	case <-ch:
		// ok
	default:
		t.Errorf("channel should be closed after cancelExportByID")
	}
	// 第二次取消：应返回 true（幂等，不 panic，不重复 close）
	if !s.cancelExportByID(eid, "user") {
		t.Errorf("second cancelExportByID(%d) = false, want true (idempotent)", eid)
	}
	// 第三次取消：仍应幂等返回 true
	if !s.cancelExportByID(eid, "user") {
		t.Errorf("third cancelExportByID(%d) = false, want true (idempotent)", eid)
	}
}

// TestExportCancelConcurrentNoPanic v5.19 P1-1 回归：并发调用 cancelExportByID 同一 eid 不得 panic。
// 触发场景：auto-cancel（新导出顶替旧导出）与 user cancel（用户点取消按钮）几乎同时到达，
// 两个 goroutine 同时进入 select-default 分支并 close 同一 channel 触发 "close of closed channel" panic。
// 验证：100 个 goroutine 并发调用，无 panic，至少 1 个返回 true，channel 最终被关闭。
// 配合 `go test -race` 可同时验证无 data race。
func TestExportCancelConcurrentNoPanic(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := exportV515TestServer(t, deps)

	const eid = int64(7)
	const goroutines = 100
	ch := make(chan struct{})
	s.exportMu.Lock()
	s.exportCancelChs[eid] = ch
	s.exportMu.Unlock()

	var wg sync.WaitGroup
	var panicCnt int32
	var trueCnt int32
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					atomic.AddInt32(&panicCnt, 1)
				}
			}()
			if s.cancelExportByID(eid, "concurrent") {
				atomic.AddInt32(&trueCnt, 1)
			}
		}()
	}
	wg.Wait()

	if panicCnt > 0 {
		t.Fatalf("concurrent cancelExportByID panicked %d times (race: close of closed channel)", panicCnt)
	}
	if trueCnt == 0 {
		t.Errorf("no goroutine returned true; expected at least one cancel signal sent")
	}
	// 验证 channel 已关闭
	select {
	case <-ch:
		// ok
	default:
		t.Errorf("channel should be closed after concurrent cancelExportByID")
	}
}

// TestExportCancelNonExistentEID v5.15 P-07: 取消不存在的 eid 返回 false（无活跃导出）。
func TestExportCancelNonExistentEID(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, _ := exportV515TestServer(t, deps)

	// eid 不在 cancel map 中，应返回 false
	if s.cancelExportByID(99999, "user") {
		t.Errorf("cancelExportByID(non-existent) = true, want false")
	}
}

// TestClassifyExportErr v5.15 P-07: 错误分类函数表驱动测试。
// 验证各种错误模式正确映射到 error_code 枚举（cancelled/timeout/oom/codec/io/probe/unknown）。
func TestClassifyExportErr(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		errStr   string
		wantCode string
	}{
		{"nil_error", nil, "", ""},
		// v5.16 P1-1: context.Canceled / SIGTERM 且未走用户 cancelCh → interrupted（用户取消由 isCancelled 短路）
		{"context_canceled", context.Canceled, "context canceled", ExportErrInterrupted},
		{"signal_terminated", errors.New("signal: terminated"), "signal: terminated", ExportErrInterrupted},
		{"deadline_exceeded", context.DeadlineExceeded, "context deadline exceeded", ExportErrTimeout},
		{"signal_killed_oom", errors.New("signal: killed"), "signal: killed", ExportErrOOM},
		{"out_of_memory_text", errors.New("ffmpeg oom"), "ffmpeg out of memory", ExportErrOOM},
		{"invalid_data_probe", errors.New("probe failed"), "Invalid data found when processing input", ExportErrProbe},
		{"moov_atom_probe", errors.New("moov not found"), "moov atom not found", ExportErrProbe},
		{"permission_denied_io", errors.New("write failed"), "Permission denied", ExportErrIO},
		{"no_space_left", errors.New("disk full"), "no space left on device", ExportErrSpace},
		{"invalid_argument_codec", errors.New("bad arg"), "Invalid argument specified", ExportErrCodec},
		{"codec_in_msg", errors.New("codec error"), "Unsupported codec", ExportErrCodec},
		{"unknown_generic", errors.New("some weird error"), "ffmpeg failed with unknown reason", ExportErrUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, msg := classifyExportErr(tc.err, tc.errStr)
			if code != tc.wantCode {
				t.Errorf("classifyExportErr code = %q, want %q (msg=%q)", code, tc.wantCode, msg)
			}
			// 验证非空 code 时 msg 也不为空（前端需要展示友好文案）
			if code != "" && msg == "" {
				t.Errorf("classifyExportErr returned non-empty code but empty message")
			}
		})
	}
}

// TestClassifyExportErrNilReturnsEmpty v5.15 P-07: nil error 必须返回空 code 与空 msg。
// 防止误分类导致正常完成的导出被标记为 failed。
func TestClassifyExportErrNilReturnsEmpty(t *testing.T) {
	code, msg := classifyExportErr(nil, "")
	if code != "" || msg != "" {
		t.Errorf("classifyExportErr(nil, \"\") = (%q, %q), want (\"\", \"\")", code, msg)
	}
}

// TestRecoverStaleExportRunning v5.15 P-07: 验证 RecoverStaleStatus 将 running 导出标记为 failed+interrupted。
// 修复前：running 状态保持不变，前端刷新后看到"running"但实际无活跃 goroutine。
// 修复后：running → failed，error_code=interrupted，finished_at=now，前端展示"程序异常中断，请重新导出"。
func TestRecoverStaleExportRunning(t *testing.T) {
	st, _ := store.Open(":memory:")
	proj, _ := st.CreateProject("test")
	// 创建一个 running 状态的 export 记录（模拟崩溃前的活跃导出）
	rec, err := st.CreateExport(proj.ID, "", `{}`, "running")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}

	// 调用 RecoverStaleStatus
	exportsN, _, err := st.RecoverStaleStatus()
	if err != nil {
		t.Fatalf("RecoverStaleStatus: %v", err)
	}
	if exportsN < 1 {
		t.Errorf("RecoverStaleStatus should recover at least 1 export, got %d", exportsN)
	}

	// 查询记录，验证状态已升级
	e, err := st.GetExport(rec.ID)
	if err != nil || e == nil {
		t.Fatalf("GetExport: %v (e=%v)", err, e)
	}
	if e.Status != "failed" {
		t.Errorf("status: want failed, got %s", e.Status)
	}
	if e.ErrorCode != ExportErrInterrupted {
		t.Errorf("error_code: want %q, got %q", ExportErrInterrupted, e.ErrorCode)
	}
	if e.FinishedAt == "" {
		t.Errorf("finished_at should be set, got empty")
	}
	if e.LastError == "" {
		t.Errorf("last_error should contain friendly message, got empty")
	}
}

// TestExportStatusRecoversFromDB v5.15 P-07: 验证 exportStatus 在内存无活跃导出时从 DB 恢复终态。
// 模拟场景：服务重启或前端刷新后，内存 map 已空，但 DB 保留上次导出的 cancelled 终态。
// 期望：返回 status=cancelled + error_code=cancelled + error_message="导出已取消"。
func TestExportStatusRecoversFromDB(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	// 创建一个 cancelled 终态记录（模拟之前取消的导出）
	rec, err := st.CreateExport(pid, "", `{}`, "cancelled")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}
	now := time.Now().Format(time.RFC3339)
	if err := st.UpdateExportResult(rec.ID, "", "cancelled", ExportErrCancelled, "导出已取消", now, 0.5); err != nil {
		t.Fatalf("UpdateExportResult: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/export", pid)))
	if err != nil {
		t.Fatalf("GET /export: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var r struct {
		Status       string  `json:"status"`
		ErrorCode    string  `json:"error_code"`
		ErrorMessage string  `json:"error_message"`
		ExportID     int64   `json:"export_id"`
		Progress     float64 `json:"progress"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if r.Status != "cancelled" {
		t.Errorf("status: want cancelled, got %s", r.Status)
	}
	if r.ErrorCode != ExportErrCancelled {
		t.Errorf("error_code: want %q, got %q", ExportErrCancelled, r.ErrorCode)
	}
	if r.ErrorMessage == "" {
		t.Errorf("error_message should not be empty")
	}
}

// TestExportStatusIdleWhenNoHistory v5.15 P-07: 无导出历史时 exportStatus 返回 idle。
// 模拟场景：新建项目从未导出过，DB 中无 exports 记录。
func TestExportStatusIdleWhenNoHistory(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/export", pid)))
	if err != nil {
		t.Fatalf("GET /export: %v", err)
	}
	defer resp.Body.Close()
	var r struct {
		Status string `json:"status"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	if r.Status != "idle" {
		t.Errorf("status: want idle, got %s", r.Status)
	}
}

// TestExportCancelDeletesHalfFile 验证后台写入部分内容后取消，终态不会留下半成品。
func TestExportCancelDeletesHalfFile(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { _ = st.Close() })
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	partial := make(chan struct{})
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
		},
		RunExportFn: func(ctx context.Context, _, _ int64, args []string, _ float64, _ chan struct{}) error {
			if err := os.WriteFile(args[len(args)-3], []byte("partial video"), 0o600); err != nil {
				return err
			}
			close(partial)
			<-ctx.Done()
			return ctx.Err()
		},
	}
	s, srv := exportV515TestServer(t, deps)
	t.Cleanup(func() {
		s.BeginShutdown()
		if !s.WaitBackgroundTimeout(5 * time.Second) {
			t.Error("export did not finish before test teardown")
		}
	})
	pid := loginAndCreateProject(t, srv)

	// The source is reachable; this test specifically cancels the encoder.
	path := filepath.Join(tmp, "source.mp4")
	s1Write(t, path, "synthetic source")
	src, _ := st.CreateSource(pid, path)
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	st.AppendClipWithFPS(pid, src.ID, 0, 300, 30)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 启动导出
	resp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/export", pid)), "application/json",
		strings.NewReader(`{"resolution":"720p","fps":30}`))
	if err != nil {
		t.Fatalf("POST /export: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("want 202, got %d", resp.StatusCode)
	}
	var r struct {
		ExportID int64 `json:"export_id"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	resp.Body.Close()
	if r.ExportID == 0 {
		t.Fatal("export_id should not be 0")
	}

	select {
	case <-partial:
	case <-time.After(5 * time.Second):
		t.Fatal("export had not produced a partial output")
	}

	// 调用 cancel 端点
	resp2, err := client.Post(apiURL(fmt.Sprintf("/exports/%d/cancel", r.ExportID)), "application/json", nil)
	if err != nil {
		t.Fatalf("POST /cancel: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp2.StatusCode)
	}
	if !s.WaitBackgroundTimeout(5 * time.Second) {
		t.Fatal("cancelled export did not finish")
	}
	exportDir := filepath.Join(tmp, "export")
	entries, err := os.ReadDir(exportDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".mp4") {
			t.Errorf("unexpected leftover file: %s", e.Name())
		}
	}
	if record, err := st.GetExport(r.ExportID); err != nil || record == nil || record.Status != "cancelled" || record.File != "" {
		t.Errorf("cancelled export record: %+v (%v)", record, err)
	}
}

// TestExportCancelHandlerNotFound v5.15 P-07: 取消不存在的 export 记录返回 404。
// 防越权：攻击者枚举 eid 探测他人导出，应统一返回 404 不区分"无此记录"与"无活跃导出"。
func TestExportCancelHandlerNotFound(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// eid=99999 在 DB 中不存在
	resp, err := client.Post(apiURL("/exports/99999/cancel"), "application/json", nil)
	if err != nil {
		t.Fatalf("POST /cancel: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("want 404, got %d", resp.StatusCode)
	}
}

// TestFinalizeExportStateGuardSkipStaleGoroutine v5.15 P-07: ExportID guard 验证。
// 当内存中 export_id 已变为新的（auto-cancel 旧导出场景），旧 goroutine 调用 finalizeExportState
// 应跳过内存状态更新，但仍更新自己的 DB 记录（保留终态供历史查询）。
func TestFinalizeExportStateGuardSkipStaleGoroutine(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	// 创建两条 export 记录：旧 eid=oldRec.ID，新 eid=newRec.ID
	oldRec, _ := st.CreateExport(pid, "", `{}`, "running")
	newRec, _ := st.CreateExport(pid, "", `{}`, "running")

	// 模拟新导出已接管内存状态（export_id=newRec.ID）
	s.mu.Lock()
	s.exports[pid] = &expState{Status: "running", ExportID: newRec.ID}
	s.mu.Unlock()

	// 旧 goroutine 退出时调用 finalizeExportState（应被 ExportID guard 跳过内存更新）
	// v5.15.1: 取消终态 status 为 cancelled（非 failed）
	s.finalizeExportState(pid, oldRec.ID, "", "cancelled", ExportErrCancelled, "导出已取消", 0.3)

	// 验证内存状态仍是新导出（未被旧 goroutine 覆盖）
	s.mu.Lock()
	cur := s.exports[pid]
	s.mu.Unlock()
	if cur.ExportID != newRec.ID {
		t.Errorf("memory export_id: want %d (new), got %d (overwritten by stale)", newRec.ID, cur.ExportID)
	}
	if cur.Status != "running" {
		t.Errorf("memory status: want running (new export), got %s", cur.Status)
	}

	// 验证旧 export 记录在 DB 中仍被更新（保留终态供历史查询，不被 guard 阻断）
	oldE, _ := st.GetExport(oldRec.ID)
	if oldE.Status != "cancelled" {
		t.Errorf("DB old export status: want cancelled, got %s", oldE.Status)
	}
	if oldE.ErrorCode != ExportErrCancelled {
		t.Errorf("DB old export error_code: want %q, got %q", ExportErrCancelled, oldE.ErrorCode)
	}
}

// TestFinalizeExportStateCancelledStatus v5.15.1: 用户取消必须写入 status=cancelled（非 failed）。
// 对抗性回归：v5.15 MVP 误写 failed+error_code=cancelled，导致前端橙色「导出已取消」UI 不触发。
func TestFinalizeExportStateCancelledStatus(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	rec, _ := st.CreateExport(pid, "", `{}`, "running")
	s.mu.Lock()
	s.exports[pid] = &expState{Status: "running", ExportID: rec.ID, Progress: 0.42}
	s.mu.Unlock()

	s.finalizeExportState(pid, rec.ID, "", "cancelled", ExportErrCancelled, "导出已取消", 0.42)

	s.mu.Lock()
	cur := s.exports[pid]
	s.mu.Unlock()
	if cur.Status != "cancelled" {
		t.Errorf("memory status: want cancelled, got %s", cur.Status)
	}
	if cur.ErrorCode != ExportErrCancelled {
		t.Errorf("memory error_code: want %q, got %q", ExportErrCancelled, cur.ErrorCode)
	}

	e, err := st.GetExport(rec.ID)
	if err != nil || e == nil {
		t.Fatalf("GetExport: %v", err)
	}
	if e.Status != "cancelled" {
		t.Errorf("DB status: want cancelled, got %s", e.Status)
	}
	if e.ErrorCode != ExportErrCancelled {
		t.Errorf("DB error_code: want %q, got %q", ExportErrCancelled, e.ErrorCode)
	}
	if e.Progress < 0.41 || e.Progress > 0.43 {
		t.Errorf("DB progress: want ~0.42, got %v", e.Progress)
	}
}

// TestFinalizeExportStateUpdatesMemoryAndDB v5.15 P-07: 正常路径下 finalizeExportState 同时更新内存与 DB。
func TestFinalizeExportStateUpdatesMemoryAndDB(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	s, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	// 创建 export 记录
	rec, _ := st.CreateExport(pid, "", `{}`, "running")
	// 内存中预置 running 状态（export_id=rec.ID）
	s.mu.Lock()
	s.exports[pid] = &expState{Status: "running", ExportID: rec.ID}
	s.mu.Unlock()

	// 调用 finalizeExportState 写入 done 终态
	file := "/files/export/1.mp4"
	s.finalizeExportState(pid, rec.ID, file, "done", "", "", 1.0)

	// 验证内存状态
	s.mu.Lock()
	cur := s.exports[pid]
	s.mu.Unlock()
	if cur.Status != "done" {
		t.Errorf("memory status: want done, got %s", cur.Status)
	}
	if cur.File != file {
		t.Errorf("memory file: want %s, got %s", file, cur.File)
	}
	if cur.Progress != 1.0 {
		t.Errorf("memory progress: want 1.0, got %f", cur.Progress)
	}

	// 验证 DB 记录
	e, _ := st.GetExport(rec.ID)
	if e.Status != "done" {
		t.Errorf("DB status: want done, got %s", e.Status)
	}
	if e.File != file {
		t.Errorf("DB file: want %s, got %s", file, e.File)
	}
	if e.Progress != 1.0 {
		t.Errorf("DB progress: want 1.0, got %f", e.Progress)
	}
	if e.FinishedAt == "" {
		t.Errorf("DB finished_at should be set")
	}
}

// TestExportTerminalOutcomeLateCancelAfterSuccess v5.16.1 EXP-P1-1:
// RunWithRetry 已成功（err==nil）后若 cancelCh 才关闭，必须仍判为 done，
// 否则会 finalize cancelled 且 defer 删除已写完的成片。
func TestExportTerminalOutcomeLateCancelAfterSuccess(t *testing.T) {
	if got := exportTerminalOutcome(nil, true); got != "done" {
		t.Fatalf("err=nil cancelled=true: want done, got %q", got)
	}
}

func TestExportTerminalOutcome(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		cancelled bool
		want      string
	}{
		{"success", nil, false, "done"},
		{"success_late_cancel", nil, true, "done"},
		{"user_cancel", context.Canceled, true, "cancelled"},
		{"failed_no_cancel", context.DeadlineExceeded, false, "failed"},
		{"failed_but_cancel_wins", errors.New("ffmpeg boom"), true, "cancelled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exportTerminalOutcome(tc.err, tc.cancelled); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestExportRetryCountIncrementOnRetry v5.21 TC-3 端到端回归测试：
// 验证 v5.15.1 retry_count 短路路径——通过 HTTP POST /api/projects/:id/export 触发真实导出流程，
// 注入 Deps.RunExportFn mock（前 3 次失败 + 第 4 次成功），验证：
//   - RunExportFn 被调用 4 次（3 失败 + 1 成功）
//   - DB retry_count 持久化为 3（attempt=4 时 rc=attempt-1=3）
//   - 终态 status='done'（成功路径）
//
// 此测试替换 v5.20 的闭包逻辑复刻版本，走真实生产代码路径（api.go:1477-1585 goroutine + RunWithRetry 闭包 + runExport helper），
// 填补 v5.15.1 关键路径无端到端单测的盲区（v5.19 audit P2-TC-11 / v5.20 P2-TC-3）。
func TestExportRetryCountIncrementOnRetry(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)

	// RunExportFn mock：失败 3 次后成功，记录调用次数
	var callCount int32
	runExportFn := func(ctx context.Context, pid, eid int64, args []string, totalSec float64, cancelCh chan struct{}) error {
		n := atomic.AddInt32(&callCount, 1)
		if n < 4 {
			return errors.New("ffmpeg mock failure (simulated)")
		}
		return os.WriteFile(args[len(args)-3], []byte("completed test export"), 0o600)
	}

	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
		FFmpegBin:     "ffmpeg-noop", // 不实际使用，由 RunExportFn 替代
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
		},
		RunExportFn: runExportFn,
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	// 创建 source + clip 满足 export handler 前置条件
	src, _ := st.CreateSource(pid, "/fake/src.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	st.AppendClipWithFPS(pid, src.ID, 0, 300, 30)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 触发导出（异步 goroutine 立即返回 202）
	resp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/export", pid)), "application/json",
		strings.NewReader(`{"resolution":"720p","fps":30}`))
	if err != nil {
		t.Fatalf("POST /export: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("want 202, got %d", resp.StatusCode)
	}
	var r struct {
		ExportID int64 `json:"export_id"`
	}
	json.NewDecoder(resp.Body).Decode(&r)
	resp.Body.Close()
	if r.ExportID == 0 {
		t.Fatal("export_id should not be 0")
	}

	// 轮询 GET /export 直到 status != "running"（mock 退避 1s+2s+4s=7s，留 15s 余量）
	deadline := time.Now().Add(15 * time.Second)
	var finalStatus string
	var finalRetryCount int
	for time.Now().Before(deadline) {
		gr, gerr := client.Get(apiURL(fmt.Sprintf("/projects/%d/export", pid)))
		if gerr != nil {
			t.Fatalf("GET /export: %v", gerr)
		}
		var gs struct {
			Status     string `json:"status"`
			RetryCount int    `json:"retry_count"`
		}
		json.NewDecoder(gr.Body).Decode(&gs)
		gr.Body.Close()
		if gs.Status != "running" {
			finalStatus = gs.Status
			finalRetryCount = gs.RetryCount
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if finalStatus == "" {
		t.Fatalf("export did not finish within 15s (callCount=%d)", atomic.LoadInt32(&callCount))
	}

	// 验证 RunExportFn 调用 4 次（3 失败 + 1 成功）
	if got := atomic.LoadInt32(&callCount); got != 4 {
		t.Errorf("RunExportFn call count = %d, want 4 (3 failures + 1 success)", got)
	}
	// 验证终态 = done（成功路径）
	if finalStatus != "done" {
		t.Errorf("final status = %q, want done", finalStatus)
	}
	// 三次重试的计数应同时保留在 GET 终态和持久导出记录里。
	if finalRetryCount != 3 {
		t.Errorf("terminal retry_count = %d, want 3", finalRetryCount)
	}

	e, gerr := st.GetExport(r.ExportID)
	if gerr != nil || e == nil {
		t.Fatalf("GetExport: %v (e=%v)", gerr, e)
	}
	if e.RetryCount != 3 {
		t.Errorf("DB retry_count = %d, want 3 (attempt=4 rc=attempt-1)", e.RetryCount)
	}
	if e.Status != "done" {
		t.Errorf("DB status = %q, want done", e.Status)
	}
}

// TestExportRetryCountZeroOnFirstSuccess v5.20 P2-TC-11 回归测试：
// 验证首次成功时 retry_count=0（attempt > 1 分支不触发，不应写入 retry_count）。
// 防止回归：误在首次成功时写入 retry_count=1 之类。
func TestExportRetryCountZeroOnFirstSuccess(t *testing.T) {
	st, _ := store.Open(":memory:")
	proj, _ := st.CreateProject("test")
	rec, err := st.CreateExport(proj.ID, "", `{}`, "running")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}

	attempt := 0
	writtenCalled := false
	err = media.RunWithRetry(3, func() error {
		attempt++
		if attempt > 1 {
			// 不应进入此分支
			writtenCalled = true
			_ = st.UpdateExportRetryCount(rec.ID, attempt-1)
		}
		return nil // 首次成功
	}, func(d time.Duration) {})

	if err != nil {
		t.Fatalf("RunWithRetry: %v", err)
	}
	if attempt != 1 {
		t.Errorf("attempt count = %d, want 1 (first success)", attempt)
	}
	if writtenCalled {
		t.Error("UpdateExportRetryCount should NOT be called on first success (attempt > 1 branch should not trigger)")
	}

	e, gerr := st.GetExport(rec.ID)
	if gerr != nil || e == nil {
		t.Fatalf("GetExport: %v (e=%v)", gerr, e)
	}
	if e.RetryCount != 0 {
		t.Errorf("DB retry_count = %d, want 0 (first success, no retry)", e.RetryCount)
	}
}

// TestExportRetryCountCancelledShortCircuit v5.20 P2-TC-11 回归测试：
// 验证 cancelCh 关闭后 isCancelled() 短路立即返回，不再执行 fn 主体，
// 不更新 retry_count（防止取消后误写 retry_count 破坏终态一致性）。
// 对应 api.go:1510-1517 isCancelled + api.go:1528-1530 短路逻辑。
func TestExportRetryCountCancelledShortCircuit(t *testing.T) {
	st, _ := store.Open(":memory:")
	proj, _ := st.CreateProject("test")
	rec, err := st.CreateExport(proj.ID, "", `{}`, "running")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}

	// 模拟 cancelCh 已关闭（用户取消或 auto-cancel 顶替）
	cancelCh := make(chan struct{})
	close(cancelCh)

	attempt := 0
	isCancelled := func() bool {
		select {
		case <-cancelCh:
			return true
		default:
			return false
		}
	}

	err = media.RunWithRetry(3, func() error {
		// 模拟 api.go:1528-1530 短路逻辑
		if isCancelled() {
			return context.Canceled
		}
		attempt++
		if attempt > 1 {
			_ = st.UpdateExportRetryCount(rec.ID, attempt-1)
		}
		return nil
	}, func(d time.Duration) {})

	if err == nil {
		t.Fatal("RunWithRetry should return error when cancelled (got nil)")
	}
	if attempt != 0 {
		t.Errorf("attempt = %d, want 0 (cancelled before any execution, isCancelled short-circuit)", attempt)
	}

	e, gerr := st.GetExport(rec.ID)
	if gerr != nil || e == nil {
		t.Fatalf("GetExport: %v (e=%v)", gerr, e)
	}
	if e.RetryCount != 0 {
		t.Errorf("DB retry_count = %d, want 0 (cancelled, no retry write should happen)", e.RetryCount)
	}
}
