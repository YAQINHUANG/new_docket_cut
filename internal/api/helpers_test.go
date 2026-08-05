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

// TestSanitizeClientErrorRedactsSensitiveLocations 验证错误详情返回客户端前会脱敏路径和 URL，
// 但保留可帮助用户判断故障类型的通用错误文本。
func TestSanitizeClientErrorRedactsSensitiveLocations(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		secret string
		keep   string
	}{
		{name: "windows path", input: `open C:\secret\video.mp4: access denied`, secret: `C:\secret\video.mp4`, keep: "access denied"},
		{name: "unc path", input: `open \\as01\share\video.mp4: permission denied`, secret: `\\as01\share\video.mp4`, keep: "permission denied"},
		{name: "posix path", input: "open /srv/media/video.mp4: no space left", secret: "/srv/media/video.mp4", keep: "no space left"},
		{name: "internal url", input: "POST https://nas.internal:8443/api/token?secret=abc failed", secret: "https://nas.internal:8443/api/token?secret=abc", keep: "POST"},
		{name: "smb url", input: "read smb://nas.internal/share/video.mp4: timeout", secret: "smb://nas.internal/share/video.mp4", keep: "timeout"},
		{name: "file url", input: "read file://nas.internal/share/video.mp4: timeout", secret: "file://nas.internal/share/video.mp4", keep: "timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeClientError(tc.input)
			if strings.Contains(got, tc.secret) {
				t.Fatalf("sanitized error still contains sensitive value %q: %q", tc.secret, got)
			}
			if !strings.Contains(got, tc.keep) {
				t.Fatalf("sanitized error lost useful detail %q: %q", tc.keep, got)
			}
		})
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

// TestPathInAllowedDirs v5.13 P2-2: 表驱动测试覆盖纯函数 pathInAllowedDirs 的所有边界场景。
// 修复前：pathInAllowedDirs 仅作为 server method 存在，cleanupSourceFiles 等非 method 场景需复制实现。
// 修复后：提取为 helpers.go 纯函数，server method 委托调用，cleanupSourceFiles 直接使用纯函数。
func TestPathInAllowedDirs(t *testing.T) {
	dataDir := t.TempDir()
	extDir1 := t.TempDir()
	extDir2 := t.TempDir()
	outside := t.TempDir() // 与所有允许目录平级但位于其外

	// 符号链接到 dataDir 外的目录（指向 outside）
	linkToOutside := filepath.Join(dataDir, "evil-link")
	if err := os.Symlink(outside, linkToOutside); err != nil {
		t.Skipf("symlink creation unsupported in this environment: %v", err)
	}
	// 符号链接到 ExternalStorageDirs 内的目录（指向 extDir1 内部子目录）
	linkToExt := filepath.Join(dataDir, "ext-link")
	if err := os.Symlink(extDir1, linkToExt); err != nil {
		t.Skipf("symlink creation unsupported in this environment: %v", err)
	}

	cases := []struct {
		name         string
		path         string
		dataDir      string
		externalDirs []string
		want         bool
	}{
		{
			name:    "path_in_dataDir",
			path:    filepath.Join(dataDir, "proxy", "1.mp4"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: true,
		},
		{
			name:    "path_in_external_dir_1",
			path:    filepath.Join(extDir1, "proxy", "1.mp4"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: true,
		},
		{
			name:    "path_in_external_dir_2",
			path:    filepath.Join(extDir2, "strip", "2.jpg"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: true,
		},
		{
			name:    "path_outside_all_dirs",
			path:    filepath.Join(outside, "secret.mp4"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: false,
		},
		{
			name:    "empty_external_dirs_path_in_dataDir",
			path:    filepath.Join(dataDir, "x.mp4"),
			dataDir: dataDir, externalDirs: []string{},
			want: true,
		},
		{
			name:    "empty_external_dirs_path_outside_dataDir",
			path:    filepath.Join(outside, "x.mp4"),
			dataDir: dataDir, externalDirs: []string{},
			want: false,
		},
		{
			name:    "empty_path_returns_true",
			path:    "",
			dataDir: dataDir, externalDirs: []string{extDir1},
			want: true,
		},
		{
			name:    "empty_dataDir_and_empty_external_dirs_returns_true",
			path:    "/some/arbitrary/path",
			dataDir: "", externalDirs: []string{},
			want: true,
		},
		{
			name:    "dataDir_prefix_collision_rejected",
			path:    filepath.Join(filepath.Dir(dataDir), filepath.Base(dataDir)+"evil", "x.mp4"),
			dataDir: dataDir, externalDirs: []string{},
			want: false,
		},
		{
			name:    "symlink_to_outside_rejected",
			path:    filepath.Join(linkToOutside, "secret.txt"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: false,
		},
		{
			name:    "symlink_to_external_dir_accepted",
			path:    filepath.Join(linkToExt, "proxy", "1.mp4"),
			dataDir: dataDir, externalDirs: []string{extDir1, extDir2},
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pathInAllowedDirs(tc.path, tc.dataDir, tc.externalDirs)
			if got != tc.want {
				t.Errorf("pathInAllowedDirs(%q, dataDir=%q, ext=%v) = %v, want %v",
					tc.path, tc.dataDir, tc.externalDirs, got, tc.want)
			}
		})
	}
}

// TestPathInExternalDirsOnly v5.13 P2-2: 纯函数 pathInExternalDirsOnly 仅校验 ExternalStorageDirs（不含 DataDir）。
// 用于 storageTransferHandler 中 target_dir 必须在 ExternalStorageDirs 白名单内的场景
// （不与 pathInAllowedDirs 的 OR 语义混淆，因为转移目标必须显式在白名单内且不在 DataDir 内）。
func TestPathInExternalDirsOnly(t *testing.T) {
	dataDir := t.TempDir()
	extDir := t.TempDir()
	outside := t.TempDir()

	cases := []struct {
		name         string
		path         string
		externalDirs []string
		want         bool
	}{
		{name: "in_external_dir", path: filepath.Join(extDir, "1.mp4"), externalDirs: []string{extDir}, want: true},
		{name: "in_dataDir_not_external", path: filepath.Join(dataDir, "1.mp4"), externalDirs: []string{extDir}, want: false},
		{name: "outside_all", path: filepath.Join(outside, "1.mp4"), externalDirs: []string{extDir}, want: false},
		{name: "empty_external_dirs", path: "/anywhere", externalDirs: []string{}, want: false},
		{name: "empty_path", path: "", externalDirs: []string{extDir}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pathInExternalDirsOnly(tc.path, tc.externalDirs)
			if got != tc.want {
				t.Errorf("pathInExternalDirsOnly(%q, ext=%v) = %v, want %v",
					tc.path, tc.externalDirs, got, tc.want)
			}
		})
	}
}
