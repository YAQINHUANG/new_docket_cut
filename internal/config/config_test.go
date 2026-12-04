package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func withTestBcrypt(t *testing.T, content string) string {
	t.Helper()
	if !strings.Contains(content, "VALID_TEST_BCRYPT") {
		return content
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("test-fixture"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(content, "VALID_TEST_BCRYPT", string(hash))
}

// writeTestConfig 将 yaml 内容写入临时文件，返回文件路径。
func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestConfigCookieSameSiteDefault 验证 yaml 未设置 cookie_samesite 时默认为 "lax" (P1-2 修复)。
func TestConfigCookieSameSiteDefault(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Auth.CookieSameSite != "lax" {
		t.Errorf("expected default CookieSameSite=lax, got %q", cfg.Auth.CookieSameSite)
	}
}

// TestConfigCookieSameSiteValidation 验证非法值返回错误。
func TestConfigCookieSameSiteValidation(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
  cookie_samesite: "invalid"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid cookie_samesite, got nil")
	}
	if !strings.Contains(err.Error(), "cookie_samesite") {
		t.Errorf("expected error to mention cookie_samesite, got %q", err.Error())
	}
}

// TestConfigCookieSameSiteNoneRequiresOrigins 验证 cookie_samesite=none 时空 origins 返回错误 (P0-4 修复)。
func TestConfigCookieSameSiteNoneRequiresOrigins(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
  cookie_samesite: "none"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for cookie_samesite=none with empty origins, got nil")
	}
	if !strings.Contains(err.Error(), "cors_allowed_origins") {
		t.Errorf("expected error to mention cors_allowed_origins, got %q", err.Error())
	}
}

// 审核 P1 测试修复：禁止 "*" 通配符条目，防止 CORS 与凭据组合滥用
func TestConfigRejectsWildcardOrigin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dir) + `"
  cors_allowed_origins:
    - "*"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for wildcard origin, got nil")
	}
	if !strings.Contains(err.Error(), "cors_allowed_origins") {
		t.Fatalf("expected error to mention cors_allowed_origins, got: %v", err)
	}
}

func TestConfigRejectsNullOriginEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dir) + `"
  cors_allowed_origins:
    - "null"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for null origin, got nil")
	}
}

func TestConfigRejectsEmptyOriginEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dir) + `"
  cors_allowed_origins:
    - ""
    - "https://x.com"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for empty origin entry, got nil")
	}
}

// 审核 P1 测试修复：none + 非空 origins 应通过
func TestConfigCookieSameSiteNoneWithOriginsPasses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dir) + `"
  cors_allowed_origins:
    - "https://x.com"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
  cookie_samesite: "none"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.Auth.CookieSameSite != "none" {
		t.Fatalf("expected CookieSameSite=none, got %q", cfg.Auth.CookieSameSite)
	}
}

func TestConfigCookieSameSiteStrictPasses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dir) + `"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
  cookie_samesite: "strict"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.Auth.CookieSameSite != "strict" {
		t.Fatalf("expected CookieSameSite=strict, got %q", cfg.Auth.CookieSameSite)
	}
}

// TestConfigFiltersInvalidExternalStorageDirs 验证外部目录配置在加载时只保留
// 绝对、非 data/media 根且可在运行时作为白名单使用的目录；非法项不能继续传入 API。
// 不存在的绝对目录保留，以支持 HDD/NAS 在服务启动后再挂载的既有语义。
func TestConfigFiltersInvalidExternalStorageDirs(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	mediaDir := filepath.Join(root, "media")
	validDir := filepath.Join(root, "hdd", "cache")
	childDir := filepath.Join(validDir, "child")
	filePath := filepath.Join(root, "not-a-directory")
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`server:
  addr: ":8080"
  data_dir: %q
  media_roots:
    - %q
  external_storage_dirs:
    - %q
    - %q
    - %q
    - %q
    - "relative/cache"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`, filepath.ToSlash(dataDir), filepath.ToSlash(mediaDir), filepath.ToSlash(validDir), filepath.ToSlash(childDir), filepath.ToSlash(filepath.Join(dataDir, "inside")), filepath.ToSlash(filePath))
	cfg, err := Load(writeTestConfig(t, config))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(cfg.Server.ExternalStorageDirs) != 1 || filepath.Clean(cfg.Server.ExternalStorageDirs[0]) != filepath.Clean(validDir) {
		t.Fatalf("ExternalStorageDirs = %#v, want only %q", cfg.Server.ExternalStorageDirs, validDir)
	}
}

// TestConfigLLMOllamaDualModels 验证 Ollama 计划模型与视觉模型配置可独立读取。
func TestConfigLLMOllamaDualModels(t *testing.T) {
	path := writeTestConfig(t, "server:\n  addr: \":8080\"\n  data_dir: \"./data\"\nauth:\n  username: \"admin\"\n  password_hash: \"VALID_TEST_BCRYPT\"\nllm:\n  provider: \"ollama\"\n  endpoint: \"http://host.docker.internal:11434/api/generate\"\n  model: \"legacy-vision\"\n  plan_model: \"deepseek-r1:1.5b-opt\"\n  vision_model: \"qwen3-vl:4b-opt\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.LLM.PlanModel != "deepseek-r1:1.5b-opt" || cfg.LLM.VisionModel != "qwen3-vl:4b-opt" {
		t.Fatalf("unexpected dual models: %+v", cfg.LLM)
	}
}

// TestConfigLLMOllamaDualModelsRemainOptional 验证旧配置未设置新字段时仍可加载。
func TestConfigLLMOllamaDualModelsRemainOptional(t *testing.T) {
	path := writeTestConfig(t, "server:\n  addr: \":8080\"\n  data_dir: \"./data\"\nauth:\n  username: \"admin\"\n  password_hash: \"VALID_TEST_BCRYPT\"\nllm:\n  provider: \"ollama\"\n  model: \"legacy-vision\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.LLM.PlanModel != "" || cfg.LLM.VisionModel != "" {
		t.Fatalf("new fields must remain empty: %+v", cfg.LLM)
	}
}

// v5.10 存储配额默认值与校验测试

// TestConfigStorageDefaults 验证未配置存储字段时三字段全 0（向后兼容，cleanup 完全禁用）。
// v5.10 P1 修复：仅在显式配置 storage_quota_gb > 0 时才应用默认值与校验，避免现有部署升级即行为变更。
func TestConfigStorageDefaults(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Server.StorageQuotaGB != 0 {
		t.Errorf("expected default StorageQuotaGB=0, got %d", cfg.Server.StorageQuotaGB)
	}
	if cfg.Server.MinFreeGB != 0 {
		t.Errorf("expected default MinFreeGB=0 (cleanup disabled when quota=0), got %d", cfg.Server.MinFreeGB)
	}
	if cfg.Server.CleanupThresholdGB != 0 {
		t.Errorf("expected default CleanupThresholdGB=0 (cleanup disabled when quota=0), got %d", cfg.Server.CleanupThresholdGB)
	}
}

// TestConfigStorageMinFreeMustBeLessThanThreshold 验证 min_free < cleanup_threshold 校验。
// v5.10 P1 修复：需配合 storage_quota_gb > 0 才触发校验（quota=0 时校验整体跳过）。
func TestConfigStorageMinFreeMustBeLessThanThreshold(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  min_free_gb: 10
  cleanup_threshold_gb: 5
  storage_quota_gb: 100
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for min_free >= cleanup_threshold, got nil")
	}
	if !strings.Contains(err.Error(), "min_free_gb") {
		t.Errorf("expected error to mention min_free_gb, got %q", err.Error())
	}
}

// TestConfigStorageThresholdMustBeLessThanQuota 验证 cleanup_threshold < storage_quota 校验。
func TestConfigStorageThresholdMustBeLessThanQuota(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  min_free_gb: 1
  cleanup_threshold_gb: 10
  storage_quota_gb: 5
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for cleanup_threshold >= storage_quota, got nil")
	}
	if !strings.Contains(err.Error(), "cleanup_threshold_gb") {
		t.Errorf("expected error to mention cleanup_threshold_gb, got %q", err.Error())
	}
}

// TestConfigStorageQuotaZeroSkipsQuotaCheck 验证 storage_quota_gb=0 跳过上限校验（向后兼容）。
func TestConfigStorageQuotaZeroSkipsQuotaCheck(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  min_free_gb: 5
  cleanup_threshold_gb: 10
  storage_quota_gb: 0
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error when quota=0, got: %v", err)
	}
	if cfg.Server.StorageQuotaGB != 0 {
		t.Errorf("expected StorageQuotaGB=0, got %d", cfg.Server.StorageQuotaGB)
	}
}

// TestConfigStorageValidConfigPasses 验证合法配额配置通过校验。
func TestConfigStorageValidConfigPasses(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  min_free_gb: 2
  cleanup_threshold_gb: 10
  storage_quota_gb: 100
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.Server.MinFreeGB != 2 || cfg.Server.CleanupThresholdGB != 10 || cfg.Server.StorageQuotaGB != 100 {
		t.Errorf("unexpected values: min=%d threshold=%d quota=%d",
			cfg.Server.MinFreeGB, cfg.Server.CleanupThresholdGB, cfg.Server.StorageQuotaGB)
	}
}

// v5.10 P1: MediaRoots 路径校验测试（仅警告不阻断）

// TestConfigMediaRootsEmptyPasses 验证空 media_roots 不触发校验。
func TestConfigMediaRootsEmptyPasses(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(cfg.Server.MediaRoots) != 0 {
		t.Errorf("expected empty media_roots, got %v", cfg.Server.MediaRoots)
	}
}

// TestConfigMediaRootsInsideDataDirWarns 验证 media_root 在 data_dir 内时仅警告不阻断。
func TestConfigMediaRootsInsideDataDirWarns(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mediaRoot := filepath.Join(dataDir, "media")
	if err := os.MkdirAll(mediaRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dataDir) + `"
  media_roots:
    - "` + filepath.ToSlash(mediaRoot) + `"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	// 仅警告不阻断
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("media_root inside data_dir should warn not block, got: %v", err)
	}
	if len(cfg.Server.MediaRoots) != 1 {
		t.Errorf("expected 1 media_root preserved, got %d", len(cfg.Server.MediaRoots))
	}
}

// TestConfigMediaRootsNonExistentPathWarns 验证不存在的 media_root 仅警告不阻断。
func TestConfigMediaRootsNonExistentPathWarns(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// nonexistent 路径位于 data_dir 之外，避免被 "inside data_dir" 校验拦截
	nonExist := filepath.Join(dir, "nonexistent_root")
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dataDir) + `"
  media_roots:
    - "` + filepath.ToSlash(nonExist) + `"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	// 仅警告不阻断
	_, err := Load(path)
	if err != nil {
		t.Fatalf("non-existent media_root should warn not block, got: %v", err)
	}
}

// TestConfigMediaRootsValidPasses 验证合法的 media_root 配置通过校验。
func TestConfigMediaRootsValidPasses(t *testing.T) {
	dir := t.TempDir()
	mediaRoot := filepath.Join(dir, "media")
	if err := os.MkdirAll(mediaRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	content := `server:
  addr: ":8080"
  data_dir: "` + filepath.ToSlash(dataDir) + `"
  media_roots:
    - "` + filepath.ToSlash(mediaRoot) + `"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`
	if err := os.WriteFile(path, []byte(withTestBcrypt(t, content)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("valid media_root should pass, got: %v", err)
	}
	if len(cfg.Server.MediaRoots) != 1 {
		t.Errorf("expected 1 media_root, got %d", len(cfg.Server.MediaRoots))
	}
}

// TestConfigIsPathWithinDir 验证 isPathWithinDir 边界判断。
func TestConfigIsPathWithinDir(t *testing.T) {
	tests := []struct {
		name string
		path string
		dir  string
		want bool
	}{
		{"equal", "/a/b", "/a/b", true},
		{"subdir", "/a/b/c", "/a/b", true},
		{"parent", "/a", "/a/b", false},
		{"sibling_prefix", "/a/bbb", "/a/b", false}, // 关键：前缀匹配但非子目录
		{"with_dot", "/a/./b", "/a/b", true},
		{"with_dotdot", "/a/x/../b", "/a/b", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 仅在非 windows 路径上运行 unix 风格用例
			if filepath.Separator != '/' && (strings.Contains(tt.path, "/") || strings.Contains(tt.dir, "/")) {
				t.Skip("skip unix-style path on windows")
			}
			got := isPathWithinDir(tt.path, tt.dir)
			if got != tt.want {
				t.Errorf("isPathWithinDir(%q, %q) = %v, want %v", tt.path, tt.dir, got, tt.want)
			}
		})
	}
}

// v5.11 磁盘空间告警阈值测试

// TestConfigDiskAlertThresholdDefaultZero 验证未配置 disk_alert_threshold_gb 时默认 0（告警禁用，向后兼容）。
func TestConfigDiskAlertThresholdDefaultZero(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Server.DiskAlertThresholdGB != 0 {
		t.Errorf("expected default DiskAlertThresholdGB=0 (alert disabled), got %d", cfg.Server.DiskAlertThresholdGB)
	}
}

// TestValidateDiskAlertThresholdQuota 验证 disk_alert_threshold_gb > storage_quota_gb（均 > 0）时仅警告不阻断。
// 这是 v5.11 P-06 任务指定的边界用例：不合理配置应被检测但不阻塞启动。
func TestValidateDiskAlertThresholdQuota(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 50
  disk_alert_threshold_gb: 100
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("threshold > quota should warn not block, got: %v", err)
	}
	if cfg.Server.DiskAlertThresholdGB != 100 {
		t.Errorf("expected DiskAlertThresholdGB=100 preserved, got %d", cfg.Server.DiskAlertThresholdGB)
	}
	if cfg.Server.StorageQuotaGB != 50 {
		t.Errorf("expected StorageQuotaGB=50 preserved, got %d", cfg.Server.StorageQuotaGB)
	}
}

// TestConfigDiskAlertThresholdLessThanQuotaPasses 验证 disk_alert_threshold_gb < storage_quota_gb 正常通过。
func TestConfigDiskAlertThresholdLessThanQuotaPasses(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 100
  disk_alert_threshold_gb: 20
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error for valid threshold < quota, got: %v", err)
	}
	if cfg.Server.DiskAlertThresholdGB != 20 {
		t.Errorf("expected DiskAlertThresholdGB=20, got %d", cfg.Server.DiskAlertThresholdGB)
	}
}

// TestConfigDiskAlertThresholdZeroSkipsCheck 验证 disk_alert_threshold_gb=0 跳过校验（向后兼容，告警禁用）。
func TestConfigDiskAlertThresholdZeroSkipsCheck(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 100
  disk_alert_threshold_gb: 0
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error when threshold=0, got: %v", err)
	}
	if cfg.Server.DiskAlertThresholdGB != 0 {
		t.Errorf("expected DiskAlertThresholdGB=0, got %d", cfg.Server.DiskAlertThresholdGB)
	}
}

// TestConfigDiskAlertThresholdQuotaZeroSkipsCheck 验证 storage_quota_gb=0 跳过校验（即使配置了 threshold 也只警告）。
// v5.10 P1 修复：quota=0 时整体校验跳过，避免现有部署升级即行为变更。
func TestConfigDiskAlertThresholdQuotaZeroSkipsCheck(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 0
  disk_alert_threshold_gb: 20
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error when quota=0, got: %v", err)
	}
	if cfg.Server.DiskAlertThresholdGB != 20 {
		t.Errorf("expected DiskAlertThresholdGB=20 preserved, got %d", cfg.Server.DiskAlertThresholdGB)
	}
}

// v5.11.1 对抗性审核修复测试

// TestConfigStorageQuotaGBOverflowRejected (P1-2) 验证 storage_quota_gb 过大值被拒绝。
// 防止 main.go 中 int64(gb) * 1024 * 1024 * 1024 在大值时溢出为负数。
func TestConfigStorageQuotaGBOverflowRejected(t *testing.T) {
	// 1<<20 = 1048576 GB ≈ 1EB 上界；超过应被拒绝
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 1048577
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for storage_quota_gb overflow, got nil")
	}
	if !strings.Contains(err.Error(), "out of range") {
		t.Errorf("expected 'out of range' error, got: %v", err)
	}
}

// TestConfigMinFreeGBOverflowRejected (P1-2) 验证 min_free_gb 过大值被拒绝。
func TestConfigMinFreeGBOverflowRejected(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 100
  min_free_gb: 2000000
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for min_free_gb overflow, got nil")
	}
}

// TestConfigCleanupThresholdGBOverflowRejected (P1-2) 验证 cleanup_threshold_gb 过大值被拒绝。
func TestConfigCleanupThresholdGBOverflowRejected(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  cleanup_threshold_gb: 2000000
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for cleanup_threshold_gb overflow, got nil")
	}
}

// TestConfigDiskAlertThresholdGBOverflowRejected (P1-2) 验证 disk_alert_threshold_gb 过大值被拒绝。
func TestConfigDiskAlertThresholdGBOverflowRejected(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  disk_alert_threshold_gb: 2000000
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for disk_alert_threshold_gb overflow, got nil")
	}
}

// TestConfigCleanupThresholdWithoutQuotaMinFreeExceedsThreshold (P1-3) 验证
// storage_quota_gb=0 但 cleanup_threshold_gb > 0 且 min_free_gb > 0 时仍校验阈值关系。
// 修复前：仅 storage_quota_gb > 0 时校验，导致 min_free_gb >= cleanup_threshold_gb 永远触发紧急模式。
func TestConfigCleanupThresholdWithoutQuotaMinFreeExceedsThreshold(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 0
  min_free_gb: 50
  cleanup_threshold_gb: 30
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for min_free_gb >= cleanup_threshold_gb, got nil")
	}
	if !strings.Contains(err.Error(), "must be less than cleanup_threshold_gb") {
		t.Errorf("expected threshold relation error, got: %v", err)
	}
}

// TestConfigCleanupThresholdWithoutQuotaValidPasses (P1-3) 验证
// storage_quota_gb=0 + cleanup_threshold_gb > 0 + min_free_gb < cleanup_threshold_gb 合法配置通过。
func TestConfigCleanupThresholdWithoutQuotaValidPasses(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
  storage_quota_gb: 0
  min_free_gb: 20
  cleanup_threshold_gb: 400
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("expected no error for valid config, got: %v", err)
	}
	if cfg.Server.CleanupThresholdGB != 400 {
		t.Errorf("expected CleanupThresholdGB=400 preserved, got %d", cfg.Server.CleanupThresholdGB)
	}
	if cfg.Server.MinFreeGB != 20 {
		t.Errorf("expected MinFreeGB=20 preserved, got %d", cfg.Server.MinFreeGB)
	}
}

func TestConfigDefaultsToAutoEncoder(t *testing.T) {
	path := writeTestConfig(t, `server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: "VALID_TEST_BCRYPT"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FFmpeg.VCodec != "auto" {
		t.Fatalf("default encoder = %q, want auto", cfg.FFmpeg.VCodec)
	}
}

func TestConfigRejectsPlaceholderOrInvalidBcrypt(t *testing.T) {
	for _, hash := range []string{"REPLACE_WITH_HASH_FROM_go_run_cmd_hashpw", "$2a$10$abc", "$2b$10$" + strings.Repeat("!", 53), "$2b$99$" + strings.Repeat(".", 53)} {
		path := writeTestConfig(t, fmt.Sprintf(`server:
  addr: ":8080"
  data_dir: "./data"
auth:
  username: "admin"
  password_hash: %q
`, hash))
		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "请生成") || strings.Contains(err.Error(), hash) {
			t.Fatalf("expected sanitized Chinese guidance, got %v", err)
		}
	}
}
