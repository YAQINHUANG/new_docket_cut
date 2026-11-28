// Package cleanup 实现 dataDir 的 LRU 清理策略 (v5.10)。
//
// v5.10.1: 仅由手动 POST /api/storage/cleanup 端点触发，启动/导入/导出后不再自动调用
// （回归需求文档 P-06「系统不自动删除任何文件」）。
//
// 清理优先级（从低到高保留价值）：
//  1. export/ 中超过 30 天的导出文件（紧急模式跳过 30 天限制）
//  2. frames/ 帧截图（可重新生成，成本低）
//  3. file_frames/ 未导入文件的帧预览（可重新生成）
//  4. waveform/ 波形数据（可重新生成，需 ShouldDelete 校验防误删活跃源）
//  5. strip/ 条带缩略图（可重新生成，需 ShouldDelete 校验）
//  6. proxy/ 代理视频文件（可重新生成但成本高，需 ShouldDelete 校验，最后清理）
//  7. uploads/ 上传源文件（永不清理）
//
// 安全保证：
//   - 路径穿越校验：所有删除路径必须在 dataDir 内（EvalSymlinks 解析符号链接）
//   - 共享文件保护：通过 ShouldDelete 回调由调用方实现 DB 校验
//   - DiskStats 失败保护：TotalDisk==0 时不触发紧急模式，避免假清理误删活跃文件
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
	// 当 DiskStats 失败（usage.TotalDisk==0）时，紧急模式被跳过，
	// 避免基于 Free=0 的假紧急清理误删用户近期 export 文件 (P1-BE-2)。
	MinFreeBytes int64
	// CleanupThresholdBytes 清理触发阈值，dataDir 占用超过此值触发 LRU 清理。
	CleanupThresholdBytes int64
	// ShouldDelete 由调用方提供的回调，用于判断文件是否可删除。
	// 返回 false 时跳过该文件（如 proxy 文件对应的 source 仍在 DB 中）。
	// nil = 始终允许删除（仅按分类规则和年龄判断）。
	// 参数：category 文件分类（proxy/strip/waveform/...），absPath 文件绝对路径。
	ShouldDelete func(category, absPath string) bool
	// Remove 将引用校验与物理删除放进调用方持有的同一个路径 lease。
	Remove func(category, absPath string, remove func() error) (bool, error)
}

// Result 是清理结果统计。
type Result struct {
	DeletedFiles  int                      `json:"deleted_files"`
	FreedBytes    int64                    `json:"freed_bytes"`
	EmergencyMode bool                     `json:"emergency_mode"`
	Categories    map[string]CategoryStats `json:"categories"`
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
	info     os.FileInfo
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
	// P1-BE-3: 使用 EvalSymlinks 解析符号链接，避免 dataDir 为符号链接时
	// filepath.Walk 不跟随导致 cleanup 静默失效（参考 filepath.Walk 默认不跟随 symlink）。
	dataAbs, absErr := filepath.Abs(cfg.DataDir)
	if absErr != nil {
		result.Reason = fmt.Sprintf("invalid data_dir: %v", absErr)
		return result, absErr
	}
	if resolved, evalErr := filepath.EvalSymlinks(dataAbs); evalErr == nil {
		dataAbs = resolved
	} else {
		// EvalSymlinks 失败时（如路径不存在），fallthrough 到 Stat 检查并返回明确错误
		log.Printf("cleanup: EvalSymlinks(%q) failed: %v (fallthrough to Stat)", dataAbs, evalErr)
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
	// P1-BE-2: DiskStats 失败时 usage.TotalDisk==0 且 usage.Free==0，
	// 此时不能基于 Free==0 触发紧急模式（会误删用户近期 export 文件）。
	// 仅在 TotalDisk>0 时（即 DiskStats 成功）才允许紧急模式判断。
	if usage.TotalDisk > 0 && usage.Free < cfg.MinFreeBytes {
		// 紧急模式：剩余空间低于阈值，需释放 (deficit + 10% buffer) 以恢复到 MinFreeBytes 以上
		emergency = true
		deficit := cfg.MinFreeBytes - usage.Free
		targetFree = deficit + deficit/10
	} else if usage.TotalDisk == 0 && cfg.MinFreeBytes > 0 {
		log.Printf("cleanup: skip emergency mode, DiskStats unavailable (TotalDisk=0, MinFreeBytes=%d)", cfg.MinFreeBytes)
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
	root, err := os.OpenRoot(dataAbs)
	if err != nil {
		return result, err
	}
	defer root.Close()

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
		var removed bool
		var rmErr error
		remove := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(dataAbs, c.absPath)
			if err != nil {
				return err
			}
			resolved, err := filepath.EvalSymlinks(c.absPath)
			if err != nil {
				return err
			}
			if resolved != c.absPath {
				return fmt.Errorf("cleanup candidate directory changed")
			}
			current, err := root.Lstat(rel)
			if err != nil {
				return err
			}
			if !os.SameFile(c.info, current) || !current.Mode().IsRegular() {
				return fmt.Errorf("cleanup candidate changed")
			}
			return root.Remove(rel)
		}
		if cfg.Remove != nil {
			removed, rmErr = cfg.Remove(c.category, c.absPath, remove)
		} else {
			rmErr = remove()
			removed = rmErr == nil
		}
		if rmErr != nil {
			log.Printf("cleanup: remove failed: %v", rmErr)
			continue
		}
		if !removed {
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
//
// uploads/ 不收集（永不清理）
//
// P1-BE-3: dataDir 已由 Run() 中 EvalSymlinks 解析为真实路径，
// 子目录通过 filepath.Join 拼接得到真实路径，filepath.Walk 默认不跟随 symlink
// 但 dataDir 本身已是真实路径，故不会出现"dataDir 为 symlink 时静默失效"。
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
			if err != nil || info == nil || !info.Mode().IsRegular() {
				return nil
			}
			// 路径穿越校验：确保文件在 dataDir 内（防御性，正常情况下不会越界）
			// P1-BE-4: 与 api.go isPathWithinDir 保持一致，使用 EvalSymlinks 解析真实路径，
			// 防止通过符号链接逃逸 dataDir 边界。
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
				info:     info,
			})
			return nil
		})
	}
	return out
}

// isPathWithinDir 判断 path 是否在 dir 之内（含等于）。
// P1-BE-4: 与 api.go isPathWithinDir 语义一致，使用 EvalSymlinks 解析符号链接，
// 防止通过 symlink 逃逸 dataDir 边界。EvalSymlinks 失败时降级为 filepath.Clean 比较
// （保持原有行为，避免破坏正常场景）。
func isPathWithinDir(path, dir string) bool {
	p := filepath.Clean(path)
	d := filepath.Clean(dir)
	// 尝试解析符号链接得到真实路径
	if realPath, err := filepath.EvalSymlinks(p); err == nil {
		p = realPath
	}
	if realDir, err := filepath.EvalSymlinks(d); err == nil {
		d = realDir
	}
	if p == d {
		return true
	}
	return strings.HasPrefix(p, d+string(os.PathSeparator))
}

// ExtractSourceID 从文件名提取 source ID（如 "proxy/123.mp4" → 123）。
// 失败返回 -1。供 api.go 的 ShouldDelete 回调使用。
func ExtractSourceID(absPath, dataDir string) int64 {
	base, err := filepath.Abs(dataDir)
	if err != nil {
		return -1
	}
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	absPath, err = filepath.Abs(absPath)
	if err != nil {
		return -1
	}
	rel, err := filepath.Rel(base, absPath)
	if err != nil || !filepath.IsLocal(rel) {
		return -1
	}
	// rel 形如 "proxy/123.mp4" 或 "strip/123/strip_001.jpg" 或 "waveform/123.json"
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return -1
	}
	name := parts[1]
	switch parts[0] {
	case diskstat.CategoryProxy:
		if len(parts) != 2 || !strings.HasSuffix(name, ".mp4") {
			return -1
		}
		name = strings.TrimSuffix(strings.TrimSuffix(name, ".mp4"), "_480")
	case diskstat.CategoryWaveform:
		if len(parts) != 2 || !strings.HasSuffix(name, ".json") {
			return -1
		}
		name = strings.TrimSuffix(name, ".json")
	case diskstat.CategoryStrip:
		if len(parts) < 3 {
			return -1
		}
	default:
		return -1
	}
	if id, task, ok := strings.Cut(name, "-import-"); ok {
		// 任务产物格式为 <source>-import-<unix-nano>-<task>，其他版本名仍保留。
		stamp, seq, valid := strings.Cut(task, "-")
		stampID, stampErr := strconv.ParseInt(stamp, 10, 64)
		seqID, seqErr := strconv.ParseUint(seq, 10, 64)
		if !valid || stampErr != nil || stampID <= 0 || seqErr != nil || seqID == 0 {
			return -1
		}
		name = id
	}
	id, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return -1
	}
	return id
}
