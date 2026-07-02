package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValid(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.yaml")
	os.WriteFile(p, []byte("server:\n  addr: \":9090\"\n  data_dir: \"d\"\n  media_roots: [\"m\"]\nauth:\n  username: \"u\"\n  password_hash: \"h\"\nffmpeg:\n  bin: \"ffmpeg\"\n  ffprobe: \"ffprobe\"\nproject:\n  default_fps: 25\nllm:\n  provider: \"cloud\"\n  api_key: \"sk-test\"\n  endpoint: \"https://api.deepseek.com/v1/chat/completions\"\n  model: \"deepseek-chat\"\n"), 0o600)
	c, err := Load(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Server.Addr != ":9090" || c.Auth.Username != "u" || c.Project.DefaultFPS != 25 {
		t.Fatalf("unexpected: %+v", c)
	}
	if len(c.Server.MediaRoots) != 1 || c.Server.MediaRoots[0] != "m" {
		t.Fatalf("media roots: %+v", c.Server.MediaRoots)
	}
	// LLM 配置应正确解析 (L-06)
	if c.LLM.Provider != "cloud" || c.LLM.APIKey != "sk-test" {
		t.Fatalf("llm config: %+v", c.LLM)
	}
	if c.LLM.Endpoint != "https://api.deepseek.com/v1/chat/completions" || c.LLM.Model != "deepseek-chat" {
		t.Fatalf("llm endpoint/model: %+v", c.LLM)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("/no/such/file.yaml"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadMissingRequired(t *testing.T) {
	tmp := t.TempDir() + "/config.yaml"
	os.WriteFile(tmp, []byte("auth:\n  username: admin\n  password_hash: x\n"), 0644)
	_, err := Load(tmp)
	if err == nil {
		t.Error("expected error for missing addr/data_dir, got nil")
	}
}

// TestConfigInvalidLLMProvider 验证非法 LLM Provider 返回错误 (P2-10)。
// 修复前：Provider 可为任意值（如拼写错误 "cluod"），main.go 按 provider 注入客户端，错误值可能静默不注入。
// 修复后：校验 Provider ∈ {"", "cloud", "ollama", "hybrid"}，非法值返回错误。
func TestConfigInvalidLLMProvider(t *testing.T) {
	dir := t.TempDir()

	// 合法 Provider 值应通过
	validProviders := []string{"", "cloud", "ollama", "hybrid"}
	for _, p := range validProviders {
		p := p
		t.Run("valid_"+p, func(t *testing.T) {
			path := filepath.Join(dir, "valid_"+p+".yaml")
			providerYaml := p
			if providerYaml == "" {
				// 空值：省略 provider 字段
				os.WriteFile(path, []byte("server:\n  addr: \":9090\"\n  data_dir: \"d\"\nauth:\n  username: \"u\"\n  password_hash: \"h\"\n"), 0o600)
			} else {
				os.WriteFile(path, []byte("server:\n  addr: \":9090\"\n  data_dir: \"d\"\nauth:\n  username: \"u\"\n  password_hash: \"h\"\nllm:\n  provider: \""+providerYaml+"\"\n"), 0o600)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatalf("valid provider %q should pass, got error: %v", p, err)
			}
			if c == nil {
				t.Fatal("config should not be nil")
			}
		})
	}

	// 非法 Provider 值应返回错误
	invalidProviders := []string{"cluod", "Cloud", "deepseek", "openai", "random"}
	for _, p := range invalidProviders {
		p := p
		t.Run("invalid_"+p, func(t *testing.T) {
			path := filepath.Join(dir, "invalid_"+p+".yaml")
			os.WriteFile(path, []byte("server:\n  addr: \":9090\"\n  data_dir: \"d\"\nauth:\n  username: \"u\"\n  password_hash: \"h\"\nllm:\n  provider: \""+p+"\"\n"), 0o600)
			_, err := Load(path)
			if err == nil {
				t.Fatalf("invalid provider %q should return error", p)
			}
		})
	}
}
