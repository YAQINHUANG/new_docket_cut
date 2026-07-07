package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestConfig 将 yaml 内容写入临时文件，返回文件路径。
func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
  password_hash: "$2a$10$abc"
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
  password_hash: "$2a$10$abc"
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
  password_hash: "$2a$10$abc"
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
  password_hash: "hash"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
  password_hash: "hash"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
  password_hash: "hash"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
  password_hash: "hash"
  cookie_samesite: "none"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
  password_hash: "hash"
  cookie_samesite: "strict"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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
