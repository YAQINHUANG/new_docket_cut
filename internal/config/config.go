package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		Addr       string   `yaml:"addr"`
		DataDir    string   `yaml:"data_dir"`
		MediaRoots []string `yaml:"media_roots"`
	} `yaml:"server"`
	Auth struct {
		Username     string `yaml:"username"`
		PasswordHash string `yaml:"password_hash"`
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
	return &c, nil
}
