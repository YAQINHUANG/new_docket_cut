package api

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var (
	clientErrorURLPattern         = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]{1,15}://[^\s"'<>]+`)
	clientErrorWindowsPathPattern = regexp.MustCompile(`(?i)(?:[A-Z]:[\\/](?:[^\\/\r\n"'<>:]+[\\/])*[^\\/\r\n"'<>:]+|\\\\[^\\/\r\n"'<>:]+(?:[\\/][^\\/\r\n"'<>:]+)+)`)
	clientErrorPosixPathPattern   = regexp.MustCompile(`(^|[^A-Za-z0-9_:])/(?:[^/\r\n"'<>:]+/)*[^/\r\n"'<>:]+`)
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

// sanitizeClientError 删除返回给已认证客户端的错误详情中的路径和内部 URL。
// 服务端日志仍记录原始错误；此函数只保护 API/UI 的 last_error 字段，避免泄露宿主机、NAS
// 共享路径或内部服务地址，同时保留诸如 permission denied、codec 等诊断关键词。
func sanitizeClientError(message string) string {
	if message == "" {
		return ""
	}
	redacted := clientErrorURLPattern.ReplaceAllString(message, "<redacted-url>")
	redacted = clientErrorWindowsPathPattern.ReplaceAllString(redacted, "<redacted-path>")
	return clientErrorPosixPathPattern.ReplaceAllString(redacted, "$1<redacted-path>")
}

// pathInAllowedDirs 判断路径是否落在 dataDir 或 externalDirs 任一目录之内（v5.13 P2-2）。
// 纯函数版本：与 server.pathInAllowedDirs method 语义一致，供非 method 场景（如 cleanupSourceFiles 闭包）使用。
// 修复前：cleanupSourceFiles 内 isPathInAnyDir 闭包重复实现 DataDir || ExternalStorageDirs 校验逻辑，
// 未来扩展新写操作时易遗漏；修复后统一调用本函数。
//
// 语义：
//   - 空 path 返回 true（兼容无路径场景）
//   - 空 dataDir 且空 externalDirs 返回 true（兼容单测场景）
//   - 路径在任一允许目录内（DataDir 或 ExternalStorageDirs 之一）→ 返回 true
//   - 路径在所有允许目录外 → 返回 false
//   - 符号链接解析后超出允许目录 → 返回 false（与 isPathWithinDir 一致）
func pathInAllowedDirs(p string, dataDir string, externalDirs []string) bool {
	if p == "" {
		return true
	}
	// dataDir 校验
	if dataDir != "" {
		dataAbs, err := filepath.Abs(dataDir)
		if err == nil {
			fileAbs, ferr := filepath.Abs(p)
			if ferr == nil && isPathWithinDir(fileAbs, dataAbs) {
				return true
			}
		}
	}
	// externalDirs 校验
	for _, dir := range externalDirs {
		if dir == "" {
			continue
		}
		dirAbs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		fileAbs, ferr := filepath.Abs(p)
		if ferr != nil {
			continue
		}
		if isPathWithinDir(fileAbs, dirAbs) {
			return true
		}
	}
	// 兼容：dataDir 与 externalDirs 均未配置时返回 true（单测场景）
	if dataDir == "" && len(externalDirs) == 0 {
		return true
	}
	return false
}

// pathInExternalDirsOnly 判断路径是否落在 externalDirs 任一目录之内（v5.13 P2-2）。
// 与 pathInAllowedDirs 区别：本函数不校验 DataDir，仅校验 ExternalStorageDirs。
// 用于 storageTransferHandler 中 target_dir 必须在 ExternalStorageDirs 白名单内的场景
// （转移目标必须显式在白名单内且不在 DataDir 内，是 OR 关系之外的独立校验）。
//
// 语义：
//   - 空 path 返回 true（兼容无路径场景）
//   - 空 externalDirs 返回 false（白名单未配置时拒绝所有路径）
//   - 路径在 externalDirs 任一目录内 → 返回 true
//   - 路径在 externalDirs 之外（含 DataDir 内的路径） → 返回 false
func pathInExternalDirsOnly(p string, externalDirs []string) bool {
	if p == "" {
		return true
	}
	if len(externalDirs) == 0 {
		return false
	}
	fileAbs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	for _, dir := range externalDirs {
		if dir == "" {
			continue
		}
		dirAbs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if isPathWithinDir(fileAbs, dirAbs) {
			return true
		}
	}
	return false
}

// shouldFallbackToCopy 判断 os.Rename 失败后是否应回退 copy+delete（v5.13 P2-3）。
// 仅跨设备错误 (EXDEV) 时返回 true；其他错误（权限不足/目标已存在/磁盘满等）返回 false。
//
// 修复前：storageTransferHandler 在 os.Rename 失败时无条件 fallback copyFile，
// 权限错误时 copy 也会失败，浪费 IO 与日志噪声。
// 修复后：仅 EXDEV 时 fallback；其他错误直接 appendFailed，日志仅 1 行 rename failed。
//
// 跨平台：syscall.EXDEV 在 Linux/macOS/Windows 下均为跨设备错误码（Windows 下 Go 标准库
// 将 ERROR_NOT_SAME_DEVICE 映射为 syscall.EXDEV），errors.Is 支持解包 wrapped error 与 os.LinkError。
func shouldFallbackToCopy(renameErr error) bool {
	if renameErr == nil {
		return false
	}
	return errors.Is(renameErr, syscall.EXDEV)
}

func exclusiveRenameUnavailable(err error) bool {
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EOPNOTSUPP)
}
