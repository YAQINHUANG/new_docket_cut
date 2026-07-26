package api

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
)

// v5.36 S-5-后续-1: CSP nonce 后端注入
//
// v5.35 S-5 在 index.html 内联 script 添加了 nonce="csp-nonce-placeholder" 占位符，
// 但后端使用 http.FileServer 静态服务 index.html，无法 per-request 注入真实 nonce。
//
// 本文件实现 CSPNonceInjector：拦截 GET / 和 GET /index.html，
// 读取预加载的 index.html 模板 + 字符串替换占位符为 per-request 随机 nonce +
// 设置 Content-Security-Policy 头部。其他路径透传到 next handler（StaticCacheControl + FileServer）。
//
// 安全性：
// - nonce 使用 crypto/rand 生成 16 字节（128 位熵），base64 编码后 22 字符
// - 每次请求生成新 nonce，符合 CSP3 规范要求
// - nonce 不复用、不缓存
//
// 兼容性：
// - 不破坏 SPA 静态资源路由：/assets/* /favicon.svg 等仍走 next handler
// - 不破坏 SPA 客户端路由：server 仍只拦截 / 和 /index.html，其他路径走 FileServer（与 v5.35 行为一致）
// - CSP 头部允许 'self' + 'nonce-XXX' + 必要的 unsafe-inline（React 内联 style）+ blob:/data:（canvas/视频帧）

// cspNoncePlaceholder 是 index.html 中预埋的 nonce 占位符（v5.35 S-5 引入）
const cspNoncePlaceholder = `nonce="csp-nonce-placeholder"`

// cspNonceBytes 是 nonce 的字节长度（128 位熵，CSP3 推荐值）
const cspNonceBytes = 16

// cspHeaderTemplate 是 CSP 头部模板，%s 替换为 per-request nonce
// - default-src 'self': 默认只允许同源
// - script-src 'self' 'nonce-%s': 外部脚本同源，内联脚本需匹配 nonce
// - style-src 'self' 'unsafe-inline': React 内联 style 需要（无 inline style 注入风险，因不渲染用户输入 HTML）
// - img-src 'self' data: blob:: canvas/视频帧用 blob URL
// - media-src 'self' blob:: 视频播放用 blob URL
// - font-src 'self' data:: 字体文件
// - connect-src 'self' ws: wss:: API + WebSocket（CSP 不控制 ws://，但 connect-src 控制 fetch/XHR）
// - manifest-src 'self': PWA manifest
// - object-src 'none': 无插件
// - base-uri 'self': 禁止 base 注入
// - form-action 'self': 表单提交同源
const cspHeaderTemplate = `default-src 'self'; script-src 'self' 'nonce-%s'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; connect-src 'self' ws: wss:; manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'`

// indexHTMLTemplate 是预加载的 index.html 模板（启动时读取一次，请求时仅做字符串替换）
// 使用 sync.Once 懒加载，避免启动时若 web/dist/index.html 不存在导致 server 启动失败
var (
	indexHTMLTemplateOnce sync.Once
	indexHTMLTemplateStr  string
	indexHTMLTemplateErr  error
)

// loadIndexHTMLTemplate 懒加载 web/dist/index.html 模板（首次调用时读取，后续缓存）
// 路径 path 通常为 "web/dist/index.html"（与 cmd/server/main.go 中 http.Dir 一致）
func loadIndexHTMLTemplate(path string) (string, error) {
	indexHTMLTemplateOnce.Do(func() {
		b, err := os.ReadFile(path)
		if err != nil {
			indexHTMLTemplateErr = fmt.Errorf("CSPNonceInjector: 读取 %s 失败: %w", path, err)
			return
		}
		tmpl := string(b)
		if !strings.Contains(tmpl, cspNoncePlaceholder) {
			indexHTMLTemplateErr = fmt.Errorf("CSPNonceInjector: %s 不含 nonce 占位符 %q", path, cspNoncePlaceholder)
			return
		}
		indexHTMLTemplateStr = tmpl
	})
	return indexHTMLTemplateStr, indexHTMLTemplateErr
}

// ResetIndexHTMLTemplateForTest 重置懒加载缓存，仅供测试使用
// 测试需要用不同路径的 index.html 模板时调用
func ResetIndexHTMLTemplateForTest() {
	indexHTMLTemplateOnce = sync.Once{}
	indexHTMLTemplateStr = ""
	indexHTMLTemplateErr = nil
}

// generateNonce 生成 per-request 随机 nonce（base64 编码，128 位熵）
func generateNonce() (string, error) {
	b := make([]byte, cspNonceBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("CSPNonceInjector: 生成 nonce 失败: %w", err)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// CSPNonceInjector 包装静态文件处理器，对 / 和 /index.html 注入 per-request nonce + CSP 头部
// 其他路径透传到 next handler（典型为 StaticCacheControl(FileServer)）
//
// 用法：mux.Handle("/", api.CSPNonceInjector(api.StaticCacheControl(http.FileServer(http.Dir("web/dist")))))
//
// indexHTMLPath 参数：index.html 在磁盘上的实际路径（如 "web/dist/index.html"）
func CSPNonceInjector(indexHTMLPath string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 仅拦截 GET / 和 GET /index.html
		if r.Method != http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			next.ServeHTTP(w, r)
			return
		}

		// 懒加载 index.html 模板
		tmpl, err := loadIndexHTMLTemplate(indexHTMLPath)
		if err != nil {
			log.Printf("ERROR [CSPNonceInjector]: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// 生成 per-request nonce
		nonce, err := generateNonce()
		if err != nil {
			log.Printf("ERROR [CSPNonceInjector]: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// 字符串替换占位符为真实 nonce
		body := strings.ReplaceAll(tmpl, cspNoncePlaceholder, fmt.Sprintf(`nonce="%s"`, nonce))

		// 设置头部
		w.Header().Set("Content-Security-Policy", fmt.Sprintf(cspHeaderTemplate, nonce))
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
}
