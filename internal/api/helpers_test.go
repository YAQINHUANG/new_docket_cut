package api

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLogInternalErrorReturnsGenericMessage v4.6：500 响应不得回传内部 err.Error()。
func TestLogInternalErrorReturnsGenericMessage(t *testing.T) {
	msg := logInternalError("test context", errors.New(`open /secret/path/db.sqlite: access denied`))
	if msg != "internal error" {
		t.Fatalf("want %q got %q", "internal error", msg)
	}
	if strings.Contains(msg, "/secret") || strings.Contains(msg, "access denied") {
		t.Fatalf("message must not leak internal detail: %q", msg)
	}
}

// TestNoInternalServerErrorLeaksErrError v4.6：api.go 中 500 响应不得直接使用 err.Error()。
// 允许 400 领域错误继续回传 err.Error()；静态扫描防回归。
func TestNoInternalServerErrorLeaksErrError(t *testing.T) {
	src, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatalf("read api.go: %v", err)
	}
	re := regexp.MustCompile(`(?m)c\.JSON\(\s*(?:http\.StatusInternalServerError|500)\s*,\s*gin\.H\{"error":\s*\w+\.Error\(\)`)
	if loc := re.FindIndex(src); loc != nil {
		snippet := string(src[loc[0]:min(loc[1]+40, len(src))])
		t.Fatalf("500 response still leaks *.Error(): %s", snippet)
	}
}

// TestEnsureDir 验证 ensureDir 在正常路径下创建目录（characterization）
func TestEnsureDir(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "subdir", "nested")
	if err := ensureDir(dir); err != nil {
		t.Fatalf("ensureDir on valid path failed: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("ensureDir did not create dir: stat err=%v isDir=%v", err, info != nil && info.IsDir())
	}
}

// TestEnsureDirFailsOnInvalidPath 验证 ensureDir 在路径组件为文件时返回 error（跨平台可移植）
// 切片83：为 api.go 中 ensureDir 调用方错误检查提供单元测试基础
func TestEnsureDirFailsOnInvalidPath(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: write file: %v", err)
	}
	// 尝试在文件下创建子目录应失败（MkdirAll 遇到非目录路径组件返回 ENOTDIR）
	err := ensureDir(filepath.Join(file, "subdir"))
	if err == nil {
		t.Fatal("ensureDir should fail when path component is a file, got nil")
	}
}

// TestStartsWithDotDot 验证路径穿越检测（helpers.go 之前无测试覆盖）
func TestStartsWithDotDot(t *testing.T) {
	// 使用 os.PathSeparator 构造 OS 原生路径，保证跨平台一致
	sep := string(os.PathSeparator)
	cases := []struct {
		in   string
		want bool
	}{
		{"..", true},
		{".." + sep + "x", true}, // OS 原生分隔符
		{".", false},
		{filepath.Join("x", ".."), false},
		{filepath.Join("x", "y"), false},
		{"", false},
		{"...", false},
	}
	for _, c := range cases {
		if got := startsWithDotDot(c.in); got != c.want {
			t.Errorf("startsWithDotDot(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestIsPathWithinDirSymlink 验证 review-v3.0 F3：media_root 内的软链接指向目录外时，
// isPathWithinDir 必须返回 false(符号链接越界穿越被拦截)。
// 软链接创建在 Windows 需管理员/开发者模式，受限时跳过(与既有 t.Skip 模式一致)。
func TestIsPathWithinDirSymlink(t *testing.T) {
	dataDir := t.TempDir()
	outside := t.TempDir() // 与 dataDir 平级但位于其外
	link := filepath.Join(dataDir, "evil-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink creation unsupported in this environment: %v", err)
	}
	// 软链接内部的文件不应被判为在 dataDir 内
	if isPathWithinDir(filepath.Join(link, "secret.txt"), dataDir) {
		t.Errorf("symlinked-outside path should NOT be within dataDir")
	}
	// 正常位于 dataDir 内的文件应判定为在内
	if !isPathWithinDir(filepath.Join(dataDir, "ok.txt"), dataDir) {
		t.Errorf("normal inside path should be within dataDir")
	}
	// 边界：dataDir 自身应判定为在内
	if !isPathWithinDir(dataDir, dataDir) {
		t.Errorf("dataDir itself should be within dataDir")
	}
}
