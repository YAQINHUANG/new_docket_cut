package api

import (
	"log"
	"os"
	"strings"
)

// httpError 用于 WithLock 回调内传递 HTTP 级别的错误（如 400/404），
// 区别于 WithLock 返回的 500 级别 DB 错误（v3.8 P2-6 引入）
type httpError struct {
	code int
	msg  string
}

func ensureDir(d string) error { return os.MkdirAll(d, 0o755) }

func startsWithDotDot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// logInternalError 记录完整错误到服务端日志，返回不含内部路径的通用消息。
// 用于 500 级别错误响应，避免泄露内部路径/结构给客户端（v4.0 P2-ERR-1）。
func logInternalError(context string, err error) string {
	log.Printf("ERROR [%s]: %v", context, err)
	return "internal error"
}
