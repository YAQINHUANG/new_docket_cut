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
	} `yaml:"ffmpeg"`
	Project struct {
		DefaultFPS int `yaml:"default_fps"`
	} `yaml:"project"`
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
	return &c, nil
}
