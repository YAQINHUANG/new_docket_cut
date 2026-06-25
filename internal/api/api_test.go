package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()}))
	t.Cleanup(srv.Close)
	return srv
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
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()}))
	t.Cleanup(srv.Close)
	return srv, st
}

func findClip(clips []store.Clip, id int64) *store.Clip {
	for i := range clips {
		if clips[i].ID == id {
			return &clips[i]
		}
	}
	return nil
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

func TestExportsManagement(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	var proj struct{ ID int64 }
	r, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"P"}`))
	json.NewDecoder(r.Body).Decode(&proj)

	e1, _ := st.CreateExport(proj.ID, "/files/export/1.mp4", `{}`, "done")
	st.CreateExport(proj.ID, "/files/export/2.mp4", `{}`, "done")

	// 列表
	r, _ = client.Get(apiURL(fmt.Sprintf("/projects/%d/exports", proj.ID)))
	var listResp struct{ Exports []store.Export }
	json.NewDecoder(r.Body).Decode(&listResp)
	if len(listResp.Exports) != 2 {
		t.Fatalf("want 2 exports, got %d", len(listResp.Exports))
	}

	// 删除单个
	req, _ := http.NewRequest("DELETE", apiURL(fmt.Sprintf("/exports/%d", e1.ID)), nil)
	r, _ = client.Do(req)
	if r.StatusCode != 200 {
		t.Fatalf("delete export want 200 got %d", r.StatusCode)
	}
	if list, _ := st.ListExports(proj.ID); len(list) != 1 {
		t.Fatalf("after delete want 1, got %d", len(list))
	}

	// 全删
	req, _ = http.NewRequest("DELETE", apiURL(fmt.Sprintf("/projects/%d/exports", proj.ID)), nil)
	r, _ = client.Do(req)
	if r.StatusCode != 200 {
		t.Fatalf("delete-all want 200 got %d", r.StatusCode)
	}
	if list, _ := st.ListExports(proj.ID); len(list) != 0 {
		t.Fatalf("after delete-all want 0, got %d", len(list))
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
	clipAID = clips[0].ID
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
	if err := st.LogAction(proj.ID, "split", 1, `{"offset":10}`); err != nil {
		t.Fatalf("LogAction split: %v", err)
	}
	if err := st.LogAction(proj.ID, "delete", 2, `{}`); err != nil {
		t.Fatalf("LogAction delete: %v", err)
	}
	if err := st.LogAction(proj.ID, "speed", 1, `{"speed":2}`); err != nil {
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
		if err := st.LogAction(proj.ID, "split", int64(i+1), `{}`); err != nil {
			t.Fatalf("LogAction split: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := st.LogAction(proj.ID, "delete", int64(i+1), `{}`); err != nil {
			t.Fatalf("LogAction delete: %v", err)
		}
	}
	if err := st.LogAction(proj.ID, "speed", 1, `{}`); err != nil {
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
