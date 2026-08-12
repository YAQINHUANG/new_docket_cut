package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/wshub"
)

// 包级共享 hash，避免每个测试重复计算 bcrypt（cost=10 约 60-100ms/次）(审核 P1 性能修复)
var sharedCORSTestHash = func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	return h
}()

// newCORSTestServer 构造带指定 CORS 与 SameSite 配置的测试 server (v1.5 切片50)。
func newCORSTestServer(t *testing.T, origins []string, sameSite string) *httptest.Server {
	t.Helper()
	st, _ := store.Open(":memory:")
	a := auth.New("admin", string(sharedCORSTestHash)) // 改用共享 hash
	_, h := NewWithServer(Deps{
		Store:              st,
		Auth:               a,
		FPS:                30,
		SessionLocker:      session.New(),
		CORSAllowedOrigins: origins,
		CookieSameSite:     sameSite,
	})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

// TestCORSMiddlewareDisabledWhenEmptyOrigins 验证空 origins 时不注册 CORS 中间件，响应无 CORS 头。
func TestCORSMiddlewareDisabledWhenEmptyOrigins(t *testing.T) {
	ts := newCORSTestServer(t, nil, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://localhost")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no CORS header when origins empty, got %q", got)
	}
}

// TestCORSMiddlewareAddsHeadersForAllowedOrigin 验证允许的 origin 请求添加 CORS 头。
func TestCORSMiddlewareAddsHeadersForAllowedOrigin(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://localhost")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://localhost" {
		t.Errorf("expected Access-Control-Allow-Origin=https://localhost, got %q", got)
	}
}

// TestCORSMiddlewareRejectsUnknownOrigin 验证未允许的 origin 不回显 Access-Control-Allow-Origin。
func TestCORSMiddlewareRejectsUnknownOrigin(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://evil.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Origin for unknown origin, got %q", got)
	}
}

// TestUnsafeRequestOriginMiddleware 验证 unsafe 请求在业务 handler 前执行统一 Origin gate。
func TestUnsafeRequestOriginMiddleware(t *testing.T) {
	cases := []struct {
		name        string
		method      string
		origins     []string
		fetchSite   string
		requestHost string
		allowed     []string
		wantStatus  int
		wantCalls   int
		wantACAO    string
	}{
		{name: "evil POST", method: http.MethodPost, origins: []string{"https://evil.example"}, allowed: []string{"https://localhost"}, wantStatus: 403},
		{name: "null POST", method: http.MethodPost, origins: []string{"null"}, allowed: []string{"https://localhost"}, wantStatus: 403},
		{name: "malformed POST", method: http.MethodPost, origins: []string{"://bad"}, allowed: []string{"https://localhost"}, wantStatus: 403},
		{name: "multiple Origin POST", method: http.MethodPost, origins: []string{"https://localhost", "https://evil.example"}, allowed: []string{"https://localhost"}, wantStatus: 403},
		{name: "allowed WebView POST", method: http.MethodPost, origins: []string{"https://localhost"}, allowed: []string{"https://localhost"}, wantStatus: 200, wantCalls: 1, wantACAO: "https://localhost"},
		{name: "same origin PWA POST", method: http.MethodPost, origins: []string{"same-origin"}, wantStatus: 200, wantCalls: 1},
		{name: "reverse proxy same-origin metadata", method: http.MethodPost, origins: []string{"proxy-same-origin"}, fetchSite: "same-origin", wantStatus: 200, wantCalls: 1},
		{name: "reverse proxy rewritten Host rejected", method: http.MethodPost, origins: []string{"https://pwa.example"}, fetchSite: "same-origin", requestHost: "backend.internal", wantStatus: 403},
		{name: "reverse proxy external Origin allowlisted", method: http.MethodPost, origins: []string{"https://pwa.example"}, fetchSite: "same-origin", requestHost: "backend.internal", allowed: []string{"https://pwa.example"}, wantStatus: 200, wantCalls: 1, wantACAO: "https://pwa.example"},
		{name: "no Origin client POST", method: http.MethodPost, wantStatus: 200, wantCalls: 1},
		{name: "no Origin cross-site POST", method: http.MethodPost, fetchSite: "cross-site", wantStatus: 403},
		{name: "evil GET remains safe", method: http.MethodGet, origins: []string{"https://evil.example"}, allowed: []string{"https://localhost"}, wantStatus: 200, wantCalls: 1},
		{name: "preflight remains 204", method: http.MethodOptions, origins: []string{"https://localhost"}, allowed: []string{"https://localhost"}, wantStatus: 204, wantACAO: "https://localhost"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r := gin.New()
			r.Use(UnsafeRequestOriginMiddleware(tc.allowed))
			if len(tc.allowed) > 0 {
				r.Use(CORSMiddleware(tc.allowed))
			}
			r.Any("/test", func(c *gin.Context) {
				calls++
				c.Status(http.StatusOK)
			})
			ts := httptest.NewServer(r)
			t.Cleanup(ts.Close)
			req, _ := http.NewRequest(tc.method, ts.URL+"/test", nil)
			if tc.requestHost != "" {
				req.Host = tc.requestHost
			}
			for _, origin := range tc.origins {
				if origin == "same-origin" {
					origin = ts.URL
				} else if origin == "proxy-same-origin" {
					origin = strings.Replace(ts.URL, "http://", "https://", 1)
				}
				req.Header.Add("Origin", origin)
			}
			if tc.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.wantStatus || calls != tc.wantCalls {
				t.Fatalf("status/calls want %d/%d got %d/%d", tc.wantStatus, tc.wantCalls, resp.StatusCode, calls)
			}
			if got := resp.Header.Get("Access-Control-Allow-Origin"); got != tc.wantACAO {
				t.Fatalf("ACAO want %q got %q", tc.wantACAO, got)
			}
			if got := resp.Header.Get("Vary"); !strings.Contains(got, "Origin") || !strings.Contains(got, "Sec-Fetch-Site") {
				t.Fatalf("Vary 应包含 Origin 和 Sec-Fetch-Site，got %q", got)
			}
		})
	}
}

// TestWebSocketOriginPatterns 验证 WebSocket GET 仍由独立 OriginPatterns 处理：
// 明确白名单来源可升级，非白名单来源在握手阶段拒绝。
func TestWebSocketOriginPatterns(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	_, handler := NewWithServer(Deps{
		Store:              st,
		Auth:               auth.New("admin", string(sharedCORSTestHash)),
		FPS:                30,
		SessionLocker:      session.New(),
		WS:                 wshub.New(),
		CORSAllowedOrigins: []string{"https://localhost"},
	})
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	loginResp, err := client.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatal(err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login want 200 got %d", loginResp.StatusCode)
	}
	projectResp, err := client.Post(ts.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"P"}`))
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatal(err)
	}
	projectResp.Body.Close()
	if projectResp.StatusCode != http.StatusCreated {
		t.Fatalf("create project want 201 got %d", projectResp.StatusCode)
	}

	cookieHeader := ""
	for _, cookie := range jar.Cookies(projectResp.Request.URL) {
		if cookieHeader != "" {
			cookieHeader += "; "
		}
		cookieHeader += cookie.Name + "=" + cookie.Value
	}
	wsURL := strings.Replace(ts.URL, "http://", "ws://", 1) + "/ws/progress?project_id=" + strconv.FormatInt(project.ID, 10)

	allowedHeader := http.Header{"Origin": []string{"https://localhost"}, "Cookie": []string{cookieHeader}}
	conn, resp, err := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{HTTPHeader: allowedHeader})
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatalf("allowlisted WebSocket handshake failed: %v", err)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")

	evilHeader := http.Header{"Origin": []string{"https://evil.example"}, "Cookie": []string{cookieHeader}}
	conn, resp, err = websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{HTTPHeader: evilHeader})
	if conn != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}
	if err == nil {
		t.Fatal("non-allowlisted WebSocket Origin should be rejected")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatalf("evil WebSocket handshake want 403, response=%v err=%v", resp, err)
	}
	resp.Body.Close()
}

// TestCORSMiddlewareHandlesPreflight 验证 OPTIONS 预检返回 204 + 正确头 + 后续 handler 未调用 (P0-4 修复)。
func TestCORSMiddlewareHandlesPreflight(t *testing.T) {
	handlerCalled := 0
	r := gin.New()
	r.Use(CORSMiddleware([]string{"https://localhost"}))
	r.GET("/test", func(c *gin.Context) {
		handlerCalled++
		c.Status(http.StatusOK)
	})
	ts := httptest.NewServer(r)
	t.Cleanup(ts.Close)

	req, _ := http.NewRequest("OPTIONS", ts.URL+"/test", nil)
	req.Header.Set("Origin", "https://localhost")
	req.Header.Set("Access-Control-Request-Method", "GET")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("expected 204, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://localhost" {
		t.Errorf("expected Access-Control-Allow-Origin=https://localhost, got %q", got)
	}
	if handlerCalled != 0 {
		t.Errorf("expected handler not called on preflight, called %d times", handlerCalled)
	}
}

// TestCORSMiddlewareCredentialsTrue 验证 Access-Control-Allow-Credentials=true。
func TestCORSMiddlewareCredentialsTrue(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://localhost")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("expected Access-Control-Allow-Credentials=true, got %q", got)
	}
}

// TestCORSMiddlewareAddsVaryOrigin 验证所有响应含 Vary: Origin (P1-2 修复)。
func TestCORSMiddlewareAddsVaryOrigin(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://localhost")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Vary"); !strings.Contains(got, "Origin") {
		t.Errorf("expected Vary to contain Origin, got %q", got)
	}
}

// TestCORSMiddlewareRejectsNullOrigin 验证 Origin: null 不回显 (P2-4 修复)。
func TestCORSMiddlewareRejectsNullOrigin(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("GET", ts.URL+"/health", nil)
	req.Header.Set("Origin", "null")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Origin for null origin, got %q", got)
	}
}

// TestCORSPreflightBypassesAuth 集成测试：OPTIONS /api/projects 返回 204 而非 401 (P1-5 修复)。
func TestCORSPreflightBypassesAuth(t *testing.T) {
	ts := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	req, _ := http.NewRequest("OPTIONS", ts.URL+"/api/projects", nil)
	req.Header.Set("Origin", "https://localhost")
	req.Header.Set("Access-Control-Request-Method", "GET")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("expected 204 (preflight bypasses auth), got %d", resp.StatusCode)
	}
}

// TestSetAuthCookieSameSiteLax 验证 cookie_samesite=lax 设置 Lax 模式 + Secure=false (P0-1 修复)。
func TestSetAuthCookieSameSiteLax(t *testing.T) {
	r := gin.New()
	r.GET("/test", func(c *gin.Context) {
		setAuthCookie(c, "test", "value", 3600, "lax")
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)
	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "SameSite=Lax") {
		t.Errorf("expected SameSite=Lax, got %q", setCookie)
	}
	if strings.Contains(setCookie, "Secure") {
		t.Errorf("expected no Secure flag for lax, got %q", setCookie)
	}
}

// TestSetAuthCookieSameSiteNone 验证 cookie_samesite=none 设置 None 模式 + Secure=true (P0-1 修复)。
func TestSetAuthCookieSameSiteNone(t *testing.T) {
	r := gin.New()
	r.GET("/test", func(c *gin.Context) {
		setAuthCookie(c, "test", "value", 3600, "none")
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)
	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "SameSite=None") {
		t.Errorf("expected SameSite=None, got %q", setCookie)
	}
	if !strings.Contains(setCookie, "Secure") {
		t.Errorf("expected Secure flag for none, got %q", setCookie)
	}
}

// TestSetAuthCookieSameSiteStrict 验证 cookie_samesite=strict 设置 Strict 模式 + Secure=false。
func TestSetAuthCookieSameSiteStrict(t *testing.T) {
	r := gin.New()
	r.GET("/test", func(c *gin.Context) {
		setAuthCookie(c, "test", "value", 3600, "strict")
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)
	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "SameSite=Strict") {
		t.Errorf("expected SameSite=Strict, got %q", setCookie)
	}
	if strings.Contains(setCookie, "Secure") {
		t.Errorf("expected no Secure flag for strict, got %q", setCookie)
	}
}

// 审核 P1 测试修复：多 origin 配置时只回显匹配的一个，不回显 * 或第一个
func TestCORSMiddlewareMultipleOriginsEchoesMatchedOnly(t *testing.T) {
	s := newCORSTestServer(t, []string{"https://a.com", "https://b.com"}, "lax")
	defer s.Close()

	req, _ := http.NewRequest("GET", s.URL+"/health", nil)
	req.Header.Set("Origin", "https://b.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	got := resp.Header.Get("Access-Control-Allow-Origin")
	if got != "https://b.com" {
		t.Fatalf("expected Access-Control-Allow-Origin=https://b.com, got %q", got)
	}
	// 确保不回显其他 origin
	if got == "https://a.com" || got == "*" {
		t.Fatalf("should not echo a.com or *, got %q", got)
	}
}

func TestCORSMiddlewareMultipleOriginsRejectsUnmatched(t *testing.T) {
	s := newCORSTestServer(t, []string{"https://a.com", "https://b.com"}, "lax")
	defer s.Close()

	req, _ := http.NewRequest("GET", s.URL+"/health", nil)
	req.Header.Set("Origin", "https://evil.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("should not echo unmatched origin, got %q", got)
	}
}

// 审核 P1 测试修复：login 端到端设置正确 SameSite
func TestLoginSetsCookieWithConfiguredSameSiteNone(t *testing.T) {
	s := newCORSTestServer(t, []string{"https://localhost"}, "none")
	defer s.Close()

	body := `{"username":"admin","password":"pw"}`
	resp, err := http.Post(s.URL+"/api/login", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// 检查 Set-Cookie 头含 SameSite=None; Secure
	cookies := resp.Header.Get("Set-Cookie")
	if !strings.Contains(cookies, "SameSite=None") {
		t.Fatalf("expected Set-Cookie to contain SameSite=None, got: %s", cookies)
	}
	if !strings.Contains(cookies, "Secure") {
		t.Fatalf("expected Set-Cookie to contain Secure (SameSite=none 联动), got: %s", cookies)
	}
}

func TestLogoutClearsAuthCookieWithSameSite(t *testing.T) {
	s := newCORSTestServer(t, []string{"https://localhost"}, "lax")
	defer s.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. login
	body := `{"username":"admin","password":"pw"}`
	resp, err := client.Post(s.URL+"/api/login", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// 2. logout
	resp2, err := client.Post(s.URL+"/api/logout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	// 检查 logout 响应的 Set-Cookie 含 Max-Age=0（清除 cookie）+ SameSite=Lax
	setCookie := resp2.Header.Get("Set-Cookie")
	if !strings.Contains(setCookie, "Max-Age=0") && !strings.Contains(setCookie, "expires=") {
		// Go 标准库 maxAge<0 时写 Max-Age=0，部分版本可能用 expires=过去时间
		t.Fatalf("expected Set-Cookie to clear (Max-Age=0 or expires), got: %s", setCookie)
	}
	if !strings.Contains(strings.ToLower(setCookie), "samesite=lax") {
		t.Fatalf("expected Set-Cookie to contain SameSite=Lax (复用 setAuthCookie), got: %s", setCookie)
	}
}
