package config

import (
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		Addr       string   `yaml:"addr"`
		DataDir    string   `yaml:"data_dir"`
		MediaRoots []string `yaml:"media_roots"`
		// CORSAllowedOrigins：CORS 回显和 unsafe request Origin gate 的明确信任来源；代理改写 Host 时须列出外部 PWA Origin。
		CORSAllowedOrigins []string `yaml:"cors_allowed_origins"`
		// StorageQuotaGB v5.10 新增：存储配额上限（GB），0=不限制（默认，向后兼容）。
		// cleanup 包据此判断是否超配额触发 LRU 清理。
		StorageQuotaGB int `yaml:"storage_quota_gb"`
		// MinFreeGB v5.10 新增：最小剩余空间阈值（GB），默认 5GB，低于此值触发紧急清理。
		MinFreeGB int `yaml:"min_free_gb"`
		// CleanupThresholdGB v5.10 新增：清理触发阈值（GB），默认 10GB。
		// dataDir 占用超过此值时触发 LRU 清理，清理到阈值以下停止。
		CleanupThresholdGB int `yaml:"cleanup_threshold_gb"`
		// DiskAlertThresholdGB v5.11 新增：磁盘剩余空间告警阈值（GB），0=禁用告警 banner（默认，向后兼容）。
		// 例如 20 表示剩余 < 20GB 时前端 DiskAlertBanner 显示告警，提示用户手动清理或转移 proxy/缓存到 HDD。
		// 语义为「剩余字节数阈值」而非百分比，简化跨磁盘场景（500GB SSD 与 4TB HDD 的 20% 含义差异大）。
		DiskAlertThresholdGB int `yaml:"disk_alert_threshold_gb"`
		// ExternalStorageDirs v5.12.1 新增：外部存储目录白名单（绝对路径），允许 serveFile/stripHandler/waveformHandler
		// 读取转移后的文件（如 HDD 上的 proxy/strip/waveform）。配置此列表后，pathInDataDir 校验升级为
		// pathInAllowedDirs 同时校验 DataDir 与 ExternalStorageDirs。
		// 空列表=禁止存储转移目标（默认 fail-closed）；典型配置：["/mnt/hdd/video_editor"]
		// 校验：路径必须绝对、不能在 data_dir 之内、不能与其他外部目录互为父子（避免重复校验）
		ExternalStorageDirs []string `yaml:"external_storage_dirs"`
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
		VCodec  string `yaml:"vcodec"` // auto 在启动时自检，必要时使用软件编码
	} `yaml:"ffmpeg"`
	Project struct {
		DefaultFPS int `yaml:"default_fps"`
	} `yaml:"project"`
	// LLM 配置 (L-06)，AI 剪辑计划生成调用
	LLM LLMConfig `yaml:"llm"`
}

// LLMConfig 是 LLM 客户端配置 (L-06)。
// Provider: "cloud" 使用 DeepSeek；"ollama" 使用本地计划模型与视觉模型；
// "hybrid" 保持现有 CloudClient 路径。
type LLMConfig struct {
	Provider    string `yaml:"provider"` // cloud | ollama | hybrid
	APIKey      string `yaml:"api_key"`
	Endpoint    string `yaml:"endpoint"`
	Model       string `yaml:"model"`
	PlanModel   string `yaml:"plan_model"`   // provider=ollama 的结构化剪辑计划模型，空=客户端默认值
	VisionModel string `yaml:"vision_model"` // provider=ollama 的缩略图描述模型，空=回退旧 Model/客户端默认值
}

var bcryptEncoding = base64.NewEncoding("./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789").WithPadding(base64.NoPadding).Strict()

func validPasswordHash(hash string) bool {
	if len(hash) != 60 || hash[:2] != "$2" || !strings.ContainsRune("aby", rune(hash[2])) || hash[3] != '$' || hash[6] != '$' {
		return false
	}
	if hash[4] < '0' || hash[4] > '9' || hash[5] < '0' || hash[5] > '9' {
		return false
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return false
	}
	salt, saltErr := bcryptEncoding.DecodeString(hash[7:29])
	digest, digestErr := bcryptEncoding.DecodeString(hash[29:])
	return saltErr == nil && digestErr == nil && len(salt) == 16 && len(digest) == 23
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("无法读取配置格式，请检查 config.yaml 的缩进和引号")
	}
	if c.FFmpeg.VCodec == "" {
		c.FFmpeg.VCodec = "auto"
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
	if c.Auth.Username == "" {
		return nil, fmt.Errorf("请在 config.yaml 中填写 auth.username")
	}
	if !validPasswordHash(c.Auth.PasswordHash) {
		return nil, fmt.Errorf("auth.password_hash 无效，请生成新的密码哈希并填写到 config.yaml。参见安装说明")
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
	// v5.10 存储配额默认值与校验：向后兼容——仅在显式配置 storage_quota_gb > 0 时启用自动清理。
	// storage_quota_gb=0（默认）时三字段全部保持 0，cleanup 完全禁用，符合"quota=0=不限制"约定。
	// 这避免了现有部署升级到 v5.10 后因默认值非 0 而被强制启用清理导致行为变更。
	// P1-2 修复（v5.11.1 对抗性审核）：4 个 GB 字段添加上界校验，防止 main.go 中
	// `int64(gb) * 1024 * 1024 * 1024` 在大值时溢出为负数（int64 最大约 9.2*10^18，
	// 1024^3 ≈ 1.07*10^9，溢出阈值约 8*10^9 GB = 8 EB，这里取 1<<20 ≈ 10^6 GB 作为合理上界）。
	const maxGB = 1 << 20 // 1EB 上界，远超任何合理存储配置
	if c.Server.StorageQuotaGB < 0 || c.Server.StorageQuotaGB > maxGB {
		return nil, fmt.Errorf("config: server.storage_quota_gb (%d) out of range [0, %d]", c.Server.StorageQuotaGB, maxGB)
	}
	if c.Server.MinFreeGB < 0 || c.Server.MinFreeGB > maxGB {
		return nil, fmt.Errorf("config: server.min_free_gb (%d) out of range [0, %d]", c.Server.MinFreeGB, maxGB)
	}
	if c.Server.CleanupThresholdGB < 0 || c.Server.CleanupThresholdGB > maxGB {
		return nil, fmt.Errorf("config: server.cleanup_threshold_gb (%d) out of range [0, %d]", c.Server.CleanupThresholdGB, maxGB)
	}
	if c.Server.DiskAlertThresholdGB < 0 || c.Server.DiskAlertThresholdGB > maxGB {
		return nil, fmt.Errorf("config: server.disk_alert_threshold_gb (%d) out of range [0, %d]", c.Server.DiskAlertThresholdGB, maxGB)
	}
	if c.Server.StorageQuotaGB > 0 {
		if c.Server.MinFreeGB == 0 {
			c.Server.MinFreeGB = 5
		}
		if c.Server.CleanupThresholdGB == 0 {
			c.Server.CleanupThresholdGB = 10
		}
		// 校验阈值关系：min_free < cleanup_threshold（否则永远触发紧急模式，无意义）
		if c.Server.MinFreeGB >= c.Server.CleanupThresholdGB {
			return nil, fmt.Errorf("config: server.min_free_gb (%d) must be less than cleanup_threshold_gb (%d)",
				c.Server.MinFreeGB, c.Server.CleanupThresholdGB)
		}
		// 启用配额时校验：cleanup_threshold < storage_quota（否则永远超配额）
		if c.Server.CleanupThresholdGB >= c.Server.StorageQuotaGB {
			return nil, fmt.Errorf("config: server.cleanup_threshold_gb (%d) must be less than storage_quota_gb (%d)",
				c.Server.CleanupThresholdGB, c.Server.StorageQuotaGB)
		}
	}
	// P1-3 修复（v5.11.1 对抗性审核）：cleanup_threshold_gb 与 min_free_gb 关系独立校验。
	// 原逻辑仅在 storage_quota_gb > 0 时校验阈值关系，但用户可仅配置 cleanup_threshold_gb
	// 而不配置 storage_quota_gb（如「不要配额限制，但占用 > 400GB 时手动清理」）。
	// 此时 min_free_gb 若 >= cleanup_threshold_gb 会导致紧急模式永远触发，逻辑矛盾。
	if c.Server.CleanupThresholdGB > 0 && c.Server.MinFreeGB > 0 &&
		c.Server.MinFreeGB >= c.Server.CleanupThresholdGB {
		return nil, fmt.Errorf("config: server.min_free_gb (%d) must be less than cleanup_threshold_gb (%d) even when storage_quota_gb is 0",
			c.Server.MinFreeGB, c.Server.CleanupThresholdGB)
	}
	// v5.10 P1: MediaRoots 路径校验（警告但不阻断，允许 media root 暂时不可用）
	c.validateMediaRoots()
	// v5.12.1 P0 修复：外部存储目录白名单校验（仅警告不阻断，允许 HDD 暂时不可用）
	c.validateExternalStorageDirs()
	// v5.11: 告警阈值与配额关系校验（警告不阻断）。
	// disk_alert_threshold_gb > storage_quota_gb（且均 > 0）属于不合理配置：
	// 告警阈值高于配额意味着「磁盘剩余还很多时已超配额」，逻辑矛盾。
	if c.Server.DiskAlertThresholdGB > 0 && c.Server.StorageQuotaGB > 0 &&
		c.Server.DiskAlertThresholdGB > c.Server.StorageQuotaGB {
		log.Printf("warning: disk_alert_threshold_gb (%d) > storage_quota_gb (%d): alert threshold higher than quota is likely misconfiguration",
			c.Server.DiskAlertThresholdGB, c.Server.StorageQuotaGB)
	}
	return &c, nil
}

// validateMediaRoots 校验 MediaRoots 配置合法性 (v5.10 P1)。
// 仅记录警告日志不阻断启动，允许 media root 暂时不可用（如 NAS 卷未挂载）。
// 校验项：
//  1. 路径非空且必须是绝对路径（避免相对路径歧义）
//  2. 路径不能在 data_dir 之内（防止 data_dir 被当作 media root 误扫描）
//  3. 路径不能是其他 media root 的子目录（避免重复扫描）
//  4. 路径必须存在且可读（仅警告，允许暂时不可用）
func (c *Config) validateMediaRoots() {
	if len(c.Server.MediaRoots) == 0 {
		return
	}
	dataAbs, err := filepath.Abs(c.Server.DataDir)
	if err != nil {
		log.Printf("warning: media_roots validate: cannot resolve data_dir %q: %v", c.Server.DataDir, err)
		return
	}
	seenAbs := make([]string, 0, len(c.Server.MediaRoots))
	for _, r := range c.Server.MediaRoots {
		if r == "" {
			log.Printf("warning: media_roots contains empty string, skipped")
			continue
		}
		if !filepath.IsAbs(r) {
			log.Printf("warning: media_root %q is not absolute path, recommend using absolute path", r)
			// 不跳过，继续校验其他项
		}
		abs, err := filepath.Abs(r)
		if err != nil {
			log.Printf("warning: media_root %q resolve error: %v", r, err)
			continue
		}
		// 校验 2：路径不能在 data_dir 之内
		if isPathWithinDir(abs, dataAbs) {
			log.Printf("warning: media_root %q is inside data_dir %q, skipped to avoid scanning data_dir", abs, dataAbs)
			continue
		}
		// 校验 3：路径不能是其他 media root 的子目录（避免重复扫描）
		duplicate := false
		for _, seen := range seenAbs {
			if isPathWithinDir(abs, seen) {
				log.Printf("warning: media_root %q is subdirectory of another media_root %q, skipped to avoid duplicate scan", abs, seen)
				duplicate = true
				break
			}
			if isPathWithinDir(seen, abs) {
				log.Printf("warning: media_root %q is parent of another media_root %q, recommend removing the sub entry", abs, seen)
			}
		}
		if duplicate {
			continue
		}
		// 校验 4：路径必须存在且可读（仅警告）
		info, err := os.Stat(abs)
		if err != nil {
			log.Printf("warning: media_root %q not accessible: %v (allowed at startup, may fail at runtime)", abs, err)
			continue
		}
		if !info.IsDir() {
			log.Printf("warning: media_root %q is not a directory", abs)
			continue
		}
		seenAbs = append(seenAbs, abs)
	}
}

// isPathWithinDir 判断 path 是否在 dir 之内（含等于，与 api.go isPathWithinDir 语义一致）。
// 用于 media_roots 与 data_dir 关系校验，防止 data_dir 被当作 media root 误扫描。
func isPathWithinDir(path, dir string) bool {
	// 归一化：filepath.Clean 处理 ./ ../ 等
	p := filepath.Clean(path)
	d := filepath.Clean(dir)
	if p == d {
		return true
	}
	// windows 路径分隔符不敏感，统一用 string(os.PathSeparator) 比较
	return strings.HasPrefix(p, d+string(os.PathSeparator))
}

// validateExternalStorageDirs 校验并归一化 ExternalStorageDirs 配置 (v5.12.1 P0 修复)。
// 结构非法项只记录警告并从运行时白名单过滤；不存在的绝对目录保留，允许 HDD/NAS
// 在服务启动后再挂载。这样既不阻断暂时未挂载的外部盘，也不会把原始非法路径传入 API。
// 校验项：
//  1. 路径非空且必须是绝对路径（避免相对路径歧义）
//  2. 路径不能在 data_dir 之内（外部存储应独立于 data_dir，否则失去转移意义）
//  3. 路径不能在 media_roots 之内（避免与媒体浏览路径混淆）
//  4. 路径不能是其他外部存储目录的子目录（避免重复校验）
//  5. 路径存在性仅警告（允许暂时不可用）
func (c *Config) validateExternalStorageDirs() {
	if len(c.Server.ExternalStorageDirs) == 0 {
		return
	}
	originalDirs := c.Server.ExternalStorageDirs
	c.Server.ExternalStorageDirs = nil
	dataAbs, err := filepath.Abs(c.Server.DataDir)
	if err != nil {
		log.Printf("warning: external_storage_dirs validate: cannot resolve data_dir %q: %v", c.Server.DataDir, err)
		return
	}
	seenAbs := make([]string, 0, len(originalDirs))
	for _, r := range originalDirs {
		if r == "" {
			log.Printf("warning: external_storage_dirs contains empty string, skipped")
			continue
		}
		if !filepath.IsAbs(r) {
			log.Printf("warning: external_storage_dir %q is not absolute path, skipped", r)
			continue
		}
		abs, err := filepath.Abs(r)
		if err != nil {
			log.Printf("warning: external_storage_dir %q resolve error: %v", r, err)
			continue
		}
		// 校验 2：路径不能在 data_dir 之内（外部存储应独立于 data_dir）
		if isPathWithinDir(abs, dataAbs) {
			log.Printf("warning: external_storage_dir %q is inside data_dir %q, skipped (must be outside data_dir)", abs, dataAbs)
			continue
		}
		// 校验 3：路径不能在 media_roots 之内（避免与媒体浏览路径混淆）
		mediaConflict := false
		for _, mr := range c.Server.MediaRoots {
			mrAbs, err := filepath.Abs(mr)
			if err != nil {
				continue
			}
			if isPathWithinDir(abs, mrAbs) {
				log.Printf("warning: external_storage_dir %q is inside media_root %q, skipped (avoid conflict with media browsing)", abs, mrAbs)
				mediaConflict = true
				break
			}
		}
		if mediaConflict {
			continue
		}
		// 校验 4：路径不能是其他外部存储目录的子目录（避免重复校验）
		duplicate := false
		for _, seen := range seenAbs {
			if isPathWithinDir(abs, seen) {
				log.Printf("warning: external_storage_dir %q is subdirectory of another external_storage_dir %q, skipped", abs, seen)
				duplicate = true
				break
			}
			if isPathWithinDir(seen, abs) {
				log.Printf("warning: external_storage_dir %q is parent of another external_storage_dir %q, recommend removing the sub entry", abs, seen)
			}
		}
		if duplicate {
			continue
		}
		// 校验 5：路径存在性仅警告（允许暂时不可用）
		info, err := os.Stat(abs)
		if err != nil {
			log.Printf("warning: external_storage_dir %q not accessible: %v (allowed at startup, transfer may fail at runtime)", abs, err)
		} else if !info.IsDir() {
			log.Printf("warning: external_storage_dir %q is not a directory, skipped", abs)
			continue
		}
		seenAbs = append(seenAbs, abs)
	}
	c.Server.ExternalStorageDirs = seenAbs
}
