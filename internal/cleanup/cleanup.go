// Package cleanup 实现 dataDir 的 LRU 自动清理策略 (v5.10)。
//
// 清理优先级（从低到高保留价值）：
//  1. export/ 中超过 30 天的导出文件（紧急模式跳过 30 天限制）
//  2. frames/ 帧截图（可重新生成，成本低）
//  3. file_frames/ 未导入文件的帧预览（可重新生成）
//  4. waveform/ 波形数据（可重新生成，需 ShouldDelete 校验防误删活跃源）
//  5. strip/ 条带缩略图（可重新生成，需 ShouldDelete 校验）
//  6. proxy/ 代理视频文件（可重新生成但成本高，需 ShouldDelete 校验，最后清理）
//  7. uploads/ 上传源文件（永不自动清理）
//
// 安全保证：
//   - 路径穿越校验：所有删除路径必须在 dataDir 内
//   - 共享文件保护：通过 ShouldDelete 回调由调用方实现 DB 校验
//   - recover 保护：所有清理操作 defer recover，不因清理失败导致主流程崩溃
//   - context 取消：长时间清理支持 context 取消
package cleanup

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"videoeditor/internal/diskstat"
)

// 导出文件保留期：超过 30 天的 export 文件可被清理（普通模式）。
const exportRetentionAge = 30 * 24 * time.Hour

// Config 是清理配置。
type Config struct {
	DataDir string
	// MinFreeBytes 最小剩余空间阈值，低于此值触发紧急清理（跳过 30 天限制）。
	MinFreeBytes int64
	// CleanupThresholdBytes 清理触发阈值，dataDir 占用超过此值触发 LRU 清理。
	CleanupThresholdBytes int64
	// StorageQuotaBytes 存储配额上限，0=不限制。
	// 配额启用时，dataDir 占用超过配额的 (quota - threshold) 也触发清理。
	StorageQuotaBytes int64
	// ShouldDelete 由调用方提供的回调，用于判断文件是否可删除。
	// 返回 false 时跳过该文件（如 proxy 文件对应的 source 仍在 DB 中）。
	// nil = 始终允许删除（仅按分类规则和年龄判断）。
	// 参数：category 文件分类（proxy/strip/waveform/...），absPath 文件绝对路径。
	ShouldDelete func(category, absPath string) bool
}

// Result 是清理结果统计。
type Result struct {
	DeletedFiles  int                       `json:"deleted_files"`
	FreedBytes    int64                     `json:"freed_bytes"`
	EmergencyMode bool                      `json:"emergency_mode"`
	Categories    map[string]CategoryStats  `json:"categories"`
	// Skipped 是否跳过清理（无需清理或配置无效）。
	Skipped bool `json:"skipped,omitempty"`
	// Reason 跳过或清理的原因，用于日志诊断。
	Reason string `json:"reason,omitempty"`
}

// CategoryStats 单分类清理统计。
type CategoryStats struct {
	Deleted int   `json:"deleted"`
	Bytes   int64 `json:"bytes"`
}

// fileEntry 是待清理文件候选。
type fileEntry struct {
	absPath  string
	size     int64
	modTime  time.Time
	category string
}

// Run 执行 LRU 清理。
// 流程：
//  1. 获取 dataDir 当前占用
//  2. 判断是否需要清理（紧急模式 / 普通模式）
//  3. 按优先级收集候选文件并按 mtime 升序排序（最旧优先删）
//  4. 逐个删除直到达到目标释放量
//  5. 返回结果统计
//
// 所有清理操作 defer recover，不因清理失败导致主流程崩溃。
// 即使 ctx 取消，已删除的文件不回滚（文件系统操作不可逆）。
func Run(ctx context.Context, cfg Config) (result *Result, err error) {
	// 顶层 recover：清理不应导致调用方崩溃
	defer func() {
		if r := recover(); r != nil {
			log.Printf("cleanup.Run: panic recovered: %v", r)
			if result == nil {
				result = &Result{
					Categories: make(map[string]CategoryStats),
					Reason:     fmt.Sprintf("panic: %v", r),
				}
			}
			err = fmt.Errorf("cleanup panic: %v", r)
		}
	}()

	result = &Result{Categories: make(map[string]CategoryStats)}

	// 配置校验：dataDir 必须存在
	dataAbs, absErr := filepath.Abs(cfg.DataDir)
	if absErr != nil {
		result.Reason = fmt.Sprintf("invalid data_dir: %v", absErr)
		return result, absErr
	}
	if info, statErr := os.Stat(dataAbs); statErr != nil || !info.IsDir() {
		result.Reason = fmt.Sprintf("data_dir not accessible: %v", statErr)
		return result, fmt.Errorf("cleanup: data_dir not accessible: %w", statErr)
	}

	// 获取当前占用
	usage, usageErr := diskstat.GetDataDirUsage(dataAbs)
	if usageErr != nil {
		result.Reason = fmt.Sprintf("GetDataDirUsage: %v", usageErr)
		return result, usageErr
	}

	// 判断是否需要清理
	emergency := false
	var targetFree int64 // 需要释放的字节数
	if usage.Free < cfg.MinFreeBytes {
		// 紧急模式：剩余空间低于阈值，需释放 (deficit + 10% buffer) 以恢复到 MinFreeBytes 以上
		emergency = true
		deficit := cfg.MinFreeBytes - usage.Free
		targetFree = deficit + deficit/10
	}
	// 超清理阈值（无论是否配额）：释放到 CleanupThresholdBytes 以下
	if usage.Total > cfg.CleanupThresholdBytes {
		over := usage.Total - cfg.CleanupThresholdBytes
		if over > targetFree {
			targetFree = over
		}
	}
	// P2 修复：targetFree 上限为磁盘总容量，避免 min_free_gb 误配（如 5000GB > 实际磁盘）
	// 导致无意义遍历全部候选文件后才发现无法满足
	if targetFree > usage.Total {
		targetFree = usage.Total
	}
	if targetFree <= 0 {
		// 无需释放：未超阈值且剩余空间充足
		result.Skipped = true
		result.Reason = fmt.Sprintf("no cleanup needed: usage=%d threshold=%d free=%d",
			usage.Total, cfg.CleanupThresholdBytes, usage.Free)
		return result, nil
	}

	result.EmergencyMode = emergency
	log.Printf("cleanup: start emergency=%v targetFree=%d usage=%d free=%d",
		emergency, targetFree, usage.Total, usage.Free)

	// 按优先级收集候选文件
	candidates := collectCandidates(ctx, dataAbs, emergency)

	// 按 mtime 升序排序（最旧优先删）
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].modTime.Before(candidates[j].modTime)
	})

	// 逐个删除直到达到目标
	deleted := int64(0)
	for _, c := range candidates {
		// ctx 取消：停止删除（已删的不回滚）
		if ctx.Err() != nil {
			result.Reason = fmt.Sprintf("context cancelled: %v", ctx.Err())
			break
		}
		if deleted >= targetFree {
			break
		}
		// 调用方校验（如 proxy 文件对应 source 仍在 DB 则跳过）
		if cfg.ShouldDelete != nil && !cfg.ShouldDelete(c.category, c.absPath) {
			continue
		}
		if rmErr := os.Remove(c.absPath); rmErr != nil {
			// 文件不存在或权限错误，跳过不中断
			log.Printf("cleanup: remove %q error: %v", c.absPath, rmErr)
			continue
		}
		deleted += c.size
		result.DeletedFiles++
		result.FreedBytes += c.size
		cat := result.Categories[c.category]
		cat.Deleted++
		cat.Bytes += c.size
		result.Categories[c.category] = cat
	}

	log.Printf("cleanup: done deleted=%d freed=%d bytes emergency=%v",
		result.DeletedFiles, result.FreedBytes, emergency)
	return result, nil
}

// collectCandidates 按清理优先级收集候选文件。
// 优先级顺序（低保留价值先清理）：
//  1. export/ > 30 天（emergency=true 跳过年龄限制）
//  2. frames/
//  3. file_frames/
//  4. waveform/
//  5. strip/
//  6. proxy/
// uploads/ 不收集（永不自动清理）
func collectCandidates(ctx context.Context, dataDir string, emergency bool) []fileEntry {
	var out []fileEntry
	// 按优先级顺序收集
	categories := []string{
		diskstat.CategoryExport,
		diskstat.CategoryFrames,
		diskstat.CategoryFileFrames,
		diskstat.CategoryWaveform,
		diskstat.CategoryStrip,
		diskstat.CategoryProxy,
	}
	now := time.Now()
	for _, cat := range categories {
		if ctx.Err() != nil {
			break
		}
		dir := filepath.Join(dataDir, cat)
		// 目录不存在则跳过
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			// 路径穿越校验：确保文件在 dataDir 内（防御性，正常情况下不会越界）
			if !isPathWithinDir(path, dataDir) {
				log.Printf("cleanup: skip path outside dataDir: %q", path)
				return nil
			}
			// export 文件年龄校验（普通模式仅清理 > 30 天的）
			if cat == diskstat.CategoryExport && !emergency {
				age := now.Sub(info.ModTime())
				if age < exportRetentionAge {
					return nil
				}
			}
			out = append(out, fileEntry{
				absPath:  path,
				size:     info.Size(),
				modTime:  info.ModTime(),
				category: cat,
			})
			return nil
		})
	}
	return out
}

// isPathWithinDir 判断 path 是否在 dir 之内（含等于）。
// 与 api.go isPathWithinDir 语义一致，用于路径穿越防护。
func isPathWithinDir(path, dir string) bool {
	p := filepath.Clean(path)
	d := filepath.Clean(dir)
	if p == d {
		return true
	}
	return strings.HasPrefix(p, d+string(os.PathSeparator))
}

// ExtractSourceID 从文件名提取 source ID（如 "proxy/123.mp4" → 123）。
// 失败返回 -1。供 api.go 的 ShouldDelete 回调使用。
func ExtractSourceID(absPath, dataDir string) int64 {
	rel, err := filepath.Rel(dataDir, absPath)
	if err != nil {
		return -1
	}
	// rel 形如 "proxy/123.mp4" 或 "strip/123/strip_001.jpg" 或 "waveform/123.json"
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return -1
	}
	// 第一级子目录是分类，第二级的第一段是 source ID
	// 对于 strip/123/strip_001.jpg，parts[1]="123"
	// 对于 proxy/123.mp4，parts[1]="123.mp4" 需要去掉扩展名
	name := parts[1]
	// 去掉扩展名（如有）
	if idx := strings.IndexByte(name, '.'); idx > 0 {
		name = name[:idx]
	}
	// 去掉质量后缀（如 "456_480" → "456"）
	if idx := strings.IndexByte(name, '_'); idx > 0 {
		name = name[:idx]
	}
	id, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return -1
	}
	return id
}
