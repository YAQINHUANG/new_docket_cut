package config

import (
	"fmt"
	"log"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		Addr       string   `yaml:"addr"`
		DataDir    string   `yaml:"data_dir"`
		MediaRoots []string `yaml:"media_roots"`
		// CORSAllowedOrigins v1.5 新增：CORS 允许的 origin 列表，空=不启用 CORS（默认 PWA 同源行为）。
		CORSAllowedOrigins []string `yaml:"cors_allowed_origins"`
	} `yaml:"server"`
	Auth struct {
		Username     string `yaml:"username"`
		PasswordHash string `yaml:"password_hash"`
		// CookieSameSite v1.5 新增：Cookie SameSite 策略，可选 lax|none|strict，默认 lax（PWA 同源行为）。
		CookieSameSite string `yaml:"cookie_samesite"`
	} `yaml:"auth"`
	FFmpeg struct {
		Bin     string `yaml:"bin"`
		FFprobe string `yaml:"ffprobe"`
		VCodec  string `yaml:"vcodec"` // 视频编码器，空=h264_qsv；本地无 QSV 可设 libx264
	} `yaml:"ffmpeg"`
	Project struct {
		DefaultFPS int `yaml:"default_fps"`
	} `yaml:"project"`
	// LLM 配置 (L-06)，AI 剪辑计划生成调用
	LLM LLMConfig `yaml:"llm"`
}

// LLMConfig 是 LLM 客户端配置 (L-06)。
// Provider: "cloud" 使用 DeepSeek；"ollama" 仅本地多模态描述缩略图；
// "hybrid" 用 Ollama 描述缩略图 + Cloud 生成计划。
type LLMConfig struct {
	Provider string `yaml:"provider"` // cloud | ollama | hybrid
	APIKey   string `yaml:"api_key"`
	Endpoint string `yaml:"endpoint"`
	Model    string `yaml:"model"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if c.Project.DefaultFPS <= 0 {
		c.Project.DefaultFPS = 30
	}
	if c.Server.Addr == "" {
		return nil, fmt.Errorf("config: server.addr is required")
	}
	if c.Server.DataDir == "" {
		return nil, fmt.Errorf("config: server.data_dir is required")
	}
	if c.Auth.Username == "" || c.Auth.PasswordHash == "" {
		return nil, fmt.Errorf("config: auth.username and auth.password_hash are required")
	}
	// 校验 LLM Provider 合法性，防止拼写错误（如 "cluod"）导致 main.go 静默不注入客户端 (P2-10)
	switch c.LLM.Provider {
	case "", "cloud", "ollama", "hybrid":
	default:
		return nil, fmt.Errorf("config: llm.provider must be one of cloud|ollama|hybrid (got %q)", c.LLM.Provider)
	}
	// v1.5 切片50：Cookie SameSite 校验，必须在校验前应用默认值，否则现有 config.yaml 加载失败 (P1-2 修复)
	if c.Auth.CookieSameSite == "" {
		c.Auth.CookieSameSite = "lax"
	}
	switch c.Auth.CookieSameSite {
	case "lax", "none", "strict":
	default:
		return nil, fmt.Errorf("config: auth.cookie_samesite must be one of lax|none|strict (got %q)", c.Auth.CookieSameSite)
	}
	// 禁止 "*" 通配符条目，防止 CORS 与凭据组合被滥用 (P2-3 修复)
	for _, o := range c.Server.CORSAllowedOrigins {
		if o == "*" || o == "null" || o == "" {
			return nil, fmt.Errorf("config: cors_allowed_origins must not contain '*', 'null', or empty string (got %q)", o)
		}
	}
	// CookieSameSite=none 时要求 CORSAllowedOrigins 非空，否则跨域 cookie 无法发送 (P0-4 修复)
	if c.Auth.CookieSameSite == "none" && len(c.Server.CORSAllowedOrigins) == 0 {
		return nil, fmt.Errorf("config: auth.cookie_samesite=none requires non-empty server.cors_allowed_origins")
	}
	// CookieSameSite=none 时警告后端必须 HTTPS，Secure cookie 在 HTTP 链路下被浏览器丢弃 (P0-5 修复，非阻断)
	if c.Auth.CookieSameSite == "none" {
		log.Printf("warning: cookie_samesite=none requires backend served over HTTPS; Secure cookie will be rejected on HTTP backend")
	}
	return &c, nil
}
