package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

// TestLoginRateLimit 验证 F14 登录暴力防护：连续失败达到阈值后返回 429。
func TestLoginRateLimit(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	post := func(b string) *http.Response {
		r, _ := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(b))
		return r
	}

	// 连续 loginMaxFails 次失败应全部返回 401，且不应抛错/panic。
	for i := 1; i <= loginMaxFails; i++ {
		r := post(`{"username":"admin","password":"wrong"}`)
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: want 401 got %d", i, r.StatusCode)
		}
	}
	// 第 loginMaxFails+1 次（阈值之后）应进入锁定，返回 429。
	r := post(`{"username":"admin","password":"wrong"}`)
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("after threshold: want 429 got %d", r.StatusCode)
	}

	// 即便此时输入正确凭据，锁定期内仍应拒绝（429），避免绕过。
	r = post(`{"username":"admin","password":"pw"}`)
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("locked correct creds: want 429 got %d", r.StatusCode)
	}
}

// TestLoginRateLimitResetsOnSuccess 验证登录成功后失败计数清零，
// 后续再次失败从零开始计数（不继承旧计数触发锁定）。
func TestLoginRateLimitResetsOnSuccess(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	post := func(b string) *http.Response {
		r, _ := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(b))
		return r
	}
	// 先失败 3 次（未达阈值）。
	for i := 0; i < 3; i++ {
		if r := post(`{"username":"admin","password":"wrong"}`); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("pre-fail want 401 got %d", r.StatusCode)
		}
	}
	// 成功登录，清零。
	if r := post(`{"username":"admin","password":"pw"}`); r.StatusCode != http.StatusOK {
		t.Fatalf("success login want 200 got %d", r.StatusCode)
	}
	// 之后再次失败应从 0 计数，前 loginMaxFails 次仍 401（不被之前的 3 次累计触发锁定）。
	for i := 1; i <= loginMaxFails; i++ {
		r := post(`{"username":"admin","password":"wrong"}`)
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("post-reset attempt %d: want 401 got %d (should not be locked)", i, r.StatusCode)
		}
	}
}

// TestPasteRejectsForeignSource 验证 F1 跨项目 paste 源 IDOR 修复：
// 直传他人项目的 source_id + target_project_id 应被拒绝（400），而非贴入当前项目。
func TestPasteRejectsForeignSource(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}

	post("/login", `{"username":"admin","password":"pw"}`)

	// 受害者项目 A 与其源。
	var victim struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"victim"}`).Body).Decode(&victim)
	vsrc, _ := st.CreateSource(victim.ID, "/fake/victim.mp4")
	st.UpdateSourceProxy(vsrc.ID, "", 10.0, "ready")

	// 攻击者项目 B。
	var attacker struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"attacker"}`).Body).Decode(&attacker)

	// 尝试把受害者源（vsrc.ID）跨项目贴入攻击者项目 B。
	body := fmt.Sprintf(`{"source_id":%d,"after_clip_id":0,"target_project_id":%d}`, vsrc.ID, attacker.ID)
	r := post(fmt.Sprintf("/projects/%d/clips/paste", attacker.ID), body)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("foreign source paste: want 400 got %d", r.StatusCode)
	}

	// 对照组：攻击者项目 B 内自建源应可正常 paste（验证修复未误伤合法流程）。
	asrc, _ := st.CreateSource(attacker.ID, "/fake/attacker.mp4")
	st.UpdateSourceProxy(asrc.ID, "", 10.0, "ready")
	r = post(fmt.Sprintf("/projects/%d/clips/paste", attacker.ID),
		fmt.Sprintf(`{"source_id":%d,"after_clip_id":0}`, asrc.ID))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("own source paste: want 200 got %d", r.StatusCode)
	}
}

// TestExportRejectsBadCodecAndBitrate 验证 F4 导出参数白名单：
// 非法 vcodec / bitrate 应在进入 ffmpeg 之前返回 400。
func TestExportRejectsBadCodecAndBitrate(t *testing.T) {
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
	st.AppendClipWithFPS(proj.ID, src.ID, 0, 300, 30)

	base := fmt.Sprintf("/projects/%d/export", proj.ID)

	// 非法编码器。
	r := post(base, `{"resolution":"1080p","vcodec":"evil_codec","bitrate":"4000k"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad vcodec: want 400 got %d", r.StatusCode)
	}
	// 非法码率格式。
	r = post(base, `{"resolution":"1080p","vcodec":"libx264","bitrate":"9999999999x"}`)
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad bitrate: want 400 got %d", r.StatusCode)
	}
	// 合法参数应不被该项校验拦截（进入后续流程，非 400）。
	r = post(base, `{"resolution":"1080p","vcodec":"libx264","bitrate":"4000k"}`)
	if r.StatusCode == http.StatusBadRequest {
		t.Fatalf("valid params unexpectedly rejected with 400")
	}
}

// TestValidBitrateWhitelist 纯函数单测：覆盖合法/非法码率格式与量级上限。
func TestValidBitrateWhitelist(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"4000k", true},
		{"8000k", true},
		{"35000k", true},
		{"4M", true},
		{"1000M", true},       // 上限 1000 Mbps
		{"1001M", false},      // 超过 M 上限
		{"1000000k", true},    // 上限 1_000_000 kbps
		{"1000001k", false},   // 超过 k 上限
		{"8000000000", false}, // 无后缀超过 1e9 bps
		{"800000000", true},   // 刚好 8e8 bps
		{"4000", true},        // 纯 bps
		{"0", true},
		{"abc", false},
		{"4000x", false},
		{"k4000", false},
		{"4000kk", false},
		{"", false},
		{"9999999999k", false}, // 超过 1e6 kbps 上限
	}
	for _, c := range cases {
		if got := validBitrate(c.in, 0, 1_000_000_000); got != c.want {
			t.Errorf("validBitrate(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestAllowedVideoCodecsWhitelist 纯函数单测：默认编码器与常见安全编码器在白名单内，
// 而空值、注入式字符串、路径等不在白名单内。
func TestAllowedVideoCodecsWhitelist(t *testing.T) {
	for _, c := range []string{"h264_qsv", "hevc_qsv", "libx264", "libx265", "mpeg4", "vp9", "av1"} {
		if !allowedVideoCodecs[c] {
			t.Errorf("expected %q in allowedVideoCodecs", c)
		}
	}
	for _, c := range []string{"", "copy", "libx264 -bsf evil", "../../bin/sh", "h264_qsv;rm"} {
		if allowedVideoCodecs[c] {
			t.Errorf("did not expect %q in allowedVideoCodecs", c)
		}
	}
}

// TestLoginUsernameTooLong 验证 v3.8 SEC-3：用户名超过 256 字符应返回 400，
// 防止超长用户名作为 map key 导致内存膨胀。
func TestLoginUsernameTooLong(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 构造 257 字符用户名（超过 256 上限）
	longName := strings.Repeat("a", 257)
	body := fmt.Sprintf(`{"username":%q,"password":"pw"}`, longName)
	r, _ := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(body))
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("username >256 chars: want 400 got %d", r.StatusCode)
	}

	// 对照组：恰好 256 字符用户名应不被该项拦截（返回 401 凭据错误而非 400）
	exactName := strings.Repeat("b", 256)
	body = fmt.Sprintf(`{"username":%q,"password":"pw"}`, exactName)
	r, _ = client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(body))
	if r.StatusCode == http.StatusBadRequest {
		t.Fatalf("username ==256 chars should not be rejected with 400, got %d", r.StatusCode)
	}
}
