package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/ai"
	"videoeditor/internal/auth"
	"videoeditor/internal/llm"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { _ = st.Close() })
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()}))
	t.Cleanup(srv.Close)
	return srv
}

// insertLegacyClipForTest 仅用于模拟历史数据库中遗留的跨项目 Source 引用。
func insertLegacyClipForTest(t *testing.T, st *store.Store, projectID, sourceID int64) {
	t.Helper()
	if _, err := st.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order) VALUES(?,?,?,?,?)", projectID, sourceID, 0, 100, 0); err != nil {
		t.Fatalf("insert legacy clip: %v", err)
	}
}

func TestLoginThenCreateProject(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, _ := client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"x"}`))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", resp.StatusCode)
	}

	resp, _ = client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	u, _ := url.Parse(srv.URL)
	if len(jar.Cookies(u)) == 0 {
		t.Fatal("expected session cookie in jar")
	}

	resp, _ = client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"My P"}`))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create want 201 got %d", resp.StatusCode)
	}

	resp, _ = client.Get(srv.URL + "/api/projects")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list want 200 got %d", resp.StatusCode)
	}
}

func TestEditingEndpointsRegistered(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	postB := func(url, body string) *http.Response {
		r, _ := client.Post(srv.URL+url, "application/json", strings.NewReader(body))
		return r
	}
	postB("/api/login", `{"username":"admin","password":"pw"}`)
	r := postB("/api/projects", `{"name":"P"}`)
	var p struct{ ID int64 }
	json.NewDecoder(r.Body).Decode(&p)
	// Split on non-existent clip — should return 400, not 404
	r = postB(fmt.Sprintf("/api/projects/%d/clips/split", p.ID), `{"clip_id":999,"offset":10}`)
	if r.StatusCode != 400 {
		t.Fatalf("split missing clip should return 400, got %d", r.StatusCode)
	}
}

func TestBrowseRejectsOutsideMediaRoots(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	resp, _ := client.Get(srv.URL + "/api/browse?path=../../etc")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reject outside media_roots want 400 got %d", resp.StatusCode)
	}
}

// ---------------------------------------------------------------------------
// Helpers for transform / aspect / copy-attrs / replace tests

func testServerWithStore(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { _ = st.Close() })
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()}))
	t.Cleanup(srv.Close)
	return srv, st
}

// index.html 必须 no-cache(否则浏览器缓存旧 index 会加载到过期 bundle，表现为修复后仍是旧行为)；
// 内容哈希资源可长缓存。
func TestStaticCacheControl(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	h := StaticCacheControl(inner)
	for _, c := range []struct{ path, want string }{
		{"/", "no-cache"},
		{"/index.html", "no-cache"},
		{"/assets/index-abc123.js", "immutable"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", c.path, nil))
		if got := w.Header().Get("Cache-Control"); !strings.Contains(got, c.want) {
			t.Fatalf("%s 的 Cache-Control 应含 %q, got %q", c.path, c.want, got)
		}
	}
}

func TestOutputDims(t *testing.T) {
	cases := []struct {
		aspect string
		short  int
		w, h   int
	}{
		{"16:9", 1080, 1920, 1080},
		{"9:16", 1080, 1080, 1920},
		{"16:9", 2160, 3840, 2160}, // 4K 按输出比例计算(16:9 → 3840×2160)
		{"9:16", 2160, 2160, 3840}, // 竖屏 4K 按比例
		{"1:1", 1080, 1080, 1080},
		{"", 720, 1280, 720}, // 默认 16:9
	}
	for _, c := range cases {
		w, h := outputDims(c.aspect, c.short)
		if w != c.w || h != c.h {
			t.Fatalf("outputDims(%q,%d) = %dx%d, want %dx%d", c.aspect, c.short, w, h, c.w, c.h)
		}
	}
}

// exportBelongsToUser 返回 false 时 deleteExportHandler 应返回 404 (P1-D)。
// 验证 GetExport 单行查询路径：不存在的 export ID 应被识别为不属于用户。
func TestDeleteExportNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	// 创建项目仅用于登录态/路由上下文；export ID 直接用不存在的 99999
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	req, _ := http.NewRequest("DELETE", apiURL("/exports/99999"), nil)
	resp, _ := client.Do(req)
	if resp.StatusCode != 404 {
		t.Fatalf("delete nonexistent export want 404, got %d", resp.StatusCode)
	}
}

// exportBelongsToUser 返回 false 时 renameExportHandler 应返回 404 (P1-D)。
// 验证 GetExport 单行查询路径：不存在的 export ID 应被识别为不属于用户。
func TestRenameExportNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	req, _ := http.NewRequest("PUT", apiURL("/exports/99999/rename"), strings.NewReader(`{"name":"newname"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := client.Do(req)
	if resp.StatusCode != 404 {
		t.Fatalf("rename nonexistent export want 404, got %d", resp.StatusCode)
	}
}

// bug3 回归：transform 自动保存后，前端持有的 clip ID 不应失效。
// 旧实现 ReplaceClips 删重建会改 ID，导致随后 split/delete/duplicate 报 "clip not found"(400)。
func TestEditAfterTransformKeepsClipIDs(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	doReq := func(method, p, b string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(p), strings.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID

	// 模拟前端防抖自动保存变换
	if r := doReq("PATCH", fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, origID), `{"scale":1.5}`); r.StatusCode != 200 {
		t.Fatalf("transform want 200 got %d", r.StatusCode)
	}
	// 用最初持有的 ID 再切割：ID 保持 → 应 200 且左段沿用原 ID
	r := post(fmt.Sprintf("/projects/%d/clips/split", proj.ID), fmt.Sprintf(`{"clip_id":%d,"offset":30}`, origID))
	if r.StatusCode != 200 {
		t.Fatalf("bug3: split after transform want 200 got %d (clip id 失效)", r.StatusCode)
	}
	after := decodeClips(r)
	if len(after) != 2 {
		t.Fatalf("split 应得 2 段, got %d", len(after))
	}
	if after[0].ID != origID {
		t.Fatalf("左段应沿用原 ID %d, got %d", origID, after[0].ID)
	}
	if after[0].Scale != 1.5 {
		t.Fatalf("左段应保留已保存的 scale=1.5, got %f", after[0].Scale)
	}
	// 再用左段原 ID 删除，仍应成功
	if r := post(fmt.Sprintf("/projects/%d/clips/%d/delete", proj.ID, origID), ""); r.StatusCode != 200 {
		t.Fatalf("bug3: delete after split want 200 got %d", r.StatusCode)
	}
}

func TestTransformAspectCopyReplace(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	api := func(path string) string { return srv.URL + "/api" + path }
	post := func(path, body string) *http.Response {
		r, _ := client.Post(api(path), "application/json", strings.NewReader(body))
		return r
	}
	get := func(path string) *http.Response {
		r, _ := client.Get(api(path))
		return r
	}
	doReq := func(method, path, body string) *http.Response {
		req, _ := http.NewRequest(method, api(path), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	// Login
	post("/login", `{"username":"admin","password":"pw"}`)

	// Create project
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// Create 2 ready sources directly in store
	src1, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src1.ID, "", 10.0, "ready")
	src2, _ := st.CreateSource(proj.ID, "/fake/2.mp4")
	st.UpdateSourceProxy(src2.ID, "", 10.0, "ready")

	// Append 2 clips
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src1.ID))
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src2.ID))

	// Get initial clip IDs
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	if len(clips) < 2 {
		t.Fatal("need at least 2 clips")
	}

	// ── 1) PATCH transform (explicit scale/rotation/fit_mode) ──
	r := doReq("PATCH", fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, clips[0].ID),
		`{"scale":1.5,"rotation":45,"fit_mode":"cover"}`)
	if r.StatusCode != 200 {
		t.Fatalf("transform want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	if clips[0].Scale != 1.5 {
		t.Fatalf("transform scale want 1.5 got %f", clips[0].Scale)
	}
	if clips[0].Rotation != 45 {
		t.Fatalf("transform rotation want 45 got %f", clips[0].Rotation)
	}
	if clips[0].FitMode != "cover" {
		t.Fatalf("transform fit_mode want cover got %s", clips[0].FitMode)
	}

	// PATCH transform (scale only → auto fit_mode='custom')
	// Use fresh clip ID from previous response (IDs change after ReplaceClips)
	r = doReq("PATCH", fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, clips[0].ID),
		`{"scale":2.0}`)
	if r.StatusCode != 200 {
		t.Fatalf("transform (scale only) want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	if clips[0].Scale != 2.0 {
		t.Fatalf("scale want 2.0 got %f", clips[0].Scale)
	}
	if clips[0].FitMode != "custom" {
		t.Fatalf("fit_mode should be 'custom' when scale changes, got %s", clips[0].FitMode)
	}

	// Capture fresh IDs for subsequent operations
	clipAID := clips[0].ID
	clipBID := clips[1].ID

	// ── 2) PUT aspect ratio ──
	r = doReq("PUT", fmt.Sprintf("/projects/%d/aspect", proj.ID), `{"ratio":"9:16"}`)
	if r.StatusCode != 200 {
		t.Fatalf("aspect want 200 got %d", r.StatusCode)
	}
	p2, err := st.GetProject(proj.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if p2.AspectRatio != "9:16" {
		t.Fatalf("aspect_ratio want 9:16 got %s", p2.AspectRatio)
	}

	// ── 3) POST copy-attrs-to (source = clipA, target = clipB) ──
	r = post(fmt.Sprintf("/projects/%d/clips/%d/copy-attrs-to", proj.ID, clipAID),
		fmt.Sprintf(`{"target_clip_ids":[%d]}`, clipBID))
	if r.StatusCode != 200 {
		t.Fatalf("copy-attrs-to want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	if clips[1].Scale != 2.0 {
		t.Fatalf("copy-attrs scale want 2.0 got %f", clips[1].Scale)
	}
	if clips[1].FitMode != "custom" {
		t.Fatalf("copy-attrs fit_mode want custom got %s", clips[1].FitMode)
	}
	clipBID = clips[1].ID

	// ── 4) POST replace source on clipB ──
	origIn := clips[1].InFrame
	origOut := clips[1].OutFrame
	origScale := clips[1].Scale

	r = post(fmt.Sprintf("/projects/%d/clips/%d/replace", proj.ID, clipBID),
		fmt.Sprintf(`{"source_id":%d}`, src1.ID))
	if r.StatusCode != 200 {
		t.Fatalf("replace want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	if clips[1].SourceID != src1.ID {
		t.Fatalf("replace source_id want %d got %d", src1.ID, clips[1].SourceID)
	}
	if clips[1].InFrame != origIn {
		t.Fatalf("replace preserved in_frame want %d got %d", origIn, clips[1].InFrame)
	}
	if clips[1].OutFrame != origOut {
		t.Fatalf("replace preserved out_frame want %d got %d", origOut, clips[1].OutFrame)
	}
	if clips[1].Scale != origScale {
		t.Fatalf("replace preserved scale want %f got %f", origScale, clips[1].Scale)
	}
}

// 帧↔秒换算应使用源真实 fps，而非全局 30。
func TestEffectiveFPS(t *testing.T) {
	cases := []struct {
		src      float64
		fallback int
		want     int
	}{
		{60, 30, 60},     // 60fps 取 60
		{50, 30, 50},     // 50fps 取 50
		{29.97, 30, 30},  // 29.97 → 30
		{23.976, 30, 24}, // 23.976 → 24
		{0, 30, 30},      // 无效 → 回退
	}
	for _, c := range cases {
		if got := effectiveFPS(c.src, c.fallback); got != c.want {
			t.Fatalf("effectiveFPS(%v,%d) = %d, want %d", c.src, c.fallback, got, c.want)
		}
	}
}

// 追加片段时 out_frame 应按源真实 fps 计算(60fps 源 10s → 600 帧)，不再写死 30。
func TestAppendClipUsesSourceFPS(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Fps: 60, DurationSec: 10, Codec: "h264", Width: 1920, Height: 1080, Status: "ready"})

	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	var resp struct{ Clips []store.Clip }
	json.NewDecoder(get(fmt.Sprintf("/projects/%d/clips", proj.ID)).Body).Decode(&resp)
	if len(resp.Clips) != 1 || resp.Clips[0].OutFrame != 600 {
		t.Fatalf("60fps 源 10s 追加应得 out_frame=600, got %+v", resp.Clips)
	}
}

// bug5: paste 传 out_frame<=0 时，后端应按源全时长补齐(与 appendClip 一致)，
// 避免前端用硬编码 fps 估算导致片段长度错误。
func TestPasteFillsOutFrameFromSource(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	anchor := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))[0]

	// paste out_frame=0 → 应补齐为源全时长 300
	r := post(fmt.Sprintf("/projects/%d/clips/paste", proj.ID),
		fmt.Sprintf(`{"source_id":%d,"in_frame":0,"out_frame":0,"after_clip_id":%d}`, src.ID, anchor.ID))
	if r.StatusCode != 200 {
		t.Fatalf("paste want 200 got %d", r.StatusCode)
	}
	out := decodeClips(r)
	var pasted *store.Clip
	for i := range out {
		if out[i].ID != anchor.ID {
			pasted = &out[i]
		}
	}
	if pasted == nil {
		t.Fatal("未找到粘贴出的新片段")
	}
	if pasted.OutFrame != 300 {
		t.Fatalf("out_frame=0 应补齐为源全时长 300, got %d", pasted.OutFrame)
	}
}

// bug6 端到端：A 右移经过视频组(C,D) 应整体跨越 → [C,D,A]，不得插入组内部。
func TestMoveClipDirEndpointJumpsGroup(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	for i := 0; i < 3; i++ {
		post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	}
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	aID, cID, dID := clips[0].ID, clips[1].ID, clips[2].ID

	// C 新建组，D 加入该组 → [A, 组(C,D)]
	gr := decodeClips(post(fmt.Sprintf("/projects/%d/groups/new", proj.ID), fmt.Sprintf(`{"clip_id":%d}`, cID)))
	var gid int64
	for _, c := range gr {
		if c.ID == cID {
			gid = c.GroupID
		}
	}
	post(fmt.Sprintf("/projects/%d/groups/join", proj.ID), fmt.Sprintf(`{"clip_id":%d,"group_id":%d}`, dID, gid))

	// A 右移：必须整体跨越组 → [C,D,A]
	r := post(fmt.Sprintf("/projects/%d/clips/%d/move-dir", proj.ID, aID), `{"dir":1}`)
	if r.StatusCode != 200 {
		t.Fatalf("move-dir want 200 got %d", r.StatusCode)
	}
	out := decodeClips(r)
	if out[0].ID != cID || out[1].ID != dID || out[2].ID != aID {
		t.Fatalf("A 右移应跨越整组得 [C,D,A], got %d,%d,%d", out[0].ID, out[1].ID, out[2].ID)
	}
}

func TestGroupEndpoints(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	c0 := clips[0].ID

	// 新建分组
	r := post(fmt.Sprintf("/projects/%d/groups/new", proj.ID), fmt.Sprintf(`{"clip_id":%d}`, c0))
	if r.StatusCode != 200 {
		t.Fatalf("new group want 200 got %d", r.StatusCode)
	}
	clips = decodeClips(r)
	var gid int64
	for _, c := range clips {
		if c.ID == c0 {
			gid = c.GroupID
		}
	}
	if gid == 0 {
		t.Fatalf("clip0 应已分组")
	}
	// 解散
	r = post(fmt.Sprintf("/projects/%d/groups/%d/dissolve", proj.ID, gid), ``)
	if r.StatusCode != 200 {
		t.Fatalf("dissolve want 200 got %d", r.StatusCode)
	}
	for _, c := range decodeClips(r) {
		if c.GroupID != 0 {
			t.Fatalf("解散后不应有组: %+v", c)
		}
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv := httptest.NewServer(New(Deps{FPS: 30}))
	defer srv.Close()
	resp, _ := http.Get(srv.URL + "/health")
	if resp.StatusCode != 200 {
		t.Fatalf("health want 200 got %d", resp.StatusCode)
	}
	var body struct{ Ok bool }
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if !body.Ok {
		t.Fatal("health should return ok=true")
	}
}

func TestMissingEndpoint(t *testing.T) {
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
	// Create a source with nonexistent path to test missing detection
	src, _ := st.CreateSource(proj.ID, "/nonexistent/file.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready"})
	r, _ := client.Get(apiURL("/projects/" + fmt.Sprint(proj.ID) + "/missing"))
	var resp struct{ Missing []store.Source }
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if len(resp.Missing) == 0 {
		t.Fatal("expected at least 1 missing source")
	}
}

func TestOpenEndpoint(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	if r, err := client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"P"}`)); err == nil {
		json.NewDecoder(r.Body).Decode(&proj)
		r.Body.Close()
	}
	r, err := client.Post(srv.URL+"/api/projects/"+fmt.Sprint(proj.ID)+"/open", "application/json", nil)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("open want 200 got %d", r.StatusCode)
	}
	var resp struct{ Ok bool }
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if !resp.Ok {
		t.Fatal("open should succeed")
	}
}

func TestImportBatch(t *testing.T) {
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
	r := post("/projects/"+fmt.Sprint(proj.ID)+"/sources/import-batch", `{"paths":[]}`)
	if r.StatusCode != 202 {
		t.Fatalf("import-batch want 202 got %d", r.StatusCode)
	}
}

func TestRenameProject(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	post := func(p, b string) *http.Response {
		r, _ := client.Post(srv.URL+"/api"+p, "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(srv.URL + "/api" + p); return r }
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct {
		ID   int64
		Name string
	}
	json.NewDecoder(post("/projects", `{"name":"Old"}`).Body).Decode(&proj)
	// Rename
	req, _ := http.NewRequest("PUT", srv.URL+"/api/projects/"+fmt.Sprint(proj.ID)+"/rename", strings.NewReader(`{"name":"New"}`))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, _ := client.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("rename want 200 got %d", resp.StatusCode)
	}
	json.NewDecoder(get("/projects/" + fmt.Sprint(proj.ID)).Body).Decode(&proj)
	if proj.Name != "New" {
		t.Fatalf("project name should be New, got %q", proj.Name)
	}
}

func TestDuplicateProject(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	post := func(p, b string) *http.Response {
		r, _ := client.Post(srv.URL+"/api"+p, "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"Orig"}`).Body).Decode(&proj)
	// Duplicate
	resp, _ := client.Post(srv.URL+"/api/projects/"+fmt.Sprint(proj.ID)+"/duplicate", "application/json", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("duplicate want 200 got %d", resp.StatusCode)
	}
	var dup struct {
		ID   int64
		Name string
	}
	json.NewDecoder(resp.Body).Decode(&dup)
	resp.Body.Close()
	if dup.Name != "Orig(副本)" {
		t.Fatalf("duplicate name should be Orig(副本), got %q", dup.Name)
	}
	if dup.ID == proj.ID {
		t.Fatal("duplicate should have different ID")
	}
}

// TestDuplicateProjectSourceLifecycleAfterArchivingOriginal 验证副本 Source ownership 和共享文件生命周期。
func TestDuplicateProjectSourceLifecycleAfterArchivingOriginal(t *testing.T) {
	srv, st, dataDir := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	post := func(path, body string) *http.Response {
		resp, err := client.Post(apiURL(path), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}

	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	loginResp.Body.Close()
	var projectA struct{ ID int64 }
	createResp := post("/projects", `{"name":"A"}`)
	if err := json.NewDecoder(createResp.Body).Decode(&projectA); err != nil {
		createResp.Body.Close()
		t.Fatalf("解析项目 A: %v", err)
	}
	createResp.Body.Close()

	paths := []string{
		filepath.Join(dataDir, "media", "source.mp4"),
		filepath.Join(dataDir, "proxy", "source.mp4"),
		filepath.Join(dataDir, "proxy", "source_480.mp4"),
		filepath.Join(dataDir, "waveform", "source.json"),
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("创建临时目录: %v", err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatalf("创建临时文件 %s: %v", path, err)
		}
	}
	stripDir := filepath.Join(dataDir, "strip", "source")
	if err := os.MkdirAll(stripDir, 0755); err != nil {
		t.Fatalf("创建 strip: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stripDir, "tile.jpg"), []byte("fixture"), 0644); err != nil {
		t.Fatalf("创建 strip tile: %v", err)
	}
	allPaths := append(append([]string{}, paths...), stripDir)

	sourceA, err := st.CreateSource(projectA.ID, paths[0])
	if err != nil {
		t.Fatalf("创建 Source A: %v", err)
	}
	if err := st.UpdateSourceMeta(sourceA.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10,
		Proxy720: paths[1], Proxy480: paths[2], StripDir: stripDir,
		WaveformPath: paths[3], Status: "ready",
	}); err != nil {
		t.Fatalf("更新 Source A: %v", err)
	}
	if _, err := st.AppendClipWithFPS(projectA.ID, sourceA.ID, 0, 300, 30); err != nil {
		t.Fatalf("创建 A clip: %v", err)
	}

	duplicateResp := post(fmt.Sprintf("/projects/%d/duplicate", projectA.ID), "")
	if duplicateResp.StatusCode != http.StatusOK {
		duplicateResp.Body.Close()
		t.Fatalf("duplicate want 200 got %d", duplicateResp.StatusCode)
	}
	var projectB struct{ ID int64 }
	if err := json.NewDecoder(duplicateResp.Body).Decode(&projectB); err != nil {
		duplicateResp.Body.Close()
		t.Fatalf("解析项目 B: %v", err)
	}
	duplicateResp.Body.Close()
	bSources, err := st.ListSources(projectB.ID)
	if err != nil || len(bSources) != 1 {
		t.Fatalf("B 应有一个独立 Source: sources=%+v err=%v", bSources, err)
	}
	bClips, err := st.ListClips(projectB.ID)
	if err != nil || len(bClips) != 1 || bClips[0].SourceID != bSources[0].ID || bSources[0].ID == sourceA.ID {
		t.Fatalf("B clip Source remap 错误: sources=%+v clips=%+v err=%v", bSources, bClips, err)
	}
	for _, path := range allPaths {
		count, err := st.CountSourcesByPath(path)
		if err != nil || count != 2 {
			t.Fatalf("duplicate 后路径应有两个 Source 引用 %s: count=%d err=%v", path, count, err)
		}
	}

	checkResp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/export/check", projectB.ID)))
	if err != nil {
		t.Fatalf("B export-check: %v", err)
	}
	var check struct {
		Missing int  `json:"missing"`
		OK      bool `json:"ok"`
	}
	_ = json.NewDecoder(checkResp.Body).Decode(&check)
	checkResp.Body.Close()
	if checkResp.StatusCode != http.StatusOK || !check.OK || check.Missing != 0 {
		t.Fatalf("移出 A 前 B 应可导出: status=%d result=%+v", checkResp.StatusCode, check)
	}

	archiveReq, _ := http.NewRequest(http.MethodDelete, apiURL(fmt.Sprintf("/projects/%d", projectA.ID)), nil)
	archiveResp, err := client.Do(archiveReq)
	if err != nil {
		t.Fatalf("移出 A: %v", err)
	}
	archiveResp.Body.Close()
	if archiveResp.StatusCode != http.StatusOK {
		t.Fatalf("archive A want 200 got %d", archiveResp.StatusCode)
	}
	bSources, _ = st.ListSources(projectB.ID)
	bClips, _ = st.ListClips(projectB.ID)
	if len(bSources) != 1 || len(bClips) != 1 || bClips[0].SourceID != bSources[0].ID {
		t.Fatalf("移出 A 后 B 不得悬空: sources=%+v clips=%+v", bSources, bClips)
	}
	for _, path := range allPaths {
		count, err := st.CountSourcesByPath(path)
		if err != nil || count != 2 {
			t.Fatalf("移出 A 后路径应保留可恢复的 A 与现有的 B 引用 %s: count=%d err=%v", path, count, err)
		}
		if path == stripDir {
			path = filepath.Join(path, "tile.jpg")
		}
		checkFixtureBytes(t, path, "fixture")
	}
	checkResp, err = client.Get(apiURL(fmt.Sprintf("/projects/%d/export/check", projectB.ID)))
	if err != nil {
		t.Fatalf("移出 A 后 B export-check: %v", err)
	}
	check = struct {
		Missing int  `json:"missing"`
		OK      bool `json:"ok"`
	}{}
	_ = json.NewDecoder(checkResp.Body).Decode(&check)
	checkResp.Body.Close()
	if checkResp.StatusCode != http.StatusOK || !check.OK || check.Missing != 0 {
		t.Fatalf("移出 A 后 B 仍应可导出: status=%d result=%+v", checkResp.StatusCode, check)
	}
	restored := post(fmt.Sprintf("/projects/%d/restore", projectA.ID), "{}")
	restored.Body.Close()
	if restored.StatusCode != http.StatusOK {
		t.Fatalf("restore A status=%d", restored.StatusCode)
	}
	restoredClips, err := st.ListClips(projectA.ID)
	if err != nil || len(restoredClips) != 1 || restoredClips[0].SourceID != sourceA.ID {
		t.Fatalf("restored A clips=%+v err=%v", restoredClips, err)
	}

}

func TestDeleteProject(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	post := func(p, b string) *http.Response {
		r, _ := client.Post(srv.URL+"/api"+p, "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"ToDel"}`).Body).Decode(&proj)
	// Delete
	req, _ := http.NewRequest("DELETE", srv.URL+"/api/projects/"+fmt.Sprint(proj.ID), nil)
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, _ := client.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("delete want 200 got %d", resp.StatusCode)
	}
}

// TestDeleteProjectRejectsHistoricalExternalSourceReference 验证旧版跨项目引用返回 409，
// 且不会进入项目/物理文件清理链路。
func TestDeleteProjectRejectsHistoricalExternalSourceReference(t *testing.T) {
	srv, st, dataDir := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	projectA, _ := st.CreateProject("A")
	projectB, _ := st.CreateProject("B")
	sourcePath := filepath.Join(dataDir, "uploads", "source.mp4")
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	src, _ := st.CreateSource(projectA.ID, sourcePath)
	insertLegacyClipForTest(t, st, projectB.ID, src.ID)

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/projects/"+fmt.Sprint(projectA.ID), nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("历史跨项目引用删除 want 409 got %d", resp.StatusCode)
	}
	if _, err := st.GetProject(projectA.ID); err != nil {
		t.Fatalf("409 后项目 A 应保留: %v", err)
	}
	if _, err := st.GetSource(src.ID); err != nil {
		t.Fatalf("409 后 Source 应保留: %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("409 后物理文件应保留: %v", err)
	}
}

// TestClipEffectiveFPS 验证导出换算的 fps 选择纯函数：
// 优先 clip.FrameFPS，缺失时回退到 source fps，再缺失回退到 fallback。
func TestClipEffectiveFPS(t *testing.T) {
	// clip.FrameFPS 优先
	c1 := store.Clip{FrameFPS: 60}
	if got := clipEffectiveFPS(c1, 30, 30); got != 60 {
		t.Fatalf("expected 60, got %d", got)
	}
	// frame_fps=0 回退到 source fps
	c2 := store.Clip{FrameFPS: 0}
	if got := clipEffectiveFPS(c2, 29.97, 30); got != 30 {
		t.Fatalf("expected 30 (round 29.97), got %d", got)
	}
	// frame_fps 缺失 + source fps 无效，回退到 fallback
	c3 := store.Clip{FrameFPS: 0}
	if got := clipEffectiveFPS(c3, 0, 25); got != 25 {
		t.Fatalf("expected 25 (fallback), got %d", got)
	}
}

// TestListActions 验证 GET /api/projects/:id/actions 返回项目用户操作历史 (L-07)。
// 先通过 store 直接记录若干操作，再请求端点校验返回列表内容与倒序排列。
func TestListActions(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 通过 store 记录 3 条不同类型的操作 (L-07 埋点)
	if err := st.LogAction(proj.ID, "split", 1, `{"offset":10}`, "", false, "", ""); err != nil {
		t.Fatalf("LogAction split: %v", err)
	}
	if err := st.LogAction(proj.ID, "delete", 2, `{}`, "", false, "", ""); err != nil {
		t.Fatalf("LogAction delete: %v", err)
	}
	if err := st.LogAction(proj.ID, "speed", 1, `{"speed":2}`, "", false, "", ""); err != nil {
		t.Fatalf("LogAction speed: %v", err)
	}

	// 请求操作历史端点
	r := get(fmt.Sprintf("/projects/%d/actions", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("list actions want 200 got %d", r.StatusCode)
	}
	var resp struct{ Actions []store.UserAction }
	if err := json.NewDecoder(r.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()
	if len(resp.Actions) != 3 {
		t.Fatalf("want 3 actions, got %d", len(resp.Actions))
	}
	// 按 id 倒序：speed > delete > split
	if resp.Actions[0].ActionType != "speed" {
		t.Fatalf("倒序首条应为 speed, got %s", resp.Actions[0].ActionType)
	}
	if resp.Actions[2].ActionType != "split" {
		t.Fatalf("倒序末条应为 split, got %s", resp.Actions[2].ActionType)
	}
	// 校验字段完整性
	first := resp.Actions[0]
	if first.ProjectID != proj.ID {
		t.Fatalf("project_id want %d got %d", proj.ID, first.ProjectID)
	}
	if first.ClipID != 1 {
		t.Fatalf("clip_id want 1 got %d", first.ClipID)
	}
	if first.ParamsJSON != `{"speed":2}` {
		t.Fatalf("params_json want {\"speed\":2} got %s", first.ParamsJSON)
	}

	// limit 查询参数应限制返回条数
	r = get(fmt.Sprintf("/projects/%d/actions?limit=1", proj.ID))
	var limited struct{ Actions []store.UserAction }
	json.NewDecoder(r.Body).Decode(&limited)
	r.Body.Close()
	if len(limited.Actions) != 1 {
		t.Fatalf("limit=1 应只返回 1 条, got %d", len(limited.Actions))
	}
	if limited.Actions[0].ActionType != "speed" {
		t.Fatalf("limit 倒序首条应为 speed, got %s", limited.Actions[0].ActionType)
	}
}

// TestActionSummaryEndpoint 验证 GET /api/projects/:id/actions/summary 返回摘要统计 (L-07)。
// 校验总数、按类型计数、最近 5 条(top_actions)。
func TestActionSummaryEndpoint(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 记录 6 条操作：3 条 split + 2 条 delete + 1 条 speed
	for i := 0; i < 3; i++ {
		if err := st.LogAction(proj.ID, "split", int64(i+1), `{}`, "", false, "", ""); err != nil {
			t.Fatalf("LogAction split: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := st.LogAction(proj.ID, "delete", int64(i+1), `{}`, "", false, "", ""); err != nil {
			t.Fatalf("LogAction delete: %v", err)
		}
	}
	if err := st.LogAction(proj.ID, "speed", 1, `{}`, "", false, "", ""); err != nil {
		t.Fatalf("LogAction speed: %v", err)
	}

	// 请求摘要端点
	r := get(fmt.Sprintf("/projects/%d/actions/summary", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("summary want 200 got %d", r.StatusCode)
	}
	var sum store.ActionSummary
	if err := json.NewDecoder(r.Body).Decode(&sum); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()

	if sum.Total != 6 {
		t.Fatalf("total want 6 got %d", sum.Total)
	}
	if sum.ByType["split"] != 3 {
		t.Fatalf("by_type split want 3 got %d", sum.ByType["split"])
	}
	if sum.ByType["delete"] != 2 {
		t.Fatalf("by_type delete want 2 got %d", sum.ByType["delete"])
	}
	if sum.ByType["speed"] != 1 {
		t.Fatalf("by_type speed want 1 got %d", sum.ByType["speed"])
	}
	// top_actions 最近 5 条 (总数 6 > 5, 故截断为 5)
	if len(sum.TopActions) != 5 {
		t.Fatalf("top_actions want 5 got %d", len(sum.TopActions))
	}
	// 倒序首条应为最后记录的 speed
	if sum.TopActions[0].ActionType != "speed" {
		t.Fatalf("top_actions 首条应为 speed, got %s", sum.TopActions[0].ActionType)
	}

	// 空项目摘要：total=0、by_type 空 map、top_actions 空切片
	var emptyProj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"Empty"}`).Body).Decode(&emptyProj)
	r = get(fmt.Sprintf("/projects/%d/actions/summary", emptyProj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("empty summary want 200 got %d", r.StatusCode)
	}
	var emptySum store.ActionSummary
	json.NewDecoder(r.Body).Decode(&emptySum)
	r.Body.Close()
	if emptySum.Total != 0 {
		t.Fatalf("empty total want 0 got %d", emptySum.Total)
	}
	if len(emptySum.TopActions) != 0 {
		t.Fatalf("empty top_actions want 0 got %d", len(emptySum.TopActions))
	}
}

// TestGetActionTimeline 验证 GET /api/projects/:id/actions/timeline 返回按时间升序排列的操作 (Task 4.1 Step 2)。
// 校验排序、字段完整性、项目归属校验。
func TestGetActionTimeline(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 通过 store 记录 3 条操作；强制间隔以稳定时间排序
	st.LogAction(proj.ID, "split", 1, `{}`, "", false, "", "")
	time.Sleep(1100 * time.Millisecond)
	st.LogAction(proj.ID, "delete", 2, `{}`, "", false, "", "")
	time.Sleep(1100 * time.Millisecond)
	st.LogAction(proj.ID, "duplicate", 3, `{}`, "", false, "", "")

	r := get(fmt.Sprintf("/projects/%d/actions/timeline", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("timeline want 200 got %d", r.StatusCode)
	}
	var resp struct{ Actions []store.UserAction }
	if err := json.NewDecoder(r.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()
	if len(resp.Actions) != 3 {
		t.Fatalf("want 3 actions, got %d", len(resp.Actions))
	}
	// 时间升序：split -> delete -> duplicate
	if resp.Actions[0].ActionType != "split" || resp.Actions[1].ActionType != "delete" || resp.Actions[2].ActionType != "duplicate" {
		t.Fatalf("timeline order wrong: %+v", resp.Actions)
	}
	// 校验字段完整性
	first := resp.Actions[0]
	if first.ProjectID != proj.ID || first.ClipID != 1 {
		t.Fatalf("first action fields wrong: %+v", first)
	}

	// 项目归属校验：访问不存在项目应 404
	r = get("/projects/99999/actions/timeline")
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestGetActionReport 验证 GET /api/projects/:id/actions/report 返回聚合报告 (Task 4.1 Step 3)。
// 校验 adoption (含 rate)/action_distribution/edit_duration_sec/total_actions 字段完整 + 项目归属校验。
func TestGetActionReport(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 记录 5 条操作：3 条 split + 2 条 delete
	// SQLite CURRENT_TIMESTAMP 精度到秒，强制 1.1s 间隔以稳定 edit_duration_sec > 0
	for i := 0; i < 3; i++ {
		st.LogAction(proj.ID, "split", int64(i+1), `{}`, "", false, "", "")
		time.Sleep(1100 * time.Millisecond)
	}
	for i := 0; i < 2; i++ {
		st.LogAction(proj.ID, "delete", int64(i+1), `{}`, "", false, "", "")
		if i == 0 {
			time.Sleep(1100 * time.Millisecond)
		}
	}

	// 创建 3 条 AI 建议：1 accepted, 1 rejected, 1 pending → rate = 1/3 ≈ 0.333 (H2)
	id1, _ := st.CreateAISuggestion(proj.ID, 1, "suggest_split", 0)
	id2, _ := st.CreateAISuggestion(proj.ID, 2, "suggest_keep", 0)
	st.CreateAISuggestion(proj.ID, 3, "suggest_rotate", 0)
	st.UpdateAISuggestionStatus(id1, "accepted")
	st.UpdateAISuggestionStatus(id2, "rejected")

	r := get(fmt.Sprintf("/projects/%d/actions/report", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("report want 200 got %d", r.StatusCode)
	}
	var rep struct {
		Adoption struct {
			Total, Accepted, Rejected, Pending int
			Rate                               float64
		}
		ActionDistribution map[string]int `json:"action_distribution"`
		EditDurationSec    float64        `json:"edit_duration_sec"`
		TotalActions       int            `json:"total_actions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()
	if rep.TotalActions != 5 {
		t.Fatalf("total_actions want 5 got %d", rep.TotalActions)
	}
	if rep.ActionDistribution["split"] != 3 || rep.ActionDistribution["delete"] != 2 {
		t.Fatalf("action_distribution wrong: %+v", rep.ActionDistribution)
	}
	if rep.EditDurationSec <= 0 {
		t.Fatalf("edit_duration_sec should be > 0, got %v", rep.EditDurationSec)
	}
	// adoption 来自 ai_suggestions 表：3 条建议，1 accepted, 1 rejected, 1 pending
	if rep.Adoption.Total != 3 {
		t.Fatalf("adoption total want 3 got %d", rep.Adoption.Total)
	}
	if rep.Adoption.Accepted != 1 || rep.Adoption.Rejected != 1 || rep.Adoption.Pending != 1 {
		t.Fatalf("adoption counts wrong: %+v", rep.Adoption)
	}
	// rate = 1/3 ≈ 0.3333 (H2 rate 字段)
	wantRate := 1.0 / 3.0
	if rep.Adoption.Rate < wantRate-1e-9 || rep.Adoption.Rate > wantRate+1e-9 {
		t.Fatalf("adoption rate want %v got %v", wantRate, rep.Adoption.Rate)
	}

	// 项目归属校验
	r = get("/projects/99999/actions/report")
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestGetActionReport_EmptyProject 验证空项目请求 report 返回全零值 (L-3 边界场景)。
func TestGetActionReport_EmptyProject(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 空项目：无 user_actions 也无 ai_suggestions
	r := get(fmt.Sprintf("/projects/%d/actions/report", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("empty project report want 200 got %d", r.StatusCode)
	}
	var rep struct {
		Adoption struct {
			Total, Accepted, Rejected, Pending int
			Rate                               float64
		}
		ActionDistribution map[string]int `json:"action_distribution"`
		EditDurationSec    float64        `json:"edit_duration_sec"`
		TotalActions       int            `json:"total_actions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()
	if rep.TotalActions != 0 {
		t.Errorf("total_actions want 0 got %d", rep.TotalActions)
	}
	if rep.Adoption.Total != 0 || rep.Adoption.Accepted != 0 || rep.Adoption.Rejected != 0 || rep.Adoption.Pending != 0 {
		t.Errorf("adoption want all zero got %+v", rep.Adoption)
	}
	if rep.Adoption.Rate != 0 {
		t.Errorf("adoption rate want 0 got %v", rep.Adoption.Rate)
	}
	if rep.EditDurationSec != 0 {
		t.Errorf("edit_duration_sec want 0 got %v", rep.EditDurationSec)
	}
	if len(rep.ActionDistribution) != 0 {
		t.Errorf("action_distribution want empty map got %+v", rep.ActionDistribution)
	}
}

// mockLocker 计数 Refresh 调用，用于验证编辑 handler 是否续期会话锁 (H-1)。
type mockLocker struct {
	refreshCount int
	refreshPID   int64
	refreshTok   string
}

func (m *mockLocker) Acquire(int64, string) (bool, time.Time) { return true, time.Time{} }
func (*mockLocker) Conflict(int64, string) (bool, time.Time)  { return false, time.Time{} }
func (m *mockLocker) Release(int64, string)                   {}
func (m *mockLocker) ForceAcquire(int64, string)              {}
func (m *mockLocker) Refresh(pid int64, tok string) {
	m.refreshCount++
	m.refreshPID = pid
	m.refreshTok = tok
}

// TestEditHandlerRefreshesLock 验证调用编辑 handler 会续期会话锁 (H-1)。
// 使用 mockLocker 注入，调用 split handler 后检查 Refresh 被调用且参数正确。
func TestEditHandlerRefreshesLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	locker := &mockLocker{}
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: locker}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))

	// 重置计数，仅观察后续 edit handler 触发的 Refresh
	locker.refreshCount = 0
	locker.refreshPID = 0
	locker.refreshTok = ""

	r := post(fmt.Sprintf("/projects/%d/clips/split", proj.ID), fmt.Sprintf(`{"clip_id":%d,"offset":30}`, clips[0].ID))
	if r.StatusCode != 200 {
		t.Fatalf("split want 200 got %d", r.StatusCode)
	}
	if locker.refreshCount == 0 {
		t.Fatal("edit handler 应调用 Refresh 续期会话锁, 但 refreshCount=0")
	}
	if locker.refreshPID != proj.ID {
		t.Fatalf("Refresh pid want %d got %d", proj.ID, locker.refreshPID)
	}
	if locker.refreshTok == "" {
		t.Fatal("Refresh token 不应为空（应取自 vsession cookie）")
	}
}

// TestFreezeTransfersKeyframes 验证 freezeHandler 在拆分片段时正确转移关键帧 (H-3)。
// 原片段在 freeze 帧之后的关键帧应移到 right 片段并调整 time_sec；
// freeze 帧之前的关键帧应保留在 left 片段（沿用原 ID）。
func TestFreezeTransfersKeyframes(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID

	// 添加 2 个关键帧：一个在 freeze 之前（2.0s），一个在 freeze 之后（5.0s）
	// freeze 在 frame=90（即 3.0s 处）→ freezeTimeSec=3.0
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":2.0,"value":1.2,"easing":"linear"}`)
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":5.0,"value":1.8,"easing":"linear"}`)

	// 调用 freeze handler
	r := post(fmt.Sprintf("/projects/%d/clips/%d/freeze", proj.ID, origID), `{"frame":90}`)
	if r.StatusCode != 200 {
		t.Fatalf("freeze want 200 got %d", r.StatusCode)
	}
	after := decodeClips(r)
	if len(after) != 3 {
		t.Fatalf("freeze 应得 3 段 (left/freeze/right), got %d", len(after))
	}
	leftID := after[0].ID
	freezeID := after[1].ID
	rightID := after[2].ID
	if leftID != origID {
		t.Fatalf("left 应沿用原 ID %d, got %d", origID, leftID)
	}

	// left 应保留 1 个关键帧 (time_sec=2.0)
	leftKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, leftID)))
	if len(leftKfs) != 1 {
		t.Fatalf("left 关键帧数 want 1 got %d", len(leftKfs))
	}
	if leftKfs[0].TimeSec != 2.0 {
		t.Fatalf("left 关键帧 time_sec want 2.0 got %f", leftKfs[0].TimeSec)
	}

	// right 应有 1 个关键帧；speed=1 时 time_sec = 5.0 - (3.0 + 1/30) ≈ 1.9667
	// freeze 帧本身占 1/(fps*speed) 时长，right 从 freeze 帧之后开始 (M-1)
	rightKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, rightID)))
	if len(rightKfs) != 1 {
		t.Fatalf("right 关键帧数 want 1 got %d (应从原片段转移)", len(rightKfs))
	}
	wantRight := 5.0 - (3.0 + 1.0/30.0)
	if rightKfs[0].TimeSec < wantRight-1e-9 || rightKfs[0].TimeSec > wantRight+1e-9 {
		t.Fatalf("right 关键帧 time_sec want %f (5.0-(3.0+1/30)) got %f", wantRight, rightKfs[0].TimeSec)
	}
	if rightKfs[0].Value != 1.8 {
		t.Fatalf("right 关键帧 value want 1.8 got %f", rightKfs[0].Value)
	}

	// freeze 片段不应有自动转移的关键帧
	freezeKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, freezeID)))
	if len(freezeKfs) != 0 {
		t.Fatalf("freeze 关键帧数 want 0 got %d", len(freezeKfs))
	}
}

// TestFreezeAtLastFrame 验证 freeze 帧=片段倒数第二帧时 right 片段为 0 长度，
// 此时关键帧应直接丢弃，不应产生负 time_sec (H-3)。
func TestFreezeAtLastFrame(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID

	// 添加 2 个关键帧，都落在 freeze 时间窗口内
	// freeze 在 frame=299 (clip.Out=300, frame+1=300 >= Out → 无 right 片段)
	// freezeTimeSec = (299-0)/30 = 9.9667s，freezeEndSec = 9.9667 + 1/30 ≈ 10.0s
	// 关键帧 time_sec < 10.0 时留在 left（沿用原 ID，防止负 time_sec）
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":9.97,"value":2.0,"easing":"linear"}`)
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":9.99,"value":2.5,"easing":"linear"}`)

	// 调用 freeze handler
	r := post(fmt.Sprintf("/projects/%d/clips/%d/freeze", proj.ID, origID), `{"frame":299}`)
	if r.StatusCode != 200 {
		t.Fatalf("freeze want 200 got %d", r.StatusCode)
	}
	after := decodeClips(r)
	if len(after) != 2 {
		t.Fatalf("freeze at last frame 应得 2 段 (left/freeze, 无 right), got %d", len(after))
	}
	leftID := after[0].ID
	freezeID := after[1].ID
	if leftID != origID {
		t.Fatalf("left 应沿用原 ID %d, got %d", origID, leftID)
	}

	// left 应保留 2 个关键帧 (落在 freeze 时间窗口内，无 right 片段时留在 left 防止负 time_sec)
	leftKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, leftID)))
	if len(leftKfs) != 2 {
		t.Fatalf("left 关键帧数 want 2 (留在 left 防止负 time_sec) got %d", len(leftKfs))
	}

	// freeze 片段不应有自动转移的关键帧
	freezeKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, freezeID)))
	if len(freezeKfs) != 0 {
		t.Fatalf("freeze 关键帧数 want 0 got %d", len(freezeKfs))
	}

	// 全项目范围校验：不存在 time_sec < 0 的关键帧
	allKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, leftID)))
	for _, kf := range allKfs {
		if kf.TimeSec < 0 {
			t.Fatalf("发现负 time_sec 关键帧: %f", kf.TimeSec)
		}
	}
}

// TestReverseSnapshot 验证 reverseHandler 写入的 before_state 与 after_state 不同 (H3)。
// 修复前 clips[idx].Reverse = body.Reverse 就地修改 clips，导致 before_state == after_state。
func TestReverseSnapshot(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	// reverse 路由是 PATCH 方法
	doReq := func(method, p, b string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(p), strings.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID
	// 初始 reverse=false
	if clips[0].Reverse {
		t.Fatalf("初始 reverse 应为 false")
	}

	// 调用 reverseHandler 启用倒放（PATCH 方法）
	r := doReq("PATCH", fmt.Sprintf("/projects/%d/clips/%d/reverse", proj.ID, origID), `{"reverse":true}`)
	if r.StatusCode != 200 {
		t.Fatalf("reverse want 200 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 拉取 user_actions，找到 reverse 操作
	actions, err := st.ListActions(proj.ID, 50)
	if err != nil {
		t.Fatalf("ListActions: %v", err)
	}
	var reverseAct *store.UserAction
	for i := range actions {
		if actions[i].ActionType == "reverse" {
			reverseAct = &actions[i]
			break
		}
	}
	if reverseAct == nil {
		t.Fatalf("未找到 reverse 操作日志")
	}
	// before_state 应含 "reverse":false（修改前状态），after_state 应含 "reverse":true（修改后状态）(H3)
	if reverseAct.BeforeState == "" || reverseAct.AfterState == "" {
		t.Fatalf("before/after state 不应为空: before=%q after=%q", reverseAct.BeforeState, reverseAct.AfterState)
	}
	if reverseAct.BeforeState == reverseAct.AfterState {
		t.Fatalf("before_state 与 after_state 相同（修复前 bug）：before=%q", reverseAct.BeforeState)
	}
	if !strings.Contains(reverseAct.BeforeState, `"reverse":false`) {
		t.Errorf("before_state 应含 reverse:false got %q", reverseAct.BeforeState)
	}
	if !strings.Contains(reverseAct.AfterState, `"reverse":true`) {
		t.Errorf("after_state 应含 reverse:true got %q", reverseAct.AfterState)
	}
}

// decodeKeyframes 从响应解码关键帧列表
func decodeKeyframes(r *http.Response) []store.Keyframe {
	var resp struct{ Keyframes []store.Keyframe }
	json.NewDecoder(r.Body).Decode(&resp)
	return resp.Keyframes
}

// TestCopyAttrsLogsAction 验证 copyAttrsHandler 在执行后写入 user_actions 日志 (M-3)。
func TestCopyAttrsLogsAction(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	// 创建 2 个片段
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	if len(clips) != 2 {
		t.Fatalf("want 2 clips got %d", len(clips))
	}
	srcID := clips[0].ID
	dstID := clips[1].ID

	// 给源片段设置一个变换属性，便于复制
	post(fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, srcID), `{"scale":2.0}`)

	// 调用 copyAttrs：把 src 的属性复制到 dst
	r := post(fmt.Sprintf("/projects/%d/clips/%d/copy-attrs-to", proj.ID, srcID),
		fmt.Sprintf(`{"target_clip_ids":[%d]}`, dstID))
	if r.StatusCode != 200 {
		t.Fatalf("copy-attrs want 200 got %d", r.StatusCode)
	}

	// 查询 user_actions，应包含一条 copy_attrs 记录
	r = get(fmt.Sprintf("/projects/%d/actions", proj.ID))
	if r.StatusCode != 200 {
		t.Fatalf("list actions want 200 got %d", r.StatusCode)
	}
	var resp struct{ Actions []store.UserAction }
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()

	var foundCopyAttrs bool
	for _, a := range resp.Actions {
		if a.ActionType == "copy_attrs" {
			foundCopyAttrs = true
			if a.ClipID != srcID {
				t.Fatalf("copy_attrs 日志 clip_id want %d got %d", srcID, a.ClipID)
			}
			break
		}
	}
	if !foundCopyAttrs {
		t.Fatal("未找到 copy_attrs 操作日志，期望 copyAttrsHandler 写入 user_actions")
	}
}

// TestSplitTransfersKeyframes 验证 splitHandler 在拆分片段时正确转移关键帧 (M-2)。
// speed=1 场景：split 在 frame=90（splitTimeSec=90/30=3.0s），
// 关键帧 time_sec=2.0 留在 left（2.0 < 3.0），time_sec=5.0 转移到 right（newTime=5.0-3.0=2.0）。
func TestSplitTransfersKeyframes(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID

	// 添加 2 个关键帧：split 前（2.0s）和 split 后（5.0s）
	// split 在 frame=90 → splitTimeSec = 90/(30*1) = 3.0s
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":2.0,"value":1.2,"easing":"linear"}`)
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":5.0,"value":1.8,"easing":"linear"}`)

	// 调用 splitHandler
	r := post(fmt.Sprintf("/projects/%d/clips/split", proj.ID), fmt.Sprintf(`{"clip_id":%d,"offset":90}`, origID))
	if r.StatusCode != 200 {
		t.Fatalf("split want 200 got %d", r.StatusCode)
	}
	after := decodeClips(r)
	if len(after) != 2 {
		t.Fatalf("split 应得 2 段 (left/right), got %d", len(after))
	}
	leftID := after[0].ID
	rightID := after[1].ID
	if leftID != origID {
		t.Fatalf("left 应沿用原 ID %d, got %d", origID, leftID)
	}

	// left 应保留 time_sec=2.0 的关键帧（2.0 < 3.0）
	leftKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, leftID)))
	if len(leftKfs) != 1 {
		t.Fatalf("left 关键帧数 want 1 got %d", len(leftKfs))
	}
	if leftKfs[0].TimeSec != 2.0 {
		t.Fatalf("left 关键帧 time_sec want 2.0 got %f", leftKfs[0].TimeSec)
	}
	if leftKfs[0].Value != 1.2 {
		t.Fatalf("left 关键帧 value want 1.2 got %f", leftKfs[0].Value)
	}

	// right 应获得 time_sec=5.0 的关键帧，新 time_sec=5.0-3.0=2.0
	rightKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, rightID)))
	if len(rightKfs) != 1 {
		t.Fatalf("right 关键帧数 want 1 got %d (应从原片段转移)", len(rightKfs))
	}
	if rightKfs[0].TimeSec != 2.0 {
		t.Fatalf("right 关键帧 time_sec want 2.0 (5.0-3.0) got %f", rightKfs[0].TimeSec)
	}
	if rightKfs[0].Value != 1.8 {
		t.Fatalf("right 关键帧 value want 1.8 got %f", rightKfs[0].Value)
	}
}

// TestSplitTransfersKeyframesWithSpeed 验证 splitHandler 在 speed=2 时正确换算关键帧时间 (M-2)。
// speed=2, In=0, Out=600, fps=30 → 源 20s / 时间线 10s。
// split 在源 frame=120 → splitTimeSec = 120/(30*2) = 2.0s（时间线秒）。
// 关键帧 time_sec=1.0 留在 left（1.0 < 2.0），time_sec=4.0 转移到 right（newTime=4.0-2.0=2.0）。
func TestSplitTransfersKeyframesWithSpeed(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	doReq := func(method, p, b string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(p), strings.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 20.0, "ready") // 20s @30fps = 600 帧（speed=2 时时间线 10s）
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	origID := clips[0].ID
	if clips[0].OutFrame != 600 {
		t.Fatalf("OutFrame want 600 got %d", clips[0].OutFrame)
	}

	// 设置 speed=2
	r := doReq("PATCH", fmt.Sprintf("/projects/%d/clips/%d/speed", proj.ID, origID), `{"speed":2.0}`)
	if r.StatusCode != 200 {
		t.Fatalf("set speed want 200 got %d", r.StatusCode)
	}

	// 添加 2 个关键帧：split 前（1.0s 时间线）和 split 后（4.0s 时间线）
	// split 在源 frame=120 → splitTimeSec = 120/(30*2) = 2.0s（时间线秒）
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":1.0,"value":1.2,"easing":"linear"}`)
	post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, origID), `{"property":"contrast","time_sec":4.0,"value":1.8,"easing":"linear"}`)

	// 调用 splitHandler
	r = post(fmt.Sprintf("/projects/%d/clips/split", proj.ID), fmt.Sprintf(`{"clip_id":%d,"offset":120}`, origID))
	if r.StatusCode != 200 {
		t.Fatalf("split want 200 got %d", r.StatusCode)
	}
	after := decodeClips(r)
	if len(after) != 2 {
		t.Fatalf("split 应得 2 段 (left/right), got %d", len(after))
	}
	leftID := after[0].ID
	rightID := after[1].ID
	if leftID != origID {
		t.Fatalf("left 应沿用原 ID %d, got %d", origID, leftID)
	}

	// left 应保留 time_sec=1.0 的关键帧（1.0 < 2.0）
	leftKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, leftID)))
	if len(leftKfs) != 1 {
		t.Fatalf("left 关键帧数 want 1 got %d", len(leftKfs))
	}
	if leftKfs[0].TimeSec != 1.0 {
		t.Fatalf("left 关键帧 time_sec want 1.0 got %f", leftKfs[0].TimeSec)
	}
	if leftKfs[0].Value != 1.2 {
		t.Fatalf("left 关键帧 value want 1.2 got %f", leftKfs[0].Value)
	}

	// right 应获得 time_sec=4.0 的关键帧，新 time_sec=4.0-2.0=2.0
	rightKfs := decodeKeyframes(get(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, rightID)))
	if len(rightKfs) != 1 {
		t.Fatalf("right 关键帧数 want 1 got %d (应从原片段转移)", len(rightKfs))
	}
	if rightKfs[0].TimeSec != 2.0 {
		t.Fatalf("right 关键帧 time_sec want 2.0 (4.0-2.0) got %f", rightKfs[0].TimeSec)
	}
	if rightKfs[0].Value != 1.8 {
		t.Fatalf("right 关键帧 value want 1.8 got %f", rightKfs[0].Value)
	}
}

// ---------------------------------------------------------------------------
// AI 计划端点测试 (L-06)

// mockLLMClient 实现 llm.Client 接口，返回预设的 PlanOutput 或 error，用于 AI 计划生成测试 (L-06)。
// v5.20 P2-Perf-1: 新增 delay 字段模拟慢速 LLM，验证 POST 立即返回 202 不等待 goroutine。
type mockLLMClient struct {
	planOutput     llm.PlanOutput
	planError      error
	delay          time.Duration // v5.20 P2-Perf-1: 模拟 LLM 调用耗时，默认 0 = 立即返回
	panicMsg       interface{}   // v5.20 对抗审核 TC-1: 模拟 LLM panic，验证 runAIPlanGeneration 的 defer recover()
	panicOnCtxDone bool          // v5.21 P2-TC-4: ctx 取消后 panic 而非返回 error，模拟 shutdown 期间 LLM 内部 panic
}

func (m *mockLLMClient) GeneratePlan(ctx context.Context, in llm.PlanInput) (llm.PlanOutput, error) {
	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			// v5.21 P2-TC-4: 模拟 shutdown 期间 LLM 内部 panic（如 ctx 取消后清理资源触发 nil 解引用）
			if m.panicOnCtxDone && m.panicMsg != nil {
				panic(m.panicMsg)
			}
			return llm.PlanOutput{}, ctx.Err()
		}
	}
	if m.panicMsg != nil {
		panic(m.panicMsg) // 模拟 LLM 实现内部 panic（如 nil 解引用、slice 越界）
	}
	if m.planError != nil {
		return llm.PlanOutput{}, m.planError
	}
	return m.planOutput, nil
}

func (m *mockLLMClient) DescribeImage(ctx context.Context, imageBytes []byte) (string, error) {
	return "", nil
}

// testServerWithLLM 构造带 LLM 客户端注入的测试服务器 (L-06)。
// client 为 nil 时模拟「AI 服务未配置」场景。
func testServerWithLLM(t *testing.T, client llm.Client) (*httptest.Server, *store.Store) {
	t.Helper()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New(), LLMClient: client}))
	t.Cleanup(srv.Close)
	return srv, st
}

// TestGenerateAIPlan v5.20 P2-Perf-1: POST /ai-plans/generate 立即返回 202 + {id, status:'generating'}，
// 后台 goroutine 完成 LLM 调用后通过 UpdateAIPlanResult 更新为 'pending'。
// 测试轮询 GET /ai-plans/:pid 验证最终状态转换。
func TestGenerateAIPlan(t *testing.T) {
	mock := &mockLLMClient{
		planOutput: llm.PlanOutput{
			Version: "1",
			Items: []llm.PlanItem{
				{Action: "split", ClipIndex: 0, AtSec: 5.0},
				{Action: "transform", ClipIndex: 0, Fields: map[string]float64{"scale": 1.5}},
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
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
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
	if resp.ID == 0 {
		t.Fatal("id should not be 0")
	}
	if resp.Status != "generating" {
		t.Fatalf("status want generating got %s", resp.Status)
	}

	// 轮询 GET /ai-plans/:pid 等待 goroutine 完成（最多 5s）
	deadline := time.Now().Add(5 * time.Second)
	var plan store.AIPlan
	for time.Now().Before(deadline) {
		g, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d", proj.ID, resp.ID)))
		// v5.21 TC-7: 强断言避免静默跳过——若 GET 非 200 立即 Fatal 暴露端点故障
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
		t.Fatalf("final status want pending got %s", plan.Status)
	}
	if plan.PlanJSON == "" {
		t.Fatal("plan_json should not be empty after goroutine completes")
	}

	// 验证 GET 列表能取到刚生成的计划
	r2, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans", proj.ID)))
	if r2.StatusCode != 200 {
		t.Fatalf("list want 200 got %d", r2.StatusCode)
	}
	var listResp struct {
		Plans []store.AIPlan `json:"plans"`
	}
	json.NewDecoder(r2.Body).Decode(&listResp)
	if len(listResp.Plans) != 1 {
		t.Fatalf("want 1 plan, got %d", len(listResp.Plans))
	}
}

// TestGenerateAIPlanLLMFailure v5.20 P2-Perf-1:
//   - nil client：未配置 LLM 时同步返回 503（保持原行为，不预创建记录）
//   - mock error：预创建记录返回 202，goroutine 失败后将 status 升级为 'failed' + last_error
func TestGenerateAIPlanLLMFailure(t *testing.T) {
	t.Run("nil client returns 503", func(t *testing.T) {
		srv, st := testServerWithLLM(t, nil)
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
		if r.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("nil client: generate want 503 got %d", r.StatusCode)
		}
	})

	t.Run("mock error returns 202 then async failed", func(t *testing.T) {
		srv, st := testServerWithLLM(t, &mockLLMClient{planError: errors.New("LLM timeout")})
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
			t.Fatalf("mock error: generate want 202 got %d", r.StatusCode)
		}
		var resp struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		}
		json.NewDecoder(r.Body).Decode(&resp)
		if resp.Status != "generating" {
			t.Fatalf("status want generating got %s", resp.Status)
		}

		// 轮询等待 goroutine 将 status 升级为 'failed'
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
			t.Fatalf("final status want failed got %s", plan.Status)
		}
		if plan.LastError == "" {
			t.Fatal("last_error should not be empty on failure")
		}
	})
}

// TestApplyAIPlan 验证 apply 端点逐项执行 split/transform/speed 操作 (L-06)。
func TestApplyAIPlan(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready") // 10s @30fps = 300 帧
	post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))

	// 直接插入 ai_plan：split at 5s + transform scale=1.5 on clip[0] + speed=2.0 on clip[1]
	planJSON := `{"version":"1","items":[` +
		`{"action":"split","clip_index":0,"at_sec":5.0},` +
		`{"action":"transform","clip_index":0,"fields":{"scale":1.5}},` +
		`{"action":"speed","clip_index":1,"speed":2.0}` +
		`]}`
	pid, _ := st.CreateAIPlan(proj.ID, planJSON)

	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, pid), `{}`)
	if r.StatusCode != 200 {
		t.Fatalf("apply want 200 got %d", r.StatusCode)
	}

	clips := decodeClips(get(fmt.Sprintf("/projects/%d/clips", proj.ID)))
	if len(clips) != 2 {
		t.Fatalf("after apply want 2 clips (split), got %d", len(clips))
	}
	if clips[0].Scale != 1.5 {
		t.Fatalf("clip[0] scale want 1.5 got %f", clips[0].Scale)
	}
	if clips[1].Speed != 2.0 {
		t.Fatalf("clip[1] speed want 2.0 got %f", clips[1].Speed)
	}

	// 验证 ai_plan 状态变为 applied
	p, _ := st.GetAIPlan(pid)
	if p.Status != "applied" {
		t.Fatalf("plan status want applied got %s", p.Status)
	}
}

// TestApplyAIPlanInvalidJSON 验证无效 plan_json 返回 400 (L-06)。
func TestApplyAIPlanInvalidJSON(t *testing.T) {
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

	pid, _ := st.CreateAIPlan(proj.ID, "{invalid json")
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, pid), `{}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("apply invalid JSON want 400 got %d", r.StatusCode)
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	r.Body.Close()
	errMsg, _ := body["error"].(string)
	if errMsg != "invalid plan_json" {
		t.Fatalf("error want %q got %q", "invalid plan_json", errMsg)
	}
	if strings.Contains(errMsg, "invalid character") || strings.Contains(errMsg, "{") {
		t.Fatalf("error must not leak unmarshal detail: %q", errMsg)
	}
}

// TestApplyAIPlanConflictSkipped 验证 clip_index 越界时返回 207 + skipped 数组 (L-06)。
func TestApplyAIPlanConflictSkipped(t *testing.T) {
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

	// clip_index=5 越界（项目只有 1 个片段）
	planJSON := `{"version":"1","items":[{"action":"delete","clip_index":5}]}`
	pid, _ := st.CreateAIPlan(proj.ID, planJSON)

	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, pid), `{}`)
	if r.StatusCode != http.StatusMultiStatus {
		t.Fatalf("apply with conflict want 207 got %d", r.StatusCode)
	}
	var resp struct {
		Skipped []map[string]any `json:"skipped"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	if len(resp.Skipped) == 0 {
		t.Fatal("expected skipped array non-empty")
	}
}

// TestApplyAIPlanUnknownActionCompatibility 锁定历史 pending 计划的后置防线：
// 统一生成校验会阻止新 unknown action 进入 pending，但旧记录 apply 时仍保持 207 + skipped。
func TestApplyAIPlanUnknownActionCompatibility(t *testing.T) {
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

	pid, _ := st.CreateAIPlan(proj.ID, `{"version":"1","items":[{"action":"unknown","clip_index":0}]}`)
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, pid), `{}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusMultiStatus {
		t.Fatalf("apply unknown action want 207 got %d", r.StatusCode)
	}
	var resp struct {
		Skipped []struct {
			Reason string `json:"reason"`
		} `json:"skipped"`
	}
	if err := json.NewDecoder(r.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Skipped) != 1 || resp.Skipped[0].Reason != "unknown action" {
		t.Fatalf("unexpected skipped response: %+v", resp.Skipped)
	}
	plan, err := st.GetAIPlan(pid)
	if err != nil || plan == nil || plan.Status != "applied" {
		t.Fatalf("legacy plan status want applied, plan=%+v err=%v", plan, err)
	}
}

// TestRejectAIPlan 验证 reject 端点更新状态为 rejected (L-06)。
func TestRejectAIPlan(t *testing.T) {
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

	pid, _ := st.CreateAIPlan(proj.ID, `{"version":"1","items":[]}`)
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/reject", proj.ID, pid), `{}`)
	if r.StatusCode != 200 {
		t.Fatalf("reject want 200 got %d", r.StatusCode)
	}
	p, _ := st.GetAIPlan(pid)
	if p.Status != "rejected" {
		t.Fatalf("plan status want rejected got %s", p.Status)
	}
}

// TestListAIPlans 验证 GET /ai-plans 返回所有计划 (L-06)。
func TestListAIPlans(t *testing.T) {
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

	st.CreateAIPlan(proj.ID, `{"version":"1","items":[]}`)
	st.CreateAIPlan(proj.ID, `{"version":"1","items":[{"action":"delete","clip_index":0}]}`)

	r, _ := client.Get(apiURL(fmt.Sprintf("/projects/%d/ai-plans", proj.ID)))
	if r.StatusCode != 200 {
		t.Fatalf("list want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Plans []store.AIPlan `json:"plans"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	if len(resp.Plans) != 2 {
		t.Fatalf("want 2 plans got %d", len(resp.Plans))
	}
}

// TestListActionsNotFound 验证 GET /projects/99999/actions 对不存在项目返回 404 (M-安全)。
func TestListActionsNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	r := get("/projects/99999/actions")
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("list actions nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestListAIPlansNotFound 验证 GET /projects/99999/ai-plans 对不存在项目返回 404 (M-安全)。
func TestListAIPlansNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	r, _ := client.Get(apiURL("/projects/99999/ai-plans"))
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("list ai-plans nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestGenerateAIPlanNotFound 验证 POST /projects/99999/ai-plans/generate 对不存在项目返回 404 (M-安全)。
// generateAIPlanHandler 先校验项目归属再检查 LLM 配置，故未配置 LLM 时仍应返回 404 而非 503。
func TestGenerateAIPlanNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	r := post("/projects/99999/ai-plans/generate", `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("generate ai-plan nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestApplyAIPlanNotFound 验证 POST /projects/99999/ai-plans/99999/apply 对不存在项目返回 404 (M-安全)。
// applyAIPlanHandler 先校验项目归属再查找 plan，故越权 apply 会先被 404 拦截。
func TestApplyAIPlanNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	r := post("/projects/99999/ai-plans/99999/apply", `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("apply ai-plan nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestRejectAIPlanNotFound 验证 POST /projects/99999/ai-plans/99999/reject 对不存在项目返回 404 (M-安全)。
func TestRejectAIPlanNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	r := post("/projects/99999/ai-plans/99999/reject", `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("reject ai-plan nonexistent project want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// ---- AI 学习剪辑策略 (L-05) ----

// TestGetAISuggestion 验证 GET /api/projects/:id/ai-suggestion?clip_id=X 返回建议
func TestGetAISuggestion(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")

	// 创建 3 个片段：
	// c1: 0-300 frames @30fps = 10s (平均时长)
	// c2: 0-150 frames @30fps = 5s
	// c3: 0-1500 frames @30fps = 50s (远超 avg*1.5=15 且 >5s，应触发 suggest_split)
	c1, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	c2, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 150, 30)
	c3, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 1500, 30)
	_ = c1
	_ = c2

	// 请求 c3 的建议，应返回 suggest_split
	r := get(fmt.Sprintf("/projects/%d/ai-suggestion?clip_id=%d", proj.ID, c3.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("get suggestion want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Type         string  `json:"type"`
		AtSec        float64 `json:"at_sec"`
		Message      string  `json:"message"`
		SuggestionID int64   `json:"suggestion_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	r.Body.Close()
	if resp.Type != "suggest_split" {
		t.Fatalf("type want suggest_split, got %s (msg=%s)", resp.Type, resp.Message)
	}
	if resp.AtSec <= 0 {
		t.Fatalf("at_sec should be > 0 for suggest_split, got %v", resp.AtSec)
	}
	if resp.SuggestionID == 0 {
		t.Fatalf("suggestion_id should be set for non-keep suggestion")
	}
	if resp.Message == "" {
		t.Fatalf("message should not be empty")
	}

	// 验证建议记录已写入 DB
	sug, _ := st.GetAISuggestion(resp.SuggestionID)
	if sug == nil || sug.Status != "pending" {
		t.Fatalf("suggestion record wrong: %+v", sug)
	}

	// 缺少 clip_id 参数应返回 400
	r = get(fmt.Sprintf("/projects/%d/ai-suggestion", proj.ID))
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing clip_id want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 不存在的 clip_id 应返回 404
	r = get(fmt.Sprintf("/projects/%d/ai-suggestion?clip_id=99999", proj.ID))
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("nonexistent clip want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestAcceptAISuggestion 验证 accept 端点更新状态为 accepted
func TestAcceptAISuggestion(t *testing.T) {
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
	// 直接通过 store 创建一条建议
	sugID, _ := st.CreateAISuggestion(proj.ID, 1, "suggest_split", 5.0)

	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sugID), `{}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("accept want 200 got %d", r.StatusCode)
	}
	r.Body.Close()
	// 验证状态已更新
	sug, _ := st.GetAISuggestion(sugID)
	if sug == nil || sug.Status != "accepted" {
		t.Fatalf("status want accepted, got %+v", sug)
	}

	// 不存在的 suggestion_id 应返回 404
	r = post(fmt.Sprintf("/projects/%d/ai-suggestion/99999/accept", proj.ID), `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("nonexistent suggestion want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestRejectAISuggestion 验证 reject 端点更新状态为 rejected
func TestRejectAISuggestion(t *testing.T) {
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
	sugID, _ := st.CreateAISuggestion(proj.ID, 1, "suggest_delete", 0)

	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/reject", proj.ID, sugID), `{}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("reject want 200 got %d", r.StatusCode)
	}
	r.Body.Close()
	sug, _ := st.GetAISuggestion(sugID)
	if sug == nil || sug.Status != "rejected" {
		t.Fatalf("status want rejected, got %+v", sug)
	}

	// 不存在的 suggestion_id 应返回 404
	r = post(fmt.Sprintf("/projects/%d/ai-suggestion/99999/reject", proj.ID), `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("nonexistent suggestion want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestAISuggestionCrossProjectRejected 验证建议不能跨项目操作（A 项目的建议不能在 B 项目 accept）
func TestAISuggestionCrossProjectRejected(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var p1 struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P1"}`).Body).Decode(&p1)
	var p2 struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P2"}`).Body).Decode(&p2)
	// 在 p1 创建建议，但用 p2 的 URL 尝试 accept（应 404）
	sugID, _ := st.CreateAISuggestion(p1.ID, 1, "suggest_split", 0)
	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", p2.ID, sugID), `{}`)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-project accept want 404 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestGetAdoptionRateEndpoint 验证 GET /api/projects/:id/ai-suggestion/adoption 返回采纳率统计
func TestGetAdoptionRateEndpoint(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 空项目采纳率：total=0, rate=0
	r := get(fmt.Sprintf("/projects/%d/ai-suggestion/adoption", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("adoption want 200 got %d", r.StatusCode)
	}
	var resp struct {
		Total    int     `json:"total"`
		Accepted int     `json:"accepted"`
		Rejected int     `json:"rejected"`
		Pending  int     `json:"pending"`
		Rate     float64 `json:"rate"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Total != 0 || resp.Rate != 0 {
		t.Fatalf("empty adoption wrong: %+v", resp)
	}

	// 创建 5 条建议：2 accepted, 1 rejected, 2 pending
	id1, _ := st.CreateAISuggestion(proj.ID, 1, "suggest_split", 0)
	id2, _ := st.CreateAISuggestion(proj.ID, 2, "suggest_delete", 0)
	id3, _ := st.CreateAISuggestion(proj.ID, 3, "suggest_keep", 0)
	st.CreateAISuggestion(proj.ID, 4, "suggest_rotate", 0)
	st.CreateAISuggestion(proj.ID, 5, "suggest_zoom", 0)
	st.UpdateAISuggestionStatus(id1, "accepted")
	st.UpdateAISuggestionStatus(id2, "accepted")
	st.UpdateAISuggestionStatus(id3, "rejected")

	r = get(fmt.Sprintf("/projects/%d/ai-suggestion/adoption", proj.ID))
	json.NewDecoder(r.Body).Decode(&resp)
	r.Body.Close()
	if resp.Total != 5 || resp.Accepted != 2 || resp.Rejected != 1 || resp.Pending != 2 {
		t.Fatalf("adoption counts wrong: %+v", resp)
	}
	// rate = 2/5 = 0.4
	if resp.Rate != 0.4 {
		t.Fatalf("rate want 0.4, got %v", resp.Rate)
	}
}

// ---- L-05 审核修复补充测试 ----

// TestAISuggestionProjectOwnership 验证不存在的项目 ID 访问 AI 建议端点返回 404 (M-安全)
func TestAISuggestionProjectOwnership(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	// 不存在的项目 ID=99999，4 个端点都应返回 404
	pid := int64(99999)
	if r := get(fmt.Sprintf("/projects/%d/ai-suggestion?clip_id=1", pid)); r.StatusCode != http.StatusNotFound {
		t.Fatalf("getAISuggestion nonexistent project want 404 got %d", r.StatusCode)
	}
	if r := get(fmt.Sprintf("/projects/%d/ai-suggestion/adoption", pid)); r.StatusCode != http.StatusNotFound {
		t.Fatalf("getAdoptionRate nonexistent project want 404 got %d", r.StatusCode)
	}
	if r := post(fmt.Sprintf("/projects/%d/ai-suggestion/1/accept", pid), `{}`); r.StatusCode != http.StatusNotFound {
		t.Fatalf("accept nonexistent project want 404 got %d", r.StatusCode)
	}
	if r := post(fmt.Sprintf("/projects/%d/ai-suggestion/1/reject", pid), `{}`); r.StatusCode != http.StatusNotFound {
		t.Fatalf("reject nonexistent project want 404 got %d", r.StatusCode)
	}
}

// TestLogActionSessionHashed 验证 logAction 写入的 session_id 是 cookie token 的 SHA-256 哈希前 16 位，而非原始 token (M-安全)
func TestLogActionSessionHashed(t *testing.T) {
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
	// 用 store 直接创建 clip 确保存在，再通过 HTTP 触发 transform（会调 logAction）
	// transform 路由是 PATCH 方法
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	cid := clip.ID
	patchReq, _ := http.NewRequest(http.MethodPatch, apiURL(fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, cid)), strings.NewReader(`{"scale":2.0}`))
	patchReq.Header.Set("Content-Type", "application/json")
	r, _ := client.Do(patchReq)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("transform want 200 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 拿 cookie 原值
	cookieURL, _ := url.Parse(apiURL(""))
	cookies := jar.Cookies(cookieURL)
	var vsession string
	for _, ck := range cookies {
		if ck.Name == "vsession" {
			vsession = ck.Value
			break
		}
	}
	if vsession == "" {
		t.Fatal("未找到 vsession cookie")
	}
	// 期望的哈希值
	h := sha256.Sum256([]byte(vsession))
	wantHash := hex.EncodeToString(h[:])[:16]

	// 读取 user_actions 验证 session_id
	actions, _ := st.ListActions(proj.ID, 10)
	var transformAction *store.UserAction
	for i := range actions {
		if actions[i].ActionType == "transform" {
			transformAction = &actions[i]
			break
		}
	}
	if transformAction == nil {
		t.Fatal("未找到 transform 操作日志")
	}
	if transformAction.SessionID != wantHash {
		t.Fatalf("session_id want hashed %q, got %q (cookie=%q)", wantHash, transformAction.SessionID, vsession)
	}
	if transformAction.SessionID == vsession {
		t.Fatal("session_id 不应等于原始 cookie token（会话劫持风险）")
	}
	if len(transformAction.SessionID) != 16 {
		t.Fatalf("session_id 长度应为 16, got %d", len(transformAction.SessionID))
	}
}

// O-08 跨项目粘贴：target_project_id 字段存在且 != 当前 pid 时，按 quick_hash 在目标项目查找匹配源。
// 找到则用该 source 跨项目引用，正常插入到当前 pid；找不到返回 404。
func TestPasteClipCrossProject(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	// 两个项目：A 是源所在项目，B 是粘贴目标项目
	var projA struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"A"}`).Body).Decode(&projA)
	var projB struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"B"}`).Body).Decode(&projB)

	// A 中有源（带 quick_hash="hashA"）
	srcA, _ := st.CreateSource(projA.ID, "/f/1.mp4")
	if err := st.UpdateSourceMeta(srcA.ID, store.SourceMeta{
		QuickHash: "hashA", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta: %v", err)
	}
	// B 中先添加一个 clip 作为锚点
	srcB, _ := st.CreateSource(projB.ID, "/f/2.mp4")
	if err := st.UpdateSourceMeta(srcB.ID, store.SourceMeta{
		QuickHash: "hashB", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta B: %v", err)
	}
	post(fmt.Sprintf("/projects/%d/clips", projB.ID), fmt.Sprintf(`{"source_id":%d}`, srcB.ID))
	anchor := decodeClips(get(fmt.Sprintf("/projects/%d/clips", projB.ID)))[0]

	// 跨项目粘贴：在 B 中插入片段，source 从 A 通过 quick_hash 查找
	body := fmt.Sprintf(`{"target_project_id":%d,"quick_hash":"hashA","in_frame":0,"out_frame":0,"after_clip_id":%d,
		"tx":0.1,"ty":-0.2,"scale":1.5,"rotation":90,"fit_mode":"custom","flip_h":true,"flip_v":true}`,
		projA.ID, anchor.ID)
	r := post(fmt.Sprintf("/projects/%d/clips/paste", projB.ID), body)
	if r.StatusCode != 200 {
		t.Fatalf("cross-project paste want 200 got %d", r.StatusCode)
	}
	out := decodeClips(r)
	var pasted *store.Clip
	for i := range out {
		if out[i].ID != anchor.ID {
			pasted = &out[i]
		}
	}
	if pasted == nil {
		t.Fatal("未找到粘贴出的新片段")
	}
	if pasted.TX != 0.1 || pasted.TY != -0.2 || pasted.Scale != 1.5 || pasted.Rotation != 90 ||
		pasted.FitMode != "custom" || !pasted.FlipH || !pasted.FlipV {
		t.Fatalf("粘贴丢失画面变换: %+v", pasted)
	}
	// P1-A: 跨项目粘贴时源应复制到当前项目(B)，新片段引用本地副本而非 A 中源(防孤儿引用)
	if pasted.SourceID == srcA.ID {
		t.Fatalf("pasted clip source_id 不应引用目标项目 A 的源 %d（孤儿风险），应已复制到当前项目", srcA.ID)
	}
	dupSrc, err := st.GetSource(pasted.SourceID)
	if err != nil {
		t.Fatalf("GetSource duplicated: %v", err)
	}
	if dupSrc.ProjectID != projB.ID {
		t.Fatalf("duplicated source project_id want %d (当前项目 B), got %d", projB.ID, dupSrc.ProjectID)
	}
	// out_frame 应按 A 中源的 fps/duration 补齐为 300（10s × 30fps）
	if pasted.OutFrame != 300 {
		t.Fatalf("out_frame want 300 (10s×30fps from A source), got %d", pasted.OutFrame)
	}
}

// O-08 跨项目粘贴：target_project_id 项目内找不到 quick_hash 时返回 404 + 新错误消息
func TestPasteClipCrossProjectSourceNotFound(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var projA struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"A"}`).Body).Decode(&projA)
	var projB struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"B"}`).Body).Decode(&projB)

	// A 中没有任何源，target_project_id=A + quick_hash="nonexistent"
	body := fmt.Sprintf(`{"target_project_id":%d,"quick_hash":"nonexistent","in_frame":0,"out_frame":0,"after_clip_id":0}`,
		projA.ID)
	r := post(fmt.Sprintf("/projects/%d/clips/paste", projB.ID), body)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("source not found in target project want 404 got %d", r.StatusCode)
	}
	var resp map[string]string
	json.NewDecoder(r.Body).Decode(&resp)
	if resp["error"] != "source not found in target project, please import first" {
		t.Fatalf("error message want %q, got %q", "source not found in target project, please import first", resp["error"])
	}
}

// O-08 跨项目粘贴：target_project_id 指向不存在的项目时应返回 404 (P0 安全)
// 防止通过伪造 target_project_id 越权探测他人项目内是否存在某 quick_hash。
func TestPasteClipCrossProjectNotOwned(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var projB struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"B"}`).Body).Decode(&projB)

	// target_project_id 指向不存在的项目 → 应返回 404，且不得泄露源查找结果
	body := `{"target_project_id":999999,"quick_hash":"hashA","in_frame":0,"out_frame":0,"after_clip_id":0}`
	r := post(fmt.Sprintf("/projects/%d/clips/paste", projB.ID), body)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("target project not found want 404 got %d", r.StatusCode)
	}
	var resp map[string]string
	json.NewDecoder(r.Body).Decode(&resp)
	if resp["error"] != "target project not found" {
		t.Fatalf("error message want %q, got %q", "target project not found", resp["error"])
	}
}

// TestUpdateWeightsForActionMapping 表驱动验证 updateWeightsForAction 的 action_type → 权重维度映射 (M-1)
func TestUpdateWeightsForActionMapping(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	// 直接构造 *server 实例调用私有方法，避免走 HTTP
	s := &server{d: Deps{Store: st, FPS: 30}, exports: map[int64]*expState{}}

	tests := []struct {
		name    string
		action  string
		params  string
		wantKey string // 期望增加的维度（0.2→0.28），其他维度 0.2→0.18
	}{
		{"split", "split", "", "split"},
		{"delete", "delete", "", "delete"},
		{"batch_delete", "batch_delete", "", "delete"},
		{"merge", "merge", "", "keep"},
		{"duplicate", "duplicate", "", "keep"},
		{"paste", "paste", "", "keep"},
		{"speed", "speed", "", "keep"},
		{"move", "move", "", "keep"},
		{"freeze", "freeze", "", "keep"},
		{"reverse", "reverse", "", "keep"},
		{"volume", "volume", "", "keep"},
		{"transform_rotation", "transform", `{"rotation":90}`, "rotate"},
		{"transform_scale", "transform", `{"scale":1.5}`, "zoom"},
		{"transform_other_keep", "transform", `{"tx":10}`, "keep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := st.CreateProject("P_" + tt.name)
			// ai.InvalidatePatternCache 不影响权重测试，无需调用
			s.updateWeightsForAction(p.ID, tt.action, tt.params)
			w, _ := st.GetStrategyWeights(p.ID)
			// 期望维度：0.2*0.9 + 1*0.1 = 0.28
			if math.Abs(w.Weights[tt.wantKey]-0.28) > 1e-9 {
				t.Fatalf("%q: %s weight want 0.28, got %v", tt.action, tt.wantKey, w.Weights[tt.wantKey])
			}
			// 其他维度：0.2*0.9 + 0*0.1 = 0.18
			for _, k := range []string{"split", "delete", "keep", "rotate", "zoom"} {
				if k == tt.wantKey {
					continue
				}
				if math.Abs(w.Weights[k]-0.18) > 1e-9 {
					t.Fatalf("%q: %s weight want 0.18, got %v", tt.action, k, w.Weights[k])
				}
			}
		})
	}

	// 未识别的 action_type 应不更新权重（返回前即 return）
	p, _ := st.CreateProject("P_unknown")
	wBefore, _ := st.GetStrategyWeights(p.ID)
	s.updateWeightsForAction(p.ID, "group_new", "")
	wAfter, _ := st.GetStrategyWeights(p.ID)
	// 权重应保持默认值（未写入 ai_strategy_weights 表）
	if wBefore.Weights["split"] != wAfter.Weights["split"] {
		t.Fatalf("unknown action should not update weights, split %v -> %v", wBefore.Weights["split"], wAfter.Weights["split"])
	}
}

// TestGetAISuggestionReusePending 验证重复 GET 同一片段复用 pending 建议记录，不新建 (M-4)
func TestGetAISuggestionReusePending(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	// 创建 3 个片段：c1=10s, c2=5s, c3=50s，avg=(10+5+50)/3≈21.67，c3=50 > avg*1.5≈32.5 且 >5s 触发 suggest_split
	c1, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	c2, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 150, 30)
	c3, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 1500, 30)
	_ = c1
	_ = c2
	// 失效缓存避免跨测试污染
	ai.InvalidatePatternCache(proj.ID)

	// 第一次 GET
	r := get(fmt.Sprintf("/projects/%d/ai-suggestion?clip_id=%d", proj.ID, c3.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("first get want 200 got %d", r.StatusCode)
	}
	var resp1 struct {
		SuggestionID int64 `json:"suggestion_id"`
	}
	json.NewDecoder(r.Body).Decode(&resp1)
	r.Body.Close()
	if resp1.SuggestionID == 0 {
		t.Fatal("first get suggestion_id should be set (suggest_split)")
	}

	// 第二次 GET 同一片段，应返回相同 suggestion_id（复用 pending）
	r = get(fmt.Sprintf("/projects/%d/ai-suggestion?clip_id=%d", proj.ID, c3.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("second get want 200 got %d", r.StatusCode)
	}
	var resp2 struct {
		SuggestionID int64 `json:"suggestion_id"`
	}
	json.NewDecoder(r.Body).Decode(&resp2)
	r.Body.Close()
	if resp2.SuggestionID != resp1.SuggestionID {
		t.Fatalf("second get should reuse pending suggestion id=%d, got %d (新建导致采纳率分母稀释)", resp1.SuggestionID, resp2.SuggestionID)
	}

	// 验证 DB 中只有 1 条 pending 建议记录
	total, _, _, pending, _ := st.GetAdoptionRate(proj.ID)
	if total != 1 || pending != 1 {
		t.Fatalf("want 1 pending suggestion, got total=%d pending=%d", total, pending)
	}
}

// TestAcceptAlreadyAcceptedReturns409 验证已 accepted 的建议再次 accept/reject 返回 409 (L-1 状态机)
func TestAcceptAlreadyAcceptedReturns409(t *testing.T) {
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
	sugID, _ := st.CreateAISuggestion(proj.ID, 1, "suggest_split", 0)

	// 首次 accept 成功
	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sugID), `{}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("first accept want 200 got %d", r.StatusCode)
	}
	r.Body.Close()
	// 再次 accept 应返回 409
	r = post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sugID), `{}`)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("second accept want 409 got %d", r.StatusCode)
	}
	r.Body.Close()
	// 已 accepted 后 reject 也应返回 409
	r = post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/reject", proj.ID, sugID), `{}`)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("reject after accept want 409 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestExportProbeParallel 验证导出 probe 阶段对多片段并行执行 (Task 4.2 Step 2)。
// 注入 mock ProbeFn 使每个 probe sleep 1s；4 个片段串行需 4s，并行应在 5s 内完成。
// 通过计时 export 端点响应时间 + 统计峰值并发数双重验证并行性（probe 阶段同步阻塞响应）。
func TestExportProbeParallel(t *testing.T) {
	st, _ := store.Open(":memory:")
	t.Cleanup(func() { _ = st.Close() })
	dataDir := t.TempDir()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	// 注入 mock ProbeFn：每个 probe sleep 1s 后返回固定 Meta；同时用 atomic 统计峰值并发数
	probeSleep := 1 * time.Second
	var inflight int32
	var peakInflight int32
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		cur := atomic.AddInt32(&inflight, 1)
		// 更新峰值并发数（CAS 循环避免竞态）
		for {
			p := atomic.LoadInt32(&peakInflight)
			if cur <= p || atomic.CompareAndSwapInt32(&peakInflight, p, cur) {
				break
			}
		}
		defer atomic.AddInt32(&inflight, -1)
		select {
		case <-time.After(probeSleep):
			return media.Meta{Width: 1920, Height: 1080, Fps: 30, HasAudio: true, DurationSec: 10}, nil
		case <-ctx.Done():
			return media.Meta{}, ctx.Err()
		}
	}
	server, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       dataDir,
		RunExportFn: func(_ context.Context, _, _ int64, args []string, _ float64, _ chan struct{}) error {
			return os.WriteFile(args[len(args)-3], []byte("completed test export"), 0o600)
		},
	})
	t.Cleanup(func() {
		server.BeginShutdown()
		if !server.WaitBackgroundTimeout(5 * time.Second) {
			t.Error("parallel-probe export did not finish before fixture teardown")
		}
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 4 个 source（不同路径），各自加 1 个 clip
	for i := 0; i < 4; i++ {
		path := filepath.Join(dataDir, fmt.Sprintf("input-%d.mp4", i+1))
		s1Write(t, path, "synthetic source for the parallel probe")
		src, _ := st.CreateSource(proj.ID, path)
		st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
		st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	}

	// 计时调用 export 端点
	start := time.Now()
	r := post(fmt.Sprintf("/projects/%d/export", proj.ID), `{"resolution":"720p","fps":30}`)
	elapsed := time.Since(start)
	r.Body.Close()

	// 串行需 4s（4 × 1s），并行应在 5s 内完成（容忍 Windows CI / GOMAXPROCS=1 / GC 抖动）
	if elapsed >= 5*time.Second {
		t.Fatalf("probe 应并行执行，4 个 1s probe 总耗时 %v 应 < 5s（串行需 4s）", elapsed)
	}
	// 端点应返回 202 Accepted（probe 阶段成功后异步执行 ffmpeg，立即返回 running 状态）
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("export want 202 got %d (elapsed %v)", r.StatusCode, elapsed)
	}
	// 直接验证并行性：至少有 2 个 probe 同时在执行
	if peak := atomic.LoadInt32(&peakInflight); peak < 2 {
		t.Fatalf("probe 应并行执行，峰值并发数 %d 应 >= 2（串行执行则为 1）", peak)
	}
}

// TestExportEnsureDirFailsUpdatesRecordToFailed 回归测试 P1-1：
// export handler 中 ensureDir(export_dir) 失败时，必须更新 DB 记录为 "failed"，
// 否则 rec.ID 永远停留 status="running"，前端列表显示永不结束的导出。
// 通过将 DataDir 指向一个文件路径（而非目录），使 MkdirAll 遇到非目录组件返回 ENOTDIR。
func TestExportEnsureDirFailsUpdatesRecordToFailed(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	// DataDir 指向一个已存在的文件，使 filepath.Dir(out) 下的 MkdirAll 必然失败
	tmp := t.TempDir()
	dataDirAsFile := filepath.Join(tmp, "iamfile")
	if err := os.WriteFile(dataDirAsFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: write file: %v", err)
	}

	// ProbeFn mock：probe 阶段成功返回有效 Meta
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{Width: 1920, Height: 1080, Fps: 30, HasAudio: true, DurationSec: 10}, nil
	}
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       dataDirAsFile, // 故意指向文件，触发 ensureDir 失败
		FFmpegBin:     "ffmpeg-noop",
	}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source + clip，使 export 端点能走到 ensureDir 路径
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	// 触发 export：ensureDir 必失败，handler 应返回 500
	r := post(fmt.Sprintf("/projects/%d/export", proj.ID), `{"resolution":"720p","fps":30}`)
	if r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("export with bad DataDir want 500 got %d", r.StatusCode)
	}
	r.Body.Close()

	// P1-1 核心断言：DB 记录必须已更新为 "failed"，而非停留 "running"
	list, err := st.ListExports(proj.ID)
	if err != nil {
		t.Fatalf("ListExports: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 export record, got %d", len(list))
	}
	if list[0].Status != "failed" {
		t.Fatalf("P1-1 regression: export record status = %q, want \"failed\" (ensureDir 失败必须清理孤儿 running 记录)", list[0].Status)
	}
}

// TestExportGenerateSendcmdFailsClosed 验证存在色彩关键帧且命令目录创建失败时，
// 导出记录不会停留在 running，且后台 ffmpeg 不会被启动。
func TestExportGenerateSendcmdFailsClosed(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	tmp := t.TempDir()
	sendcmdAsFile := filepath.Join(tmp, "sendcmd")
	if err := os.WriteFile(sendcmdAsFile, []byte("sentinel"), 0o644); err != nil {
		t.Fatalf("setup sendcmd path: %v", err)
	}
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{Width: 1920, Height: 1080, Fps: 30, HasAudio: false, DurationSec: 10}, nil
	}
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       tmp,
		FFmpegBin:     "ffmpeg-noop",
		RunExportFn: func(context.Context, int64, int64, []string, float64, chan struct{}) error {
			t.Fatalf("ffmpeg must not start when sendcmd generation fails")
			return nil
		},
	}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, body string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", p, err)
		}
		return r
	}

	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	loginResp.Body.Close()
	var project struct{ ID int64 }
	projectResp := post("/projects", `{"name":"P"}`)
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("create project response: %v", err)
	}
	projectResp.Body.Close()
	src, err := st.CreateSource(project.ID, "/f/1.mp4")
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	clip, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 300, 30)
	if err != nil {
		t.Fatalf("AppendClipWithFPS: %v", err)
	}
	if _, err := st.AddKeyframe(clip.ID, "brightness", 0, 0, "linear"); err != nil {
		t.Fatalf("AddKeyframe: %v", err)
	}

	r := post(fmt.Sprintf("/projects/%d/export", project.ID), `{"resolution":"720p","fps":30}`)
	if r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("export with bad sendcmd directory want 500 got %d", r.StatusCode)
	}
	r.Body.Close()

	list, err := st.ListExports(project.ID)
	if err != nil {
		t.Fatalf("ListExports: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 export record, got %d", len(list))
	}
	if list[0].Status != "failed" {
		t.Fatalf("GenerateSendcmdFiles failure must fail closed, got status=%q", list[0].Status)
	}
	if list[0].ErrorCode != ExportErrIO {
		t.Fatalf("GenerateSendcmdFiles failure error_code=%q, want %q", list[0].ErrorCode, ExportErrIO)
	}
	if _, err := os.Stat(sendcmdAsFile); err != nil {
		t.Fatalf("sendcmd sentinel should remain: %v", err)
	}
}

// TestExportGenerateSendcmdPartialFailureCleansCommandDir 验证命令文件已开始生成但写入失败时，
// API 会清理本次导出的整个 sendcmd 目录，不启动 FFmpeg，也不留下可被后续导出误用的残留。
func TestExportGenerateSendcmdPartialFailureCleansCommandDir(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	tmp := t.TempDir()
	s, handler := newServerWithRoutes(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
		},
		DataDir:   tmp,
		FFmpegBin: "ffmpeg-noop",
		RunExportFn: func(context.Context, int64, int64, []string, float64, chan struct{}) error {
			t.Fatalf("ffmpeg must not start when command file creation fails")
			return nil
		},
	})
	_ = s
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, body string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", p, err)
		}
		return r
	}

	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	loginResp.Body.Close()
	projectResp := post("/projects", `{"name":"P"}`)
	var project struct{ ID int64 }
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("create project response: %v", err)
	}
	projectResp.Body.Close()

	previous, err := st.CreateExport(project.ID, "", `{}`, "done")
	if err != nil {
		t.Fatalf("CreateExport previous: %v", err)
	}
	cmdDir := filepath.Join(tmp, "sendcmd", fmt.Sprintf("%d", previous.ID+1))
	if err := os.MkdirAll(filepath.Join(cmdDir, "clip_0.cmd"), 0o755); err != nil {
		t.Fatalf("setup command file blocker: %v", err)
	}

	src, err := st.CreateSource(project.ID, "/f/1.mp4")
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta: %v", err)
	}
	clip, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 300, 30)
	if err != nil {
		t.Fatalf("AppendClipWithFPS: %v", err)
	}
	if _, err := st.AddKeyframe(clip.ID, "brightness", 0, 0, "linear"); err != nil {
		t.Fatalf("AddKeyframe: %v", err)
	}

	r := post(fmt.Sprintf("/projects/%d/export", project.ID), `{"resolution":"720p","fps":30}`)
	if r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("export with command file blocker want 500 got %d", r.StatusCode)
	}
	r.Body.Close()
	if _, err := os.Stat(cmdDir); !os.IsNotExist(err) {
		t.Fatalf("failed export command directory must be removed, stat err=%v", err)
	}

	list, err := st.ListExports(project.ID)
	if err != nil {
		t.Fatalf("ListExports: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want previous and failed export records, got %d", len(list))
	}
	if list[0].Status != "failed" || list[0].ErrorCode != ExportErrIO {
		t.Fatalf("latest export must be failed/io, got status=%q error_code=%q", list[0].Status, list[0].ErrorCode)
	}
}

// TestSynchronousExportFailureMemoryStateOrdering 验证同步的 sendcmd 生成失败不会破坏导出状态顺序：
// 新失败应替换旧终态，但不能覆盖仍在运行的旧导出。
func TestSynchronousExportFailureMemoryStateOrdering(t *testing.T) {
	for _, tt := range []struct {
		name           string
		previousStatus string
		wantStatus     string
		wantExportID   func(oldID, newID int64) int64
	}{
		{
			name:           "replace previous terminal state",
			previousStatus: "done",
			wantStatus:     "failed",
			wantExportID: func(_, newID int64) int64 {
				return newID
			},
		},
		{
			name:           "preserve previous running state",
			previousStatus: "running",
			wantStatus:     "running",
			wantExportID: func(oldID, _ int64) int64 {
				return oldID
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st, _ := store.Open(":memory:")
			hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
			tmp := t.TempDir()
			sendcmdAsFile := filepath.Join(tmp, "sendcmd")
			if err := os.WriteFile(sendcmdAsFile, []byte("sentinel"), 0o644); err != nil {
				t.Fatalf("setup sendcmd path: %v", err)
			}
			s, handler := newServerWithRoutes(Deps{
				Store:         st,
				Auth:          auth.New("admin", string(hash)),
				FPS:           30,
				SessionLocker: session.New(),
				ProbeFn: func(context.Context, string, string) (media.Meta, error) {
					return media.Meta{Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
				},
				DataDir:   tmp,
				FFmpegBin: "ffmpeg-noop",
			})
			srv := httptest.NewServer(handler)
			t.Cleanup(srv.Close)

			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
			apiURL := func(p string) string { return srv.URL + "/api" + p }
			post := func(p, body string) *http.Response {
				r, err := client.Post(apiURL(p), "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatalf("POST %s: %v", p, err)
				}
				return r
			}

			loginResp := post("/login", `{"username":"admin","password":"pw"}`)
			loginResp.Body.Close()
			projectResp := post("/projects", `{"name":"P"}`)
			var project struct{ ID int64 }
			if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
				projectResp.Body.Close()
				t.Fatalf("create project response: %v", err)
			}
			projectResp.Body.Close()

			oldRec, err := st.CreateExport(project.ID, "", `{}`, tt.previousStatus)
			if err != nil {
				t.Fatalf("CreateExport old: %v", err)
			}
			s.mu.Lock()
			s.exports[project.ID] = &expState{Status: tt.previousStatus, ExportID: oldRec.ID}
			s.mu.Unlock()

			src, err := st.CreateSource(project.ID, "/f/1.mp4")
			if err != nil {
				t.Fatalf("CreateSource: %v", err)
			}
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
				Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready",
			}); err != nil {
				t.Fatalf("UpdateSourceMeta: %v", err)
			}
			clip, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 300, 30)
			if err != nil {
				t.Fatalf("AppendClipWithFPS: %v", err)
			}
			if _, err := st.AddKeyframe(clip.ID, "brightness", 0, 0, "linear"); err != nil {
				t.Fatalf("AddKeyframe: %v", err)
			}

			r := post(fmt.Sprintf("/projects/%d/export", project.ID), `{"resolution":"720p","fps":30}`)
			if r.StatusCode != http.StatusInternalServerError {
				t.Fatalf("export with bad sendcmd directory want 500 got %d", r.StatusCode)
			}
			r.Body.Close()

			list, err := st.ListExports(project.ID)
			if err != nil {
				t.Fatalf("ListExports: %v", err)
			}
			if len(list) != 2 {
				t.Fatalf("want 2 export records, got %d", len(list))
			}
			newRec := list[0]
			if newRec.Status != "failed" || newRec.ErrorCode != ExportErrIO {
				t.Fatalf("new export must be failed/io, got status=%q error_code=%q", newRec.Status, newRec.ErrorCode)
			}

			statusResp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/export", project.ID)))
			if err != nil {
				t.Fatalf("GET export status: %v", err)
			}
			defer statusResp.Body.Close()
			var got expState
			if err := json.NewDecoder(statusResp.Body).Decode(&got); err != nil {
				t.Fatalf("decode export status: %v", err)
			}
			if got.Status != tt.wantStatus {
				t.Fatalf("export status=%q, want %q", got.Status, tt.wantStatus)
			}
			if got.ExportID != tt.wantExportID(oldRec.ID, newRec.ID) {
				t.Fatalf("export id=%d, want %d", got.ExportID, tt.wantExportID(oldRec.ID, newRec.ID))
			}
		})
	}
}

// TestExportKeyframeReadFailsClosed 验证关键帧查询失败时，导出不会创建 running 记录。
func TestExportKeyframeReadFailsClosed(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{Width: 1920, Height: 1080, Fps: 30, HasAudio: false, DurationSec: 10}, nil
	}
	tmp := t.TempDir()
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       tmp,
		FFmpegBin:     "ffmpeg-noop",
	}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, body string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", p, err)
		}
		return r
	}

	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	loginResp.Body.Close()
	var project struct{ ID int64 }
	projectResp := post("/projects", `{"name":"P"}`)
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("create project response: %v", err)
	}
	projectResp.Body.Close()
	src, err := st.CreateSource(project.ID, "/f/1.mp4")
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 300, 30); err != nil {
		t.Fatalf("AppendClipWithFPS: %v", err)
	}
	if _, err := st.Exec("DROP TABLE keyframes"); err != nil {
		t.Fatalf("drop keyframes table: %v", err)
	}

	r := post(fmt.Sprintf("/projects/%d/export", project.ID), `{"resolution":"720p","fps":30}`)
	if r.StatusCode != http.StatusInternalServerError {
		t.Fatalf("export with keyframe read failure want 500 got %d", r.StatusCode)
	}
	r.Body.Close()
	list, err := st.ListExports(project.ID)
	if err != nil {
		t.Fatalf("ListExports: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("keyframe read failure must not create export record, got %d", len(list))
	}
}

// TestProcessImportUsesProbeFn (v2.6 P2-1): 验证 processImport 使用注入的 ProbeFn 而非直接调用 media.Probe。
// 同时验证 proxy720 ensureDir 失败时 source 被正确标记为 "failed"（覆盖 line 629 异步路径）。
// 这是 v2.4 defer 到 v2.6 的最后一项 P2，完成后项目达到「零 defer 项」状态。
func TestProcessImportUsesProbeFn(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	probeCalled := false
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		probeCalled = true
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, HasAudio: false, DurationSec: 10}, nil
	}

	// DataDir 指向文件 → ensureDir(proxy720) 必失败（line 629）
	tmp := t.TempDir()
	dataDirAsFile := filepath.Join(tmp, "iamfile")
	if err := os.WriteFile(dataDirAsFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	srv, _ := newServerWithRoutes(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       dataDirAsFile,
		FFmpegBin:     "ffmpeg-noop",
	})

	proj, _ := st.CreateProject("P")
	src, _ := st.CreateSource(proj.ID, "/f/test.mp4")

	// 直接调用 processImport（同步，不经 Jobs.Submit）
	srv.processImport(src, "/f/test.mp4", "hash123", proj.ID)

	// P2-1 核心断言 1：ProbeFn 被调用（而非 media.Probe 直接调用）
	if !probeCalled {
		t.Fatal("P2-1: processImport should use injected ProbeFn, but media.Probe was called directly")
	}

	// P2-1 核心断言 2：proxy720 ensureDir 失败 → source 标记 "failed"（line 629-632）
	updated, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("GetSource: %v", err)
	}
	if updated.Status != "failed" {
		t.Fatalf("P2-1: processImport with bad DataDir: source status = %q, want \"failed\" (proxy720 ensureDir 失败必须标记 failed)", updated.Status)
	}
}

// P1-A 跨项目粘贴：源应在当前项目创建副本，避免目标项目删除后孤儿引用。
// 验证粘贴出的片段引用的源属于当前项目(pid)，且源元数据(quick_hash/path/fps 等)与目标项目源一致。
func TestPasteClipCrossProjectDuplicatesSource(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	// A 是源所在项目，B 是粘贴目标项目(当前项目)
	var projA struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"A"}`).Body).Decode(&projA)
	var projB struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"B"}`).Body).Decode(&projB)

	// A 中有源（带 quick_hash="hashA"），覆盖全部非默认字段以验证副本完整性 (P1-C)
	srcA, _ := st.CreateSource(projA.ID, "/f/1.mp4")
	if err := st.UpdateSourceMeta(srcA.ID, store.SourceMeta{
		QuickHash:    "hashA",
		Codec:        "h264",
		Width:        1920,
		Height:       1080,
		Fps:          30,
		Rotation:     90,
		IsHDR:        true,
		Proxy720:     "/720/1.mp4",
		Proxy480:     "/p/1.mp4",
		StripDir:     "/s/1",
		DurationSec:  10.0,
		Bitrate:      5000000,
		Status:       "ready",
		WaveformPath: "/w/1.json",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta: %v", err)
	}
	// B 中先添加一个 clip 作为锚点
	srcB, _ := st.CreateSource(projB.ID, "/f/2.mp4")
	if err := st.UpdateSourceMeta(srcB.ID, store.SourceMeta{
		QuickHash: "hashB", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta B: %v", err)
	}
	post(fmt.Sprintf("/projects/%d/clips", projB.ID), fmt.Sprintf(`{"source_id":%d}`, srcB.ID))
	anchor := decodeClips(get(fmt.Sprintf("/projects/%d/clips", projB.ID)))[0]

	// 跨项目粘贴：在 B 中插入片段，source 从 A 通过 quick_hash 查找
	body := fmt.Sprintf(`{"target_project_id":%d,"quick_hash":"hashA","in_frame":0,"out_frame":0,"after_clip_id":%d}`,
		projA.ID, anchor.ID)
	r := post(fmt.Sprintf("/projects/%d/clips/paste", projB.ID), body)
	if r.StatusCode != 200 {
		t.Fatalf("cross-project paste want 200 got %d", r.StatusCode)
	}
	out := decodeClips(r)
	var pasted *store.Clip
	for i := range out {
		if out[i].ID != anchor.ID {
			pasted = &out[i]
		}
	}
	if pasted == nil {
		t.Fatal("未找到粘贴出的新片段")
	}
	// 新片段引用的源应属于当前项目 B（复制副本），而不是 A 中的源 ID
	if pasted.SourceID == srcA.ID {
		t.Fatalf("pasted clip source_id 不应引用目标项目 A 的源 %d（孤儿风险），应已复制到当前项目", srcA.ID)
	}
	dupSrc, err := st.GetSource(pasted.SourceID)
	if err != nil {
		t.Fatalf("GetSource duplicated: %v", err)
	}
	if dupSrc.ProjectID != projB.ID {
		t.Fatalf("duplicated source project_id want %d (当前项目 B), got %d", projB.ID, dupSrc.ProjectID)
	}
	// 副本应保留源全部元数据字段 (P1-C)：逐一比对非默认字段，确保 DuplicateSourceToProject 完整复制
	if dupSrc.QuickHash != "hashA" {
		t.Fatalf("duplicated source quick_hash want hashA, got %q", dupSrc.QuickHash)
	}
	if dupSrc.Path != "/f/1.mp4" {
		t.Fatalf("duplicated source path want /f/1.mp4, got %q", dupSrc.Path)
	}
	if dupSrc.ProxyPath != "/720/1.mp4" {
		t.Fatalf("duplicated source proxy_path want /720/1.mp4, got %q", dupSrc.ProxyPath)
	}
	if dupSrc.Codec != "h264" {
		t.Fatalf("duplicated source codec want h264, got %q", dupSrc.Codec)
	}
	if dupSrc.Width != 1920 || dupSrc.Height != 1080 {
		t.Fatalf("duplicated source width/height want 1920/1080, got %d/%d", dupSrc.Width, dupSrc.Height)
	}
	if dupSrc.Fps != 30 || dupSrc.DurationSec != 10.0 {
		t.Fatalf("duplicated source fps/duration want 30/10.0, got %f/%f", dupSrc.Fps, dupSrc.DurationSec)
	}
	if dupSrc.Rotation != 90 {
		t.Fatalf("duplicated source rotation want 90, got %d", dupSrc.Rotation)
	}
	if dupSrc.IsHDR != true {
		t.Fatalf("duplicated source is_hdr want true, got %v", dupSrc.IsHDR)
	}
	if dupSrc.Proxy480 != "/p/1.mp4" {
		t.Fatalf("duplicated source proxy480 want /p/1.mp4, got %q", dupSrc.Proxy480)
	}
	if dupSrc.StripDir != "/s/1" {
		t.Fatalf("duplicated source strip_dir want /s/1, got %q", dupSrc.StripDir)
	}
	if dupSrc.Bitrate != 5000000 {
		t.Fatalf("duplicated source bitrate want 5000000, got %d", dupSrc.Bitrate)
	}
	if dupSrc.Status != "ready" {
		t.Fatalf("duplicated source status want ready, got %q", dupSrc.Status)
	}
	if dupSrc.WaveformPath != "/w/1.json" {
		t.Fatalf("duplicated source waveform_path want /w/1.json, got %q", dupSrc.WaveformPath)
	}
	// out_frame 应按源 fps/duration 补齐为 300
	if pasted.OutFrame != 300 {
		t.Fatalf("out_frame want 300 (10s×30fps), got %d", pasted.OutFrame)
	}
	// P1-B: 删除目标项目 A 后，当前项目 B 中的片段引用的源应仍存在（不产生孤儿引用）
	if err := st.DeleteProject(projA.ID); err != nil {
		t.Fatalf("DeleteProject A: %v", err)
	}
	if _, err := st.GetSource(pasted.SourceID); err != nil {
		t.Fatalf("delete target project 后当前项目源应仍存在: %v", err)
	}
}

// P1-A 跨项目粘贴：当前项目已有同 quick_hash 源时应复用，不再重复复制。
func TestPasteClipCrossProjectReusesExistingSource(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	decodeClips := func(r *http.Response) []store.Clip {
		var resp struct{ Clips []store.Clip }
		json.NewDecoder(r.Body).Decode(&resp)
		return resp.Clips
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var projA struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"A"}`).Body).Decode(&projA)
	var projB struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"B"}`).Body).Decode(&projB)

	// A 中有源 hashA
	srcA, _ := st.CreateSource(projA.ID, "/f/1.mp4")
	st.UpdateSourceMeta(srcA.ID, store.SourceMeta{
		QuickHash: "hashA", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	})
	// B 中已存在同 hash 的源（复用场景）
	srcBExisting, _ := st.CreateSource(projB.ID, "/f/1.mp4")
	st.UpdateSourceMeta(srcBExisting.ID, store.SourceMeta{
		QuickHash: "hashA", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	})
	// B 中先添加一个 clip 作为锚点（用另一个源避免冲突）
	srcBAnchor, _ := st.CreateSource(projB.ID, "/f/2.mp4")
	st.UpdateSourceMeta(srcBAnchor.ID, store.SourceMeta{
		QuickHash: "hashB", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready",
	})
	post(fmt.Sprintf("/projects/%d/clips", projB.ID), fmt.Sprintf(`{"source_id":%d}`, srcBAnchor.ID))
	anchor := decodeClips(get(fmt.Sprintf("/projects/%d/clips", projB.ID)))[0]

	// 跨项目粘贴：B 中已有 hashA 源，应复用而非复制
	body := fmt.Sprintf(`{"target_project_id":%d,"quick_hash":"hashA","in_frame":0,"out_frame":0,"after_clip_id":%d}`,
		projA.ID, anchor.ID)
	r := post(fmt.Sprintf("/projects/%d/clips/paste", projB.ID), body)
	if r.StatusCode != 200 {
		t.Fatalf("cross-project paste want 200 got %d", r.StatusCode)
	}
	out := decodeClips(r)
	var pasted *store.Clip
	for i := range out {
		if out[i].ID != anchor.ID {
			pasted = &out[i]
		}
	}
	if pasted == nil {
		t.Fatal("未找到粘贴出的新片段")
	}
	// 应复用 B 中已有的同 hash 源
	if pasted.SourceID != srcBExisting.ID {
		t.Fatalf("应复用 B 中已有源 %d，got source_id=%d", srcBExisting.ID, pasted.SourceID)
	}
	// 验证 B 中源数量没有增加（未创建新副本）
	bSources, _ := st.ListSources(projB.ID)
	if len(bSources) != 2 {
		t.Fatalf("B 中源数量应为 2（anchor + existing），未复用导致多复制，got %d", len(bSources))
	}
}

// P2-3 outputDims：奇数 shortSide 时，后端 long 计算应基于取偶后的 short（与前端一致）。
// 修复前：后端用 shortSide(1081) 算 long=1922，前端用 short(1082) 算 long=1924，差 2 像素。
// 修复后：后端也用 short(1082) 算 long=1924，与前端 exportDims.ts 一致。
func TestOutputDimsOddShortSide(t *testing.T) {
	cases := []struct {
		aspect string
		short  int
		w, h   int
	}{
		{"16:9", 1081, 1924, 1082}, // 奇数 shortSide：long 基于 short=1082 计算
		{"9:16", 1081, 1082, 1924}, // 竖屏奇数 shortSide
		{"16:9", 719, 1280, 720},   // 719→720(短边)，long=even(round(720*16/9))=even(1280)=1280
	}
	for _, c := range cases {
		w, h := outputDims(c.aspect, c.short)
		if w != c.w || h != c.h {
			t.Fatalf("outputDims(%q,%d) = %dx%d, want %dx%d (long 应基于取偶后的 short 计算)", c.aspect, c.short, w, h, c.w, c.h)
		}
	}
}

// TestFrameHandlerInvalidSec 验证 frameHandler 对非法 sec 参数返回 400 (P2-6)。
// 修复前：sec, _ := strconv.ParseFloat(...) 吞掉错误，sec=abc 静默回退到第 0 秒。
// 修复后：返回 400 "invalid sec param"。
func TestFrameHandlerInvalidSec(t *testing.T) {
	srv, st := testServerWithStore(t)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }

	resp, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(resp.Body).Decode(&proj)

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: "hashF", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10.0, Status: "ready", Proxy720: "/proxy/1.mp4",
	})

	// 非法 sec 参数应返回 400
	r := get(fmt.Sprintf("/projects/%d/sources/%d/frame?sec=abc", proj.ID, src.ID))
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid sec=abc should return 400, got %d", r.StatusCode)
	}
	r.Body.Close()

	// 合法 sec 参数不应返回 400
	r2 := get(fmt.Sprintf("/projects/%d/sources/%d/frame?sec=0.5", proj.ID, src.ID))
	defer r2.Body.Close()
	if r2.StatusCode == http.StatusBadRequest {
		t.Fatalf("valid sec=0.5 should not return 400, got %d", r2.StatusCode)
	}
}

// TestPathIDInvalidParamLogs 验证 pathID 对非数字 id 参数不导致 500 (P2-8)。
// /projects/abc 走 pathID 返回 0，下游 GetProject(0) 应返回 404（归属校验兜底）。
func TestPathIDInvalidParamLogs(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	r := get("/projects/abc")
	defer r.Body.Close()
	if r.StatusCode != http.StatusNotFound && r.StatusCode != http.StatusBadRequest {
		t.Fatalf("/projects/abc should return 404 or 400, got %d", r.StatusCode)
	}
}

// TestImportBatchRefreshesLock 验证调用 importBatchHandler 会续期会话锁 (打磨项 1)。
// 与 importSource/uploadSourceHandler 保持一致，避免批量导入期间(30分钟+)会话锁 TTL 过期被其他会话抢占。
// 参照 TestEditHandlerRefreshesLock 模式，用 mockLocker 计数 Refresh 调用。
func TestImportBatchRefreshesLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	locker := &mockLocker{}
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: locker}))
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

	// 重置计数，仅观察 import-batch 触发的 Refresh
	locker.refreshCount = 0
	locker.refreshPID = 0
	locker.refreshTok = ""

	// 发送空 paths 数组：不依赖文件系统，refreshSessionLock 应在循环前已调用
	r := post(fmt.Sprintf("/projects/%d/sources/import-batch", proj.ID), `{"paths":[]}`)
	if r.StatusCode != 202 {
		t.Fatalf("import-batch want 202 got %d", r.StatusCode)
	}
	r.Body.Close()
	if locker.refreshCount == 0 {
		t.Fatal("importBatchHandler 应调用 Refresh 续期会话锁, 但 refreshCount=0")
	}
	if locker.refreshPID != proj.ID {
		t.Fatalf("Refresh pid want %d got %d", proj.ID, locker.refreshPID)
	}
	if locker.refreshTok == "" {
		t.Fatal("Refresh token 不应为空（应取自 vsession cookie）")
	}
}

// ---------------------------------------------------------------------------
// 切片35 安全修复 + F-07 源重链 API 测试
// ---------------------------------------------------------------------------

// testServerWithDataDir 创建带 DataDir/MediaRoots 的测试服务器（serveFile 归属校验测试需要）。
func testServerWithDataDir(t *testing.T, probeFn func(ctx context.Context, ffprobe, in string) (media.Meta, error)) (*httptest.Server, *store.Store, string) {
	t.Helper()
	tmp := t.TempDir()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	deps := Deps{
		Store: st, Auth: a, FPS: 30,
		DataDir:       tmp,
		MediaRoots:    []string{tmp},
		SessionLocker: session.New(),
	}
	if probeFn != nil {
		deps.ProbeFn = probeFn
	}
	apiSrv, handler := NewWithServer(deps)
	srv := httptest.NewServer(handler)
	// relink/import 的 HTTP 响应可能先返回，后台任务仍持有 TempDir 内的 staging 文件。
	// 关闭测试服务器时同步取消并等待在途导入，避免 t.TempDir 清理与异步任务竞态。
	t.Cleanup(func() {
		apiSrv.BeginShutdown()
		srv.Close()
		apiSrv.WaitImportsTimeout(5 * time.Second)
	})
	return srv, st, tmp
}

// TestServeFileOwnershipCheck 验证 serveFile 按路径前缀做归属校验 (P1-1)。
// 单用户系统下，"其他用户" 通过 project_id 不存在的记录模拟（orphan export/source）。
func TestServeFileOwnershipCheck(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	fileURL := func(p string) string { return srv.URL + "/files" + p }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P1"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 创建 export 文件目录
	os.MkdirAll(filepath.Join(tmp, "export"), 0755)
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0755)

	// 1. 访问自己的 export → 200
	e1, _ := st.CreateExport(proj.ID, "/files/export/1.mp4", `{}`, "done")
	os.WriteFile(filepath.Join(tmp, "export", fmt.Sprintf("%d.mp4", e1.ID)), []byte("test"), 0644)
	unauthClient := &http.Client{}
	resp, _ := unauthClient.Get(fileURL(fmt.Sprintf("/export/%d.mp4", e1.ID)))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth export access want 401 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp, _ = client.Get(fileURL(fmt.Sprintf("/export/%d.mp4", e1.ID)))
	if resp.StatusCode != 200 {
		t.Fatalf("access own export want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2. 访问 orphan export（project_id=99999 不存在）→ 403
	e2, _ := st.CreateExport(99999, "/files/export/2.mp4", `{}`, "done")
	os.WriteFile(filepath.Join(tmp, "export", fmt.Sprintf("%d.mp4", e2.ID)), []byte("test"), 0644)
	resp, _ = client.Get(fileURL(fmt.Sprintf("/export/%d.mp4", e2.ID)))
	if resp.StatusCode != 403 {
		t.Fatalf("access orphan export want 403 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 3. 访问 orphan source 的 proxy（source.ProjectID=99999 不存在）→ 403
	s1, _ := st.CreateSource(99999, "/f/1.mp4")
	st.UpdateSourceMeta(s1.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready",
	})
	os.WriteFile(filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", s1.ID)), []byte("test"), 0644)
	resp, _ = client.Get(fileURL(fmt.Sprintf("/proxy/%d.mp4", s1.ID)))
	if resp.StatusCode != 403 {
		t.Fatalf("access orphan proxy want 403 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. 访问自己的 source 的 proxy → 200
	s2, _ := st.CreateSource(proj.ID, "/f/2.mp4")
	st.UpdateSourceMeta(s2.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready",
	})
	os.WriteFile(filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", s2.ID)), []byte("test"), 0644)
	resp, _ = unauthClient.Get(fileURL(fmt.Sprintf("/proxy/%d.mp4", s2.ID)))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth proxy access want 401 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp, _ = client.Get(fileURL(fmt.Sprintf("/proxy/%d.mp4", s2.ID)))
	if resp.StatusCode != 200 {
		t.Fatalf("access own proxy want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 5. 访问自己的 source 的 480p proxy (<sid>_480.mp4) → 200（H-1 回归测试）
	os.WriteFile(filepath.Join(tmp, "proxy", fmt.Sprintf("%d_480.mp4", s2.ID)), []byte("test"), 0644)
	resp, _ = client.Get(fileURL(fmt.Sprintf("/proxy/%d_480.mp4", s2.ID)))
	if resp.StatusCode != 200 {
		t.Fatalf("access own 480p proxy want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 6. 访问 orphan source 的 480p proxy (<sid>_480.mp4) → 403（H-1 回归测试：_480 后缀不能绕过归属校验）
	os.WriteFile(filepath.Join(tmp, "proxy", fmt.Sprintf("%d_480.mp4", s1.ID)), []byte("test"), 0644)
	resp, _ = client.Get(fileURL(fmt.Sprintf("/proxy/%d_480.mp4", s1.ID)))
	if resp.StatusCode != 403 {
		t.Fatalf("access orphan 480p proxy want 403 got %d (归属校验被 _480 后缀绕过)", resp.StatusCode)
	}
	resp.Body.Close()
}

// TestServeFileUploadsForbidden v5.0 P1-SEC-1：禁止经 /files/uploads/* 直读上传暂存文件。
func TestServeFileUploadsForbidden(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	fileURL := func(p string) string { return srv.URL + "/files" + p }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	uploadsDir := filepath.Join(tmp, "uploads")
	os.MkdirAll(uploadsDir, 0755)
	os.WriteFile(filepath.Join(uploadsDir, "leak.mp4"), []byte("secret"), 0644)

	resp, err := client.Get(fileURL("/uploads/leak.mp4"))
	if err != nil {
		t.Fatalf("GET uploads: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("uploads path want 403 got %d", resp.StatusCode)
	}
}

// TestExportRefreshesLock 验证 export handler 续期会话锁 (P1-2)。
func TestExportRefreshesLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	locker := &mockLocker{}
	srv := httptest.NewServer(New(Deps{
		Store: st, Auth: a, FPS: 30,
		SessionLocker: locker,
		FFmpegBin:     "ffmpeg-noop",
	}))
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

	// 创建 source + clip 使 export 至少能进入后续流程
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", Proxy720: "/proxy/1.mp4",
	})
	st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	locker.refreshCount = 0
	// export 会因 ffmpeg 不可用而失败，但 refreshSessionLock 应在失败前已调用
	r := post(fmt.Sprintf("/projects/%d/export", proj.ID), `{"resolution":"720p","fps":30}`)
	r.Body.Close()
	if locker.refreshCount == 0 {
		t.Fatal("export handler 应调用 Refresh 续期会话锁, 但 refreshCount=0")
	}
	if locker.refreshPID != proj.ID {
		t.Fatalf("Refresh pid want %d got %d", proj.ID, locker.refreshPID)
	}
}

// TestListExportsProjectOwnership 验证 listExportsHandler 校验项目归属 (P1-3)。
func TestListExportsProjectOwnership(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 不存在的项目 ID → 404
	resp, err := client.Get(apiURL("/projects/99999/exports"))
	if err != nil {
		t.Fatalf("listExports request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("listExports nonexistent project want 404 got %d", resp.StatusCode)
	}
}

// TestDeleteAllExportsProjectOwnership 验证 deleteAllExportsHandler 校验项目归属 (P1-3)。
func TestDeleteAllExportsProjectOwnership(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	req, _ := http.NewRequest("DELETE", apiURL("/projects/99999/exports"), nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("deleteAllExports request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("deleteAllExports nonexistent project want 404 got %d", resp.StatusCode)
	}
}

// TestWSProgressProjectOwnership 验证 wsProgressHandler 校验项目归属 (P1-4)。
// 非 WS 升级阶段（归属校验在升级前）应返回 404。
func TestWSProgressProjectOwnership(t *testing.T) {
	srv, st, _ := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 创建一个有效项目（确保区别于 99999）
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 不存在的项目 → 404（在 WS 升级前返回）
	resp, err := client.Get(srv.URL + "/ws/progress?project_id=99999")
	if err != nil {
		t.Fatalf("GET ws/progress: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("wsProgress nonexistent project want 404 got %d", resp.StatusCode)
	}
	_ = st
	_ = proj
}

// TestGetEndpointsProjectOwnership 验证 GET 端点校验项目归属 (P1-5)。
func TestGetEndpointsProjectOwnership(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	tests := []struct {
		name string
		path string
	}{
		{"getProject", "/projects/99999"},
		{"listSources", "/projects/99999/sources"},
		{"listClips", "/projects/99999/clips"},
		{"listMarkers", "/projects/99999/markers"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.Get(apiURL(tc.path))
			if err != nil {
				t.Fatalf("%s request: %v", tc.name, err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 404 {
				t.Fatalf("%s nonexistent project want 404 got %d", tc.name, resp.StatusCode)
			}
		})
	}
}

// TestRelinkSource 验证 F-07 源重链 API 端点。
func TestRelinkSource(t *testing.T) {
	// mock probe：返回与 source 元数据匹配的 Meta
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{
			Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
			DurationSec: 10, HasAudio: true,
		}, nil
	}
	srv, st, tmp := testServerWithDataDir(t, mockProbe)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source（Width=1920, Height=1080, Fps=30, DurationSec=10 与 mock probe 匹配）
	src, _ := st.CreateSource(proj.ID, "/old/1.mp4")
	// 设置 Proxy720 为已存在的文件，避免 relink 后异步 processImport 改写 status 引起竞态
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(proxyPath), 0755)
	os.WriteFile(proxyPath, []byte("proxy"), 0644)
	// 新路径（在 MediaRoots 下）—— 先创建以便计算真实 hash
	newPath := filepath.Join(tmp, "new_video.mp4")
	os.WriteFile(newPath, []byte("dummy"), 0644)
	// D1 v3.4: 用新文件的真实 hash 作为 source.QuickHash，模拟"同文件移动/改名"场景。
	// 这样 relink 时 hash 匹配 → forceRegenProxy=false → 不触发异步 processImport → status 保持 ready。
	// （若用假 hash "abc123"，D1 修复后会强制重生成 proxy，触发 processImport 在 dummy 文件上失败）
	realHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("compute real hash: %v", err)
	}
	realContentHash, err := media.ContentHash(newPath)
	if err != nil {
		t.Fatalf("compute real content hash: %v", err)
	}
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: realHash, ContentHash: realContentHash, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10, Status: "ready", Proxy720: proxyPath,
	})

	t.Run("success", func(t *testing.T) {
		r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src.ID),
			fmt.Sprintf(`{"new_path":%q}`, newPath))
		defer r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("relink want 200 got %d", r.StatusCode)
		}
		// 验证 source 路径已更新
		updated, _ := st.GetSource(src.ID)
		if updated.Path != newPath {
			t.Fatalf("source path want %q got %q", newPath, updated.Path)
		}
		if updated.Status != "ready" {
			t.Fatalf("source status want 'ready' got %q", updated.Status)
		}
	})

	t.Run("match_fail", func(t *testing.T) {
		// 创建另一个 source（不同分辨率）
		src2, _ := st.CreateSource(proj.ID, "/old/2.mp4")
		st.UpdateSourceMeta(src2.ID, store.SourceMeta{
			QuickHash: "def456", Codec: "h264", Width: 3840, Height: 2160,
			Fps: 30, DurationSec: 10, Status: "ready",
		})
		// mock probe 返回 1920x1080，与 source 3840x2160 不匹配 → 409
		r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src2.ID),
			fmt.Sprintf(`{"new_path":%q}`, newPath))
		defer r.Body.Close()
		if r.StatusCode != 409 {
			t.Fatalf("relink mismatch want 409 got %d", r.StatusCode)
		}
	})

	t.Run("cross_project", func(t *testing.T) {
		// 创建第二个项目，尝试 relink 第一个项目的 source
		var proj2 struct{ ID int64 }
		json.NewDecoder(post("/projects", `{"name":"P2"}`).Body).Decode(&proj2)
		r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj2.ID, src.ID),
			fmt.Sprintf(`{"new_path":%q}`, newPath))
		defer r.Body.Close()
		// source 属于 proj 而非 proj2 → 404
		if r.StatusCode != 404 {
			t.Fatalf("relink cross-project want 404 got %d", r.StatusCode)
		}
	})
}

// TestRelinkDifferentHashForcesProxyRegen (D1 v3.4) 验证 relink 到不同文件（hash 不匹配）时，
// 即使规格匹配，旧 proxy 文件应被删除、DB 中 proxy 路径应被清空。
// 修复前：sm.Proxy720 = src.ProxyPath 直接复用旧 proxy，导致预览与源不符。
func TestRelinkDifferentHashForcesProxyRegen(t *testing.T) {
	// mock probe：返回与 source 元数据匹配的 Meta（同 codec/分辨率/帧率/时长）
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{
			Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
			DurationSec: 10, HasAudio: true,
		}, nil
	}
	srv, st, tmp := testServerWithDataDir(t, mockProbe)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source，QuickHash="abc123"（与新文件 hash 必然不同，因新文件内容为 "dummy"）
	src, _ := st.CreateSource(proj.ID, "/old/1.mp4")
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(proxyPath), 0755)
	os.WriteFile(proxyPath, []byte("old proxy content"), 0644)
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: "abc123", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10, Status: "ready", Proxy720: proxyPath,
	})

	// 新路径（在 tmp 下，pathAllowed 通过；hash 与 "abc123" 不同）
	newPath := filepath.Join(tmp, "new_video.mp4")
	os.WriteFile(newPath, []byte("dummy"), 0644)

	r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src.ID),
		fmt.Sprintf(`{"new_path":%q}`, newPath))
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("relink want 200 got %d", r.StatusCode)
	}

	// 验证 DB 中 Proxy720 已被清空（强制重生成）
	updated, _ := st.GetSource(src.ID)
	if updated.ProxyPath != "" {
		t.Fatalf("after relink with different hash, Proxy720 should be empty (force regen), got %q", updated.ProxyPath)
	}

	// 验证旧 proxy 文件已被删除
	if _, err := os.Stat(proxyPath); !os.IsNotExist(err) {
		t.Fatalf("old proxy file should be deleted, but stat err=%v", err)
	}
}

// TestRelinkSameQuickHashDifferentContentForcesProxyRegen 验证重链不能仅依赖 quick_hash。
// 新旧文件保持大小、头部和尾部相同，只改变中间字节；完整 content_hash 不同，旧代理必须失效。
func TestRelinkSameQuickHashDifferentContentForcesProxyRegen(t *testing.T) {
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{
			Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
			DurationSec: 10, HasAudio: true,
		}, nil
	}
	srv, st, tmp := testServerWithDataDir(t, mockProbe)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		if err != nil {
			t.Fatalf("POST %s: %v", p, err)
		}
		return r
	}
	resp := post("/login", `{"username":"admin","password":"pw"}`)
	resp.Body.Close()
	var proj struct{ ID int64 }
	resp = post("/projects", `{"name":"P"}`)
	if err := json.NewDecoder(resp.Body).Decode(&proj); err != nil {
		resp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	resp.Body.Close()

	oldPath := filepath.Join(tmp, "old.mp4")
	newPath := filepath.Join(tmp, "new.mp4")
	oldContent := bytes.Repeat([]byte("o"), 2*64*1024+1)
	newContent := append([]byte(nil), oldContent...)
	newContent[len(newContent)/2] = 'n'
	if err := os.WriteFile(oldPath, oldContent, 0o644); err != nil {
		t.Fatalf("write old media: %v", err)
	}
	if err := os.WriteFile(newPath, newContent, 0o644); err != nil {
		t.Fatalf("write new media: %v", err)
	}
	quickHash, err := media.QuickHash(oldPath)
	if err != nil {
		t.Fatalf("quick hash old media: %v", err)
	}
	newQuickHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("quick hash new media: %v", err)
	}
	if quickHash != newQuickHash {
		t.Fatalf("fixture quick hashes differ: old=%s new=%s", quickHash, newQuickHash)
	}
	oldContentHash, err := media.ContentHash(oldPath)
	if err != nil {
		t.Fatalf("content hash old media: %v", err)
	}
	newContentHash, err := media.ContentHash(newPath)
	if err != nil {
		t.Fatalf("content hash new media: %v", err)
	}
	if oldContentHash == newContentHash {
		t.Fatal("fixture content hashes should differ")
	}
	src, err := st.CreateSource(proj.ID, oldPath)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	if err := os.MkdirAll(filepath.Dir(proxyPath), 0o755); err != nil {
		t.Fatalf("create proxy dir: %v", err)
	}
	if err := os.WriteFile(proxyPath, []byte("old proxy"), 0o644); err != nil {
		t.Fatalf("write proxy: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: quickHash, ContentHash: oldContentHash,
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10,
		Status: "ready", Proxy720: proxyPath,
	}); err != nil {
		t.Fatalf("seed source: %v", err)
	}

	resp = post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src.ID),
		fmt.Sprintf(`{"new_path":%q}`, newPath))
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("relink want 200 got %d", resp.StatusCode)
	}
	resp.Body.Close()
	updated, err := st.GetSource(src.ID)
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if updated.ProxyPath != "" {
		t.Fatalf("same quick hash but different content must clear proxy, got %q", updated.ProxyPath)
	}
	if _, err := os.Stat(proxyPath); !os.IsNotExist(err) {
		t.Fatalf("old proxy should be deleted, stat err=%v", err)
	}
}

// TestRelinkSameHashKeepsProxy (D1 v3.4) 验证 relink 到同一文件（hash 相同）时，proxy 应被保留。
// 通过预先用 media.QuickHash 计算新文件的真实 hash，并设为 source.QuickHash，构造 hash 一致场景。
func TestRelinkSameHashKeepsProxy(t *testing.T) {
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{
			Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
			DurationSec: 10, HasAudio: true,
		}, nil
	}
	srv, st, tmp := testServerWithDataDir(t, mockProbe)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 先创建新文件并计算其真实 hash
	newPath := filepath.Join(tmp, "same_video.mp4")
	os.WriteFile(newPath, []byte("identical content for hash"), 0644)
	realHash, err := media.QuickHash(newPath)
	if err != nil {
		t.Fatalf("compute real hash: %v", err)
	}
	realContentHash, err := media.ContentHash(newPath)
	if err != nil {
		t.Fatalf("compute real content hash: %v", err)
	}

	// 创建 source，QuickHash 设为新文件的真实 hash（模拟同文件移动/改名场景）
	src, _ := st.CreateSource(proj.ID, "/old/1.mp4")
	proxyPath := filepath.Join(tmp, "proxy", fmt.Sprintf("%d.mp4", src.ID))
	os.MkdirAll(filepath.Dir(proxyPath), 0755)
	os.WriteFile(proxyPath, []byte("proxy"), 0644)
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: realHash, ContentHash: realContentHash, Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, DurationSec: 10, Status: "ready", Proxy720: proxyPath,
	})

	r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src.ID),
		fmt.Sprintf(`{"new_path":%q}`, newPath))
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("relink want 200 got %d", r.StatusCode)
	}

	// hash 相同 → proxy 应被保留
	updated, _ := st.GetSource(src.ID)
	if updated.ProxyPath != proxyPath {
		t.Fatalf("same hash should keep proxy, want %q got %q", proxyPath, updated.ProxyPath)
	}
	// proxy 文件应仍存在
	if _, err := os.Stat(proxyPath); err != nil {
		t.Fatalf("proxy file should still exist, stat err=%v", err)
	}
}

// TestFrameHandlerNegativeSec 验证 frameHandler 拒绝负数 sec (P2)。
func TestFrameHandlerNegativeSec(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", Proxy720: "/proxy/1.mp4",
	})

	r, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/sources/%d/frame?sec=-1", proj.ID, src.ID)))
	if err != nil {
		t.Fatalf("frame request: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != 400 {
		t.Fatalf("negative sec want 400 got %d", r.StatusCode)
	}
}

// TestImportBatchPathLimit 验证 importBatchHandler 限制路径数量上限 (P2)。
func TestImportBatchPathLimit(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 构造 101 个路径
	paths := make([]string, 101)
	for i := range paths {
		paths[i] = fmt.Sprintf("/f/%d.mp4", i)
	}
	body, _ := json.Marshal(map[string][]string{"paths": paths})
	var err error
	r, err = client.Post(apiURL(fmt.Sprintf("/projects/%d/sources/import-batch", proj.ID)),
		"application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatalf("import-batch request: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != 400 {
		t.Fatalf("import-batch >100 paths want 400 got %d", r.StatusCode)
	}
}

// TestAddMarkerLimits 验证 addMarkerHandler 参数上限校验 (P2)。
func TestAddMarkerLimits(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// position_sec 超上限（86400*30 = 2592000 秒 ≈ 30 天）
	r := post(fmt.Sprintf("/projects/%d/markers", proj.ID), `{"position_sec":9999999,"label":"x","color":"#fff"}`)
	if r.StatusCode != 400 {
		t.Fatalf("position_sec over limit want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// label 过长（>200 字符）
	longLabel := strings.Repeat("a", 201)
	r = post(fmt.Sprintf("/projects/%d/markers", proj.ID),
		fmt.Sprintf(`{"position_sec":1,"label":%q,"color":"#fff"}`, longLabel))
	if r.StatusCode != 400 {
		t.Fatalf("label over limit want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// color 过长（>32 字符）
	longColor := strings.Repeat("b", 33)
	r = post(fmt.Sprintf("/projects/%d/markers", proj.ID),
		fmt.Sprintf(`{"position_sec":1,"label":"x","color":%q}`, longColor))
	if r.StatusCode != 400 {
		t.Fatalf("color over limit want 400 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestDeleteOrphanSourceEndpoint 验证 DELETE /projects/:id/orphans/:sid 端点 (切片42)。
// 流程：导入源（无 clip）→ 调用删除 → 200 + 磁盘文件清理。
// 对抗用例：有 clip 引用时返回 409。
func TestDeleteOrphanSourceEndpoint(t *testing.T) {
	srv, st, data := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	do := func(method, p, path string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(p), strings.NewReader(confirmedOrphanPayload(path)))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建孤儿源（无 clip 引用）
	src, _ := st.CreateSource(proj.ID, filepath.Join(data, "uploads", "missing-orphan.mp4"))

	// 删除孤儿源 → 200
	r := do("DELETE", fmt.Sprintf("/projects/%d/orphans/%d", proj.ID, src.ID), src.Path)
	if r.StatusCode != 200 {
		t.Fatalf("删除孤儿源 want 200 got %d", r.StatusCode)
	}
	var result struct {
		Outcome string `json:"cleanup_outcome"`
	}
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil || result.Outcome != "missing" {
		t.Fatalf("-missing outcome=%+v err=%v", result, err)
	}
	r.Body.Close()

	// 原文件找不到时保留行和准确结果
	if got, _ := st.GetSource(src.ID); got == nil {
		t.Fatal("缺失文件的素材记录应保留")
	}

	// 对抗用例：创建有 clip 引用的源，删除应返回 409
	src2, _ := st.CreateSource(proj.ID, "/tmp/test-referenced.mp4")
	st.AppendClip(proj.ID, src2.ID, 0, 100)
	r = do("DELETE", fmt.Sprintf("/projects/%d/orphans/%d", proj.ID, src2.ID), src2.Path)
	if r.StatusCode != 409 {
		t.Fatalf("有 clip 引用的源删除应返回 409, got %d", r.StatusCode)
	}
	r.Body.Close()
	// source2 应保留
	if got, _ := st.GetSource(src2.ID); got == nil {
		t.Errorf("source2 应保留（有引用不删）")
	}

	// 不存在的 source 返回 404
	r = do("DELETE", fmt.Sprintf("/projects/%d/orphans/99999", proj.ID), "")
	if r.StatusCode != 404 {
		t.Fatalf("不存在的 source 应返回 404, got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestDeleteOrphanSourceAPIPreservesSharedFiles 验证历史跨项目 Source 引用不能绕过 orphan 删除保护。
func TestDeleteOrphanSourceAPIPreservesSharedFiles(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatalf("打开临时 SQLite: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		st.Close()
		t.Fatalf("生成测试密码: %v", err)
	}
	apiSrv, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: dataDir, MediaRoots: []string{dataDir}, SessionLocker: session.New(),
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		apiSrv.BeginShutdown()
		srv.Close()
		apiSrv.WaitImportsTimeout(5 * time.Second)
		st.Close()
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	login, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("登录: %v", err)
	}
	login.Body.Close()

	pA, err := st.CreateProject("A")
	if err != nil {
		t.Fatalf("创建 A: %v", err)
	}
	pB, err := st.CreateProject("B")
	if err != nil {
		t.Fatalf("创建 B: %v", err)
	}
	stripDir := filepath.Join(dataDir, "strip", "shared")
	paths := []string{
		filepath.Join(dataDir, "uploads", "shared.mp4"),
		filepath.Join(dataDir, "proxy", "shared.mp4"),
		filepath.Join(dataDir, "proxy", "shared_480.mp4"),
		filepath.Join(dataDir, "waveform", "shared.json"),
		stripDir,
	}
	for i, path := range paths {
		if i == len(paths)-1 {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatalf("创建 StripDir: %v", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("创建文件目录: %v", err)
		}
		if err := os.WriteFile(path, []byte("shared-source"), 0o600); err != nil {
			t.Fatalf("创建文件 %q: %v", path, err)
		}
	}
	src, err := st.CreateSource(pA.ID, paths[0])
	if err != nil {
		t.Fatalf("创建 Source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Proxy720: paths[1], Proxy480: paths[2], WaveformPath: paths[3], StripDir: paths[4], Status: "ready",
	}); err != nil {
		t.Fatalf("写入 Source 路径: %v", err)
	}
	insertLegacyClipForTest(t, st, pB.ID, src.ID)

	// RED-3 前半段：跨项目引用的 Source 不应出现在 A 的 orphan 列表。
	listResp, err := client.Get(apiURL(fmt.Sprintf("/storage?project_id=%d", pA.ID)))
	if err != nil {
		t.Fatalf("读取 orphan 列表: %v", err)
	}
	if listResp.StatusCode != http.StatusOK {
		listResp.Body.Close()
		t.Fatalf("读取 orphan 列表应返回 200, got %d", listResp.StatusCode)
	}
	var storageResp struct {
		Orphans []store.Source `json:"orphans"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&storageResp); err != nil {
		listResp.Body.Close()
		t.Fatalf("解析 orphan 列表: %v", err)
	}
	listResp.Body.Close()
	for _, orphan := range storageResp.Orphans {
		if orphan.ID == src.ID {
			t.Errorf("跨项目引用的 Source 不应出现在 orphan 列表: %+v", storageResp.Orphans)
		}
	}

	deleteReq, err := http.NewRequest(http.MethodDelete, apiURL(fmt.Sprintf("/projects/%d/orphans/%d", pA.ID, src.ID)), strings.NewReader(confirmedOrphanPayload(src.Path)))
	if err != nil {
		t.Fatalf("构造删除请求: %v", err)
	}
	deleteReq.Header.Set("Content-Type", "application/json")
	deleteResp, err := client.Do(deleteReq)
	if err != nil {
		t.Fatalf("删除 orphan Source: %v", err)
	}
	if deleteResp.StatusCode != http.StatusConflict {
		t.Errorf("跨项目引用的 Source 删除应返回 409, got %d", deleteResp.StatusCode)
	}
	deleteResp.Body.Close()

	got, err := st.GetSource(src.ID)
	if err != nil || got == nil {
		t.Errorf("Source 应保留, got=%+v err=%v", got, err)
	}
	clips, err := st.ListClips(pB.ID)
	if err != nil {
		t.Fatalf("读取 B clips: %v", err)
	}
	if len(clips) != 1 || clips[0].SourceID != src.ID {
		t.Errorf("B clip 应保留原 Source 引用, got %+v", clips)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("共享路径不应被 orphan 删除清理: %q: %v", path, err)
		}
	}
}

// TestDeleteOrphanSourceAndDuplicateSourceAreLifecycleSerialized 验证 orphan API 删除与 Source 浅拷贝不能交错清理共享文件。
// RED 阶段暂停 DuplicateSourceToProject 读到 Source 后，基线 orphan API 可先删除并清理五类路径；
// GREEN 阶段二者共用 Store 生命周期锁，删除后 CountSourcesByPath 必须保留 B 的共享文件。
func TestDeleteOrphanSourceAndDuplicateSourceAreLifecycleSerialized(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatalf("打开临时 SQLite: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		st.Close()
		t.Fatalf("生成测试密码: %v", err)
	}
	apiSrv, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30,
		DataDir: dataDir, MediaRoots: []string{dataDir}, SessionLocker: session.New(),
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		apiSrv.BeginShutdown()
		srv.Close()
		apiSrv.WaitImportsTimeout(5 * time.Second)
		st.Close()
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	login, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("登录: %v", err)
	}
	login.Body.Close()

	pA, err := st.CreateProject("A")
	if err != nil {
		t.Fatalf("创建 A: %v", err)
	}
	pB, err := st.CreateProject("B")
	if err != nil {
		t.Fatalf("创建 B: %v", err)
	}
	stripDir := filepath.Join(dataDir, "strip", "shared")
	paths := []string{
		filepath.Join(dataDir, "uploads", "shared.mp4"),
		filepath.Join(dataDir, "proxy", "shared.mp4"),
		filepath.Join(dataDir, "proxy", "shared_480.mp4"),
		filepath.Join(dataDir, "waveform", "shared.json"),
		stripDir,
	}
	for i, path := range paths {
		if i == len(paths)-1 {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatalf("创建 StripDir: %v", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("创建文件目录: %v", err)
		}
		if err := os.WriteFile(path, []byte("shared-source"), 0o600); err != nil {
			t.Fatalf("创建文件 %q: %v", path, err)
		}
	}
	src, err := st.CreateSource(pA.ID, paths[0])
	if err != nil {
		t.Fatalf("创建 Source: %v", err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Proxy720: paths[1], Proxy480: paths[2], WaveformPath: paths[3], StripDir: paths[4], Status: "ready",
	}); err != nil {
		t.Fatalf("写入 Source 路径: %v", err)
	}

	duplicateRead := make(chan struct{})
	resumeDuplicate := make(chan struct{})
	orphanDeleteStarted := make(chan struct{})
	var duplicateReadOnce, orphanDeleteOnce sync.Once
	st.SetLifecycleTestHookForTest(func(name string) {
		switch name {
		case "afterDuplicateSourceRead":
			duplicateReadOnce.Do(func() { close(duplicateRead) })
			<-resumeDuplicate
		case "beforeOrphanSourceDelete":
			orphanDeleteOnce.Do(func() { close(orphanDeleteStarted) })
		}
	})
	t.Cleanup(func() { st.SetLifecycleTestHookForTest(nil) })

	duplicateDone := make(chan struct {
		id  int64
		err error
	}, 1)
	go func() {
		id, duplicateErr := st.DuplicateSourceToProject(src.ID, pB.ID)
		duplicateDone <- struct {
			id  int64
			err error
		}{id: id, err: duplicateErr}
	}()
	<-duplicateRead

	deleteReq, err := http.NewRequest(http.MethodDelete, apiURL(fmt.Sprintf("/projects/%d/orphans/%d", pA.ID, src.ID)), strings.NewReader(confirmedOrphanPayload(src.Path)))
	if err != nil {
		t.Fatalf("构造删除请求: %v", err)
	}
	deleteReq.Header.Set("Content-Type", "application/json")
	deleteHTTPDone := make(chan *http.Response, 1)
	deleteErrDone := make(chan error, 1)
	go func() {
		resp, requestErr := client.Do(deleteReq)
		if requestErr != nil {
			deleteErrDone <- requestErr
			return
		}
		deleteHTTPDone <- resp
	}()

	var deleteResp *http.Response
	// 基线 orphan handler 可先进入 delete hook；GREEN 中 Store.mu 会让该 hook 等到复制放行后才出现。
	select {
	case <-orphanDeleteStarted:
		select {
		case requestErr := <-deleteErrDone:
			t.Fatalf("orphan API delete: %v", requestErr)
		case deleteResp = <-deleteHTTPDone:
			if deleteResp.StatusCode != http.StatusOK {
				deleteResp.Body.Close()
				t.Fatalf("基线交错删除应完成 200, got %d", deleteResp.StatusCode)
			}
		}
	case <-time.After(2 * time.Second):
	}
	close(resumeDuplicate)
	duplicateResult := <-duplicateDone
	if duplicateResult.err != nil {
		t.Fatalf("DuplicateSourceToProject: %v", duplicateResult.err)
	}
	if duplicateResult.id == 0 {
		t.Fatal("复制应返回目标 Source ID")
	}

	if deleteResp == nil {
		select {
		case requestErr := <-deleteErrDone:
			t.Fatalf("orphan API delete: %v", requestErr)
		case deleteResp = <-deleteHTTPDone:
		}
	}
	if deleteResp.StatusCode != http.StatusOK {
		deleteResp.Body.Close()
		t.Fatalf("orphan API delete 应返回 200, got %d", deleteResp.StatusCode)
	}
	deleteResp.Body.Close()

	// 目标 Source 必须仍可解析且五类共享路径均存在；基线会在 duplicate 插入前清理它们，测试稳定失败。
	dupSource, err := st.GetSource(duplicateResult.id)
	if err != nil || dupSource == nil {
		t.Fatalf("目标 Source 应保留, got=%+v err=%v", dupSource, err)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("并发 orphan 删除不得清理目标 Source 仍共享的路径 %q: %v", path, err)
		}
	}
}

// TestMarkerUndoRedo 验证标记点添加/删除支持 undo/redo (切片40 L-16)。
// 流程：添加 marker → 删除 marker → Undo 恢复 marker → Redo 重新删除。
func TestMarkerUndoRedo(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	do := func(method, p string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(p), nil)
		r, _ := client.Do(req)
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 添加 marker
	r := post(fmt.Sprintf("/projects/%d/markers", proj.ID), `{"position_sec":2.5,"label":"M1","color":"#ff9500"}`)
	if r.StatusCode != 201 {
		t.Fatalf("add marker want 201 got %d", r.StatusCode)
	}
	var m struct {
		ID int64 `json:"id"`
	}
	json.NewDecoder(r.Body).Decode(&m)
	r.Body.Close()

	// 删除 marker（handler 内部先 PushHistory 再删除）
	dr := do("DELETE", fmt.Sprintf("/projects/%d/markers/%d", proj.ID, m.ID))
	if dr.StatusCode != 200 {
		t.Fatalf("delete marker want 200 got %d", dr.StatusCode)
	}
	dr.Body.Close()

	// 验证 marker 已删除
	lr := do("GET", fmt.Sprintf("/projects/%d/markers", proj.ID))
	var listResp struct {
		Markers []struct {
			ID int64 `json:"id"`
		} `json:"markers"`
	}
	json.NewDecoder(lr.Body).Decode(&listResp)
	lr.Body.Close()
	if len(listResp.Markers) != 0 {
		t.Fatalf("删除后 markers 应为 0, got %d", len(listResp.Markers))
	}

	// Undo 应恢复 marker
	ur := submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", proj.ID)), "undo", "http-legacy-marker-undo")
	if ur.StatusCode != 200 {
		t.Fatalf("undo want 200 got %d", ur.StatusCode)
	}
	ur.Body.Close()
	lr = do("GET", fmt.Sprintf("/projects/%d/markers", proj.ID))
	json.NewDecoder(lr.Body).Decode(&listResp)
	lr.Body.Close()
	if len(listResp.Markers) != 1 {
		t.Fatalf("undo 后 markers 应恢复为 1, got %d", len(listResp.Markers))
	}

	// Redo 应重新删除 marker
	rr := submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", proj.ID)), "redo", "http-legacy-marker-redo")
	if rr.StatusCode != 200 {
		t.Fatalf("redo want 200 got %d", rr.StatusCode)
	}
	rr.Body.Close()
	lr = do("GET", fmt.Sprintf("/projects/%d/markers", proj.ID))
	json.NewDecoder(lr.Body).Decode(&listResp)
	lr.Body.Close()
	if len(listResp.Markers) != 0 {
		t.Fatalf("redo 后 markers 应为 0, got %d", len(listResp.Markers))
	}
}

// TestAcceptAISuggestionLogsAction 验证 acceptAISuggestionHandler 记录操作日志 (P2)。
func TestAcceptAISuggestionLogsAction(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source + clip + AI suggestion
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	sid, _ := st.CreateAISuggestion(proj.ID, clip.ID, "suggest_split", 1.0)

	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sid), `{}`)
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("accept suggestion want 200 got %d", r.StatusCode)
	}

	// 验证 user_actions 表记录了 accept_suggestion
	actions, _ := st.ListActions(proj.ID, 50)
	found := false
	for _, a := range actions {
		if a.ActionType == "accept_suggestion" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("accept_suggestion action not logged in user_actions")
	}
}

// TestRejectAISuggestionLogsAction 验证 rejectAISuggestionHandler 记录操作日志 (P2)。
func TestRejectAISuggestionLogsAction(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	sid, _ := st.CreateAISuggestion(proj.ID, clip.ID, "suggest_split", 1.0)

	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/reject", proj.ID, sid), `{}`)
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("reject suggestion want 200 got %d", r.StatusCode)
	}

	actions, _ := st.ListActions(proj.ID, 50)
	found := false
	for _, a := range actions {
		if a.ActionType == "reject_suggestion" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("reject_suggestion action not logged in user_actions")
	}
}

// TestAcceptSuggestionMarksSubsequentActions 验证采纳 AI 建议后，
// 该 session 后续操作标记 suggested_by_ai=true。
func TestAcceptSuggestionMarksSubsequentActions(t *testing.T) {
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

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	sid, _ := st.CreateAISuggestion(proj.ID, clip.ID, "suggest_keep", 1.0)

	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sid), `{}`)
	if r.StatusCode != 200 {
		t.Fatalf("accept want 200 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 触发后续编辑操作（transform），应被标记 suggested_by_ai=true
	patchReq, _ := http.NewRequest(http.MethodPatch, apiURL(fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, clip.ID)), strings.NewReader(`{"scale":1.5}`))
	patchReq.Header.Set("Content-Type", "application/json")
	pr, _ := client.Do(patchReq)
	if pr.StatusCode != http.StatusOK {
		t.Fatalf("transform want 200 got %d", pr.StatusCode)
	}
	pr.Body.Close()

	actions, _ := st.ListActions(proj.ID, 50)
	var transformAction *store.UserAction
	for i := range actions {
		if actions[i].ActionType == "transform" {
			transformAction = &actions[i]
			break
		}
	}
	if transformAction == nil {
		t.Fatalf("transform action not found in %d actions", len(actions))
	}
	if !transformAction.SuggestedByAI {
		t.Errorf("transform suggested_by_ai=false, want true (session has accepted AI suggestion)")
	}
}

// TestNonAcceptedSuggestionNotMarked 验证未采纳建议的 session，操作 suggested_by_ai=false。
func TestNonAcceptedSuggestionNotMarked(t *testing.T) {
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

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	patchReq, _ := http.NewRequest(http.MethodPatch, apiURL(fmt.Sprintf("/projects/%d/clips/%d/transform", proj.ID, clip.ID)), strings.NewReader(`{"scale":1.0}`))
	patchReq.Header.Set("Content-Type", "application/json")
	pr, _ := client.Do(patchReq)
	if pr.StatusCode != http.StatusOK {
		t.Fatalf("transform want 200 got %d", pr.StatusCode)
	}
	pr.Body.Close()

	actions, _ := st.ListActions(proj.ID, 10)
	var transformAction *store.UserAction
	for i := range actions {
		if actions[i].ActionType == "transform" {
			transformAction = &actions[i]
			break
		}
	}
	if transformAction == nil {
		t.Fatalf("transform action not found in %d actions", len(actions))
	}
	if transformAction.SuggestedByAI {
		t.Errorf("suggested_by_ai=true, want false (no AI suggestion accepted)")
	}
}

// TestLogoutClearsAISessions 验证 logout 清理 aiSessions 条目，避免内存泄漏 (P1-后端5)。
// 采纳 AI 建议后 aiSessions 有条目；logout 后该条目应被删除。
func TestLogoutClearsAISessions(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srvInstance, handler := newServerWithRoutes(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()})
	srv := httptest.NewServer(handler)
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

	// 创建 source + clip + AI suggestion
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)
	sid, _ := st.CreateAISuggestion(proj.ID, clip.ID, "suggest_keep", 1.0)

	// 采纳建议 → aiSessions.Store(sessionID, true)
	r := post(fmt.Sprintf("/projects/%d/ai-suggestion/%d/accept", proj.ID, sid), `{}`)
	if r.StatusCode != 200 {
		t.Fatalf("accept want 200 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 从 cookie 提取 session token，计算 aiSessions 的 key
	u, _ := url.Parse(srv.URL)
	var tok string
	for _, c := range jar.Cookies(u) {
		if c.Name == "vsession" {
			tok = c.Value
			break
		}
	}
	if tok == "" {
		t.Fatal("session cookie not found")
	}
	h := sha256.Sum256([]byte(tok))
	sessionKey := hex.EncodeToString(h[:])[:16]

	// 验证 aiSessions 确实有条目
	if _, ok := srvInstance.aiSessions.Load(sessionKey); !ok {
		t.Fatal("aiSessions should have entry after accepting suggestion")
	}

	// logout → 应清理 aiSessions 条目
	logoutResp, _ := client.Post(apiURL("/logout"), "application/json", nil)
	logoutResp.Body.Close()

	if _, ok := srvInstance.aiSessions.Load(sessionKey); ok {
		t.Fatal("aiSessions should be cleared after logout")
	}
}

// TestWriteHandlersProjectOwnership 验证所有写 handler 对不存在的项目返回 404 (P1-后端1)。
// 表驱动测试覆盖 40 个代表性 handler：split/delete/transform/freeze/reverse/speed/volume/
// paste/duplicate/merge/move_dir/group_new/undo/redo/aspect/copy_attrs/replace/batch_delete/
// add_marker/delete_marker/append_clip +
// rename_project/duplicate_project/delete_project/import_source/import_batch/upload_source/
// list_keyframes/add_keyframe/update_keyframe/delete_keyframe/open/close/
// group_join/group_leave/group_delete/group_duplicate/group_move/group_dissolve。
func TestWriteHandlersProjectOwnership(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	const nonexistentPID = 99999
	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"split", "POST", fmt.Sprintf("/projects/%d/clips/split", nonexistentPID), `{"clip_id":1,"offset":10}`},
		{"delete", "POST", fmt.Sprintf("/projects/%d/clips/1/delete", nonexistentPID), `{}`},
		{"transform", "PATCH", fmt.Sprintf("/projects/%d/clips/1/transform", nonexistentPID), `{"scale":1.5}`},
		{"freeze", "POST", fmt.Sprintf("/projects/%d/clips/1/freeze", nonexistentPID), `{"frame":5}`},
		{"reverse", "PATCH", fmt.Sprintf("/projects/%d/clips/1/reverse", nonexistentPID), `{"reverse":true}`},
		{"speed", "PATCH", fmt.Sprintf("/projects/%d/clips/1/speed", nonexistentPID), `{"speed":2.0}`},
		{"volume", "PATCH", fmt.Sprintf("/projects/%d/clips/1/volume", nonexistentPID), `{"volume":1.0,"muted":false}`},
		{"paste", "POST", fmt.Sprintf("/projects/%d/clips/paste", nonexistentPID), `{"source_id":1,"in_frame":0,"out_frame":100}`},
		{"duplicate", "POST", fmt.Sprintf("/projects/%d/clips/1/duplicate", nonexistentPID), `{}`},
		{"merge", "POST", fmt.Sprintf("/projects/%d/clips/1/merge-next", nonexistentPID), `{}`},
		{"move_dir", "POST", fmt.Sprintf("/projects/%d/clips/1/move-dir", nonexistentPID), `{"dir":1}`},
		{"group_new", "POST", fmt.Sprintf("/projects/%d/groups/new", nonexistentPID), `{"clip_id":1}`},
		{"undo", "POST", fmt.Sprintf("/projects/%d/undo", nonexistentPID), `{}`},
		{"redo", "POST", fmt.Sprintf("/projects/%d/redo", nonexistentPID), `{}`},
		{"aspect", "PUT", fmt.Sprintf("/projects/%d/aspect", nonexistentPID), `{"ratio":"16:9"}`},
		{"copy_attrs", "POST", fmt.Sprintf("/projects/%d/clips/1/copy-attrs-to", nonexistentPID), `{"target_clip_ids":[2]}`},
		{"replace", "POST", fmt.Sprintf("/projects/%d/clips/1/replace", nonexistentPID), `{"source_id":1}`},
		{"batch_delete", "POST", fmt.Sprintf("/projects/%d/clips/batch-delete", nonexistentPID), `{"ids":[1]}`},
		{"add_marker", "POST", fmt.Sprintf("/projects/%d/markers", nonexistentPID), `{"position_sec":1.0,"label":"x","color":"#fff"}`},
		{"delete_marker", "DELETE", fmt.Sprintf("/projects/%d/markers/1", nonexistentPID), ``},
		{"append_clip", "POST", fmt.Sprintf("/projects/%d/clips", nonexistentPID), `{"source_id":1}`},
		// P0 安全：项目级/source 导入/keyframe handler 归属校验回归 (P1-测试3)
		{"rename_project", "PUT", fmt.Sprintf("/projects/%d/rename", nonexistentPID), `{"name":"x"}`},
		{"duplicate_project", "POST", fmt.Sprintf("/projects/%d/duplicate", nonexistentPID), `{}`},
		{"delete_project", "DELETE", fmt.Sprintf("/projects/%d", nonexistentPID), ``},
		{"import_source", "POST", fmt.Sprintf("/projects/%d/sources/import", nonexistentPID), `{"path":"/x"}`},
		{"import_batch", "POST", fmt.Sprintf("/projects/%d/sources/import-batch", nonexistentPID), `{"paths":[]}`},
		{"upload_source", "POST", fmt.Sprintf("/projects/%d/sources/upload", nonexistentPID), ``},
		{"list_keyframes", "GET", fmt.Sprintf("/projects/%d/clips/1/keyframes", nonexistentPID), ``},
		{"add_keyframe", "POST", fmt.Sprintf("/projects/%d/clips/1/keyframes", nonexistentPID), `{"property":"brightness","time_sec":1.0,"value":0.5}`},
		{"update_keyframe", "PATCH", fmt.Sprintf("/projects/%d/keyframes/1", nonexistentPID), `{"value":0.5}`},
		{"delete_keyframe", "DELETE", fmt.Sprintf("/projects/%d/keyframes/1", nonexistentPID), ``},
		// P1 中危：会话锁 handler 归属校验回归
		{"open", "POST", fmt.Sprintf("/projects/%d/open", nonexistentPID), ``},
		{"close", "POST", fmt.Sprintf("/projects/%d/close", nonexistentPID), ``},
		// P1 回归：6 个 group handler 归属校验
		{"group_join", "POST", fmt.Sprintf("/projects/%d/groups/join", nonexistentPID), `{"clip_id":1,"group_id":1}`},
		{"group_leave", "POST", fmt.Sprintf("/projects/%d/clips/1/leave-group", nonexistentPID), ``},
		{"group_delete", "POST", fmt.Sprintf("/projects/%d/groups/1/delete", nonexistentPID), ``},
		{"group_duplicate", "POST", fmt.Sprintf("/projects/%d/groups/1/duplicate", nonexistentPID), ``},
		{"group_move", "POST", fmt.Sprintf("/projects/%d/groups/1/move", nonexistentPID), `{"dir":1}`},
		{"group_dissolve", "POST", fmt.Sprintf("/projects/%d/groups/1/dissolve", nonexistentPID), ``},
		// v1.1 审核闭环：export_status/storage/list_actions/relink 归属校验回归
		{"export_status", "GET", fmt.Sprintf("/projects/%d/export", nonexistentPID), ``},
		{"storage", "GET", fmt.Sprintf("/storage?project_id=%d", nonexistentPID), ``},
		{"list_actions", "GET", fmt.Sprintf("/projects/%d/actions", nonexistentPID), ``},
		{"relink", "POST", fmt.Sprintf("/projects/%d/sources/1/relink", nonexistentPID), `{"new_path":"/f/x.mp4"}`},
		// v4.6: stripHandler 补 projectBelongsToUser，与 frame/waveform 对齐
		{"strip", "GET", fmt.Sprintf("/projects/%d/sources/1/strip/0.jpg", nonexistentPID), ``},
		// v4.7: frame/waveform 补 projectBelongsToUser
		{"frame", "GET", fmt.Sprintf("/projects/%d/sources/1/frame?sec=0", nonexistentPID), ``},
		{"waveform", "GET", fmt.Sprintf("/projects/%d/sources/1/waveform", nonexistentPID), ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var req *http.Request
			if c.body == "" {
				req, _ = http.NewRequest(c.method, apiURL(c.path), nil)
			} else {
				req, _ = http.NewRequest(c.method, apiURL(c.path), strings.NewReader(c.body))
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("%s request error: %v", c.name, err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("%s nonexistent project want 404 got %d", c.name, resp.StatusCode)
			}
		})
	}
}

func TestKeyframeWhitelistAllowsSupportedGeometryAndColor(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, client, 1)
	clip := readHistoryHTTP(t, client, base+"/clips").Clips[0]
	route := fmt.Sprintf("/clips/%d/keyframes", clip.ID)
	for _, property := range []string{"tx", "ty", "scale", "rotation", "brightness", "contrast", "saturation"} {
		s3Edit(t, client, base, http.MethodPost, route,
			fmt.Sprintf(`{"property":%q,"time_sec":1,"value":0.5,"easing":"linear"}`, property), http.StatusCreated)
	}
	for _, invalid := range []string{
		`{"property":"unknown","time_sec":1,"value":0.5}`,
		`{"property":"scale","time_sec":1,"value":0}`,
		`{"property":"rotation","time_sec":1,"value":3601}`,
	} {
		s3Edit(t, client, base, http.MethodPost, route, invalid, http.StatusBadRequest)
	}
	keys, err := st.ListKeyframes(clip.ID)
	if err != nil || len(keys) != 7 {
		t.Fatalf("expected exactly seven supported keyframes: %+v, %v", keys, err)
	}
}

// TestMaxGroupIDConcurrent 验证并发 group_new 不会产生重复 group_id 或丢失组 (P1-后端2)。
// 修复前：editWithHistory 中 ListClips→MaxGroupID→PushHistoryAndReplaceTx 三步非原子，
// 并发请求读到相同 MaxGroupID 导致重复 group_id，或后写覆盖前写导致组丢失。
// 修复后：groupNewHandler/groupDuplicateHandler 用 Store.mu 串行化整个 editWithHistory。
func TestMaxGroupIDConcurrent(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 创建项目
	var proj struct {
		ID int64 `json:"id"`
	}
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)
	src, err := st.CreateSource(proj.ID, "/fake/group.mp4")
	if err != nil {
		t.Fatalf("创建 group 测试 Source: %v", err)
	}

	// 添加 8 个片段
	const N = 8
	for i := 0; i < N; i++ {
		if _, err := st.AppendClip(proj.ID, src.ID, 0, 100); err != nil {
			t.Fatalf("AppendClip %d: %v", i, err)
		}
	}
	clips, _ := st.ListClips(proj.ID)
	if len(clips) != N {
		t.Fatalf("want %d clips, got %d", N, len(clips))
	}

	// 并发为每个片段创建组
	var wg sync.WaitGroup
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(clipID int64) {
			defer wg.Done()
			body := fmt.Sprintf(`{"clip_id":%d}`, clipID)
			resp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/groups/new", proj.ID)), "application/json", strings.NewReader(body))
			if err == nil {
				resp.Body.Close()
			}
		}(clips[i].ID)
	}
	wg.Wait()

	// 验证每个片段有唯一的非零 group_id
	finalClips, _ := st.ListClips(proj.ID)
	seen := make(map[int64]bool)
	for _, c := range finalClips {
		if c.GroupID == 0 {
			t.Errorf("clip %d has no group (group_id=0), group lost due to race", c.ID)
			continue
		}
		if seen[c.GroupID] {
			t.Errorf("duplicate group_id %d on clip %d", c.GroupID, c.ID)
		}
		seen[c.GroupID] = true
	}
	if len(seen) != N {
		t.Errorf("want %d unique group IDs, got %d", N, len(seen))
	}
}

// TestServeFileNonNumericNameReturns403 验证 serveFile 对非数字文件名返回 403 (P2-1)。
// 修复前：ParseInt 失败时静默跳过归属校验，攻击者可用 export/abc.mp4 绕过。
func TestServeFileNonNumericNameReturns403(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	fileURL := func(p string) string { return srv.URL + "/files" + p }

	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 创建非数字文件名文件
	os.MkdirAll(filepath.Join(tmp, "export"), 0755)
	os.WriteFile(filepath.Join(tmp, "export", "abc.mp4"), []byte("x"), 0644)
	os.MkdirAll(filepath.Join(tmp, "proxy"), 0755)
	os.WriteFile(filepath.Join(tmp, "proxy", "abc.mp4"), []byte("x"), 0644)

	// export/abc.mp4 → 403（非数字文件名，归属校验无法执行）
	resp, _ := client.Get(fileURL("/export/abc.mp4"))
	if resp.StatusCode != 403 {
		t.Fatalf("export/abc.mp4 want 403 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// proxy/abc.mp4 → 403
	resp, _ = client.Get(fileURL("/proxy/abc.mp4"))
	if resp.StatusCode != 403 {
		t.Fatalf("proxy/abc.mp4 want 403 got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

// TestServeFilePathTraversalBoundary 验证 serveFile 路径穿越边界防护 (P2-2)。
// 修复前：strings.HasPrefix(fileAbs, dataAbs) 在 DataDir=/app/data 时会匹配 /app/dataevil/x.mp4。
// 修复后：要求 fileAbs == dataAbs 或以 dataAbs+分隔符 开头。
// 直接调用 isPathWithinDir 纯函数验证边界逻辑（Go net/http 对 ".." 路径预处理返回 400，
// 无法通过 HTTP 触发路径穿越，故改用纯函数表驱动测试覆盖边界场景）。
func TestServeFilePathTraversalBoundary(t *testing.T) {
	sep := string(filepath.Separator)
	cases := []struct {
		name    string
		fileAbs string
		dataAbs string
		want    bool
	}{
		// 相等：目录本身
		{"equal", "/app/data", "/app/data", true},
		// 直接子文件
		{"child_file", "/app/data" + sep + "x.mp4", "/app/data", true},
		// 多层子目录
		{"nested_file", "/app/data" + sep + "sub" + sep + "x.mp4", "/app/data", true},
		// 前缀匹配但非目录边界：/app/dataevil 不应通过
		{"prefix_not_boundary", "/app/dataevil" + sep + "x.mp4", "/app/data", false},
		// 兄弟目录 data2 不应通过
		{"sibling_dir", "/app/data2" + sep + "x.mp4", "/app/data", false},
		// 短前缀：/app/dat 不应通过
		{"short_prefix", "/app/dat", "/app/data", false},
		// 完全不同路径
		{"unrelated", "/etc/passwd", "/app/data", false},
		// 空字符串
		{"empty_file", "", "/app/data", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := isPathWithinDir(tc.fileAbs, tc.dataAbs)
			if got != tc.want {
				t.Fatalf("isPathWithinDir(%q, %q) = %v, want %v", tc.fileAbs, tc.dataAbs, got, tc.want)
			}
		})
	}
}

// TestImportBatchCreateSourceErrorLogged 验证 CreateSource 失败时记录日志并在 results 中追加 error 项 (P2-3)。
// 修复前：CreateSource 失败静默 continue，前端无法看到哪些路径失败。
func TestImportBatchCreateSourceErrorLogged(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 删除 sources 表使 CreateSource 失败，但 projects 表保留使 projectBelongsToUser 校验通过 (P0)
	st.Exec("DROP TABLE sources")

	// 传一个 pathAllowed=true 的路径（在 tmp 下），CreateSource 会因 sources 表不存在而失败
	fakePath := filepath.Join(tmp, "nonexistent.mp4")
	body := fmt.Sprintf(`{"paths":[%q]}`, fakePath)
	resp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/sources/import-batch", proj.ID)), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("import-batch request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 202 {
		t.Fatalf("import-batch want 202 got %d", resp.StatusCode)
	}

	var result struct {
		Sources []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"sources"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	if len(result.Sources) != 1 {
		t.Fatalf("want 1 result, got %d", len(result.Sources))
	}
	if result.Sources[0].Status != "error" {
		t.Fatalf("want status=error, got %q", result.Sources[0].Status)
	}
	if result.Sources[0].Error == "" {
		t.Fatal("want non-empty error message")
	}
}

// TestFrameHandlerSecExceedsDuration 验证 sec 超过源时长时返回 400 (P2-4)。
// 修复前：超大 sec 导致 ffmpeg seek 到源末尾产生空帧或异常。
func TestFrameHandlerSecExceedsDuration(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	resp, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(resp.Body).Decode(&proj)

	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10.0, Status: "ready", Proxy720: "/proxy/1.mp4",
	})

	// sec=999999 超过 DurationSec=10 → 400
	r := get(fmt.Sprintf("/projects/%d/sources/%d/frame?sec=999999", proj.ID, src.ID))
	defer r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("sec=999999 exceeds duration want 400, got %d", r.StatusCode)
	}

	// sec=5 在 DurationSec=10 内 → 不应返回 400（可能 200 或其他）
	r2 := get(fmt.Sprintf("/projects/%d/sources/%d/frame?sec=5", proj.ID, src.ID))
	defer r2.Body.Close()
	if r2.StatusCode == http.StatusBadRequest {
		t.Fatalf("sec=5 within duration should not return 400, got %d", r2.StatusCode)
	}
}

// TestRelinkRefreshesLock 验证 relinkHandler 调用会续期会话锁 (v1.1 审核闭环 P2-1)。
// 与 uploadSourceHandler/importBatchHandler 保持一致，避免 30s probe + 异步 re-import 期间会话锁 TTL 过期。
func TestRelinkRefreshesLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	locker := &mockLocker{}
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: locker}))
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

	// 创建 source（无需真实文件，relink 在 path 校验阶段就会失败，但 refreshSessionLock 应已调用）
	src, _ := st.CreateSource(proj.ID, "/f/1.mp4")

	// 重置计数，仅观察 relink 触发的 Refresh
	locker.refreshCount = 0
	locker.refreshPID = 0
	locker.refreshTok = ""

	// 发送 relink 请求：new_path 不在 media_roots 下会返回 400，但 refreshSessionLock 应在路径校验前已调用
	r := post(fmt.Sprintf("/projects/%d/sources/%d/relink", proj.ID, src.ID), `{"new_path":"/nonexistent/x.mp4"}`)
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("relink with invalid path want 400 got %d", r.StatusCode)
	}
	if locker.refreshCount == 0 {
		t.Fatal("relinkHandler 应调用 Refresh 续期会话锁, 但 refreshCount=0")
	}
	if locker.refreshPID != proj.ID {
		t.Fatalf("Refresh pid want %d got %d", proj.ID, locker.refreshPID)
	}
}

// TestListActionsLimitCapped 验证 listActionsHandler limit 参数有上限 500 (v1.1 审核闭环 P2-4)。
// 防止拉取整个 user_actions 表（含 before_state/after_state 大 JSON）造成内存放大。
func TestListActionsLimitCapped(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)
	r.Body.Close()

	// 插入 10 条操作记录
	for i := 0; i < 10; i++ {
		st.LogAction(proj.ID, "transform", 1, "{}", "", false, "", "")
	}

	// limit=999999 应被截断为 500，但仍能返回全部 10 条记录
	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/actions?limit=999999", proj.ID)))
	if err != nil {
		t.Fatalf("list actions request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("want 200 got %d", resp.StatusCode)
	}
	var result struct {
		Actions []store.UserAction `json:"actions"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	if len(result.Actions) != 10 {
		t.Fatalf("limit=999999 capped to 500, want 10 actions returned, got %d", len(result.Actions))
	}

	// limit=5 应只返回 5 条
	resp2, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/actions?limit=5", proj.ID)))
	if err != nil {
		t.Fatalf("list actions limit=5 request: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != 200 {
		t.Fatalf("want 200 got %d", resp2.StatusCode)
	}
	var result2 struct {
		Actions []store.UserAction `json:"actions"`
	}
	json.NewDecoder(resp2.Body).Decode(&result2)
	if len(result2.Actions) != 5 {
		t.Fatalf("limit=5 want 5 actions, got %d", len(result2.Actions))
	}
}

// TestCleanupExpiredAISessions 验证 aiSessions 定期清理逻辑 (V33 P2-6)。
// 超过 SessionTTL 的条目应被清理，未过期的保留。
func TestCleanupExpiredAISessions(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv, _ := newServerWithRoutes(Deps{Store: st, Auth: a, FPS: 30})

	// 写入 3 条 aiSessions：1 条过期、2 条未过期
	srv.aiSessions.Store("expired-session", time.Now().Add(-(auth.SessionTTL + time.Hour)))
	srv.aiSessions.Store("fresh1", time.Now())
	srv.aiSessions.Store("fresh2", time.Now().Add(-time.Minute))

	// 执行清理
	srv.CleanupExpiredAISessions()

	// 过期条目应被删除
	if _, ok := srv.aiSessions.Load("expired-session"); ok {
		t.Error("expired-session should be cleaned up")
	}
	// 未过期条目应保留
	if _, ok := srv.aiSessions.Load("fresh1"); !ok {
		t.Error("fresh1 should be retained")
	}
	if _, ok := srv.aiSessions.Load("fresh2"); !ok {
		t.Error("fresh2 should be retained")
	}
}

// TestPreviewFileNotAllowed 验证 previewFileHandler 复用 pathAllowed 校验，
// 拒绝 MediaRoots 之外的路径（防路径穿越）。
func TestPreviewFileNotAllowed(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 1. 空 path → 400
	resp, _ := client.Get(srv.URL + "/api/preview-file")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty path want 400 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2. 路径穿越到系统目录 → 403
	resp, _ = client.Get(srv.URL + "/api/preview-file?path=" + url.QueryEscape(filepath.Join(tmp, "..", "..", "etc", "passwd")))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("path traversal want 403 got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

// TestPreviewFileOK 验证 previewFileHandler 对 MediaRoots 内的合法文件返回文件内容，
// 且 Content-Type 为 video/mp4（c.File 支持 Range 请求，video 标签可拖动 seek）。
func TestPreviewFileOK(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 在 MediaRoots 内写入一个测试 mp4 文件
	videoPath := filepath.Join(tmp, "test.mp4")
	os.WriteFile(videoPath, []byte("fake-mp4-content"), 0644)

	resp, _ := client.Get(srv.URL + "/api/preview-file?path=" + url.QueryEscape(videoPath))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid path want 200 got %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "video/mp4") {
		t.Fatalf("want Content-Type video/mp4* got %q", ct)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "fake-mp4-content" {
		t.Fatalf("want file content 'fake-mp4-content' got %q", string(body))
	}
}

// TestGetExportProgress 验证 getExportProgress 读取导出进度 (审核 P1)。
func TestGetExportProgress(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv, _ := NewWithServer(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()})
	s := srv // *server 实例

	// 未设置时返回 0
	if p := s.exportTaskProgress(999, 0); p != 0 {
		t.Fatalf("unset export progress want 0, got %v", p)
	}

	// 设置进度 0.45 → 读取应返回 0.45
	s.exports[1] = &expState{Status: "running", Progress: 0.45, ETA: "约 30 秒"}
	if p := s.exportTaskProgress(1, 0); p != 0.45 {
		t.Fatalf("after setExport(0.45) want 0.45, got %v", p)
	}

	// 更新为 0.80 → 读取应返回 0.80
	s.exports[1] = &expState{Status: "running", Progress: 0.80, ETA: "约 10 秒"}
	if p := s.exportTaskProgress(1, 0); p != 0.80 {
		t.Fatalf("after setExport(0.80) want 0.80, got %v", p)
	}

	// done 状态（Progress=0 因 omitempty）→ 读取返回 0
	s.exports[1] = &expState{Status: "done", File: "/files/export/1.mp4"}
	if p := s.exportTaskProgress(1, 0); p != 0 {
		t.Fatalf("done state progress want 0, got %v", p)
	}
}

// TestExportStatusProgressField 验证 exportStatus API 返回 progress/eta 字段 (审核 P0)。
func TestExportStatusProgressField(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 通过 HTTP 调用 exportStatus，验证 JSON 中有 progress/eta 字段
	r, _ = client.Get(apiURL(fmt.Sprintf("/projects/%d/export", proj.ID)))
	var st struct {
		Status   string  `json:"status"`
		Progress float64 `json:"progress"`
		ETA      string  `json:"eta"`
	}
	json.NewDecoder(r.Body).Decode(&st)
	if st.Status != "idle" {
		t.Fatalf("want idle, got %q", st.Status)
	}
	// idle 状态下 progress/eta 应为 0/空（omitempty 省略）
	if st.Progress != 0 {
		t.Fatalf("idle progress want 0, got %v", st.Progress)
	}
	if st.ETA != "" {
		t.Fatalf("idle eta want empty, got %q", st.ETA)
	}
}

// ---- P0+P1 修复回归测试 ----

// TestStorageHandlerReturnsOrphans 验证 P1-6 修复（正常路径）：
// storageHandler 在 OrphanSources 成功时返回 orphans 字段，不再静默吞掉错误。
//
// 错误路径（返回 500 "failed to list orphan sources"）需要 mock store 错误，
// 但 Deps.Store 是具体类型 *store.Store 而非接口，无法在不修改非测试文件的前提下注入错误。
// 此处验证正常路径：项目下有孤儿源时 orphans 字段被正确返回；无 project_id 时不返回 orphans。
func TestStorageHandlerReturnsOrphans(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// 创建 2 个 source，只有 src1 有 clip 引用，src2 是孤儿
	src1, _ := st.CreateSource(proj.ID, "/f/1.mp4")
	st.UpdateSourceMeta(src1.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	src2, _ := st.CreateSource(proj.ID, "/f/2.mp4")
	st.UpdateSourceMeta(src2.ID, store.SourceMeta{Codec: "h264", Width: 1280, Height: 720, Fps: 30, DurationSec: 5, Status: "ready"})
	st.AppendClip(proj.ID, src1.ID, 0, 100)

	// 调用 storageHandler 应返回 orphans 字段包含 src2
	r, err := client.Get(apiURL(fmt.Sprintf("/storage?project_id=%d", proj.ID)))
	if err != nil {
		t.Fatalf("storage request: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("storage want 200, got %d", r.StatusCode)
	}
	var resp struct {
		FreeRatio float64        `json:"free_ratio"`
		Low       bool           `json:"low"`
		Orphans   []store.Source `json:"orphans"`
	}
	json.NewDecoder(r.Body).Decode(&resp)
	if len(resp.Orphans) != 1 {
		t.Fatalf("want 1 orphan, got %d", len(resp.Orphans))
	}
	if resp.Orphans[0].ID != src2.ID {
		t.Fatalf("orphan should be src2 (id=%d), got id=%d", src2.ID, resp.Orphans[0].ID)
	}

	// 无 project_id 参数时 orphans 字段不存在（不调用 OrphanSources）
	r2, err := client.Get(apiURL("/storage"))
	if err != nil {
		t.Fatalf("storage without project_id request: %v", err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("storage without project_id want 200, got %d", r2.StatusCode)
	}
	var resp2 map[string]interface{}
	json.NewDecoder(r2.Body).Decode(&resp2)
	if _, ok := resp2["orphans"]; ok {
		t.Fatalf("无 project_id 时不应返回 orphans 字段")
	}
}

// TestStorageHandlerFreeRatioError 验证 P2-4 修复：
// diskstat.FreeRatio 错误时（DataDir 不存在），storageHandler 应返回 low=false + free_ratio=-1 避免误导用户。
// 修复前：FreeRatio 错误被静默忽略，free=0 触发 LowSpace(0, 0.2)=true 误报低空间。
// P2-1 修复：free_ratio=-1 表示未知，前端 fmtPct(-1) 显示"未知"，避免 0.0% 误导。
func TestStorageHandlerFreeRatioError(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	// DataDir 设为不存在的路径，触发 diskstat.FreeRatio 错误
	badDir := filepath.Join(t.TempDir(), "nonexistent_subdir")
	deps := Deps{
		Store: st, Auth: a, FPS: 30,
		DataDir:       badDir,
		MediaRoots:    []string{badDir},
		SessionLocker: session.New(),
	}
	srv := httptest.NewServer(New(deps))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(srv.URL + "/api/storage")
	if err != nil {
		t.Fatalf("GET /storage error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("FreeRatio error want 200 (不阻塞响应), got %d", resp.StatusCode)
	}
	var r struct {
		FreeRatio float64 `json:"free_ratio"`
		Low       bool    `json:"low"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if r.Low {
		t.Fatalf("FreeRatio 错误时应返回 low=false 避免误报, got low=true free_ratio=%v", r.FreeRatio)
	}
	// P1-4 修复：断言 free_ratio=-1（未知），防止有人改为 0.99 仍 low=false 通过测试
	if r.FreeRatio != -1 {
		t.Fatalf("FreeRatio 错误时应返回 free_ratio=-1 (未知), got %v", r.FreeRatio)
	}
}

// TestStorageHandlerParsePidLogs 验证 P2-6 修复：
// storageHandler 的 project_id query 参数 ParseInt 失败时不返回 500（保留 0 兜底）。
// 修复前：ParseInt 失败静默忽略，难以排查；修复后：log.Printf 记录但响应正常。
func TestStorageHandlerParsePidLogs(t *testing.T) {
	srv, _, _ := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// project_id=abc 无法解析为 int64，应不返回 500
	resp, err := client.Get(apiURL("/storage?project_id=abc"))
	if err != nil {
		t.Fatalf("GET /storage?project_id=abc error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ParseInt 失败应返回 200 (pid=0 兜底), got %d", resp.StatusCode)
	}
	var r map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&r)
	// pid=0 时不应调用 OrphanSources，orphans 字段不存在
	if _, ok := r["orphans"]; ok {
		t.Fatalf("project_id=abc 解析失败时不应返回 orphans 字段")
	}
}

// TestTrimRouteRemoved 验证 O-05 trim 路由未注册（回归测试）。
// 修剪功能通过前端直接提交新 in/out_frame 经 ReplaceClipsTx 实现，不存在独立 /trim 路由。
// 此测试确保未来不会误添加 /trim 路由，导致与前端 onTrim 屏蔽状态冲突。
func TestTrimRouteRemoved(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	// POST /projects/:id/clips/:cid/trim 应返回 404（路由未注册）
	trimResp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/clips/1/trim", proj.ID)), "application/json", strings.NewReader(`{"in_frame":0,"out_frame":100}`))
	if err != nil {
		t.Fatalf("trim request: %v", err)
	}
	defer trimResp.Body.Close()
	if trimResp.StatusCode != http.StatusNotFound {
		t.Fatalf("trim 路由应返回 404 (未注册), got %d", trimResp.StatusCode)
	}
}

// TestCleanupSourceFilesSharedPath 验证 P0-1 修复：跨项目文件共享保护。
// DuplicateSourceToProject 复制 source 的 path 字段但不复制物理文件，
// cleanupSourceFiles 删除前用 CountSourcesByPath 检查：count>0 表示被共享，跳过物理删除。
// 真实流程：先从 DB 删除 source 记录，再调用 cleanupSourceFiles 清理磁盘文件。
func TestCleanupSourceFilesSharedPath(t *testing.T) {
	srv, st := testServerWithStore(t)
	_ = srv
	dir := t.TempDir()

	// 创建 2 个项目各有一个 source 引用同一物理文件（模拟 DuplicateSourceToProject）
	p1, _ := st.CreateProject("P1")
	p2, _ := st.CreateProject("P2")
	sharedPath := filepath.Join(dir, "shared.mp4")
	// 创建物理文件
	if err := os.WriteFile(sharedPath, []byte("fake video content"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	src1, _ := st.CreateSource(p1.ID, sharedPath)
	src2, _ := st.CreateSource(p2.ID, sharedPath)

	// 场景 1：从 DB 删除 src1 后调用 cleanupSourceFiles(src1)
	// 由于 src2 仍引用 sharedPath（CountSourcesByPath 返回 1>0），物理文件不应被删除
	st.DeleteSource(src1.ID)
	// v5.12.2 P1-2: cleanupSourceFiles 新增 externalDirs 参数（同时校验 dataDir 与 ExternalStorageDirs）
	cleanupSourceFiles(st, src1, dir, nil)
	if _, err := os.Stat(sharedPath); err != nil {
		t.Fatalf("场景1: 共享文件不应被删除 (src2 仍引用): %v", err)
	}

	// 场景 2：从 DB 删除 src2 后调用 cleanupSourceFiles(src2)
	// 此时 CountSourcesByPath 返回 0（两个 source 都已从 DB 删除），物理文件应被删除
	st.DeleteSource(src2.ID)
	cleanupSourceFiles(st, src2, dir, nil)
	assertPhysicalCleanup(t, sharedPath)
}

// A project archive retains source bytes and preserves its project ID on restore.
func TestArchiveProjectKeepsSourceAndProxyFiles(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	proxy := filepath.Join(tmp, "proxy", "1.mp4")
	proxy480 := filepath.Join(tmp, "proxy", "1_480.mp4")
	stripDir := filepath.Join(tmp, "strip", "1")
	waveform := filepath.Join(tmp, "waveform", "1.json")
	sourcePath := filepath.Join(tmp, "media", "src.mp4")
	for _, p := range []string{proxy, proxy480, waveform, sourcePath} {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	if err := os.MkdirAll(stripDir, 0755); err != nil {
		t.Fatalf("mkdir strip: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stripDir, "tile.jpg"), []byte("x"), 0644); err != nil {
		t.Fatalf("write strip: %v", err)
	}

	src, _ := st.CreateSource(proj.ID, sourcePath)
	st.UpdateSourceMeta(src.ID, store.SourceMeta{
		Status: "ready", Proxy720: proxy, Proxy480: proxy480, StripDir: stripDir, WaveformPath: waveform,
	})

	req, _ := http.NewRequest("DELETE", apiURL(fmt.Sprintf("/projects/%d", proj.ID)), nil)
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("delete want 200 got %d", resp.StatusCode)
	}

	for _, path := range []string{proxy, proxy480, waveform, sourcePath, filepath.Join(stripDir, "tile.jpg")} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "x" {
			t.Fatalf("archive changed %q: %q %v", path, got, err)
		}
	}
	if list, err := st.ListProjects(); err != nil || len(list) != 0 {
		t.Fatalf("archive active list=%+v %v", list, err)
	}
	if list, err := st.ListArchivedProjects(); err != nil || len(list) != 1 || list[0].ID != proj.ID {
		t.Fatalf("archive list=%+v %v", list, err)
	}
	result, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/restore", proj.ID)), "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	result.Body.Close()
	if result.StatusCode != 200 {
		t.Fatalf("restore status=%d", result.StatusCode)
	}
	if list, err := st.ListProjects(); err != nil || len(list) != 1 || list[0].ID != proj.ID {
		t.Fatalf("restore list=%+v %v", list, err)
	}
	if got, err := st.GetSource(src.ID); err != nil || got.Path != sourcePath {
		t.Fatalf("restore source=%+v %v", got, err)
	}
}

// Project visibility changes preserve both export data and export records.
func TestArchiveProjectKeepsExportFiles(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	exportPath := filepath.Join(tmp, "export", "out.mp4")
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(exportPath, []byte("export"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	st.CreateExport(proj.ID, "/files/export/out.mp4", `{}`, "done")

	req, _ := http.NewRequest("DELETE", apiURL(fmt.Sprintf("/projects/%d", proj.ID)), nil)
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("delete want 200 got %d", resp.StatusCode)
	}
	if got, err := os.ReadFile(exportPath); err != nil || string(got) != "export" {
		t.Fatalf("archive changed export: %q %v", got, err)
	}
	if list, err := st.ListExports(proj.ID); err != nil || len(list) != 1 {
		t.Fatalf("archive export list=%+v %v", list, err)
	}
}

// TestDeleteProjectPreservesSharedSourcePath 验证删项目时跨项目共享路径不被误删。
func TestDeleteProjectPreservesSharedSourcePath(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var p1, p2 struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P1"}`))
	json.NewDecoder(r.Body).Decode(&p1)
	r, _ = client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P2"}`))
	json.NewDecoder(r.Body).Decode(&p2)

	sharedPath := filepath.Join(tmp, "shared.mp4")
	if err := os.WriteFile(sharedPath, []byte("shared"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	st.CreateSource(p1.ID, sharedPath)
	st.CreateSource(p2.ID, sharedPath)

	req, _ := http.NewRequest("DELETE", apiURL(fmt.Sprintf("/projects/%d", p1.ID)), nil)
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("delete want 200 got %d", resp.StatusCode)
	}
	if _, err := os.Stat(sharedPath); err != nil {
		t.Fatalf("shared file should remain: %v", err)
	}
}

// TestDeleteProjectNotFound 验证 404 不触发磁盘清理。
func TestDeleteProjectNotFound(t *testing.T) {
	srv, st, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	keepPath := filepath.Join(tmp, "keep.mp4")
	if err := os.WriteFile(keepPath, []byte("keep"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	st.CreateSource(proj.ID, keepPath)

	req, _ := http.NewRequest("DELETE", apiURL("/projects/999999"), nil)
	for _, c := range jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("delete missing project want 404 got %d", resp.StatusCode)
	}
	if _, err := os.Stat(keepPath); err != nil {
		t.Fatalf("file should remain after 404 delete: %v", err)
	}
	if _, err := st.GetProject(proj.ID); err != nil {
		t.Fatalf("project should still exist")
	}
}

// TestAddMarkerRejectsPositionSecAboveMax 验证 position_sec 超上限返回 400。
func TestAddMarkerRejectsPositionSecAboveMax(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	r := post(fmt.Sprintf("/projects/%d/markers", proj.ID),
		fmt.Sprintf(`{"position_sec":%v,"label":"x","color":"#fff"}`, store.MaxMarkerPositionSec+1))
	defer r.Body.Close()
	if r.StatusCode != 400 {
		t.Fatalf("position_sec over max want 400 got %d", r.StatusCode)
	}
}

// TestAddMarkerAcceptsPositionSecAtMax 验证 position_sec 边界值 86400 可添加。
func TestAddMarkerAcceptsPositionSecAtMax(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	r := post(fmt.Sprintf("/projects/%d/markers", proj.ID),
		fmt.Sprintf(`{"position_sec":%v,"label":"x","color":"#fff"}`, store.MaxMarkerPositionSec))
	defer r.Body.Close()
	if r.StatusCode != 201 {
		t.Fatalf("position_sec at max want 201 got %d", r.StatusCode)
	}
}

// ---- v2.8 切片97 测试盲区补全：browseHandler mod_time/size/视频扩展名过滤 ----

// TestBrowseReturnsModTimeAndSize 验证 browseHandler 在响应中包含 mod_time/size 字段（v2.8 切片93 O-19）。
// mod_time 用于前端按日期排序，size 用于显示文件大小。
func TestBrowseReturnsModTimeAndSize(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 在 MediaRoots 内创建测试视频文件
	videoPath := filepath.Join(tmp, "test.mp4")
	if err := os.WriteFile(videoPath, []byte("fake mp4 content"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	// 调整 mtime 到固定时刻便于断言
	fixedTime := time.Date(2025, 6, 15, 12, 30, 0, 0, time.UTC)
	if err := os.Chtimes(videoPath, fixedTime, fixedTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name    string `json:"name"`
			Path    string `json:"path"`
			IsDir   bool   `json:"is_dir"`
			Size    int64  `json:"size"`
			ModTime int64  `json:"mod_time"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(result.Entries))
	}
	e := result.Entries[0]
	if e.Name != "test.mp4" {
		t.Errorf("name want test.mp4 got %q", e.Name)
	}
	if e.IsDir {
		t.Errorf("is_dir want false got true")
	}
	if e.Size != int64(len("fake mp4 content")) {
		t.Errorf("size want %d got %d", len("fake mp4 content"), e.Size)
	}
	// mod_time 应为 fixedTime 的 Unix 秒
	wantMod := fixedTime.Unix()
	if e.ModTime != wantMod {
		t.Errorf("mod_time want %d got %d", wantMod, e.ModTime)
	}
}

// TestBrowseDirEntryHasModTime 验证目录条目包含 mod_time 字段。
func TestBrowseDirEntryHasModTime(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 在 MediaRoots 内创建子目录
	subDir := filepath.Join(tmp, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	fixedTime := time.Date(2025, 7, 1, 9, 0, 0, 0, time.UTC)
	if err := os.Chtimes(subDir, fixedTime, fixedTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name    string `json:"name"`
			IsDir   bool   `json:"is_dir"`
			ModTime int64  `json:"mod_time"`
			Size    int64  `json:"size"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(result.Entries))
	}
	e := result.Entries[0]
	if e.Name != "subdir" {
		t.Errorf("name want subdir got %q", e.Name)
	}
	if !e.IsDir {
		t.Errorf("is_dir want true got false")
	}
	wantMod := fixedTime.Unix()
	if e.ModTime != wantMod {
		t.Errorf("mod_time want %d got %d", wantMod, e.ModTime)
	}
	// 目录条目不应包含 size 字段（按代码逻辑只在文件条目添加 size）
	// JSON 解码后零值表示字段未返回或返回 0
	// 注意：目录条目 JSON 中无 "size" 键，反序列化后为零值
}

// TestBrowseFiltersNonVideoExtensions 验证 browseHandler 只返回视频扩展名白名单内的文件。
// 非视频文件（如 .txt/.jpg/.json）应被过滤掉。
func TestBrowseFiltersNonVideoExtensions(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 创建各种文件
	files := []struct {
		name    string
		content string
	}{
		{"video.mp4", "mp4 content"},
		{"clip.mov", "mov content"},
		{"notes.txt", "text content"},
		{"image.jpg", "jpg content"},
		{"config.json", "json content"},
		{"doc.pdf", "pdf content"},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(tmp, f.name), []byte(f.content), 0644); err != nil {
			t.Fatalf("WriteFile %s: %v", f.name, err)
		}
	}

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// 只应返回 .mp4 和 .mov 两个视频文件
	if len(result.Entries) != 2 {
		t.Fatalf("want 2 video entries, got %d: %+v", len(result.Entries), result.Entries)
	}
	names := map[string]bool{}
	for _, e := range result.Entries {
		names[e.Name] = true
	}
	if !names["video.mp4"] {
		t.Errorf("missing video.mp4 in entries: %+v", names)
	}
	if !names["clip.mov"] {
		t.Errorf("missing clip.mov in entries: %+v", names)
	}
}

// TestBrowseNonExistentPathReturns400 验证 browseHandler 对不存在路径返回 400。
// v4.5 P1-SEC-1: 错误文案为通用 "path not readable"，不得回传绝对路径。
func TestBrowseNonExistentPathReturns400(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 不存在的子目录路径
	nonExist := filepath.Join(tmp, "does_not_exist")
	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(nonExist))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-existent path want 400 got %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	errMsg, _ := body["error"].(string)
	if errMsg != "path not readable" {
		t.Fatalf("error want %q got %q", "path not readable", errMsg)
	}
	if strings.Contains(errMsg, tmp) || strings.Contains(errMsg, "does_not_exist") {
		t.Fatalf("error must not leak path: %q", errMsg)
	}
}

// TestBrowseEmptyDirReturnsEmptyEntries 验证 browseHandler 对空目录返回空 entries 数组。
func TestBrowseEmptyDirReturnsEmptyEntries(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Entries) != 0 {
		t.Errorf("empty dir want 0 entries got %d", len(result.Entries))
	}
}

// TestBrowseVideoExtensionWhitelist 验证 browseHandler 接受所有视频扩展名白名单内的文件。
// 白名单：.mp4 .mov .avi .mkv .webm .m4v .flv .wmv .ts .mts .3gp
func TestBrowseVideoExtensionWhitelist(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	videoExts := []string{".mp4", ".mov", ".avi", ".mkv", ".webm", ".m4v", ".flv", ".wmv", ".ts", ".mts", ".3gp"}
	for _, ext := range videoExts {
		name := "video" + ext
		if err := os.WriteFile(filepath.Join(tmp, name), []byte("content"), 0644); err != nil {
			t.Fatalf("WriteFile %s: %v", name, err)
		}
	}

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Entries) != len(videoExts) {
		t.Fatalf("want %d entries got %d", len(videoExts), len(result.Entries))
	}
}

// TestBrowseRequiresAuth 验证 browseHandler 需要登录认证（未登录返回 401）。
func TestBrowseRequiresAuth(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	// 不登录直接请求
	resp, err := http.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated want 401 got %d", resp.StatusCode)
	}
}

// TestBrowseUpperCaseExtensionFiltered 验证 browseHandler 大小写不敏感过滤视频扩展名。
// 后端使用 strings.ToLower 转换扩展名，所以 .MP4 应被接受。
func TestBrowseUpperCaseExtensionFiltered(t *testing.T) {
	srv, _, tmp := testServerWithDataDir(t, nil)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))

	// 创建大写扩展名的视频文件
	files := []string{"video.MP4", "clip.MOV", "notes.TXT"}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte("content"), 0644); err != nil {
			t.Fatalf("WriteFile %s: %v", name, err)
		}
	}

	resp, err := client.Get(srv.URL + "/api/browse?path=" + url.QueryEscape(tmp))
	if err != nil {
		t.Fatalf("GET browse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("browse want 200 got %d", resp.StatusCode)
	}

	var result struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// 大写视频扩展名也应被识别（.MP4 和 .MOV），.TXT 应被过滤
	if len(result.Entries) != 2 {
		t.Fatalf("want 2 entries (MP4/MOV), got %d: %+v", len(result.Entries), result.Entries)
	}
	names := map[string]bool{}
	for _, e := range result.Entries {
		names[e.Name] = true
	}
	if !names["video.MP4"] {
		t.Errorf("missing video.MP4: %+v", names)
	}
	if !names["clip.MOV"] {
		t.Errorf("missing clip.MOV: %+v", names)
	}
}

// ===== v3.5 P0 回归测试：D7-D13 后端修复护栏 =====

// TestD7KeyframeTimeSecUpperLimit 验证关键帧 time_sec 上限 MaxKeyframeTimeSec=86400 (D7 v3.4)。
// 超出范围应被 addKeyframeHandler 拒绝，边界值 86400 应通过。
func TestD7KeyframeTimeSecUpperLimit(t *testing.T) {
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
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)
	cid := clip.ID

	// time_sec=99999 → 400
	r := post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"brightness","time_sec":99999,"value":0.5,"easing":"linear"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("D7: time_sec=99999 want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// time_sec=-1 → 400
	r = post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"brightness","time_sec":-1,"value":0.5,"easing":"linear"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("D7: time_sec=-1 want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// time_sec=86400 → 201 (边界值)
	r = post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"brightness","time_sec":86400,"value":0.5,"easing":"linear"}`)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("D7: time_sec=86400 want 201 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestD8ApplyTransformFieldFadeRange 验证 AI 计划 applyTransformField 对 fade_in_sec/fade_out_sec 校验 [0,60] (D8 v3.4)。
func TestD8ApplyTransformFieldFadeRange(t *testing.T) {
	// 超出上限
	if err := applyTransformField(&timeline.TClip{}, "fade_in_sec", 70); err == nil {
		t.Fatal("D8: fade_in_sec=70 should return error")
	}
	if err := applyTransformField(&timeline.TClip{}, "fade_out_sec", 70); err == nil {
		t.Fatal("D8: fade_out_sec=70 should return error")
	}
	// 负数
	if err := applyTransformField(&timeline.TClip{}, "fade_in_sec", -1); err == nil {
		t.Fatal("D8: fade_in_sec=-1 should return error")
	}
	// 边界值 60 → 通过
	if err := applyTransformField(&timeline.TClip{}, "fade_in_sec", 60); err != nil {
		t.Fatalf("D8: fade_in_sec=60 should pass: %v", err)
	}
	if err := applyTransformField(&timeline.TClip{}, "fade_out_sec", 0); err != nil {
		t.Fatalf("D8: fade_out_sec=0 should pass: %v", err)
	}
}

// TestD9AppendClipRejectsNonPositiveDuration 验证 AppendClipWithFPS 拒绝 outFrame <= inFrame (D9 v3.4)。
func TestD9AppendClipRejectsNonPositiveDuration(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	proj, _ := st.CreateProject("P")
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")

	// outFrame == inFrame → 错误
	if _, err := st.AppendClipWithFPS(proj.ID, src.ID, 100, 100, 30); err == nil {
		t.Fatal("D9: outFrame==inFrame should return error")
	}
	// outFrame < inFrame → 错误
	if _, err := st.AppendClipWithFPS(proj.ID, src.ID, 200, 100, 30); err == nil {
		t.Fatal("D9: outFrame<inFrame should return error")
	}
	// outFrame > inFrame → 成功
	if _, err := st.AppendClipWithFPS(proj.ID, src.ID, 100, 200, 30); err != nil {
		t.Fatalf("D9: outFrame>inFrame should succeed: %v", err)
	}
}

// TestD10KeyframeValueRange 验证关键帧 value 范围校验 (D10 v3.4)。
// brightness [-1,1] / contrast [0,3] / saturation [0,3]；NaN/Inf 拒绝。
func TestD10KeyframeValueRange(t *testing.T) {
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
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)
	cid := clip.ID

	// brightness=2 → 400（超上限 1）
	r := post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"brightness","time_sec":1,"value":2,"easing":"linear"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("D10: brightness=2 want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// contrast=-1 → 400（超下限 0）
	r = post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"contrast","time_sec":1,"value":-1,"easing":"linear"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("D10: contrast=-1 want 400 got %d", r.StatusCode)
	}
	r.Body.Close()

	// saturation=1.5 → 201（在 [0,3] 范围内）
	r = post(fmt.Sprintf("/projects/%d/clips/%d/keyframes", proj.ID, cid),
		`{"property":"saturation","time_sec":1,"value":1.5,"easing":"linear"}`)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("D10: saturation=1.5 want 201 got %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestD11ActionTimelineNoBeforeAfterState 验证 ListActionTimeline SQL 不加载 before_state/after_state (D11 v3.4)。
// 避免 200 条 × 数百 KB JSON 的内存放大。
func TestD11ActionTimelineNoBeforeAfterState(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 记录一条带 before/after 快照的操作
	st.LogAction(proj.ID, "split", 1, `{"count":1}`, "", false,
		`{"clips":[{"id":1}]}`, `{"clips":[{"id":1},{"id":2}]}`)

	r := get(fmt.Sprintf("/projects/%d/actions/timeline", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("D11: timeline want 200 got %d", r.StatusCode)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()

	// before_state/after_state 应不在响应中（SQL 不 SELECT 这两列，反序列化为空字符串）
	var resp struct{ Actions []store.UserAction }
	json.Unmarshal(body, &resp)
	if len(resp.Actions) != 1 {
		t.Fatalf("D11: want 1 action got %d", len(resp.Actions))
	}
	if resp.Actions[0].BeforeState != "" || resp.Actions[0].AfterState != "" {
		t.Fatalf("D11: timeline should not load before_state/after_state, got before=%q after=%q",
			resp.Actions[0].BeforeState, resp.Actions[0].AfterState)
	}
}

// TestD12RestoreProjectKeyframesNilGuard 验证 restoreProjectTx 的 keyframes nil 守卫 (D12 v3.4 + P1-1 v3.5)。
// nil=旧格式快照保留现有 keyframes；空切片=新格式快照清空 keyframes。
// 通过 st.Exec 手动插入旧/新格式快照到 snaps 表，再用 Undo 触发 restoreProjectTx，测试真实路径。
func TestD12RestoreProjectKeyframesNilGuard(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	proj, _ := st.CreateProject("P")
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)

	// 场景 1：旧格式快照（Keyframes=nil）→ Undo 应保留现有 keyframes
	st.AddKeyframe(clip.ID, "brightness", 1.0, 0.5, "linear")
	// 构造旧格式快照（裸 []ClipInput JSON，无 keyframes 字段），保留 clip.ID 避免 ReplaceClipsTx 级联删除
	oldClips := []store.ClipInput{{ID: clip.ID, SourceID: src.ID, InFrame: 0, OutFrame: 100, FrameFPS: 30}}
	oldJSON, _ := json.Marshal(oldClips)
	if _, err := st.Exec(`INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',1,?)`, proj.ID, string(oldJSON)); err != nil {
		t.Fatalf("D12: insert old-format snap: %v", err)
	}
	// Undo → unmarshalSnapshot 返回 SnapshotData{Clips: inputs, Keyframes: nil}
	// → restoreProjectTx 跳过 keyframes DELETE → 保留现有 keyframes
	if err := st.Undo(proj.ID); err != nil {
		t.Fatalf("D12: Undo with old-format snapshot: %v", err)
	}
	kfs, _ := st.ListKeyframes(clip.ID)
	if len(kfs) != 1 {
		t.Fatalf("D12: after undo with nil Keyframes, want 1 keyframe preserved, got %d", len(kfs))
	}

	// 场景 2：新格式快照（Keyframes=空切片）→ Undo 应清空 keyframes
	if len(kfs) == 0 {
		st.AddKeyframe(clip.ID, "brightness", 1.0, 0.5, "linear")
	}
	newSnap := store.SnapshotData{
		Clips:     []store.ClipInput{{ID: clip.ID, SourceID: src.ID, InFrame: 0, OutFrame: 100, FrameFPS: 30}},
		Keyframes: []store.Keyframe{}, // 空切片 → 清空
	}
	newJSON, _ := json.Marshal(newSnap)
	if _, err := st.Exec(`INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',2,?)`, proj.ID, string(newJSON)); err != nil {
		t.Fatalf("D12: insert new-format snap: %v", err)
	}
	if err := st.Undo(proj.ID); err != nil {
		t.Fatalf("D12: Undo with new-format snapshot: %v", err)
	}
	kfs2, _ := st.ListKeyframes(clip.ID)
	if len(kfs2) != 0 {
		t.Fatalf("D12: after undo with empty Keyframes, want 0 keyframes (cleared), got %d", len(kfs2))
	}

	// 场景 3：omitempty 移除后的 json round-trip（空切片序列化为 [] → 反序列化为空切片，非 nil）
	raw, _ := json.Marshal(newSnap)
	var decoded store.SnapshotData
	json.Unmarshal(raw, &decoded)
	if decoded.Keyframes == nil {
		t.Fatal("D12: P1-1: empty slice should not be nil after round-trip (omitempty removed)")
	}
	if len(decoded.Keyframes) != 0 {
		t.Fatalf("D12: decoded Keyframes should be empty slice, got %d items", len(decoded.Keyframes))
	}
}

// TestD13ProcessImportUploadCleanupGuard 验证 processImport 的 uploads 文件清理 (D13 v3.4)。
// 导入失败时（ffmpeg 不可用）不应删除 upload 文件；仅成功后才删除。
func TestD13ProcessImportUploadCleanupGuard(t *testing.T) {
	tmp := t.TempDir()
	uploadsDir := filepath.Join(tmp, "uploads")
	os.MkdirAll(uploadsDir, 0o755)
	uploadFile := filepath.Join(uploadsDir, "test_video.mp4")
	os.WriteFile(uploadFile, []byte("fake video content"), 0o644)

	st, _ := store.Open(":memory:")
	defer st.Close()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, HasAudio: false, DurationSec: 10}, nil
	}

	srv, _ := newServerWithRoutes(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		DataDir:       tmp,
		FFmpegBin:     "ffmpeg-nonexistent-binary",
	})

	proj, _ := st.CreateProject("P")
	src, _ := st.CreateSource(proj.ID, uploadFile)

	// 调用 processImport — ffmpeg 不存在 → proxy720 失败 → 导入失败
	srv.processImport(src, uploadFile, "hash123", proj.ID)

	// D13: 导入失败时 upload 文件不应被删除（清理仅在成功后执行）
	if _, err := os.Stat(uploadFile); os.IsNotExist(err) {
		t.Fatal("D13: upload file should NOT be deleted when import fails (cleanup only on success)")
	}

	// source 应为 failed 状态
	updated, _ := st.GetSource(src.ID)
	if updated.Status != "failed" {
		t.Fatalf("D13: source status = %q, want \"failed\" (ffmpeg not found)", updated.Status)
	}
}

func TestD14KeyframeWhitelistMigrationConsistency(t *testing.T) {
	// 2. 行为测试：插入非白名单属性关键帧 → 重启 → 应被迁移删除
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("D14: Open: %v", err)
	}
	proj, _ := st.CreateProject("P")
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	clip, _ := st.AppendClipWithFPS(proj.ID, src.ID, 0, 100, 30)

	// Reopen preserves supported geometry and color and removes unknown properties.
	st.AddKeyframe(clip.ID, "brightness", 1.0, 0.5, "linear") // 白名单
	st.AddKeyframe(clip.ID, "scale", 1.0, 2.0, "linear")
	st.AddKeyframe(clip.ID, "rotation", 2.0, 90, "linear")
	st.AddKeyframe(clip.ID, "unsupported", 1.5, 0.3, "linear")
	st.AddKeyframe(clip.ID, "contrast", 1.5, 0.3, "linear") // 白名单

	// 关闭并重新打开 → 触发迁移 DELETE
	st.Close()
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("D14: reopen: %v", err)
	}
	defer st2.Close()

	// 验证：白名单属性保留，非白名单属性被删除
	kfs, _ := st2.ListKeyframes(clip.ID)
	brightnessCount := 0
	contrastCount := 0
	geometryCount := 0
	nonWhitelistCount := 0
	for _, kf := range kfs {
		switch kf.Property {
		case "brightness":
			brightnessCount++
		case "contrast":
			contrastCount++
		case "scale", "rotation":
			geometryCount++
		default:
			nonWhitelistCount++
		}
	}
	if brightnessCount != 1 {
		t.Fatalf("D14: brightness keyframes want 1, got %d", brightnessCount)
	}
	if contrastCount != 1 {
		t.Fatalf("D14: contrast keyframes want 1, got %d", contrastCount)
	}
	if geometryCount != 2 {
		t.Fatalf("supported geometry count = %d, want 2", geometryCount)
	}
	if nonWhitelistCount != 0 {
		t.Fatalf("D14: non-whitelist keyframes want 0 (migration should delete), got %d", nonWhitelistCount)
	}
}

// TestAspectRatioValidation 验证 aspectHandler 的比例分量范围校验 (v3.8 SEC-1)：
// w>32 或 h<=0 应返回 400，合法比例仍返回 200。
func TestAspectRatioValidation(t *testing.T) {
	srv, _ := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	doReq := func(method, path, body string) *http.Response {
		req, _ := http.NewRequest(method, apiURL(path), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, _ := client.Do(req)
		return r
	}

	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)
	base := fmt.Sprintf("/projects/%d/aspect", proj.ID)

	// w=33 超过上限 32 → 400
	r = doReq("PUT", base, `{"ratio":"33:9"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("ratio 33:9 (w>32): want 400 got %d", r.StatusCode)
	}

	// h=0 非正整数 → 400
	r = doReq("PUT", base, `{"ratio":"9:0"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("ratio 9:0 (h<=0): want 400 got %d", r.StatusCode)
	}

	// 合法比例 16:9 → 200
	r = doReq("PUT", base, `{"ratio":"16:9"}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("ratio 16:9 (valid): want 200 got %d", r.StatusCode)
	}
}

// TestExportConflictWhileRunning v5.15 P-07 改造：原 v3.7 409 Conflict 方案已废弃，
// 改为「自动取消旧导出」（R6 决策）：再次发起导出时，旧导出通过 cancelExportByID 被取消，
// 新导出正常启动（返回 202 Accepted），不阻塞用户。
// 验证点：
//  1. 第二次 export 请求返回 202（而非 409）
//  2. 旧导出的 cancel channel 被关闭（cancelExportByID 返回 true）
//  3. 内存状态更新为新导出（export_id 不同）
func TestExportConflictWhileRunning(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	s, handler := newServerWithRoutes(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		DataDir:       t.TempDir(),
		SessionLocker: session.New(),
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10}, nil
		},
	})
	srv := httptest.NewServer(handler)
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
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	st.UpdateSourceProxy(src.ID, "", 10.0, "ready")
	st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	previous, err := st.CreateExport(proj.ID, "", "{}", "running")
	if err != nil {
		t.Fatal(err)
	}
	prevCh := make(chan struct{})
	if _, ok := s.activateExport(proj.ID, previous.ID, prevCh); !ok {
		t.Fatal("previous export should be active")
	}

	r := post(fmt.Sprintf("/projects/%d/export", proj.ID), `{}`)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("export while running: want 202 (auto-cancel prev) got %d", r.StatusCode)
	}
	var started expState
	if err := json.NewDecoder(r.Body).Decode(&started); err != nil || started.ExportID <= previous.ID {
		t.Fatalf("new export ID = %d; previous = %d; decode error: %v", started.ExportID, previous.ID, err)
	}
	r.Body.Close()
	// 验证旧 cancel channel 已被关闭
	select {
	case <-prevCh:
		// ok: 已关闭
	default:
		t.Errorf("prev export cancel channel should be closed after auto-cancel")
	}
}

// TestStripRejectsPathOutsideDataDir v4.8 P1-SEC-1：StripDir 指向 DataDir 外时拒绝读盘。
func TestStripRejectsPathOutsideDataDir(t *testing.T) {
	dataDir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.jpg")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	handler := New(Deps{Store: st, Auth: a, FPS: 30, DataDir: dataDir, SessionLocker: session.New()})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	pr, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(pr.Body).Decode(&proj)
	pr.Body.Close()
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	_ = st.UpdateSourceMeta(src.ID, store.SourceMeta{
		DurationSec: 10, Status: "ready", StripDir: outside,
	})

	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/sources/%d/strip/secret.jpg", proj.ID, src.ID)))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("strip outside DataDir want 403 got %d", resp.StatusCode)
	}
}

// TestWaveformRejectsPathOutsideDataDir v4.8：WaveformPath 越界时返回空波形而非读盘。
func TestWaveformRejectsPathOutsideDataDir(t *testing.T) {
	dataDir := t.TempDir()
	outside := t.TempDir()
	wf := filepath.Join(outside, "w.json")
	if err := os.WriteFile(wf, []byte(`[0.1,0.2]`), 0o644); err != nil {
		t.Fatalf("write wf: %v", err)
	}

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	handler := New(Deps{Store: st, Auth: a, FPS: 30, DataDir: dataDir, SessionLocker: session.New()})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	pr, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(pr.Body).Decode(&proj)
	pr.Body.Close()
	src, _ := st.CreateSource(proj.ID, "/fake/1.mp4")
	_ = st.UpdateSourceMeta(src.ID, store.SourceMeta{
		DurationSec: 10, Status: "ready", WaveformPath: wf,
	})

	resp, err := client.Get(apiURL(fmt.Sprintf("/projects/%d/sources/%d/waveform", proj.ID, src.ID)))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("waveform want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Data    []float32 `json:"data"`
		Buckets int       `json:"buckets"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	if len(body.Data) != 0 {
		t.Fatalf("outside waveform must not be served, got data=%v", body.Data)
	}
}

// TestPathInDataDirEmptyDataDirAllows v4.8：未配置 DataDir 时不误拦（兼容单测）。
func TestPathInDataDirEmptyDataDirAllows(t *testing.T) {
	s := &server{d: Deps{DataDir: ""}}
	if !s.pathInDataDir(`/anywhere/file.jpg`) {
		t.Fatal("empty DataDir should allow (compat)")
	}
}

// TestWaitImportsTracksFallback v5.1 P1-JOB-1：队列满/无 Jobs 时的 fallback 导入须被 WaitImports 等待。
func TestWaitImportsTracksFallback(t *testing.T) {
	s := &server{} // Jobs=nil → scheduleImport 走 fallback goroutine
	started := make(chan struct{})
	release := make(chan struct{})
	var ran atomic.Bool
	s.scheduleImport(1, func() {
		close(started)
		<-release
		ran.Store(true)
	})
	<-started
	done := make(chan struct{})
	go func() {
		s.WaitImports()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("WaitImports returned before fallback import finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WaitImports did not return after fallback finished")
	}
	if !ran.Load() {
		t.Fatal("fallback import must run")
	}
}

// TestWaitBackgroundTracksTask v5.2 P1-JOB-1：导出/权重等后台任务须被 WaitBackground 等待。
func TestWaitBackgroundTracksTask(t *testing.T) {
	s := &server{}
	started := make(chan struct{})
	release := make(chan struct{})
	var ran atomic.Bool
	s.goBackground(func() {
		close(started)
		<-release
		ran.Store(true)
	})
	<-started
	done := make(chan struct{})
	go func() {
		s.WaitBackground()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("WaitBackground returned before background task finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WaitBackground did not return after task finished")
	}
	if !ran.Load() {
		t.Fatal("background task must run")
	}
}

// TestBeginShutdownCancelsJobContext v5.3 P1-JOB-1：BeginShutdown 须取消 jobContext，避免 Wait* 卡死。
func TestBeginShutdownCancelsJobContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{shutdownCtx: ctx, shutdownCancel: cancel}
	jobCtx, jobCancel := s.jobContext(30 * time.Minute)
	defer jobCancel()
	s.BeginShutdown()
	select {
	case <-jobCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("jobContext was not cancelled by BeginShutdown")
	}
}

// TestWaitImportsTimeoutReturns v5.4 P1-JOB-1：超时后 WaitImportsTimeout 必须返回，不永久阻塞。
func TestWaitImportsTimeoutReturns(t *testing.T) {
	s := &server{}
	s.importWG.Add(1) // 故意不 Done，模拟卡住的导入
	start := time.Now()
	s.WaitImportsTimeout(80 * time.Millisecond)
	elapsed := time.Since(start)
	if elapsed < 50*time.Millisecond {
		t.Fatalf("returned too early: %v", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("did not time out promptly: %v", elapsed)
	}
	// 释放以免测试进程泄漏 WaitGroup（不影响断言）
	s.importWG.Done()
}

// TestAppendClipUndoRemovesClip v5.6 P1-BE-1：追加片段后 undo 必须移除该片段。
func TestAppendClipUndoRemovesClip(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		if err != nil {
			t.Fatalf("post %s: %v", p, err)
		}
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`).Body.Close()
	var proj struct{ ID int64 }
	pr := post("/projects", `{"name":"P"}`)
	json.NewDecoder(pr.Body).Decode(&proj)
	pr.Body.Close()
	src, _ := st.CreateSource(proj.ID, "/f/append-undo.mp4")
	st.UpdateSourceMeta(src.ID, store.SourceMeta{Fps: 30, DurationSec: 5, Codec: "h264", Width: 1280, Height: 720, Status: "ready"})

	ar := post(fmt.Sprintf("/projects/%d/clips", proj.ID), fmt.Sprintf(`{"source_id":%d}`, src.ID))
	if ar.StatusCode != http.StatusCreated {
		t.Fatalf("append status=%d", ar.StatusCode)
	}
	ar.Body.Close()
	beforeUndo, _ := st.ListClips(proj.ID)
	if len(beforeUndo) != 1 {
		t.Fatalf("want 1 clip after append, got %d", len(beforeUndo))
	}
	ur := submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", proj.ID)), "undo", "http-append-clip-undo")
	ur.Body.Close()
	afterUndo, _ := st.ListClips(proj.ID)
	if len(afterUndo) != 0 {
		t.Fatalf("undo after append must remove clip, got %d clips", len(afterUndo))
	}
}

// TestApplyAIPlanAlreadyAppliedReturns200 v5.6 P1-BE-2：非 pending 计划返回 200 幂等而非 400。
func TestApplyAIPlanAlreadyAppliedReturns200(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, err := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`).Body.Close()
	var proj struct{ ID int64 }
	pr := post("/projects", `{"name":"P"}`)
	json.NewDecoder(pr.Body).Decode(&proj)
	pr.Body.Close()
	planJSON := `{"version":"1","items":[]}`
	planID, err := st.CreateAIPlan(proj.ID, planJSON)
	if err != nil {
		t.Fatalf("CreateAIPlan: %v", err)
	}
	if err := st.UpdateAIPlanStatus(planID, "applied"); err != nil {
		t.Fatalf("UpdateAIPlanStatus: %v", err)
	}
	r := post(fmt.Sprintf("/projects/%d/ai-plans/%d/apply", proj.ID, planID), `{}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("want 200 for already-applied plan, got %d", r.StatusCode)
	}
}

// P1-TEST-1 (v5.9): v5.7/v5.8 新增 API 回归测试

// TestExportCheckHandler 验证 exportCheck 的 missing/fallback_proxy 计数 + 跨项目 404
func TestExportCheckHandler(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 3 个 source：1 个文件存在、1 个文件缺失但有 proxy、1 个文件缺失且无 proxy
	dir := t.TempDir()
	src1Path := filepath.Join(dir, "src1.mp4")
	src2Path := filepath.Join(dir, "src2.mp4")
	src2Proxy := filepath.Join(dir, "src2_proxy.mp4")
	src3Path := filepath.Join(dir, "src3.mp4")
	os.WriteFile(src1Path, []byte("dummy"), 0644)
	os.WriteFile(src2Proxy, []byte("dummy"), 0644)

	s1, _ := st.CreateSource(proj.ID, src1Path)
	st.UpdateSourceMeta(s1.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	st.AppendClipWithFPS(proj.ID, s1.ID, 0, 300, 30)

	s2, _ := st.CreateSource(proj.ID, src2Path)
	st.UpdateSourceMeta(s2.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	st.UpdateSourceProxy(s2.ID, src2Proxy, 10, "ready")
	st.AppendClipWithFPS(proj.ID, s2.ID, 0, 300, 30)

	s3, _ := st.CreateSource(proj.ID, src3Path)
	st.UpdateSourceMeta(s3.ID, store.SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	st.AppendClipWithFPS(proj.ID, s3.ID, 0, 300, 30)

	r := get(fmt.Sprintf("/projects/%d/export/check", proj.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("want 200 got %d", r.StatusCode)
	}
	var result struct {
		Missing       int  `json:"missing"`
		FallbackProxy int  `json:"fallback_proxy"`
		OK            bool `json:"ok"`
	}
	json.NewDecoder(r.Body).Decode(&result)
	r.Body.Close()

	if result.Missing != 1 {
		t.Errorf("missing want 1 (src3) got %d", result.Missing)
	}
	if result.FallbackProxy != 1 {
		t.Errorf("fallback_proxy want 1 (src2) got %d", result.FallbackProxy)
	}
	if result.OK {
		t.Errorf("ok want false (missing=1) got true")
	}

	// 跨项目 404
	r2 := get("/projects/99999/export/check")
	if r2.StatusCode != http.StatusNotFound {
		t.Errorf("cross-project want 404 got %d", r2.StatusCode)
	}
	r2.Body.Close()
}

// TestExportCheckEmptyPathCountsAsMissing 验证 P1-BE-3：空 Path 直接计 missing（与 export 行为对齐）
func TestExportCheckEmptyPathCountsAsMissing(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source 但 Path 为空，ProxyPath 存在
	dir := t.TempDir()
	proxyPath := filepath.Join(dir, "proxy.mp4")
	os.WriteFile(proxyPath, []byte("dummy"), 0644)

	s, _ := st.CreateSource(proj.ID, "")
	st.UpdateSourceMeta(s.ID, store.SourceMeta{Codec: "h264", Width: 1280, Height: 720, Fps: 30, DurationSec: 10, Status: "ready"})
	st.UpdateSourceProxy(s.ID, proxyPath, 10, "ready")
	st.AppendClipWithFPS(proj.ID, s.ID, 0, 300, 30)

	r := get(fmt.Sprintf("/projects/%d/export/check", proj.ID))
	var result struct {
		Missing       int  `json:"missing"`
		FallbackProxy int  `json:"fallback_proxy"`
		OK            bool `json:"ok"`
	}
	json.NewDecoder(r.Body).Decode(&result)
	r.Body.Close()

	// P1-BE-3: 空 Path 应直接计 missing，不进入 proxy 回退分支
	if result.Missing != 1 {
		t.Errorf("empty Path should count as missing, got missing=%d", result.Missing)
	}
	if result.FallbackProxy != 0 {
		t.Errorf("empty Path should not enter proxy fallback, got fallback_proxy=%d", result.FallbackProxy)
	}
}

// TestMediaRootsHandler 验证 mediaRoots 返回 name/path + 未认证 401
func TestMediaRootsHandler(t *testing.T) {
	dir := t.TempDir()
	root1 := filepath.Join(dir, "videos")
	os.MkdirAll(root1, 0755)
	root2 := filepath.Join(dir, "clips")
	os.MkdirAll(root2, 0755)

	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		MediaRoots:    []string{root1, root2},
	}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	get := func(p string) *http.Response { r, _ := client.Get(apiURL(p)); return r }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	// 未认证 401
	r := get("/media-roots")
	if r.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated want 401 got %d", r.StatusCode)
	}
	r.Body.Close()

	// 登录后获取 roots
	post("/login", `{"username":"admin","password":"pw"}`)
	r2 := get("/media-roots")
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("want 200 got %d", r2.StatusCode)
	}
	var result struct {
		Roots []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"roots"`
	}
	json.NewDecoder(r2.Body).Decode(&result)
	r2.Body.Close()

	if len(result.Roots) != 2 {
		t.Fatalf("want 2 roots got %d", len(result.Roots))
	}
	if result.Roots[0].Name != "videos" {
		t.Errorf("root[0] name want 'videos' got %q", result.Roots[0].Name)
	}
	if result.Roots[1].Name != "clips" {
		t.Errorf("root[1] name want 'clips' got %q", result.Roots[1].Name)
	}
}

// TestExportProxyFallbackProbeFails 验证 P1-BE-2：proxy 回退 probe 失败时导出失败
func TestExportProxyFallbackProbeFails(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))

	// mock ProbeFn 总是返回 error
	mockProbe := func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
		return media.Meta{}, errors.New("probe failed")
	}
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          a,
		FPS:           30,
		SessionLocker: session.New(),
		ProbeFn:       mockProbe,
		FFmpegBin:     "ffmpeg-noop",
	}))
	t.Cleanup(srv.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)

	// 创建 source：原始文件不存在，proxy 文件存在（触发 usingProxy=true）
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.mp4")
	proxyPath := filepath.Join(dir, "proxy.mp4")
	os.WriteFile(proxyPath, []byte("dummy"), 0644)

	s, _ := st.CreateSource(proj.ID, srcPath)
	st.UpdateSourceMeta(s.ID, store.SourceMeta{Codec: "h264", Width: 3840, Height: 2160, Fps: 30, DurationSec: 10, Status: "ready"})
	st.UpdateSourceProxy(s.ID, proxyPath, 10, "ready")
	st.AppendClipWithFPS(proj.ID, s.ID, 0, 300, 30)

	endpoint := fmt.Sprintf("/projects/%d/export", proj.ID)
	unconfirmed := post(endpoint, `{"resolution":"720p","fps":30}`)
	var conflict struct{ Code string }
	err := json.NewDecoder(unconfirmed.Body).Decode(&conflict)
	unconfirmed.Body.Close()
	if unconfirmed.StatusCode != http.StatusConflict || err != nil || conflict.Code != ExportErrProxyConsent {
		t.Fatalf("proxy export needs consent: status %d, %+v (%v)", unconfirmed.StatusCode, conflict, err)
	}

	// 确认后才探测代理；探测失败应返回脱敏的 500。
	r := post(endpoint, `{"resolution":"720p","fps":30,"allow_proxy_fallback":true}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusInternalServerError {
		t.Errorf("probe fail + usingProxy want 500 got %d", r.StatusCode)
	}
	body, _ := io.ReadAll(r.Body)
	var errBody struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatalf("decode probe failure response: %v; body=%s", err, body)
	}
	if strings.Contains(errBody.Error, proxyPath) {
		t.Errorf("500 response must not expose proxy path %q, error=%q", proxyPath, errBody.Error)
	}
	if errBody.Error != "internal error" {
		t.Errorf("probe failure should return generic internal error, error=%q", errBody.Error)
	}
}
