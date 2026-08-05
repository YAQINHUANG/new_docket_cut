package api

// v5.16 P-07: WS 导出进度扩展 + last_error 暴露 单元测试

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/wshub"
)

// TestPubExportProgressPayload v5.16 P0-1: pubExportProgress 推送字段齐全。
// 期望 JSON 含 phase=export、export_id、progress、status；source_id=0（不再把 eid 塞进 source_id）。
func TestPubExportProgressPayload(t *testing.T) {
	hub := wshub.New()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	s, _ := newServerWithRoutes(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: t.TempDir(), MediaRoots: []string{t.TempDir()},
		SessionLocker: session.New(), WS: hub,
	})

	const pid int64 = 42
	ch := hub.Subscribe(pid)
	defer hub.Unsubscribe(pid, ch)

	s.pubExportProgress(pid, 99, "running", 0.45, "约 30 秒", 1, "", "")

	select {
	case raw := <-ch:
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if msg["phase"] != "export" {
			t.Errorf("phase: want export, got %v", msg["phase"])
		}
		if msg["status"] != "running" {
			t.Errorf("status: want running, got %v", msg["status"])
		}
		// export_id 显式字段
		eid, ok := msg["export_id"].(float64)
		if !ok || int64(eid) != 99 {
			t.Errorf("export_id: want 99, got %v", msg["export_id"])
		}
		// source_id 固定 0，勿再塞 export_id
		sid, _ := msg["source_id"].(float64)
		if int64(sid) != 0 {
			t.Errorf("source_id: want 0, got %v", msg["source_id"])
		}
		prog, ok := msg["progress"].(float64)
		if !ok || prog < 0.44 || prog > 0.46 {
			t.Errorf("progress: want ~0.45, got %v", msg["progress"])
		}
		if msg["eta"] != "约 30 秒" {
			t.Errorf("eta: want 约 30 秒, got %v", msg["eta"])
		}
		rc, _ := msg["retry_count"].(float64)
		if int(rc) != 1 {
			t.Errorf("retry_count: want 1, got %v", msg["retry_count"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for WS message")
	}
}

// TestPubExportProgressTerminalFields v5.16: 终态推送含 error_code / error_message。
func TestPubExportProgressTerminalFields(t *testing.T) {
	hub := wshub.New()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	s, _ := newServerWithRoutes(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: t.TempDir(), MediaRoots: []string{t.TempDir()},
		SessionLocker: session.New(), WS: hub,
	})

	const pid int64 = 7
	ch := hub.Subscribe(pid)
	defer hub.Unsubscribe(pid, ch)

	s.pubExportProgress(pid, 3, "failed", 0.5, "", 0, ExportErrOOM, "内存不足，请尝试降低分辨率或关闭其他应用")

	select {
	case raw := <-ch:
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if msg["error_code"] != ExportErrOOM {
			t.Errorf("error_code: want %q, got %v", ExportErrOOM, msg["error_code"])
		}
		if msg["error_message"] == "" {
			t.Error("error_message should not be empty on terminal")
		}
		if msg["status"] != "failed" {
			t.Errorf("status: want failed, got %v", msg["status"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for WS message")
	}
}

// TestExportStatusIncludesLastError v5.16 P0-2: exportStatus 暴露 last_error 原文。
func TestExportStatusIncludesLastError(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: tmp, MediaRoots: []string{tmp}, SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	rec, err := st.CreateExport(pid, "", `{}`, "failed")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}
	raw := "ffmpeg failed: Invalid data found when processing input"
	now := time.Now().Format(time.RFC3339)
	if err := st.UpdateExportResult(rec.ID, "", "failed", ExportErrProbe, raw, now, 0.2); err != nil {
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
	var r struct {
		Status       string `json:"status"`
		ErrorCode    string `json:"error_code"`
		ErrorMessage string `json:"error_message"`
		LastError    string `json:"last_error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if r.Status != "failed" {
		t.Errorf("status: want failed, got %s", r.Status)
	}
	if r.LastError != raw {
		t.Errorf("last_error: want %q, got %q", raw, r.LastError)
	}
	// error_message 应为友好文案，非原文
	if r.ErrorMessage == raw {
		t.Error("error_message should be friendly text, not raw last_error")
	}
	if r.ErrorMessage == "" {
		t.Error("error_message should not be empty")
	}
}

// TestExportStatusSanitizesLastErrorPaths 验证导出详情不会把宿主机路径或内部 URL 返回给客户端。
func TestExportStatusSanitizesLastErrorPaths(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: tmp, MediaRoots: []string{tmp}, SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)
	rec, err := st.CreateExport(pid, "", `{}`, "failed")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}
	raw := `open C:\secret\video.mp4 via https://nas.internal:8443/api: permission denied`
	if err := st.UpdateExportResult(rec.ID, "", "failed", ExportErrIO, raw, time.Now().Format(time.RFC3339), 0.2); err != nil {
		t.Fatalf("UpdateExportResult: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	if resp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`)); err != nil {
		t.Fatalf("login: %v", err)
	} else {
		resp.Body.Close()
	}
	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/export", pid)))
	if err != nil {
		t.Fatalf("GET /export: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		LastError string `json:"last_error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if strings.Contains(body.LastError, `C:\secret\video.mp4`) || strings.Contains(body.LastError, "https://nas.internal:8443") {
		t.Fatalf("last_error leaked sensitive location: %q", body.LastError)
	}
	if !strings.Contains(body.LastError, "permission denied") {
		t.Fatalf("last_error lost useful error detail: %q", body.LastError)
	}
}

// TestListExportsIncludesV515Fields v5.16 P0-3: ListExports API 返回五字段。
func TestListExportsIncludesV515Fields(t *testing.T) {
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	deps := Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: tmp, MediaRoots: []string{tmp}, SessionLocker: session.New(),
	}
	_, srv := exportV515TestServer(t, deps)
	pid := loginAndCreateProject(t, srv)

	rec, err := st.CreateExport(pid, "/files/export/1.mp4", `{}`, "failed")
	if err != nil {
		t.Fatalf("CreateExport: %v", err)
	}
	now := time.Now().Format(time.RFC3339)
	raw := "no space left on device"
	if err := st.UpdateExportResult(rec.ID, "/files/export/1.mp4", "failed", ExportErrIO, raw, now, 0.7); err != nil {
		t.Fatalf("UpdateExportResult: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/exports", pid)))
	if err != nil {
		t.Fatalf("GET /exports: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		Exports []struct {
			ID         int64   `json:"id"`
			Status     string  `json:"status"`
			ErrorCode  string  `json:"error_code"`
			LastError  string  `json:"last_error"`
			FinishedAt string  `json:"finished_at"`
			Progress   float64 `json:"progress"`
		} `json:"exports"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Exports) != 1 {
		t.Fatalf("want 1 export, got %d", len(body.Exports))
	}
	e := body.Exports[0]
	if e.Status != "failed" {
		t.Errorf("status: want failed, got %s", e.Status)
	}
	if e.ErrorCode != ExportErrIO {
		t.Errorf("error_code: want %q, got %q", ExportErrIO, e.ErrorCode)
	}
	if e.LastError != raw {
		t.Errorf("last_error: want %q, got %q", raw, e.LastError)
	}
	if e.FinishedAt == "" {
		t.Error("finished_at should not be empty")
	}
	if e.Progress < 0.69 || e.Progress > 0.71 {
		t.Errorf("progress: want ~0.7, got %v", e.Progress)
	}
}

// TestClassifyExportErrShutdownIsInterrupted v5.16 P1-1: context.Canceled 且非用户 cancel → interrupted。
func TestClassifyExportErrShutdownIsInterrupted(t *testing.T) {
	code, msg := classifyExportErr(context.Canceled, "context canceled")
	if code != ExportErrInterrupted {
		t.Errorf("code: want interrupted, got %q", code)
	}
	if msg == "" {
		t.Error("message should not be empty")
	}
}
