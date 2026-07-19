package diskstat

import (
	"log"
	"os"
	"path/filepath"
)

// 数据目录分类常量（与 dataDir 子目录命名一致）
const (
	CategoryProxy      = "proxy"      // 代理视频文件（可重新生成，成本高）
	CategoryStrip      = "strip"      // 条带缩略图（可重新生成）
	CategoryFrames     = "frames"     // 帧截图（项目内，可重新生成）
	CategoryFileFrames = "file_frames" // 未导入文件的帧预览（可重新生成）
	CategoryWaveform   = "waveform"   // 波形数据（可重新生成）
	CategoryExport     = "export"     // 导出文件（30 天后可清理）
	CategoryUploads    = "uploads"    // 上传源文件（永不自动清理）
	CategoryOther      = "other"      // 其他未分类文件
)

// DataDirUsage 表示 dataDir 各分类的磁盘占用情况 (v5.10)。
type DataDirUsage struct {
	Total      int64            // dataDir 总占用字节数（所有分类之和）
	ByCategory map[string]int64 // 分类占用字节数，key 为 CategoryXxx 常量
	CountByCat map[string]int   // 分类文件数量
	Free       int64            // 磁盘剩余字节数
	TotalDisk  int64            // 磁盘总容量字节数
	// DiskFreePercent v5.11 新增：剩余空间百分比（Free / TotalDisk * 100，保留 2 位小数）。
	// TotalDisk==0 时为 0（DiskStats 失败或根目录不可访问）。
	DiskFreePercent float64
}

// classifyByRelPath 根据文件相对于 dataDir 的路径返回分类名。
// 第一级子目录决定分类，未匹配的归入 other。
func classifyByRelPath(rel string) string {
	// rel 形如 "proxy/1.mp4" 或 "strip/12/strip_001.jpg"
	if rel == "" || rel == "." {
		return CategoryOther
	}
	first := rel
	if idx := indexByte(rel, os.PathSeparator); idx >= 0 {
		first = rel[:idx]
	}
	// 兼容 windows 反斜杠分隔符（filepath.Walk 已归一为 Separator，但保险起见）
	if idx := indexByte(rel, '/'); idx >= 0 && idx < len(first) {
		first = rel[:idx]
	}
	switch first {
	case CategoryProxy, CategoryStrip, CategoryFrames, CategoryFileFrames,
		CategoryWaveform, CategoryExport, CategoryUploads:
		return first
	default:
		return CategoryOther
	}
}

// indexByte 返回 b 在 s 中首次出现的位置，未找到返回 -1。
// 不使用 strings.IndexByte 是为了避免引入 strings 包（diskstat 原本无此依赖，保持最小化）。
func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// GetDataDirUsage 遍历 dataDir 计算各分类磁盘占用 (v5.10)。
// 仅统计常规文件大小，跳过目录自身（目录 inode 不计入）。
// 失败时返回错误，部分统计结果仍可用于诊断。
//
// v5.12 P2-2 修复: 入口处使用 EvalSymlinks 解析 dataDir 真实路径，
// 与 cleanup.Run 行为一致。修复前 dataDir 为符号链接时 filepath.Walk 不跟随，
// 导致 stats 端点返回 0 占用（cleanup 已在 v5.10.1 P1-BE-3 修复，此处同步）。
// EvalSymlinks 失败时记录 warning 日志并回退到原路径（与 cleanup.Run fallback 一致）。
func GetDataDirUsage(dataDir string) (*DataDirUsage, error) {
	u := &DataDirUsage{
		ByCategory: make(map[string]int64, 8),
		CountByCat: make(map[string]int, 8),
	}
	// v5.12 P2-2: 解析符号链接得到真实路径（与 cleanup.Run 一致）。
	// 失败时 fallback 到原路径，由后续 os.Stat 返回明确错误。
	resolvedDataDir := dataDir
	if resolved, evalErr := filepath.EvalSymlinks(dataDir); evalErr == nil {
		resolvedDataDir = resolved
	} else {
		// EvalSymlinks 失败时记录 warning，回退到原路径（与 cleanup.Run 一致）
		log.Printf("GetDataDirUsage: EvalSymlinks(%q) failed: %v (fallthrough to original path)", dataDir, evalErr)
	}
	// 根目录不存在时返回错误（filepath.Walk 会调用 walkFn(root,nil,err) 但返回 nil，吞掉根错误）
	if _, statErr := os.Stat(resolvedDataDir); statErr != nil {
		return u, statErr
	}
	// 磁盘剩余/总容量（跨平台）
	// P1-BE-2: DiskStats 失败不再静默吞掉，记录警告日志便于诊断；
	// Free/TotalDisk 保持 0 值，由调用方（如 cleanup.Run）检测 TotalDisk==0
	// 时跳过紧急判断，避免假紧急清理误删用户近期文件。
	if free, total, err := DiskStats(resolvedDataDir); err == nil {
		u.Free = free
		u.TotalDisk = total
		// v5.11: 计算剩余空间百分比，TotalDisk==0 时保持 0（DiskStats 失败已记录 warning）
		if total > 0 {
			// 保留 2 位小数：Free/Total*100 后四舍五入到 0.01
			pct := float64(free) * 100.0 / float64(total)
			u.DiskFreePercent = float64(int(pct*100+0.5)) / 100.0
		}
	} else {
		log.Printf("warning: DiskStats(%q) failed: %v (Free/TotalDisk reported as 0)", resolvedDataDir, err)
	}
	// 遍历 resolvedDataDir 计算分类占用
	// Walk 不跟随符号链接（默认行为），避免符号链接循环或越界
	// 注：resolvedDataDir 已是真实路径，子目录通过 filepath.Join 拼接得到真实路径，
	// 故不会出现"dataDir 为 symlink 时静默失效"。
	walkErr := filepath.Walk(resolvedDataDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// 单个文件访问错误（如权限不足）不中断整体统计
			return nil
		}
		if info == nil || info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(resolvedDataDir, path)
		if relErr != nil {
			return nil
		}
		cat := classifyByRelPath(rel)
		size := info.Size()
		u.ByCategory[cat] += size
		u.CountByCat[cat]++
		u.Total += size
		return nil
	})
	if walkErr != nil {
		return u, walkErr
	}
	return u, nil
}

// IsDiskFreeLow 判断 dataDir 所在磁盘剩余空间是否低于阈值 (v5.11)。
// thresholdBytes <= 0 时永远返回 false（禁用告警，向后兼容）。
// DiskStats 失败时返回 false（保守不告警，与 v5.10.1 P1-BE-2 修复一致：
// 避免基于 Free=0 的假告警打扰用户；同时 TotalDisk==0 时也无法判定真实剩余）。
func IsDiskFreeLow(dataDir string, thresholdBytes int64) bool {
	if thresholdBytes <= 0 {
		return false
	}
	free, total, err := DiskStats(dataDir)
	if err != nil || total <= 0 {
		return false
	}
	return free < thresholdBytes
}
