package api

import (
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
