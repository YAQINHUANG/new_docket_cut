package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// v5.36 S-5-后续-1: CSP nonce 后端注入测试
// 验证 CSPNonceInjector 拦截 / 和 /index.html、注入真实 nonce、设置 CSP 头部

// setupCSPTestEnv 创建临时 web/dist 目录 + index.html 模板
// 返回 indexHTMLPath 与 cleanup 函数；测试自行创建 next handler
func setupCSPTestEnv(t *testing.T, template string) (string, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	distDir := filepath.Join(tmpDir, "web", "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatalf("mkdir dist: %v", err)
	}
	indexHTMLPath := filepath.Join(distDir, "index.html")
	if err := os.WriteFile(indexHTMLPath, []byte(template), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	// 重置懒加载缓存（确保用新模板）
	ResetIndexHTMLTemplateForTest()

	cleanup := func() {
		ResetIndexHTMLTemplateForTest()
	}
	return indexHTMLPath, cleanup
}

// makeCountingNext 返回一个 next handler 与调用计数指针
func makeCountingNext() (*int, http.Handler) {
	called := 0
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("from-next"))
	})
	return &called, h
}

// TestCSPNonceInjector_ReplacesPlaceholderForRoot 验证 / 路径注入真实 nonce
func TestCSPNonceInjector_ReplacesPlaceholderForRoot(t *testing.T) {
	template := `<!doctype html><html><head>
<script nonce="csp-nonce-placeholder">FOUC</script>
</head><body><script type="module" src="/src/main.tsx"></script>
<script nonce="csp-nonce-placeholder">SW</script>
</body></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	// 占位符必须被替换（响应中不应再出现 csp-nonce-placeholder）
	if strings.Contains(body, "csp-nonce-placeholder") {
		t.Errorf("响应仍含占位符 csp-nonce-placeholder\nbody: %s", body)
	}
	// 必须有 2 个真实 nonce 属性（与模板中 2 个内联 script 对应）
	re := regexp.MustCompile(`nonce="([A-Za-z0-9+/=]+)"`)
	matches := re.FindAllStringSubmatch(body, -1)
	if len(matches) != 2 {
		t.Fatalf("nonce 属性数 = %d, want 2\nbody: %s", len(matches), body)
	}
	// 两个 nonce 应相同（同一次请求的 nonce 应一致应用于所有占位符）
	if matches[0][1] != matches[1][1] {
		t.Errorf("同次请求 nonce 不一致: %q vs %q", matches[0][1], matches[1][1])
	}
	// nonce 应为 base64 编码 16 字节（22 字符）
	nonce := matches[0][1]
	if len(nonce) < 22 {
		t.Errorf("nonce 长度 = %d, want ≥22 (16 bytes base64)", len(nonce))
	}
}

// TestCSPNonceInjector_SetsCSPHeaderWithNonce 验证 CSP 头部含 nonce
func TestCSPNonceInjector_SetsCSPHeaderWithNonce(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("缺少 Content-Security-Policy 头部")
	}
	// CSP 应含 'nonce-XXX'，且 XXX 应为非空 base64
	re := regexp.MustCompile(`'nonce-([A-Za-z0-9+/=]+)'`)
	m := re.FindStringSubmatch(csp)
	if m == nil {
		t.Fatalf("CSP 头部不含 'nonce-XXX': %q", csp)
	}
	if len(m[1]) < 22 {
		t.Errorf("CSP nonce 长度 = %d, want ≥22", len(m[1]))
	}
	// CSP 必须包含必要 directive
	checks := []string{
		"default-src 'self'",
		"script-src 'self' 'nonce-",
		"object-src 'none'",
		"base-uri 'self'",
	}
	for _, c := range checks {
		if !strings.Contains(csp, c) {
			t.Errorf("CSP 缺少 %q\n完整 CSP: %q", c, csp)
		}
	}
	// nonce 在 body 与 CSP 头部中应一致
	body := rec.Body.String()
	bodyRe := regexp.MustCompile(`nonce="([A-Za-z0-9+/=]+)"`)
	bm := bodyRe.FindStringSubmatch(body)
	if bm == nil {
		t.Fatalf("body 中无 nonce 属性")
	}
	if m[1] != bm[1] {
		t.Errorf("body nonce %q ≠ CSP nonce %q", bm[1], m[1])
	}
}

// TestCSPNonceInjector_NonceUniquePerRequest 验证每次请求 nonce 唯一
func TestCSPNonceInjector_NonceUniquePerRequest(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	seen := make(map[string]bool)
	for i := 0; i < 20; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		csp := rec.Header().Get("Content-Security-Policy")
		re := regexp.MustCompile(`'nonce-([A-Za-z0-9+/=]+)'`)
		m := re.FindStringSubmatch(csp)
		if m == nil {
			t.Fatalf("第 %d 次请求：CSP 无 nonce", i)
		}
		if seen[m[1]] {
			t.Fatalf("第 %d 次请求：nonce %q 重复出现", i, m[1])
		}
		seen[m[1]] = true
	}
	if len(seen) < 20 {
		t.Errorf("唯一 nonce 数 = %d, want 20", len(seen))
	}
}

// TestCSPNonceInjector_IndexHtmlPathAlsoHandled 验证 /index.html 也被拦截
func TestCSPNonceInjector_IndexHtmlPathAlsoHandled(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("/index.html status = %d, want 200", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("/index.html 缺少 CSP 头部")
	}
	if !strings.Contains(csp, "'nonce-") {
		t.Errorf("/index.html CSP 不含 nonce: %q", csp)
	}
}

// TestCSPNonceInjector_OtherPathsPassThrough 验证非 / 路径透传到 next handler
func TestCSPNonceInjector_OtherPathsPassThrough(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	nextCalled, next := makeCountingNext()
	handler := CSPNonceInjector(indexHTMLPath, next)

	// 静态资源路径应透传
	for _, path := range []string{"/assets/main.js", "/favicon.svg", "/manifest.json", "/icon-180.png"} {
		*nextCalled = 0
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if *nextCalled != 1 {
			t.Errorf("path %q: next 调用次数 = %d, want 1", path, *nextCalled)
		}
		if rec.Body.String() != "from-next" {
			t.Errorf("path %q: body = %q, want from-next", path, rec.Body.String())
		}
		// 透传时不应设置 CSP 头部
		if csp := rec.Header().Get("Content-Security-Policy"); csp != "" {
			t.Errorf("path %q: 不应设置 CSP 头部, got %q", path, csp)
		}
	}
}

// TestCSPNonceInjector_PostMethodPassesThrough 验证非 GET 方法透传
func TestCSPNonceInjector_PostMethodPassesThrough(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	nextCalled, next := makeCountingNext()
	handler := CSPNonceInjector(indexHTMLPath, next)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodHead} {
		*nextCalled = 0
		req := httptest.NewRequest(method, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if *nextCalled != 1 {
			t.Errorf("%s /: next 调用次数 = %d, want 1", method, *nextCalled)
		}
	}
}

// TestCSPNonceInjector_NoPlaceholderFails 验证模板不含占位符时返回 500
func TestCSPNonceInjector_NoPlaceholderFails(t *testing.T) {
	template := `<html><script>x</script></html>` // 无占位符
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("无占位符时 status = %d, want 500", rec.Code)
	}
}

// TestCSPNonceInjector_FileNotFound 验证 index.html 不存在时返回 500
func TestCSPNonceInjector_FileNotFound(t *testing.T) {
	ResetIndexHTMLTemplateForTest()
	defer ResetIndexHTMLTemplateForTest()

	// 用不存在的路径
	handler := CSPNonceInjector("/nonexistent/path/index.html", http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("文件不存在时 status = %d, want 500", rec.Code)
	}
}

// TestCSPNonceInjector_SetsCacheControlNoCache 验证 Cache-Control: no-cache
func TestCSPNonceInjector_SetsCacheControlNoCache(t *testing.T) {
	template := `<html><script nonce="csp-nonce-placeholder">x</script></html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	cc := rec.Header().Get("Cache-Control")
	if cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	xcto := rec.Header().Get("X-Content-Type-Options")
	if xcto != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", xcto)
	}
}

// TestCSPNonceInjector_PreservesExternalScriptSrc 验证外部 script 标签不被注入 nonce
func TestCSPNonceInjector_PreservesExternalScriptSrc(t *testing.T) {
	// 模板含 2 个内联 script（占位符）+ 1 个外部 script（有 src，不应注入 nonce）
	template := `<html>
<script nonce="csp-nonce-placeholder">FOUC</script>
<script type="module" src="/src/main.tsx"></script>
<script nonce="csp-nonce-placeholder">SW</script>
</html>`
	indexHTMLPath, cleanup := setupCSPTestEnv(t, template)
	defer cleanup()

	handler := CSPNonceInjector(indexHTMLPath, http.NotFoundHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	// 外部 script 标签不应有 nonce 属性
	if strings.Contains(body, `src="/src/main.tsx" nonce=`) || strings.Contains(body, `nonce="" src="/src/main.tsx"`) {
		t.Errorf("外部 script 被注入了 nonce 属性\nbody: %s", body)
	}
	// 应有 2 个 nonce 属性（仅内联 script）
	re := regexp.MustCompile(`nonce="([A-Za-z0-9+/=]+)"`)
	matches := re.FindAllString(body, -1)
	if len(matches) != 2 {
		t.Errorf("nonce 属性数 = %d, want 2（仅内联 script）\nbody: %s", len(matches), body)
	}
}
