package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
	"videoeditor/internal/media"
)

// MaxMarkerPositionSec 标记点 position_sec 上限（24 小时），addMarker 与 restoreProjectTx 共用。
const MaxMarkerPositionSec = 86400

// MaxKeyframeTimeSec 关键帧 time_sec 上限（24 小时），与 MaxMarkerPositionSec 对齐 (D7 v3.4)。
// 防止存储明显无效值（如 99999s 的关键帧，远超任何片段时长，插值永远不到达）。
const MaxKeyframeTimeSec = 86400

// ErrNothingToUndo / ErrNothingToRedo 供 API 层 errors.Is 区分 400 与 500 (v4.7 P2-CORR-1)。
var (
	ErrNothingToUndo                     = errors.New("nothing to undo")
	ErrNothingToRedo                     = errors.New("nothing to redo")
	ErrProjectNotFound                   = errors.New("project not found")
	ErrProjectSourceReferencedExternally = errors.New("project source is referenced by another project")
	ErrAmbiguousUploadReceipt            = errors.New("legacy upload receipt matches multiple sources")
	ErrSourceNotFound                    = errors.New("source not found")
)

// Store 封装 SQLite 数据访问。mu 用于保护需要读-改-写串行化的操作（如权重更新），避免并发丢失更新 (L-05)。
type Store struct {
	db                *sql.DB
	mu                sync.Mutex
	defaultProjectFPS int
	// sourcePathLeases 保护 Source 路径生命周期与物理 cleanup 之间的并发关系。
	sourcePathLeases *sourcePathLeaseManager
	// lifecycleTestHook 仅供确定性并发测试固定交错窗口；生产默认 nil，不参与业务控制流。
	lifecycleTestHook func(string)
}

// maxHistoryStack 是 undo/redo 栈各自的最大深度，超过此数量自动裁剪最旧记录，
// 防止 snaps 表长期运行无限制膨胀 (P1-4 v3.7)。
const maxHistoryStack = 50

type Project struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	AspectRatio  string `json:"aspect_ratio"`
	ProjectFPS   int    `json:"project_fps"`
	Version      int    `json:"version"`
	HistoryEpoch *int64 `json:"history_epoch,string,omitempty"`
}
type Source struct {
	HasAudio    *bool   `json:"-"` // nil 表示历史数据未记录音轨
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"project_id"`
	Path        string  `json:"path"`
	DisplayName string  `json:"display_name,omitempty"`
	UploadKey   string  `json:"-"` // 初次上传时保存，重链只改变 Path。
	ProxyPath   string  `json:"proxy_path"`
	DurationSec float64 `json:"duration_sec"`
	Status      string  `json:"status"`
	// New fields for slice 2:
	QuickHash        string  `json:"quick_hash"`
	ContentHash      string  `json:"content_hash,omitempty"`
	Codec            string  `json:"codec"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Fps              float64 `json:"fps"`
	Rotation         int     `json:"rotation"`
	IsHDR            bool    `json:"is_hdr"`
	Proxy480         string  `json:"proxy480"`
	StripDir         string  `json:"strip_dir"`
	Bitrate          int     `json:"bitrate"`     // 总码率(bps)
	FrameCount       int64   `json:"frame_count"` // 视频帧数
	FileSize         int64   `json:"file_size"`   // 源文件大小（字节）
	FileModTimeNS    int64   `json:"-"`
	InputDurationSec float64 `json:"-"`
	OriginalLocation string  `json:"-"`
	WaveformPath     string  `json:"waveform_path"` // 音频波形 JSON 路径 (L-19)
}

func (src Source) ProcessingDuration() float64 {
	return max(src.InputDurationSec, src.DurationSec)
}

type SourceMeta struct {
	HasAudio                             *bool
	QuickHash, ContentHash, Codec        string
	Width, Height                        int
	Fps                                  float64
	Rotation                             int
	IsHDR                                bool
	DurationSec                          float64
	InputDurationSec                     float64
	Bitrate                              int
	FrameCount, FileSize, FileModTimeNS  int64
	Proxy720, Proxy480, StripDir, Status string
	WaveformPath                         string // 音频波形 JSON 路径 (L-19)
	OriginalLocation                     string
}

type Export struct {
	ID                int64  `json:"id"`
	ProjectID         int64  `json:"project_id"`
	File              string `json:"file"`
	DisplayName       string `json:"display_name,omitempty"`
	Params            string `json:"params"`
	CreatedAt         string `json:"created_at"`
	Status            string `json:"status"`
	OutputOwner       string `json:"-"` // private reservation proof, retained by SQLite backups
	OutputFingerprint string `json:"-"`
	// v5.15 P-07: 导出取消与失败恢复相关字段（向后兼容，旧记录 NULL/0）
	ErrorCode  string  `json:"error_code,omitempty"`  // 错误分类枚举（cancelled/timeout/oom/codec/io/probe/panic/interrupted/unknown）
	LastError  string  `json:"last_error,omitempty"`  // 截断后的错误描述（≤500 字符）
	FinishedAt string  `json:"finished_at,omitempty"` // 结束时间 RFC3339
	RetryCount int     `json:"retry_count,omitempty"` // 自动重试次数
	Progress   float64 `json:"progress,omitempty"`    // 进度 0-1
}

type Clip struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"project_id"`
	SourceID  int64   `json:"source_id"`
	InFrame   int     `json:"in_frame"`
	OutFrame  int     `json:"out_frame"`
	SortOrder int     `json:"sort_order"`
	TX        float64 `json:"tx"`
	TY        float64 `json:"ty"`
	Scale     float64 `json:"scale"`
	Rotation  float64 `json:"rotation"`
	FitMode   string  `json:"fit_mode"`
	FlipH     bool    `json:"flip_h"`
	FlipV     bool    `json:"flip_v"`
	GroupID   int64   `json:"group_id"`
	FrameFPS  int     `json:"frame_fps"`
	Speed     float64 `json:"speed"`
	Volume    float64 `json:"volume"`
	Muted     bool    `json:"muted"`
	// 色彩调色 (L-02)
	Brightness  float64 `json:"brightness"`
	Contrast    float64 `json:"contrast"`
	Saturation  float64 `json:"saturation"`
	Temperature float64 `json:"temperature"`
	Tint        float64 `json:"tint"`
	// 音频淡入淡出 (L-10)
	FadeInSec  float64 `json:"fade_in_sec"`
	FadeOutSec float64 `json:"fade_out_sec"`
	// 倒放 (L-15)
	Reverse           bool    `json:"reverse"`
	FreezeDurationSec float64 `json:"freeze_duration_sec,omitempty"`
}

type ClipInput struct {
	ID       int64   `json:"id"` // 0 表示新片段；非 0 表示保持该已有片段的 ID
	SourceID int64   `json:"source_id"`
	InFrame  int     `json:"in_frame"`
	OutFrame int     `json:"out_frame"`
	TX       float64 `json:"tx"`
	TY       float64 `json:"ty"`
	Scale    float64 `json:"scale"`
	Rotation float64 `json:"rotation"`
	FitMode  string  `json:"fit_mode"`
	FlipH    bool    `json:"flip_h"`
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
	// 色彩调色 (L-02)
	Brightness  float64 `json:"brightness"`
	Contrast    float64 `json:"contrast"`
	Saturation  float64 `json:"saturation"`
	Temperature float64 `json:"temperature"`
	Tint        float64 `json:"tint"`
	// 音频淡入淡出 (L-10)
	FadeInSec  float64 `json:"fade_in_sec"`
	FadeOutSec float64 `json:"fade_out_sec"`
	// 倒放 (L-15)
	Reverse           bool    `json:"reverse"`
	FreezeDurationSec float64 `json:"freeze_duration_sec,omitempty"`
}

// Keyframe 表示片段某属性的关键帧动画节点 (L-20)。
type Keyframe struct {
	ID        int64   `json:"id"`
	ClipID    int64   `json:"clip_id"`
	Property  string  `json:"property"` // tx/ty/scale/rotation/brightness/contrast/saturation
	TimeSec   float64 `json:"time_sec"` // 片段内时间位置（秒）
	Value     float64 `json:"value"`
	Easing    string  `json:"easing"` // linear/ease_in/ease_out/ease_in_out
	CreatedAt string  `json:"created_at"`
}

const schema = `
CREATE TABLE IF NOT EXISTS projects (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
  path TEXT NOT NULL, proxy_path TEXT NOT NULL DEFAULT '',
  duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending',
  import_generation INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS clips (
  id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
  source_id INTEGER NOT NULL, in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL,
  sort_order INTEGER NOT NULL);`

func Open(path string) (*Store, error) {
	return OpenWithProjectFPS(path, 30)
}

func sqliteDSN(path string) (string, bool, error) {
	var databaseURL *url.URL
	switch {
	case path == ":memory:":
		databaseURL = &url.URL{Scheme: "file", Opaque: ":memory:"}
	case strings.HasPrefix(path, "file:"):
		var err error
		databaseURL, err = url.Parse(path)
		if err != nil {
			return "", false, err
		}
	default:
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", false, err
		}
		name := filepath.ToSlash(abs)
		if len(name) >= 2 && name[1] == ':' {
			name = "/" + name
		}
		databaseURL = &url.URL{Scheme: "file", Path: name}
	}
	q := databaseURL.Query()
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "busy_timeout(5000)")
	fsPath := databaseURL.Path
	if fsPath == "" {
		fsPath, _ = url.PathUnescape(databaseURL.Opaque)
	}
	smb := q.Get("mode") != "memory" && sqliteOnSMB(fsPath)
	if smb {
		// SMB mandatory byte-range locks can reject the ordinary shared to
		// exclusive upgrade even for one writer. This VFS takes a real
		// exclusive OS lock before use and holds it until the connection closes.
		q.Set("vfs", "unix-excl")
	}
	databaseURL.RawQuery = q.Encode()
	return databaseURL.String(), smb, nil
}

// OpenWithProjectFPS 使用服务的默认帧率初始化新项目和没有项目帧率的旧项目。
func OpenWithProjectFPS(path string, defaultFPS int) (*Store, error) {
	dsn, smb, err := sqliteDSN(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	opened := false
	defer func() {
		if !opened {
			_ = db.Close()
		}
	}()
	db.SetMaxOpenConns(1) // SQLite 写串行，单连接避免锁冲突
	if smb {
		// A rollback journal keeps the SQLite recovery protocol on the share
		// without requiring WAL shared-memory coordination on a network mount.
		var mode string
		if err := db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode); err != nil {
			return nil, fmt.Errorf("set SMB rollback journal: %w", err)
		}
		if mode != "delete" {
			return nil, fmt.Errorf("SMB rollback journal unavailable: %s", mode)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	// WAL 保持数据库级设置。外键和 busy_timeout 由每个连接的 DSN 设置。
	if !smb {
		if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
			return nil, fmt.Errorf("set WAL: %w", err)
		}
	}
	st := &Store{db: db, defaultProjectFPS: normalizeDefaultProjectFPS(defaultFPS), sourcePathLeases: newSourcePathLeaseManager()}
	ensureColumns := func(table string, columns [][2]string) error {
		for _, column := range columns {
			if err := st.ensureColumn(table, column[0], column[1]); err != nil {
				return err
			}
		}
		return nil
	}
	if err := ensureColumns("sources", [][2]string{
		{"display_name", "TEXT NOT NULL DEFAULT ''"},
		{"upload_key", "TEXT NOT NULL DEFAULT ''"},
		{"import_generation", "INTEGER NOT NULL DEFAULT 1"},
		{"quick_hash", "TEXT NOT NULL DEFAULT ''"},
		{"content_hash", "TEXT NOT NULL DEFAULT ''"},
		{"codec", "TEXT NOT NULL DEFAULT ''"},
		{"width", "INTEGER NOT NULL DEFAULT 0"},
		{"height", "INTEGER NOT NULL DEFAULT 0"},
		{"fps", "REAL NOT NULL DEFAULT 0"},
		{"rotation", "INTEGER NOT NULL DEFAULT 0"},
		{"is_hdr", "INTEGER NOT NULL DEFAULT 0"},
		{"proxy480", "TEXT NOT NULL DEFAULT ''"},
		{"strip_dir", "TEXT NOT NULL DEFAULT ''"},
		{"bitrate", "INTEGER NOT NULL DEFAULT 0"},
		{"frame_count", "INTEGER NOT NULL DEFAULT 0"},
		{"file_size", "INTEGER NOT NULL DEFAULT 0"},
		{"file_mtime_ns", "INTEGER NOT NULL DEFAULT 0"},
		{"input_duration_sec", "REAL NOT NULL DEFAULT 0"},
		{"original_location", "TEXT NOT NULL DEFAULT ''"},
		{"waveform_path", "TEXT NOT NULL DEFAULT ''"},
		{"has_audio", "INTEGER CHECK(has_audio IN (0,1))"},
	}); err != nil {
		return nil, err
	}
	// 必需表失败会使后续 API 无法工作，必须阻止 Store 启动；纯索引优化允许降级。
	execRequired := func(name, sqlStr string) error {
		if _, err := st.db.Exec(sqlStr); err != nil {
			return fmt.Errorf("migrate required %s: %w", name, err)
		}
		return nil
	}
	execBestEffort := func(sqlStr string) {
		if _, err := st.db.Exec(sqlStr); err != nil {
			log.Printf("store: migrate exec failed (sql=%q): %v", sqlStr, err)
		}
	}
	if err := execRequired("upload source identity", `CREATE UNIQUE INDEX IF NOT EXISTS idx_sources_upload_key
		ON sources(project_id,upload_key) WHERE upload_key<>''`); err != nil {
		return nil, err
	}
	if err := execRequired("source cleanup jobs table", `CREATE TABLE IF NOT EXISTS source_cleanup_jobs(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source_id INTEGER NOT NULL,
		paths_json TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','running','completed','failed')),
		attempts INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return nil, err
	}
	if err := execRequired("storage transfer jobs", `CREATE TABLE IF NOT EXISTS storage_transfer_jobs(id TEXT PRIMARY KEY,state TEXT NOT NULL CHECK(state IN ('preparing','committed','completed','rolled_back')),payload TEXT NOT NULL)`); err != nil {
		return nil, err
	}
	if err := execRequired("storage transfer operations", `CREATE TABLE IF NOT EXISTS storage_transfer_operations(id TEXT PRIMARY KEY,canceled INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return nil, err
	}
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_storage_transfer_jobs_pending ON storage_transfer_jobs(state) WHERE state IN ('preparing','committed')`)
	if err := execRequired("snaps table", `CREATE TABLE IF NOT EXISTS snaps(project_id INTEGER, stack TEXT, seq INTEGER, json TEXT)`); err != nil {
		return nil, err
	}
	if err := execRequired("exports table", `CREATE TABLE IF NOT EXISTS exports(id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT)`); err != nil {
		return nil, err
	}
	if err := execRequired("orphan cleanup receipts", orphanCleanupReceiptSchema); err != nil {
		return nil, err
	}
	if err := execRequired("export deletion receipts", exportDeletionSchema); err != nil {
		return nil, err
	}
	// 标记点表 (L-16)
	if err := execRequired("markers table", `CREATE TABLE IF NOT EXISTS markers(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		position_sec REAL NOT NULL,
		label TEXT NOT NULL DEFAULT '',
		color TEXT NOT NULL DEFAULT '#ff9500',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return nil, err
	}
	// 关键帧动画表 (L-20)
	if err := execRequired("keyframes table", `CREATE TABLE IF NOT EXISTS keyframes(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		clip_id INTEGER NOT NULL,
		property TEXT NOT NULL,
		time_sec REAL NOT NULL,
		value REAL NOT NULL,
		easing TEXT DEFAULT 'linear',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (clip_id) REFERENCES clips(id) ON DELETE CASCADE
	)`); err != nil {
		return nil, err
	}
	// idx_keyframes_clip(clip_id) 已删除：被 idx_keyframes_clip_time(clip_id, time_sec) 覆盖（复合索引可服务前缀查询）(P-5)
	// 显式 DROP 旧库残留索引，确保新库与 baseline-v1.0.md 文档一致（10 个索引）
	execBestEffort(`DROP INDEX IF EXISTS idx_keyframes_clip`)
	// 用户操作日志表 (L-07)，记录用户编辑操作，为后续 AI 学习剪辑策略提供数据基础
	if err := execRequired("user_actions table", `CREATE TABLE IF NOT EXISTS user_actions(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		action_type TEXT NOT NULL,
		clip_id INTEGER DEFAULT 0,
		params_json TEXT DEFAULT '',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return nil, err
	}
	// idx_user_actions_project(project_id) 已删除：是 idx_user_actions_project_type(project_id, action_type)
	// 和 idx_user_actions_project_created(project_id, created_at, id) 的纯左前缀，无查询收益反而增加写放大 (M-性能)
	execBestEffort(`DROP INDEX IF EXISTS idx_user_actions_project`)
	// 复合索引加速按 project_id + action_type 过滤的查询（如 ListActionsByTypes）(H-2)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_user_actions_project_type ON user_actions(project_id, action_type)`)
	// 复合索引加速 ListActionTimeline 的 WHERE project_id=? ORDER BY created_at ASC, id ASC 查询 (L-2)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_user_actions_project_created ON user_actions(project_id, created_at, id)`)
	// user_actions 扩展字段 (L-05)：session_id 关联会话，suggested_by_ai 标记操作源自 AI 建议采纳
	if err := st.ensureColumnUserActions("session_id", "TEXT"); err != nil {
		return nil, err
	}
	if err := st.ensureColumnUserActions("suggested_by_ai", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	// before_state/after_state 存储结构操作前后的 clips JSON 快照 (Task 4.1 Step 1)
	if err := st.ensureColumnUserActions("before_state", "TEXT"); err != nil {
		return nil, err
	}
	if err := st.ensureColumnUserActions("after_state", "TEXT"); err != nil {
		return nil, err
	}
	// AI 建议表 (L-05)，存储个性化建议记录，追踪采纳率
	if err := execRequired("ai_suggestions table", `CREATE TABLE IF NOT EXISTS ai_suggestions(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		clip_id INTEGER NOT NULL,
		suggestion_type TEXT NOT NULL,
		time_sec REAL,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
	)`); err != nil {
		return nil, err
	}
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_ai_suggestions_project ON ai_suggestions(project_id)`)
	// AI 策略权重表 (L-05)，存储项目级策略权重(指数移动平均更新)
	if err := execRequired("ai_strategy_weights table", `CREATE TABLE IF NOT EXISTS ai_strategy_weights(
		project_id INTEGER PRIMARY KEY,
		weights_json TEXT NOT NULL DEFAULT '{"split":0.2,"delete":0.2,"keep":0.2,"rotate":0.2,"zoom":0.2}',
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
	)`); err != nil {
		return nil, err
	}
	// AI 计划表 (L-06)，存储 LLM 生成的剪辑计划，用户可应用/拒绝
	// v5.20 P2-Perf-1: status 新增 'generating' 中间态；last_error 字段记录异步生成失败原因
	if err := execRequired("ai_plans table", `CREATE TABLE IF NOT EXISTS ai_plans(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		plan_json TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		last_error TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
	)`); err != nil {
		return nil, err
	}
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_ai_plans_project ON ai_plans(project_id)`)
	// v5.21 SEC-4 + PERF-3: 复合索引加速 WHERE status='generating'（RecoverStaleGeneratingPlans）
	// 与 CleanupOldAIPlans 的 status IN(...) AND created_at < ? 查询。
	// v5.21 PERF-4 修订：原注释提及 CountActiveGeneratingPlans 不准确——该函数查询
	// 条件为 project_id=? AND status='generating'，实际走 idx_ai_plans_project 索引。
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_ai_plans_status_created ON ai_plans(status, created_at)`)
	// v5.20 P2-Perf-1: 旧库迁移——为已存在的 ai_plans 表添加 last_error 列
	if err := st.ensureColumn("ai_plans", "last_error", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if err := st.ensureColumn("projects", "archived", "INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0,1))"); err != nil {
		return nil, err
	}
	if err := st.ensureColumn("projects", "version", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	if err := ensureColumns("clips", [][2]string{
		{"tx", "REAL NOT NULL DEFAULT 0"},
		{"ty", "REAL NOT NULL DEFAULT 0"},
		{"scale", "REAL NOT NULL DEFAULT 1"},
		{"rotation", "REAL NOT NULL DEFAULT 0"},
		{"fit_mode", "TEXT NOT NULL DEFAULT 'contain'"},
		{"flip_h", "INTEGER NOT NULL DEFAULT 0"},
		{"flip_v", "INTEGER NOT NULL DEFAULT 0"},
		{"group_id", "INTEGER NOT NULL DEFAULT 0"},
		{"frame_fps", "INTEGER NOT NULL DEFAULT 0"},
		{"speed", "REAL NOT NULL DEFAULT 1.0"},
		{"volume", "REAL NOT NULL DEFAULT 1.0"},
		{"muted", "INTEGER NOT NULL DEFAULT 0"},
		{"brightness", "REAL NOT NULL DEFAULT 0"},
		{"contrast", "REAL NOT NULL DEFAULT 1"},
		{"saturation", "REAL NOT NULL DEFAULT 1"},
		{"temperature", "REAL NOT NULL DEFAULT 0"},
		{"tint", "REAL NOT NULL DEFAULT 0"},
		{"fade_in_sec", "REAL NOT NULL DEFAULT 0"},
		{"fade_out_sec", "REAL NOT NULL DEFAULT 0"},
		{"reverse", "INTEGER NOT NULL DEFAULT 0"},
		{"freeze_duration_sec", "REAL NOT NULL DEFAULT 0 CHECK(freeze_duration_sec BETWEEN 0 AND 30)"},
	}); err != nil {
		return nil, err
	}
	if err := st.ensureColumn("projects", "aspect_ratio", "TEXT NOT NULL DEFAULT '16:9'"); err != nil {
		return nil, err
	}
	// v5.15 P-07: exports 表扩展字段，支持导出取消与失败恢复。
	// 使用 ALTER TABLE ADD COLUMN（默认 NULL/0），向后兼容旧版本数据：
	//   - error_code: 错误分类枚举（cancelled/timeout/oom/codec/io/probe/panic/interrupted/unknown）
	//   - last_error: 截断后的 ffmpeg stderr 关键错误信息（≤500 字符）
	//   - finished_at: 导出结束时间（RFC3339），用于审计与超时统计
	//   - retry_count: 自动重试次数（首次执行=0，重试一次=1，依此类推）
	//   - progress: 进度持久化（0-1），崩溃恢复时前端可见最后进度
	if err := ensureColumns("exports", [][2]string{
		{"display_name", "TEXT NOT NULL DEFAULT ''"},
		{"output_owner", "TEXT NOT NULL DEFAULT ''"},
		{"output_fingerprint", "TEXT NOT NULL DEFAULT ''"},
		{"error_code", "TEXT"},
		{"last_error", "TEXT"},
		{"finished_at", "DATETIME"},
		{"retry_count", "INTEGER NOT NULL DEFAULT 0"},
		{"progress", "REAL NOT NULL DEFAULT 0"},
	}); err != nil {
		return nil, err
	}
	if err := st.migrateHistorySchema(); err != nil {
		return nil, err
	}
	if err := st.migrateProjectFPS(); err != nil {
		return nil, err
	}
	if err := verifyRequiredSchema(st.db); err != nil {
		return nil, err
	}
	// 性能索引补全 (Task 4.2 Step 1)：覆盖高频查询路径
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_clips_project_sortorder ON clips(project_id, sort_order)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_project_hash ON sources(project_id, quick_hash)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_exports_project ON exports(project_id)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_markers_project_pos ON markers(project_id, position_sec)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_snaps_project_stack_seq ON snaps(project_id, stack, seq)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_keyframes_clip_time ON keyframes(clip_id, time_sec)`)
	// v4.2 P1-INDEX-1: clips.source_id 索引，消除 RefCount 全表扫描
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_clips_source ON clips(source_id)`)
	// v4.4 P2-7 / v4.5 P1-PERF-1: sources 各路径列索引，配合 CountSourcesByPath UNION 查询
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_path ON sources(path)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_proxy_path ON sources(proxy_path)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_proxy480 ON sources(proxy480)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_strip_dir ON sources(strip_dir)`)
	execBestEffort(`CREATE INDEX IF NOT EXISTS idx_sources_waveform_path ON sources(waveform_path)`)
	// P1-5 v3.5: 清理 D2 收窄白名单后的孤儿关键帧（scale/rotation/tx/ty 等已不在白名单内）。
	// 这些关键帧无 UI 删除入口，避免导出路径误应用。
	// 迁移幂等：非白名单行已清空时 DELETE 影响 0 行，开销可忽略；保留每次启动执行作为安全网，
	// 可兜底捕获未来代码路径意外写入的非白名单关键帧 (v4.2 复审：版本化跳过会丢失此安全网，故保留无条件执行)。
	if err := st.migrateKeyframeHistory(); err != nil {
		return nil, fmt.Errorf("migrate keyframe history: %w", err)
	}
	opened = true
	return st, nil
}

func (s *Store) Close() error { return s.db.Close() }

// SetLifecycleTestHookForTest 设置仅测试用的 Source 生命周期 hook。
// 生产调用方不应设置；nil（默认值）时不产生任何额外行为。
func (s *Store) SetLifecycleTestHookForTest(hook func(string)) {
	s.lifecycleTestHook = hook
}

func (s *Store) invokeLifecycleTestHook(name string) {
	if s.lifecycleTestHook != nil {
		s.lifecycleTestHook(name)
	}
}

// Exec 执行原始 SQL 语句，返回 sql.Result。用于测试或高级运维场景（如破坏单表以触发错误路径）。
func (s *Store) Exec(query string, args ...any) (sql.Result, error) {
	return s.db.Exec(query, args...)
}

// allowedEnsureTables 是 ensureColumn 允许操作的表名白名单。
// ensureColumn 仅在 Open 中以硬编码表名调用，白名单防止任何外部输入混入 SQL 拼接 (B16)。
// user_actions 在 Open 中由 ensureColumnUserActions 经硬编码列名调用，纳入白名单统一走 ensureColumn (L-1)。
// v5.15 P-07: 新增 exports 表，用于新增 error_code/last_error/finished_at/retry_count/progress 字段。
var allowedEnsureTables = map[string]bool{"sources": true, "clips": true, "projects": true, "user_actions": true, "exports": true, "ai_plans": true}

var requiredSchemaChecks = []struct {
	table string
	query string
}{
	{"projects", `SELECT id,name,version,aspect_ratio,history_epoch,project_fps FROM projects LIMIT 0`},
	{"sources", "SELECT " + sourceSelectFields + ",import_generation FROM sources LIMIT 0"},
	{"clips", `SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec,reverse,freeze_duration_sec FROM clips LIMIT 0`},
	{"snaps", `SELECT project_id,stack,seq,json FROM snaps LIMIT 0`},
	{"history_receipts", `SELECT operation_id,protocol,project_id,action,expected_version,expected_epoch,outcome,version,epoch FROM history_receipts LIMIT 0`},
	{"exports", "SELECT " + exportSelectFields + " FROM exports LIMIT 0"},
	{"markers", `SELECT id,project_id,position_sec,label,color,created_at FROM markers LIMIT 0`},
	{"keyframes", `SELECT id,clip_id,property,time_sec,value,easing,created_at FROM keyframes LIMIT 0`},
	{"user_actions", `SELECT id,project_id,action_type,clip_id,params_json,created_at,session_id,suggested_by_ai,before_state,after_state FROM user_actions LIMIT 0`},
	{"ai_suggestions", `SELECT id,project_id,clip_id,suggestion_type,time_sec,status,created_at FROM ai_suggestions LIMIT 0`},
	{"ai_strategy_weights", `SELECT project_id,weights_json,updated_at FROM ai_strategy_weights LIMIT 0`},
	{"ai_plans", `SELECT id,project_id,plan_json,status,created_at,last_error FROM ai_plans LIMIT 0`},
	{"source_cleanup_jobs", `SELECT id,source_id,paths_json,status,attempts,last_error,created_at,updated_at FROM source_cleanup_jobs LIMIT 0`},
	{"storage_transfer_jobs", `SELECT id,state,payload FROM storage_transfer_jobs LIMIT 0`},
	{"storage_transfer_operations", `SELECT id,canceled FROM storage_transfer_operations LIMIT 0`},
}

// verifyRequiredSchema 防止同名 VIEW 或缺少基础列的残缺表静默通过 IF NOT EXISTS。
func verifyRequiredSchema(db *sql.DB) error {
	for _, check := range requiredSchemaChecks {
		var objectType string
		err := db.QueryRow(`SELECT type FROM sqlite_schema WHERE name = ?`, check.table).Scan(&objectType)
		if err != nil {
			return fmt.Errorf("verify required table %s: %w", check.table, err)
		}
		if objectType != "table" {
			return fmt.Errorf("verify required table %s: object type is %s", check.table, objectType)
		}
		rows, err := db.Query(check.query)
		if err != nil {
			return fmt.Errorf("verify required columns %s: %w", check.table, err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("verify required columns %s: close rows: %w", check.table, err)
		}
	}
	return nil
}

// ensureColumn 检查表是否存在指定列，不存在则添加。
// 安全说明：SQLite 的 PRAGMA/ALTER TABLE 不支持参数占位符，故 table/col/decl 通过字符串拼接；
// 但三者均为 Open 中硬编码常量（不接收外部输入），并经 allowedEnsureTables 白名单二次校验，无注入风险 (B16)。
func (s *Store) ensureColumn(table, col, decl string) error {
	if !allowedEnsureTables[table] {
		return fmt.Errorf("migrate required column %s.%s: table is not allowed", table, col)
	}
	rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return fmt.Errorf("migrate required column %s.%s: inspect schema: %w", table, col, err)
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return fmt.Errorf("migrate required column %s.%s: scan schema: %w", table, col, err)
		}
		if name == col {
			found = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("migrate required column %s.%s: read schema: %w", table, col, err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("migrate required column %s.%s: close schema rows: %w", table, col, err)
	}
	if found {
		return nil
	}
	if _, err := s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + decl); err != nil {
		return fmt.Errorf("migrate required column %s.%s: %w", table, col, err)
	}
	return nil
}

// ensureColumnUserActions 为 user_actions 表添加列，复用 ensureColumn 白名单校验 (L-1)。
// 列名/声明均为硬编码常量，无注入风险 (L-05)。
func (s *Store) ensureColumnUserActions(col, decl string) error {
	return s.ensureColumn("user_actions", col, decl)
}

// nzf 零值或负值回退默认值（用于 speed 等需要正值的字段）
func nzf(v, def float64) float64 {
	if v <= 0 {
		return def
	}
	return v
}

func (s *Store) CreateProject(name string) (*Project, error) {
	r, err := s.db.Exec("INSERT INTO projects(name,project_fps) VALUES(?,?)", name, s.defaultProjectFPS)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	return &Project{ID: id, Name: name, AspectRatio: "16:9", ProjectFPS: s.defaultProjectFPS}, nil
}

func (s *Store) SetAspectRatio(id int64, r string) error {
	_, err := s.db.Exec("UPDATE projects SET aspect_ratio=? WHERE id=?", r, id)
	return err
}

func (s *Store) RenameProject(id int64, name string) error {
	_, err := s.db.Exec("UPDATE projects SET name=? WHERE id=?", name, id)
	return err
}

func (s *Store) DeleteProject(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 历史版本可能留下跨项目 clip→source 引用；在完成数据迁移前删除必须 fail-closed，
	// 否则会让其他项目片段悬空并触发共享物理文件误清理。
	var externalRefs int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM clips c
		JOIN sources s ON s.id=c.source_id
		WHERE s.project_id=? AND c.project_id<>?`, id, id).Scan(&externalRefs); err != nil {
		return fmt.Errorf("check external source references: %w", err)
	}
	if externalRefs > 0 {
		return ErrProjectSourceReferencedExternally
	}
	if err := preserveOtherProjectHistory(tx, id); err != nil {
		return err
	}

	// v4.4 P2-2: keyframes 由 clips 的 FK ON DELETE CASCADE 自动级联删除，无需手动 DELETE
	// ai_suggestions/ai_strategy_weights/ai_plans 由 projects 的 FK ON DELETE CASCADE 自动级联删除
	if _, err := tx.Exec("DELETE FROM clips WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM sources WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM exports WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM markers WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM user_actions WHERE project_id=?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM projects WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// DuplicateProjectData 在事务内把源项目被引用的素材、片段、标记点、关键帧复制到目标项目 (T5)。
// Source 记录归目标项目独立所有，物理路径保持共享；片段和关键帧分别按 ID 映射复制。
func (s *Store) DuplicateProjectData(srcPID, dstPID int64) error {
	_, err := s.duplicateProject(context.Background(), srcPID, dstPID)
	return err
}

func (s *Store) DuplicateProject(ctx context.Context, srcPID int64) (*Project, error) {
	return s.duplicateProject(ctx, srcPID, 0)
}

func (s *Store) duplicateProject(ctx context.Context, srcPID, dstPID int64) (*Project, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		snapshot, err := s.ListSources(srcPID)
		if err != nil {
			return nil, err
		}
		pathLease := s.AcquireSourcePathRead(sourceListPathStrings(snapshot))
		s.invokeLifecycleTestHook("duplicateProjectPathLease")
		s.mu.Lock()
		currentSources, readErr := s.ListSources(srcPID)
		if readErr != nil {
			s.mu.Unlock()
			pathLease.Release()
			return nil, readErr
		}
		if !sourceListCleanupPathsEqual(snapshot, currentSources) {
			s.mu.Unlock()
			pathLease.Release()
			continue
		}
		project, err := s.duplicateProjectDataLocked(ctx, srcPID, dstPID, currentSources)
		s.mu.Unlock()
		pathLease.Release()
		return project, err
	}
}

func (s *Store) duplicateProjectDataLocked(ctx context.Context, srcPID, dstPID int64, srcSources []Source) (*Project, error) {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var sourceName, sourceAspect string
	var sourceFPS int
	if err := tx.QueryRow("SELECT name,aspect_ratio,project_fps FROM projects WHERE id=?", srcPID).Scan(&sourceName, &sourceAspect, &sourceFPS); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	var target Project
	if dstPID == 0 {
		target.Name = sourceName + "(副本)"
		result, err := tx.Exec("INSERT INTO projects(name,aspect_ratio,history_epoch,project_fps) VALUES(?,?,1,?)", target.Name, sourceAspect, sourceFPS)
		if err != nil {
			return nil, err
		}
		dstPID, err = result.LastInsertId()
		if err != nil {
			return nil, err
		}
		s.invokeLifecycleTestHook("duplicateProjectInserted")
	}
	target.ID = dstPID
	if err := tx.QueryRow("SELECT name,aspect_ratio,project_fps FROM projects WHERE id=?", dstPID).Scan(&target.Name, &target.AspectRatio, &target.ProjectFPS); err != nil {
		return nil, err
	}
	srcClips, err := listClips(tx, srcPID)
	if err != nil {
		return nil, fmt.Errorf("list src clips: %w", err)
	}
	sourceByID := make(map[int64]Source, len(srcSources))
	for _, src := range srcSources {
		sourceByID[src.ID] = src
	}
	referencedSources := make([]Source, 0, len(srcSources))
	seenSourceIDs := make(map[int64]struct{}, len(srcSources))
	for _, clip := range srcClips {
		if _, seen := seenSourceIDs[clip.SourceID]; seen {
			continue
		}
		src, ok := sourceByID[clip.SourceID]
		if !ok {
			return nil, fmt.Errorf("resolve src source %d: not owned by project %d", clip.SourceID, srcPID)
		}
		seenSourceIDs[clip.SourceID] = struct{}{}
		referencedSources = append(referencedSources, src)
	}
	srcMarkers, err := listMarkers(tx, srcPID)
	if err != nil {
		return nil, fmt.Errorf("list src markers: %w", err)
	}
	srcKfs, err := listProjectKeyframes(tx, srcPID)
	if err != nil {
		return nil, fmt.Errorf("list src keyframes: %w", err)
	}

	// 同一原 Source 只复制一次；物理文件路径保持共享。
	sourceIDMap := make(map[int64]int64, len(referencedSources))
	for _, src := range referencedSources {
		newID, err := insertDuplicatedSource(tx, src, dstPID)
		if err != nil {
			return nil, err
		}
		sourceIDMap[src.ID] = newID
	}

	// 复制片段（保持顺序），建立 oldID→newID 映射用于关键帧复制
	clipIDMap := make(map[int64]int64, len(srcClips))
	for i, c := range srcClips {
		newSourceID, ok := sourceIDMap[c.SourceID]
		if !ok {
			return nil, fmt.Errorf("remap src source %d: mapping missing", c.SourceID)
		}
		scale := c.Scale
		if scale == 0 {
			scale = 1
		}
		fitMode := c.FitMode
		if fitMode == "" {
			fitMode = "contain"
		}
		r, err := tx.Exec(`INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec,reverse,freeze_duration_sec) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			dstPID, newSourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), c.Volume, c.Muted, c.Brightness, c.Contrast, c.Saturation, c.Temperature, c.Tint, c.FadeInSec, c.FadeOutSec, c.Reverse, c.FreezeDurationSec)
		if err != nil {
			return nil, fmt.Errorf("insert clip: %w", err)
		}
		newID, _ := r.LastInsertId()
		clipIDMap[c.ID] = newID
	}

	// 复制标记点
	for _, m := range srcMarkers {
		if _, err := tx.Exec("INSERT INTO markers(project_id,position_sec,label,color) VALUES(?,?,?,?)",
			dstPID, m.PositionSec, m.Label, m.Color); err != nil {
			return nil, fmt.Errorf("insert marker: %w", err)
		}
	}

	// 按映射复制关键帧到新片段
	for _, kf := range srcKfs {
		newClipID, ok := clipIDMap[kf.ClipID]
		if !ok {
			continue
		}
		if _, err := tx.Exec("INSERT INTO keyframes(clip_id,property,time_sec,value,easing) VALUES(?,?,?,?,?)",
			newClipID, kf.Property, kf.TimeSec, kf.Value, kf.Easing); err != nil {
			return nil, fmt.Errorf("insert keyframe: %w", err)
		}
	}

	if len(srcClips)+len(srcMarkers)+len(srcKfs) > 0 {
		if err := advanceHistoryVersion(tx, dstPID, false); err != nil {
			return nil, err
		}
	}
	if err := tx.QueryRow("SELECT version FROM projects WHERE id=?", dstPID).Scan(&target.Version); err != nil {
		return nil, err
	}
	s.invokeLifecycleTestHook("duplicateProjectBeforeCommit")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &target, nil
}

func (s *Store) GetProject(id int64) (*Project, error) {
	return getProject(s.db, id)
}

func getProject(q historyQueryer, id int64) (*Project, error) {
	var p Project
	err := q.QueryRow("SELECT id,name,aspect_ratio,version,project_fps FROM projects WHERE id=?", id).
		Scan(&p.ID, &p.Name, &p.AspectRatio, &p.Version, &p.ProjectFPS)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListProjects() ([]Project, error) {
	return s.listProjects(false)
}

func (s *Store) listProjects(archived bool) ([]Project, error) {
	rows, err := s.db.Query("SELECT id,name,history_epoch FROM projects WHERE archived=? ORDER BY id DESC", archived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Project, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.HistoryEpoch); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateSource(projectID int64, path string) (*Source, error) {
	return s.createSource(projectID, path, "", "", "", "", "", false)
}

// CreateSourceWithQuickHash 在创建 pending source 时一并写入请求阶段的快速指纹。
// 这样同一项目的后续并发导入可以看到候选记录，不必等待后台完整 hash 完成。
func (s *Store) CreateSourceWithQuickHash(projectID int64, path, quickHash string) (*Source, error) {
	return s.CreateSourceWithImportLocation(projectID, path, quickHash, "")
}

// CreateSourceWithImportLocation binds a source to the file inspected for import.
func (s *Store) CreateSourceWithImportLocation(projectID int64, path, quickHash, location string) (*Source, error) {
	return s.createSource(projectID, path, quickHash, "", "", "", location, true)
}

func (s *Store) CreateUploadedSource(projectID int64, path, displayName, contentHash string) (*Source, error) {
	return s.createSource(projectID, path, "", contentHash, displayName, filepath.Base(path), "", true)
}

// FindUploadReceiptSource 优先核对创建时登记的上传归属。没有归属的旧凭据
// 只能在项目、路径、摘要和导入代次唯一匹配时恢复。
func (s *Store) FindUploadReceiptSource(projectID int64, path, alternatePath, digest, sourceKey string, receiptGeneration int64) (int64, string, int64, error) {
	bindingRequired := sourceKey != ""
	if !bindingRequired {
		sourceKey = filepath.Base(path)
	}
	var id int64
	var generation int64
	var status, storedPath, storedDigest string
	err := s.db.QueryRow(`SELECT id,status,import_generation,path,content_hash FROM sources WHERE project_id=? AND upload_key=? AND upload_key<>''`,
		projectID, sourceKey).Scan(&id, &status, &generation, &storedPath, &storedDigest)
	if err == nil {
		if (storedPath == path || storedPath == alternatePath) && (storedDigest == "" || storedDigest == digest) {
			return id, status, generation, nil
		}
		return 0, "", 0, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, "", 0, err
	}
	if bindingRequired {
		return 0, "", 0, nil
	}
	var matches int
	err = s.db.QueryRow(`SELECT count(*),coalesce(min(id),0),coalesce(min(status),'') FROM sources WHERE project_id=? AND path IN (?,?)
		AND upload_key='' AND import_generation=? AND (content_hash='' OR content_hash=?)`,
		projectID, path, alternatePath, receiptGeneration, digest).Scan(&matches, &id, &status)
	if err != nil {
		return 0, "", 0, err
	}
	if matches > 1 {
		return 0, "", 0, ErrAmbiguousUploadReceipt
	}
	return id, status, receiptGeneration, nil
}

// ResumeUnpublishedUpload 恢复当前凭据，或在用户重传失败素材时原子接管为下一代次。
func (s *Store) ResumeUnpublishedUpload(id, projectID int64, path, sourceKey, digest string, expectedGeneration, generation int64) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE sources SET status='pending',import_generation=?,upload_key=?
		WHERE id=? AND project_id=? AND path=? AND import_generation=?
		AND upload_key IN ('',?) AND (content_hash='' OR content_hash=?)
		AND (status='failed' OR (status='pending' AND import_generation=?))`, generation, sourceKey, id, projectID, path, expectedGeneration, sourceKey, digest, generation))
}

// DiscardUnpublishedUpload 撤销尚未交付给客户端、也没有成功发布文件的待导入记录。
func (s *Store) DiscardUnpublishedUpload(id, projectID int64, path string) error {
	_, err := s.db.Exec(`DELETE FROM sources WHERE id=? AND project_id=? AND path=? AND import_generation=1 AND status='pending'
		AND NOT EXISTS (SELECT 1 FROM clips WHERE source_id=sources.id)`, id, projectID, path)
	return err
}

func (s *Store) createSource(projectID int64, path, quickHash, contentHash, displayName, uploadKey, location string, requireProject bool) (*Source, error) {
	pathLease := s.AcquireSourcePathRead([]string{path})
	defer pathLease.Release()
	if !requireProject {
		// CreateSource accepts the current entry without a prior fingerprint.
		location = SourceFileLocation(path, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	query := "INSERT INTO sources(project_id,path,quick_hash,content_hash,display_name,upload_key,original_location,status) VALUES(?,?,?,?,?,?,?,'pending')"
	args := []any{projectID, path, quickHash, contentHash, displayName, uploadKey, location}
	if requireProject {
		query = `INSERT INTO sources(project_id,path,quick_hash,content_hash,display_name,upload_key,original_location,status)
			SELECT ?, ?, ?, ?, ?, ?, ?, 'pending'
			WHERE EXISTS (SELECT 1 FROM projects WHERE id=?)`
		args = append(args, projectID)
	}
	r, err := s.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	if affected, affectedErr := r.RowsAffected(); affectedErr != nil {
		return nil, affectedErr
	} else if affected != 1 {
		return nil, ErrProjectNotFound
	}
	id, _ := r.LastInsertId()
	return &Source{ID: id, ProjectID: projectID, Path: path, DisplayName: displayName, UploadKey: uploadKey, QuickHash: quickHash, ContentHash: contentHash, Status: "pending", OriginalLocation: location}, nil
}

func (s *Store) UpdateSourceProxy(id int64, proxyPath string, durationSec float64, status string) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, proxyPath)
	defer pathLease.Release()
	r, err := s.db.Exec("UPDATE sources SET proxy_path=?,duration_sec=?,status=? WHERE id=?",
		proxyPath, durationSec, status, id)
	if err != nil {
		return err
	}
	return sourceRowsAffectedError(r)
}

func (s *Store) UpdateSourceMeta(id int64, m SourceMeta) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath)
	defer pathLease.Release()
	r, err := s.db.Exec(`UPDATE sources SET quick_hash=?,content_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,frame_count=?,file_size=?,file_mtime_ns=?,input_duration_sec=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,bitrate=?,status=?,waveform_path=?,has_audio=? WHERE id=?`,
		m.QuickHash, m.ContentHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.FrameCount, m.FileSize, m.FileModTimeNS, m.InputDurationSec, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Bitrate, m.Status, m.WaveformPath, m.HasAudio, id)
	if err != nil {
		return err
	}
	return sourceRowsAffectedError(r)
}

func sourceRowsAffectedError(r sql.Result) error {
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSourceNotFound
	}
	return nil
}

// GetSourceImportGeneration 读取导入任务的当前代次；代次不加入 Source 全量扫描，
// 以避免迁移字段扩散到历史 Source 查询和复制逻辑。
func (s *Store) GetSourceImportGeneration(id int64) (int64, error) {
	var generation int64
	err := s.db.QueryRow("SELECT import_generation FROM sources WHERE id=?", id).Scan(&generation)
	return generation, err
}

// FailPendingSourceImport 保留原有素材元数据，只结束仍在等待的当前任务。
func (s *Store) FailPendingSourceImport(id, projectID, generation int64) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE sources SET status='failed'
		WHERE id=? AND project_id=? AND import_generation=? AND status='pending'`, id, projectID, generation))
}

// UpdateSourceMetaIfGeneration 只允许当前项目和代次仍待导入的任务提交元数据。
// 返回 false 表示任务已陈旧、Source 已删除或项目归属已变化，不是数据库执行错误。
func (s *Store) UpdateSourceMetaIfGeneration(id, projectID, generation int64, m SourceMeta) (bool, error) {
	pathLease := s.sourcePathReadLeaseForUpdate(id, m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath)
	defer pathLease.Release()
	r, err := s.db.Exec(`UPDATE sources SET quick_hash=?,content_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,frame_count=?,file_size=?,file_mtime_ns=?,input_duration_sec=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,bitrate=?,status=?,waveform_path=?,has_audio=?,
		original_location=COALESCE(NULLIF(original_location,''),?) WHERE id=? AND project_id=? AND import_generation=? AND status='pending'`,
		m.QuickHash, m.ContentHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.FrameCount, m.FileSize, m.FileModTimeNS, m.InputDurationSec, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Bitrate, m.Status, m.WaveformPath, m.HasAudio, m.OriginalLocation, id, projectID, generation)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// UpdateSourceMetaIfGenerationAndCurrent 同时校验任务代次、项目归属、源路径和完整 hash。
// 重链任务使用该接口，避免仅做一次锁外 current 检查后又被新任务覆盖。
func (s *Store) UpdateSourceMetaIfGenerationAndCurrent(id, projectID, generation int64, expectedPath, expectedContentHash string, m SourceMeta) (bool, error) {
	pathLease := s.sourcePathReadLeaseForUpdate(id, expectedPath, m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath)
	defer pathLease.Release()
	r, err := s.db.Exec(`UPDATE sources SET quick_hash=?,content_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,frame_count=?,file_size=?,file_mtime_ns=?,input_duration_sec=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,bitrate=?,status=?,waveform_path=?,has_audio=? WHERE id=? AND project_id=? AND import_generation=? AND path=? AND content_hash=?`,
		m.QuickHash, m.ContentHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.FrameCount, m.FileSize, m.FileModTimeNS, m.InputDurationSec, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Bitrate, m.Status, m.WaveformPath, m.HasAudio, id, projectID, generation, expectedPath, expectedContentHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// UpdateSourceProxyIfGenerationAndCurrent 是重链任务的阶段失败 CAS。
func (s *Store) UpdateSourceProxyIfGenerationAndCurrent(id, projectID, generation int64, expectedPath, expectedContentHash, proxyPath string, durationSec float64, status string) (bool, error) {
	pathLease := s.sourcePathReadLeaseForUpdate(id, expectedPath, proxyPath)
	defer pathLease.Release()
	r, err := s.db.Exec("UPDATE sources SET proxy_path=?,duration_sec=?,status=? WHERE id=? AND project_id=? AND import_generation=? AND path=? AND content_hash=?",
		proxyPath, durationSec, status, id, projectID, generation, expectedPath, expectedContentHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// IsSourceImportCurrent 判断任务是否仍可提交或发布进度。
func (s *Store) IsSourceImportCurrent(id, projectID, generation int64) (bool, error) {
	var current bool
	err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM sources WHERE id=? AND project_id=? AND import_generation=?)", id, projectID, generation).Scan(&current)
	return current, err
}

// UpdateSourceMetaIfCurrent 仅在 source 仍指向 expectedPath 且完整 hash 未变化时更新元数据。
// 重链后台任务使用该 CAS 边界，防止旧任务覆盖随后提交的新重链结果。
func (s *Store) UpdateSourceMetaIfCurrent(id int64, expectedPath, expectedContentHash string, m SourceMeta) (bool, error) {
	pathLease := s.sourcePathReadLeaseForUpdate(id, expectedPath, m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath)
	defer pathLease.Release()
	r, err := s.db.Exec(`UPDATE sources SET quick_hash=?,content_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,frame_count=?,file_size=?,file_mtime_ns=?,input_duration_sec=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,bitrate=?,status=?,waveform_path=?,has_audio=? WHERE id=? AND path=? AND content_hash=?`,
		m.QuickHash, m.ContentHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.FrameCount, m.FileSize, m.FileModTimeNS, m.InputDurationSec, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Bitrate, m.Status, m.WaveformPath, m.HasAudio, id, expectedPath, expectedContentHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// UpdateSourceProxyIfCurrent 仅在 source 仍匹配重链任务的路径和完整 hash 时标记失败。
func (s *Store) UpdateSourceProxyIfCurrent(id int64, expectedPath, expectedContentHash, proxyPath string, durationSec float64, status string) (bool, error) {
	pathLease := s.sourcePathReadLeaseForUpdate(id, expectedPath, proxyPath)
	defer pathLease.Release()
	r, err := s.db.Exec("UPDATE sources SET proxy_path=?,duration_sec=?,status=? WHERE id=? AND path=? AND content_hash=?",
		proxyPath, durationSec, status, id, expectedPath, expectedContentHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

const sourceSelectFields = "id,project_id,path,proxy_path,duration_sec,status,quick_hash,content_hash,codec,width,height,fps,rotation,is_hdr,frame_count,file_size,file_mtime_ns,input_duration_sec,proxy480,strip_dir,bitrate,waveform_path,has_audio,display_name,upload_key,original_location"

func scanSource(row interface{ Scan(...any) error }) (Source, error) {
	var src Source
	err := row.Scan(&src.ID, &src.ProjectID, &src.Path, &src.ProxyPath, &src.DurationSec, &src.Status,
		&src.QuickHash, &src.ContentHash, &src.Codec, &src.Width, &src.Height, &src.Fps, &src.Rotation, &src.IsHDR, &src.FrameCount, &src.FileSize, &src.FileModTimeNS, &src.InputDurationSec,
		&src.Proxy480, &src.StripDir, &src.Bitrate, &src.WaveformPath, &src.HasAudio, &src.DisplayName, &src.UploadKey, &src.OriginalLocation)
	return src, err
}

func (s *Store) GetSource(id int64) (*Source, error) {
	src, err := scanSource(s.db.QueryRow("SELECT "+sourceSelectFields+" FROM sources WHERE id=?", id))
	if err != nil {
		return nil, err
	}
	return &src, nil
}

func (s *Store) FindSourceByHash(projectID int64, hash string) (*Source, error) {
	src, err := scanSource(s.db.QueryRow("SELECT "+sourceSelectFields+" FROM sources WHERE project_id=? AND quick_hash=?", projectID, hash))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &src, nil
}

type sourceExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertDuplicatedSource(exec sourceExecutor, src Source, targetProjectID int64) (int64, error) {
	r, err := exec.Exec(`INSERT INTO sources(project_id,path,proxy_path,duration_sec,status,quick_hash,content_hash,codec,width,height,fps,rotation,is_hdr,frame_count,file_size,file_mtime_ns,input_duration_sec,proxy480,strip_dir,bitrate,waveform_path,has_audio,display_name,original_location) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		targetProjectID, src.Path, src.ProxyPath, src.DurationSec, src.Status,
		src.QuickHash, src.ContentHash, src.Codec, src.Width, src.Height, src.Fps, src.Rotation, src.IsHDR, src.FrameCount, src.FileSize, src.FileModTimeNS, src.InputDurationSec, src.Proxy480, src.StripDir, src.Bitrate, src.WaveformPath, src.HasAudio, src.DisplayName, src.OriginalLocation)
	if err != nil {
		return 0, fmt.Errorf("insert duplicated source: %w", err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get duplicated source id: %w", err)
	}
	return id, nil
}

// DuplicateSourceToProject 在 targetProjectID 项目内创建 srcID 源的浅拷贝：
// 复制 DB 记录(所有元数据字段)，物理文件不复制(共享磁盘路径)，project_id 改为 targetProjectID。
// 用于跨项目粘贴时避免孤儿引用：目标项目删除后，当前项目的片段仍引用本地副本 (P1-A)。
func (s *Store) DuplicateSourceToProject(srcID, targetProjectID int64) (int64, error) {
	snapshot, err := s.GetSource(srcID)
	if err != nil {
		return 0, fmt.Errorf("get source: %w", err)
	}
	pathLease := s.AcquireSourcePathRead(sourcePathStrings(*snapshot))
	defer pathLease.Release()
	s.mu.Lock()
	defer s.mu.Unlock()

	var targetExists bool
	if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM projects WHERE id=?)", targetProjectID).Scan(&targetExists); err != nil {
		return 0, fmt.Errorf("check target project: %w", err)
	}
	if !targetExists {
		return 0, fmt.Errorf("target project missing: %d", targetProjectID)
	}
	src, err := s.GetSource(srcID)
	if err != nil {
		return 0, fmt.Errorf("get source: %w", err)
	}
	s.invokeLifecycleTestHook("afterDuplicateSourceRead")
	return insertDuplicatedSource(s.db, *src, targetProjectID)
}

// DeleteSource 删除指定 source 记录。
// 用于跨项目粘贴补偿：当 editWithHistory 失败时清理本轮新复制的源，避免孤儿残留 (P1-A)。
// 仅在无 clip 引用时调用；物理文件不在此删除(共享磁盘路径)。
func (s *Store) DeleteSource(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec("DELETE FROM sources WHERE id=? AND NOT EXISTS (SELECT 1 FROM clips WHERE clips.source_id=?)", id, id)
	return err
}

// DeleteSourceIfUnreferenced 仅删除当前没有 clip 引用的 source。
// 引用检查与 DELETE 在同一条 SQL 中完成，避免先 COUNT 再 DELETE 的竞态。
func (s *Store) DeleteSourceIfUnreferenced(id int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.db.Exec("DELETE FROM sources WHERE id=? AND NOT EXISTS (SELECT 1 FROM clips WHERE source_id=?)", id, id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// DeleteDuplicateSourceIfCurrent 仅在当前代次仍有同项目、同完整内容的 ready 源时删除临时源。
func (s *Store) DeleteDuplicateSourceIfCurrent(id, projectID, generation, candidateID int64, contentHash string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.db.Exec(`DELETE FROM sources WHERE id=? AND project_id=? AND import_generation=?
		AND EXISTS (SELECT 1 FROM projects WHERE id=?)
		AND NOT EXISTS (SELECT 1 FROM clips WHERE source_id=?)
		AND EXISTS (SELECT 1 FROM sources AS candidate WHERE candidate.id=? AND candidate.id<>sources.id
			AND candidate.project_id=? AND candidate.status='ready' AND candidate.content_hash=? AND candidate.content_hash<>'')`,
		id, projectID, generation, projectID, id, candidateID, projectID, contentHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

func (s *Store) ListSources(projectID int64) ([]Source, error) {
	return listSources(s.db, projectID)
}

func listSources(q historyQueryer, projectID int64) ([]Source, error) {
	rows, err := q.Query("SELECT "+sourceSelectFields+" FROM sources WHERE project_id=? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Source, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// ListAllSources 返回所有项目的 source 列表（v5.12 P-06 转移功能用）。
// 转移功能需扫描全部 source 更新 proxy_path/strip_dir/waveform_path，
// 不限项目范围（与 cleanup.Run 全盘扫描 shouldDeleteCleanupFile 一致）。
func (s *Store) ListAllSources() ([]Source, error) {
	rows, err := s.db.Query("SELECT " + sourceSelectFields + " FROM sources ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Source, 0, 64)
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// UpdateSourceStripDir 更新 source 的 strip_dir 字段（v5.12 P-06 转移功能用）。
// 转移 strip 目录到 HDD 后需更新 DB 中 strip_dir 路径，避免后续 cleanup 误删。
func (s *Store) UpdateSourceStripDir(id int64, stripDir string) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, stripDir)
	defer pathLease.Release()
	_, err := s.db.Exec("UPDATE sources SET strip_dir=? WHERE id=?", stripDir, id)
	return err
}

// UpdateSourceWaveformPath 更新 source 的 waveform_path 字段（v5.12 P-06 转移功能用）。
// 转移 waveform 文件到 HDD 后需更新 DB 中 waveform_path 路径，避免后续 cleanup 误删。
func (s *Store) UpdateSourceWaveformPath(id int64, waveformPath string) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, waveformPath)
	defer pathLease.Release()
	_, err := s.db.Exec("UPDATE sources SET waveform_path=? WHERE id=?", waveformPath, id)
	return err
}

// UpdateSourceProxyPath 仅更新 source 的 proxy_path 字段（v5.12.1 P1-5 修复）。
// 转移 proxy 文件后需更新 DB 中 proxy_path 路径，避免后续 cleanup 误删。
// 与 UpdateSourceProxy 区别：仅更新 proxy_path 一列，不覆盖 duration_sec/status，
// 避免转移操作意外重置 source 的元数据（v5.12 P0-5 审核发现 UpdateSourceProxy 会用 src.DurationSec/src.Status 覆盖，
// 而 src 是转移前从 DB 读取的快照，期间若 probe/transfer 改了 status 会丢失更新）。
func (s *Store) UpdateSourceProxyPath(id int64, proxyPath string) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, proxyPath)
	defer pathLease.Release()
	_, err := s.db.Exec("UPDATE sources SET proxy_path=? WHERE id=?", proxyPath, id)
	return err
}

// UpdateSourceProxy480Path 仅更新 source 的 proxy480 字段（v5.12.1 需求/UI P1-1 修复）。
// 转移 proxy_480 文件后需更新 DB 中 proxy480 路径，避免后续 cleanup 误删。
// v5.12 转移功能未更新 proxy480，导致转移后的 480p 代理仍指向旧路径 → 前端预览 404。
func (s *Store) UpdateSourceProxy480Path(id int64, proxy480Path string) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, proxy480Path)
	defer pathLease.Release()
	_, err := s.db.Exec("UPDATE sources SET proxy480=? WHERE id=?", proxy480Path, id)
	return err
}

// TransferPathUpdate 描述单个 source 的单字段路径更新（v5.12.1 P0-5 修复）。
// Field 取值：proxy_path / proxy480 / strip_dir / waveform_path
type TransferPathUpdate struct {
	SourceID int64
	Field    string // proxy_path | proxy480 | strip_dir | waveform_path
	NewPath  string
}

// TransferSourcePathsTx 事务化批量更新 source 路径字段（v5.12.1 P0-5 修复）。
// 用 BEGIN / COMMIT 包裹所有 UPDATE，避免逐字段独立提交导致部分更新：
//   - 全部成功 → COMMIT
//   - 任一失败 → ROLLBACK 并返回 error（已转移的文件不回滚，文件系统不可逆，由调用方标记 db_update_error）
//
// 本方法自行按 path lease → Store.mu 顺序串行化，调用方不能再用 WithLock 包裹，
// 避免先持有 Store.mu 再等待 cleanup path lease 造成锁顺序反转。
// v5.12.2 P0 修复：失败时返回 0 而非 updated 计数。事务 ROLLBACK 后实际更新行数为 0，
// 若返回 updated 会导致调用方误以为部分更新成功，前端显示「已更新 N 个 source 路径」
// 但 DB 中所有路径都是旧值，文件已物理转移但 DB 仍指向旧路径。
func (s *Store) TransferSourcePathsTx(updates []TransferPathUpdate) (int, error) {
	if len(updates) == 0 {
		return 0, nil
	}
	pathLease := s.sourcePathReadLeaseForUpdates(updates)
	defer pathLease.Release()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	updated := 0
	for _, u := range updates {
		var q string
		switch u.Field {
		case "proxy_path":
			q = "UPDATE sources SET proxy_path=? WHERE id=?"
		case "proxy480":
			q = "UPDATE sources SET proxy480=? WHERE id=?"
		case "strip_dir":
			q = "UPDATE sources SET strip_dir=? WHERE id=?"
		case "waveform_path":
			q = "UPDATE sources SET waveform_path=? WHERE id=?"
		default:
			// v5.12.2 P0-4: 失败时返回 0（事务 ROLLBACK 后无任何更新）
			return 0, fmt.Errorf("unsupported field %q (allowed: proxy_path|proxy480|strip_dir|waveform_path)", u.Field)
		}
		res, err := tx.Exec(q, u.NewPath, u.SourceID)
		if err != nil {
			// v5.12.2 P0-4: 失败时返回 0（事务 ROLLBACK 后无任何更新）
			return 0, fmt.Errorf("update source %d field %s: %w", u.SourceID, u.Field, err)
		}
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			updated++
		}
	}
	if err := tx.Commit(); err != nil {
		// v5.12.2 P0-4: 失败时返回 0（COMMIT 失败时事务已被自动回滚）
		return 0, fmt.Errorf("commit tx: %w", err)
	}
	committed = true
	return updated, nil
}

// RefCount 返回引用 sourceID 的 clip 数量。
func (s *Store) RefCount(sourceID int64) int {
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM clips WHERE source_id=?", sourceID).Scan(&n); err != nil {
		return 0 // 查询失败视为无引用
	}
	return n
}

// GetSourceRefCount 返回引用 sourceID 的 clip 数量（v5.12 P-06 引用计数）。
// 与 RefCount 语义相同但返回 error，便于调用方保守处理 DB 错误：
// shouldDeleteCleanupFile 在 DB 错误时需保守保留文件（避免误删活跃源）。
// SQL 使用 COUNT(*) 聚合函数，source 不存在时返回 (0, nil)（非 ErrNoRows）。
// 复用 idx_clips_source 索引（v4.2 P1-INDEX-1 已添加），避免全表扫描。
func (s *Store) GetSourceRefCount(sourceID int64) (int, error) {
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM clips WHERE source_id=?", sourceID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// OrphanSources 返回 projectID 下没有任何项目 clip 引用的源(供清理提示用)。
// Source 归属仍限定在 projectID，但引用判断必须覆盖所有项目，保护历史跨项目引用。
func (s *Store) OrphanSources(projectID int64) ([]Source, error) {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT `+sourceSelectFields+`
		FROM sources AS src
		WHERE src.project_id=?
		  AND NOT EXISTS (SELECT 1 FROM clips AS c WHERE c.source_id=src.id)`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Source, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 0 {
		references, err := historySourceIDs(tx, 0)
		if err != nil {
			return nil, err
		}
		out = slices.DeleteFunc(out, func(src Source) bool { return references[src.ID] })
	}
	return out, tx.Commit()
}

// DeleteOrphanSource 删除没有活动片段或历史引用的孤儿 Source。
func (s *Store) DeleteOrphanSource(id, projectID int64) (deleted bool, err error) {
	err = s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := preserveHistorySource(tx, id); err != nil {
			return err
		}
		s.invokeLifecycleTestHook("beforeOrphanSourceDelete")
		deleted, err = deleteOrphanSourceTx(tx, id, projectID)
		if err != nil || !deleted {
			return err
		}
		return tx.Commit()
	})
	return deleted && err == nil, err
}

func deleteOrphanSourceTx(tx *sql.Tx, id, projectID int64) (bool, error) {
	return rowChanged(tx.Exec(`DELETE FROM sources
		WHERE id=? AND project_id=?
		  AND NOT EXISTS (SELECT 1 FROM clips WHERE clips.source_id=?)`, id, projectID, id))
}

// CountSourcesByPath 返回引用指定路径的 source 数量（跨所有项目）(P0-1 修复)。
// 用于 cleanupSourceFiles 删除磁盘文件前检查：若 count>1 表示该文件被其他 source 共享，
// 不能物理删除（DuplicateSourceToProject 复制路径字段但不复制物理文件）。
// 任意一个路径字段（path/proxy_path/proxy480/strip_dir/waveform_path）匹配即视为引用。
func (s *Store) CountSourcesByPath(path string) (int, error) {
	return s.CountSourcesByPathExcept(path, 0)
}

func (s *Store) CountSourcesByPathExcept(path string, exceptID int64) (int, error) {
	return s.countSourcesByPaths([]SourceCleanupPath{{Path: path}}, exceptID, false)
}

var ErrSourceReferencesUnavailable = errors.New("an original source cannot be inspected")

// CheckSourcePathReferences is used before deleting originals or files that a
// project could have imported through a different mount. An offline path
// cannot rule out such a reference, even if its name differs.
func (s *Store) CheckSourcePathReferences(paths []SourceCleanupPath) (int, error) {
	return s.CheckSourcePathReferencesExcept(paths, 0)
}

func (s *Store) CheckSourcePathReferencesExcept(paths []SourceCleanupPath, exceptID int64) (int, error) {
	return s.countSourcesByPaths(paths, exceptID, true)
}

func (s *Store) countSourcesByPaths(paths []SourceCleanupPath, exceptID int64, checkOriginals bool) (int, error) {
	stats := make(sourcePathStats)
	identities := make(sourceIdentityCache)
	fingerprints := make(sourceFingerprintCache)
	targets := make([]sourceReferenceTarget, 0, len(paths))
	for _, path := range paths {
		if key := sourcePathKey(path.Path); key != "" {
			target := sourceReferenceTarget{sourcePathLocation: stats.location(key)}
			if sameSourceFileVersion(path.VerifiedFile, target.info) {
				target.quick = sourceDigest{value: path.VerifiedQuickHash, read: path.VerifiedQuickHash != ""}
				target.full = sourceDigest{value: path.VerifiedContentHash, read: path.VerifiedContentHash != ""}
			}
			if path.VerifiedQuickHash != "" && !target.full.read {
				// A sampled export must not be read in full to rule out a legacy alias.
				target.full = sourceDigest{err: ErrSourceReferencesUnavailable, read: true}
			}
			if checkOriginals && path.IsDir && target.info != nil && target.info.IsDir() {
				// A generated thumbnail directory is flat. Check its files,
				// including originals that were registered via an offline alias.
				entries, err := os.ReadDir(key)
				if err == nil && !slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return !entry.Type().IsRegular() }) {
					target.inspectedDirectory = true
					for _, entry := range entries {
						targets = append(targets, sourceReferenceTarget{sourcePathLocation: stats.location(filepath.Join(key, entry.Name()))})
					}
				}
			}
			targets = append(targets, target)
		}
	}
	if len(targets) == 0 {
		return 0, nil
	}
	sources, err := s.ListAllSources()
	if err != nil {
		return 0, err
	}
	n := 0
	unavailable := false
nextSource:
	for _, src := range sources {
		if src.ID == exceptID {
			// Explicit orphan cleanup excludes its own reference, but must
			// still reject a different file presented at that recorded path.
			if checkOriginals && stats.stat(sourcePathKey(src.Path)) != nil &&
				(!sourceOriginalAvailable(src, stats, fingerprints) || originalLocationChanged(src, stats, identities)) {
				unavailable = true
			}
			continue
		}
		for _, asset := range sourcePathStrings(src) {
			if asset == "" {
				continue
			}
			location := stats.location(sourcePathKey(asset))
			for _, target := range targets {
				if target.overlaps(location) {
					n++
					continue nextSource
				}
			}
		}
		if checkOriginals && !unavailable && src.Path != "" && originalMayNeedTarget(src, stats, identities, fingerprints, targets) {
			// A failed upload can leave a placeholder without an original.
			// A previously indexed source or any timeline reference still
			// needs protection while its mount is unavailable.
			if src.Status == "ready" || src.Status == "missing" || src.QuickHash != "" || src.ContentHash != "" || src.FrameCount > 0 || src.DurationSec > 0 {
				unavailable = true
			} else {
				clips, err := s.GetSourceRefCount(src.ID)
				if err != nil {
					return 0, err
				}
				if clips > 0 {
					unavailable = true
				} else {
					unavailable, err = s.SourceHasHistory(src.ID)
					if err != nil {
						return 0, err
					}
				}
			}
		}
	}
	if n == 0 && unavailable {
		return 0, ErrSourceReferencesUnavailable
	}
	return n, nil
}

type sourceDigest struct {
	value string
	err   error
	read  bool
}

type sourceReferenceTarget struct {
	sourcePathLocation
	quick, full        sourceDigest
	inspectedDirectory bool
}

type sourceFingerprintKey struct {
	path  string
	quick bool
}

type sourceFingerprintCache map[sourceFingerprintKey]sourceDigest

func (cache sourceFingerprintCache) read(path string, info os.FileInfo, quick bool) (string, error) {
	key := sourceFingerprintKey{path, quick}
	if result, ok := cache[key]; ok {
		return result.value, result.err
	}
	value, err := readSourceFingerprint(path, info, quick)
	cache[key] = sourceDigest{value: value, err: err}
	return value, err
}

func (t *sourceReferenceTarget) fingerprint(quick bool) (string, error) {
	result := &t.full
	if quick {
		result = &t.quick
	}
	if !result.read {
		result.value, result.err = readSourceFingerprint(t.key, t.info, quick)
		result.read = true
	}
	return result.value, result.err
}

func originalLocationChanged(src Source, stats sourcePathStats, identities sourceIdentityCache) bool {
	file, _, _ := strings.Cut(src.OriginalLocation, "|")
	return file != "" && identities.identify(sourcePathKey(src.Path), stats) != file
}

func originalMayNeedTarget(src Source, stats sourcePathStats, identities sourceIdentityCache, fingerprints sourceFingerprintCache, targets []sourceReferenceTarget) bool {
	path := sourcePathKey(src.Path)
	info := stats.stat(path)
	if original, registeredPath, _ := strings.Cut(src.OriginalLocation, "|"); original != "" {
		if identities.identify(path, stats) == original {
			// Physical overlap was already checked. The registered file is still mounted.
			return false
		}
		parent, name, _ := strings.Cut(registeredPath, "|")
		volume := identityVolume(original)
		for _, target := range targets {
			identity := identities.identify(target.key, stats)
			if target.inspectedDirectory && identity != "" && identity != parent {
				continue // Its actual files are checked below with the other targets.
			}
			if identity == "" || !target.info.Mode().IsRegular() || identity == original ||
				identityVolume(identity) != volume ||
				(parent != "" && name == filepath.Base(target.key) &&
					identities.identify(filepath.Dir(target.key), stats) == parent) {
				return true
			}
		}
		return false
	}

	// Old rows have no filesystem identity. Contents alone cannot prove that
	// a second file on a different mount is the registered original.
	if info == nil || !info.Mode().IsRegular() {
		return true
	}
	want, quick := storedSourceFingerprint(src)
	size := src.FileSize
	if size == 0 {
		size = info.Size()
	}
	for i := range targets {
		target := &targets[i]
		if target.info == nil || !target.info.Mode().IsRegular() || size != target.info.Size() {
			continue
		}
		if want == "" {
			var err error
			want, err = fingerprints.read(path, info, true)
			if err != nil {
				return true
			}
			quick = true
		}
		got, err := target.fingerprint(quick)
		if err != nil || got == want {
			return true
		}
	}
	return !sourceOriginalAvailable(src, stats, fingerprints)
}

func storedSourceFingerprint(src Source) (digest string, quick bool) {
	for i, value := range []string{src.ContentHash, src.QuickHash} {
		if len(value) == 64 {
			if _, err := hex.DecodeString(value); err == nil {
				return value, i == 1
			}
		}
	}
	return "", false
}

func sourceOriginalAvailable(src Source, stats sourcePathStats, fingerprints sourceFingerprintCache) bool {
	path := sourcePathKey(src.Path)
	info := stats.stat(path)
	if info == nil || !info.Mode().IsRegular() || (src.FileSize > 0 && info.Size() != src.FileSize) {
		return false
	}
	want, quick := storedSourceFingerprint(src)
	if want == "" {
		return true
	}
	got, err := fingerprints.read(path, info, quick)
	return err == nil && got == want
}

func sameSourceFileVersion(before, after os.FileInfo) bool {
	return before != nil && after != nil && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

func readSourceFingerprint(path string, info os.FileInfo, quick bool) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !sameSourceFileVersion(info, before) {
		return "", ErrSourceReferencesUnavailable
	}
	fingerprint := media.ContentHashFile
	if quick {
		fingerprint = media.QuickHashFile
	}
	got, err := fingerprint(file)
	after, statErr := file.Stat()
	if err != nil || statErr != nil || !sameSourceFileVersion(info, after) {
		return "", ErrSourceReferencesUnavailable
	}
	return got, nil
}

// MarkSourceMissing 把源标记为缺失，用于文件不可访问时。
func (s *Store) MarkSourceMissing(id int64) error {
	_, err := s.db.Exec("UPDATE sources SET status='missing' WHERE id=?", id)
	return err
}

// MarkSourcesMissingBatch 批量标记多个 source 为 missing（v4.2 P1-DB-3: 替代 N+1 逐条 UPDATE）。
func (s *Store) MarkSourcesMissingBatch(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	// SQLite 参数上限 999，分批处理
	for i := 0; i < len(ids); i += 500 {
		end := i + 500
		if end > len(ids) {
			end = len(ids)
		}
		placeholders := strings.Repeat("?,", end-i-1) + "?"
		args := make([]interface{}, end-i)
		for j, id := range ids[i:end] {
			args[j] = id
		}
		if _, err := s.db.Exec("UPDATE sources SET status='missing' WHERE id IN ("+placeholders+")", args...); err != nil {
			return err
		}
	}
	return nil
}

// RelinkSource 把源指向新路径并更新元数据(重链匹配后调用)。
func (s *Store) RelinkSource(id int64, newPath string, m SourceMeta) error {
	pathLease := s.sourcePathReadLeaseForUpdate(id, newPath, m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath)
	defer pathLease.Release()
	status := m.Status
	if status == "" {
		status = "ready"
	}
	r, err := s.db.Exec(`UPDATE sources SET path=?,quick_hash=?,content_hash=?,codec=?,width=?,height=?,fps=?,rotation=?,is_hdr=?,frame_count=?,file_size=?,file_mtime_ns=?,input_duration_sec=?,proxy_path=?,proxy480=?,strip_dir=?,duration_sec=?,bitrate=?,status=?,waveform_path=?,has_audio=?,original_location=?,import_generation=import_generation+1 WHERE id=?`,
		newPath, m.QuickHash, m.ContentHash, m.Codec, m.Width, m.Height, m.Fps, m.Rotation, m.IsHDR, m.FrameCount, m.FileSize, m.FileModTimeNS, m.InputDurationSec, m.Proxy720, m.Proxy480, m.StripDir, m.DurationSec, m.Bitrate, status, m.WaveformPath, m.HasAudio, m.OriginalLocation, id)
	if err != nil {
		return err
	}
	return sourceRowsAffectedError(r)
}

func (s *Store) AppendClip(projectID, sourceID int64, inFrame, outFrame int) (*Clip, error) {
	return s.AppendClipWithFPS(projectID, sourceID, inFrame, outFrame, 0)
}

// AppendClipWithFPS 创建新片段并记录 frame_fps（帧号对应的源真实 fps）。
// frame_fps=0 表示未指定（历史片段，由 MigrateFrameFPS 补全）。
func (s *Store) AppendClipWithFPS(projectID, sourceID int64, inFrame, outFrame, frameFPS int) (*Clip, error) {
	// D9 v3.4: 负时长片段兜底校验。outFrame 必须 > inFrame，否则片段时长 <=0 是无效片段。
	// 防止上游 bug（如 split/paste 计算错误）写入无效片段到 DB。
	if outFrame <= inFrame {
		return nil, fmt.Errorf("AppendClipWithFPS: outFrame (%d) must be > inFrame (%d)", outFrame, inFrame)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var sourceProjectID int64
	if err := s.db.QueryRow("SELECT project_id FROM sources WHERE id=?", sourceID).Scan(&sourceProjectID); err != nil {
		return nil, fmt.Errorf("AppendClipWithFPS: source %d not found: %w", sourceID, err)
	}
	if sourceProjectID != projectID {
		return nil, fmt.Errorf("AppendClipWithFPS: source %d does not belong to project %d", sourceID, projectID)
	}
	s.invokeLifecycleTestHook("beforeAppendClipInsert")
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var next int
	if err := tx.QueryRow("SELECT COALESCE(MAX(sort_order)+1,0) FROM clips WHERE project_id=?", projectID).Scan(&next); err != nil {
		return nil, err
	}
	r, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,frame_fps,speed,volume,muted,contrast,saturation,reverse) VALUES(?,?,?,?,?,0,0,1,0,'contain',0,0,?,1.0,1.0,0,1,1,0)",
		projectID, sourceID, inFrame, outFrame, next, frameFPS)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	if err := advanceHistoryVersion(tx, projectID, false); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Clip{ID: id, ProjectID: projectID, SourceID: sourceID, InFrame: inFrame, OutFrame: outFrame, SortOrder: next,
		Scale: 1, FitMode: "contain", FrameFPS: frameFPS, Speed: 1.0, Volume: 1.0, Muted: false, Contrast: 1, Saturation: 1}, nil
}

func (s *Store) ListClips(projectID int64) ([]Clip, error) {
	return listClips(s.db, projectID)
}

func listClips(q historyQueryer, projectID int64) ([]Clip, error) {
	rows, err := q.Query("SELECT id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec,reverse,freeze_duration_sec FROM clips WHERE project_id=? ORDER BY sort_order", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Clip, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var c Clip
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.SourceID, &c.InFrame, &c.OutFrame, &c.SortOrder, &c.TX, &c.TY, &c.Scale, &c.Rotation, &c.FitMode, &c.FlipH, &c.FlipV, &c.GroupID, &c.FrameFPS, &c.Speed, &c.Volume, &c.Muted, &c.Brightness, &c.Contrast, &c.Saturation, &c.Temperature, &c.Tint, &c.FadeInSec, &c.FadeOutSec, &c.Reverse, &c.FreezeDurationSec); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MigrateFrameFPS 把历史片段(frame_fps=0)的帧号从 30fps 基准换算为源真实 fps。
//   - 30fps 源：仅标记 frame_fps=30，不改帧号（帧号本就按 30fps 正确存储）
//   - 非 30fps 源：按比例缩放 newFrame = round(oldFrame * srcFps / 30)
//   - 已迁移(frame_fps>0)的跳过，保证幂等
//   - 源 fps 无效时回退 fallbackFPS
func (s *Store) MigrateFrameFPS(fallbackFPS int) error {
	if fallbackFPS <= 0 {
		fallbackFPS = 30
	}
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		rows, err := tx.Query(`SELECT c.id,c.project_id,c.in_frame,c.out_frame,COALESCE(s.fps,0)
			FROM clips c LEFT JOIN sources s ON s.id=c.source_id WHERE c.frame_fps=0`)
		if err != nil {
			return err
		}
		type migration struct {
			id, projectID int64
			in, out       int
			sourceFPS     float64
		}
		var migrations []migration
		for rows.Next() {
			var change migration
			if err := rows.Scan(&change.id, &change.projectID, &change.in, &change.out, &change.sourceFPS); err != nil {
				rows.Close()
				return err
			}
			migrations = append(migrations, change)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		changed := make(map[int64]bool)
		for _, item := range migrations {
			fps, in, out := migratedFrameFPS(item.sourceFPS, fallbackFPS, item.in, item.out)
			if _, err := tx.Exec("UPDATE clips SET in_frame=?,out_frame=?,frame_fps=? WHERE id=?", in, out, fps, item.id); err != nil {
				return err
			}
			changed[item.projectID] = true
		}
		sourceRates := make(map[int64]float64)
		if err := migrateHistorySnapshots(tx, changed, func(data *SnapshotData) (bool, error) {
			updated := false
			for i := range data.Clips {
				clip := &data.Clips[i]
				if clip.FrameFPS != 0 {
					continue
				}
				rate, found := sourceRates[clip.SourceID]
				if !found {
					err := tx.QueryRow("SELECT fps FROM sources WHERE id=?", clip.SourceID).Scan(&rate)
					if err != nil && !errors.Is(err, sql.ErrNoRows) {
						return false, err
					}
					sourceRates[clip.SourceID] = rate
				}
				clip.FrameFPS, clip.InFrame, clip.OutFrame = migratedFrameFPS(rate, fallbackFPS, clip.InFrame, clip.OutFrame)
				updated = true
			}
			return updated, nil
		}); err != nil {
			return err
		}
		return finishHistoryMigration(tx, changed)
	})
}

func migratedFrameFPS(sourceFPS float64, fallbackFPS, in, out int) (int, int, int) {
	fps := fallbackFPS
	if sourceFPS >= 1 && sourceFPS <= 1000 {
		fps = int(math.Round(sourceFPS))
	}
	newIn := int(math.Round(float64(in) * float64(fps) / 30))
	newOut := int(math.Round(float64(out) * float64(fps) / 30))
	if out > in && newOut <= newIn {
		newOut = newIn + 1
	}
	return fps, newIn, newOut
}

// RecoverStaleStatus 进程启动时将不可能仍在进行的中间态标记为 failed（切片 88a）。
// exports running→failed（v5.15 P-07: 同时写入 error_code=interrupted + finished_at，前端可展示「程序异常中断」）；
// sources pending→failed。幂等，重复调用无副作用。
func (s *Store) RecoverStaleStatus() (exportsN, sourcesN int64, err error) {
	// v5.15 P-07: 标记 interrupted 错误码，便于前端展示「程序异常中断，请重新导出」。
	// finished_at 设为当前时间，便于审计与超时统计。
	now := time.Now().UTC().Format(time.RFC3339)
	r, err := s.db.Exec(`UPDATE exports SET status='failed', error_code='interrupted', last_error='程序异常中断，请重新导出', finished_at=? WHERE status='running'`, now)
	if err != nil {
		return 0, 0, err
	}
	exportsN, _ = r.RowsAffected()
	r, err = s.db.Exec("UPDATE sources SET status='failed' WHERE status='pending'")
	if err != nil {
		return exportsN, 0, err
	}
	sourcesN, _ = r.RowsAffected()
	return exportsN, sourcesN, nil
}

// ReplaceClipsTx 是 ReplaceClips 的事务版本，使用外部传入的 tx，不自行提交 (T2)。
// 这样 Undo/Redo 可把片段替换与快照表操作放在同一事务内原子完成。
// 行为：ID!=0 且已存在→UPDATE；ID!=0 且不存在→按显式 ID 插入；ID==0→自动分配；
// 现有但不在输入中→删除（含关键帧级联）。保持 ID 稳定，避免前端 clip ID 失效。
func (s *Store) ReplaceClipsTx(tx *sql.Tx, projectID int64, clips []ClipInput) error {
	// 现有 clip id 集合
	existing := map[int64]int64{}
	rows, err := tx.Query("SELECT id,source_id FROM clips WHERE project_id=?", projectID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, sourceID int64
		if err := rows.Scan(&id, &sourceID); err != nil {
			rows.Close()
			return err
		}
		existing[id] = sourceID
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// 在删除旧 clip 前一次性校验全部输入 Source，避免事务中途才发现缺失或跨项目引用。
	// 查询必须使用传入 tx，不能在 MaxOpenConns(1) 下调用 s.GetSource 抢占另一条连接。
	for _, c := range clips {
		if c.SourceID <= 0 {
			return fmt.Errorf("clip source_id must be positive: %d", c.SourceID)
		}
		var sourceProjectID int64
		if err := tx.QueryRow("SELECT project_id FROM sources WHERE id=?", c.SourceID).Scan(&sourceProjectID); err != nil {
			return fmt.Errorf("source %d not found: %w", c.SourceID, err)
		}
		if sourceProjectID != projectID {
			return fmt.Errorf("source %d does not belong to project %d", c.SourceID, projectID)
		}
	}

	// 保留集合：输入中带非 0 ID 的片段
	keep := map[int64]bool{}
	for _, c := range clips {
		if c.ID != 0 {
			keep[c.ID] = true
		}
	}
	// 先删除不再保留的片段（避免与显式 ID 插入冲突）
	for id := range existing {
		if !keep[id] {
			// 级联删除被移除片段的关键帧 (L-20)
			if _, err := tx.Exec("DELETE FROM keyframes WHERE clip_id=?", id); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM clips WHERE id=? AND project_id=?", id, projectID); err != nil {
				return err
			}
		}
	}

	for i, c := range clips {
		// D9 v3.4: 负时长片段日志警告（不阻断，避免历史快照恢复失败）。
		// AppendClipWithFPS 已硬拒绝负时长；ReplaceClipsTx 走日志路径是因为它承载 undo/redo 快照恢复，
		// 旧快照可能含历史无效数据，硬拒会导致用户无法 undo 回安全状态。
		if c.OutFrame <= c.InFrame {
			log.Printf("store: ReplaceClipsTx warning - clip id=%d has non-positive duration (in=%d out=%d)", c.ID, c.InFrame, c.OutFrame)
		}
		scale := c.Scale
		if scale == 0 {
			scale = 1
		}
		fitMode := c.FitMode
		if fitMode == "" {
			fitMode = "contain"
		}
		switch {
		case c.ID != 0 && existing[c.ID] != 0:
			res, err := tx.Exec(`UPDATE clips SET source_id=?,in_frame=?,out_frame=?,sort_order=?,tx=?,ty=?,scale=?,rotation=?,fit_mode=?,flip_h=?,flip_v=?,group_id=?,frame_fps=?,speed=?,volume=?,muted=?,brightness=?,contrast=?,saturation=?,temperature=?,tint=?,fade_in_sec=?,fade_out_sec=?,reverse=?,freeze_duration_sec=? WHERE id=? AND project_id=? AND EXISTS (SELECT 1 FROM sources WHERE id=? AND project_id=?)`,
				c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), c.Volume, c.Muted, c.Brightness, c.Contrast, c.Saturation, c.Temperature, c.Tint, c.FadeInSec, c.FadeOutSec, c.Reverse, c.FreezeDurationSec, c.ID, projectID, c.SourceID, projectID)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				if err != nil {
					return err
				}
				return fmt.Errorf("source %d disappeared while updating clip %d", c.SourceID, c.ID)
			}
		case c.ID != 0:
			res, err := tx.Exec("INSERT INTO clips(id,project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec,reverse,freeze_duration_sec) SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,? WHERE EXISTS (SELECT 1 FROM sources WHERE id=? AND project_id=?)",
				c.ID, projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), c.Volume, c.Muted, c.Brightness, c.Contrast, c.Saturation, c.Temperature, c.Tint, c.FadeInSec, c.FadeOutSec, c.Reverse, c.FreezeDurationSec, c.SourceID, projectID)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				if err != nil {
					return err
				}
				return fmt.Errorf("source %d disappeared while inserting clip %d", c.SourceID, c.ID)
			}
		default:
			res, err := tx.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,group_id,frame_fps,speed,volume,muted,brightness,contrast,saturation,temperature,tint,fade_in_sec,fade_out_sec,reverse,freeze_duration_sec) SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,? WHERE EXISTS (SELECT 1 FROM sources WHERE id=? AND project_id=?)",
				projectID, c.SourceID, c.InFrame, c.OutFrame, i, c.TX, c.TY, scale, c.Rotation, fitMode, c.FlipH, c.FlipV, c.GroupID, c.FrameFPS, nzf(c.Speed, 1.0), c.Volume, c.Muted, c.Brightness, c.Contrast, c.Saturation, c.Temperature, c.Tint, c.FadeInSec, c.FadeOutSec, c.Reverse, c.FreezeDurationSec, c.SourceID, projectID)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				if err != nil {
					return err
				}
				return fmt.Errorf("source %d disappeared while inserting clip", c.SourceID)
			}
		}
	}
	return advanceHistoryVersion(tx, projectID, false)
}

// ReplaceClips 以 ID 保持的方式同步片段列表：
//   - ID!=0 且已存在 → UPDATE（保持 ID，仅改字段与顺序）
//   - ID!=0 且不存在 → 按显式 ID 插入（用于 undo/redo 恢复旧快照，保持 ID 稳定）
//   - ID==0 → 插入并自动分配新 ID
//   - 现有但不在输入中的片段 → 删除
//
// 这样 transform 保存、reorder 等"原地"编辑不会改变片段 ID，
// 避免前端持有的 clip ID 失效导致后续切割/删除/复制报 "clip not found"。
// 内部开启事务并委托给 ReplaceClipsTx (T2)。
func (s *Store) ReplaceClips(projectID int64, clips []ClipInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.ReplaceClipsTx(tx, projectID, clips); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- 已导出记录 ----

func (s *Store) CreateExport(projectID int64, file, params, status string) (*Export, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	r, err := s.db.Exec("INSERT INTO exports(project_id,file,params,created_at,status) VALUES(?,?,?,?,?)",
		projectID, file, params, now, status)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	return &Export{ID: id, ProjectID: projectID, File: file, Params: params, CreatedAt: now, Status: status}, nil
}

func (s *Store) SetExportOutputOwner(id, projectID int64, owner string) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE exports SET output_owner=? WHERE id=? AND project_id=?
		AND status='running' AND file='' AND output_owner=''`, owner, id, projectID))
}

const exportSelectFields = "id,project_id,file,display_name,params,created_at,status,error_code,last_error,finished_at,retry_count,progress,output_owner,output_fingerprint"

func scanExport(row interface{ Scan(...any) error }) (*Export, error) {
	var e Export
	var ec, le, fa sql.NullString
	err := row.Scan(&e.ID, &e.ProjectID, &e.File, &e.DisplayName, &e.Params, &e.CreatedAt, &e.Status,
		&ec, &le, &fa, &e.RetryCount, &e.Progress, &e.OutputOwner, &e.OutputFingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.ErrorCode, e.LastError, e.FinishedAt = ec.String, le.String, fa.String
	return &e, nil
}

func (s *Store) ListExports(projectID int64) ([]Export, error) {
	rows, err := s.db.Query("SELECT "+exportSelectFields+" FROM exports WHERE project_id=? ORDER BY id DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Export, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		e, err := scanExport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

func (s *Store) GetExport(id int64) (*Export, error) {
	return scanExport(s.db.QueryRow("SELECT "+exportSelectFields+" FROM exports WHERE id=?", id))
}

func (s *Store) UpdateExport(id int64, file, status string) error {
	_, err := s.db.Exec("UPDATE exports SET file=?,status=? WHERE id=?", file, status, id)
	return err
}

func (s *Store) UpdateExportDisplayName(id int64, file, name string) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE exports SET display_name=? WHERE id=? AND file=? AND status='done'`, name, id, file))
}

// UpdateExportResult v5.15 P-07: 更新导出终态结果（status/file/error_code/last_error/finished_at/progress）。
// 用于导出 done/failed/cancelled 终态时一次性写入所有结果字段。
// file 为空表示保持原值不变；errorCode/lastError 为空字符串表示清空（成功导出时清空错误信息）。
// finishedAt 为空表示不设置结束时间（一般调用方传入 time.Now().UTC().Format(time.RFC3339)）。
func (s *Store) UpdateExportResult(id int64, file, status, errorCode, lastError, finishedAt string, progress float64) error {
	updated, err := rowChanged(s.db.Exec(`UPDATE exports SET file=?,status=?,error_code=?,last_error=?,finished_at=?,progress=? WHERE id=?`,
		file, status, errorCode, lastError, finishedAt, progress, id))
	if err == nil && !updated {
		return sql.ErrNoRows
	}
	return err
}

// FinishRunningExport 仅结束同项目下仍在运行的任务，重试不得覆盖已登记的结果。
func (s *Store) FinishRunningExport(projectID, id int64, file, status, errorCode, lastError, finishedAt string, progress float64) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE exports SET file=?,status=?,error_code=?,last_error=?,finished_at=?,progress=?
		WHERE id=? AND project_id=? AND status='running' AND file=''`,
		file, status, errorCode, lastError, finishedAt, progress, id, projectID))
}

// RegisterCompletedExport 提交已成功生成的成片，允许恢复启动中断标记。
func (s *Store) RegisterCompletedExport(id, projectID int64, file, finishedAt, fingerprint string) (bool, error) {
	return rowChanged(s.db.Exec(`UPDATE exports
		SET file=?,status='done',error_code='',last_error='',finished_at=?,progress=1,output_fingerprint=?
		WHERE id=? AND project_id=? AND file=''
		  AND (status='running' OR (status='failed' AND error_code IN ('interrupted','registration_pending')))
		  AND EXISTS (SELECT 1 FROM projects WHERE id=exports.project_id)`, file, finishedAt, fingerprint, id, projectID))
}

// UpdateExportProgress v5.15 P-07: 节流持久化导出进度（每 5% 或每 10s 调用一次）。
// progress 取值 0-1；调用方负责节流策略，本方法仅执行一次 UPDATE。
func (s *Store) UpdateExportProgress(id int64, progress float64) error {
	_, err := s.db.Exec("UPDATE exports SET progress=? WHERE id=?", progress, id)
	return err
}

// UpdateExportRetryCount v5.15 P-07: 更新自动重试次数（重试期间 +1）。
func (s *Store) UpdateExportRetryCount(id int64, retryCount int) error {
	_, err := s.db.Exec("UPDATE exports SET retry_count=? WHERE id=?", retryCount, id)
	return err
}

// GetLastExport v5.15 P-07: 查询项目最近一条导出记录（用于 exportStatus 内存无状态时从 DB 恢复终态）。
// 按 id DESC 排序取首条；项目无导出记录时返回 (nil, nil)。
func (s *Store) GetLastExport(projectID int64) (*Export, error) {
	return scanExport(s.db.QueryRow("SELECT "+exportSelectFields+" FROM exports WHERE project_id=? ORDER BY id DESC LIMIT 1", projectID))
}

func (s *Store) DeleteExport(id int64) error {
	_, err := s.db.Exec("DELETE FROM exports WHERE id=?", id)
	return err
}

func (s *Store) DeleteAllExports(projectID int64) error {
	_, err := s.db.Exec("DELETE FROM exports WHERE project_id=?", projectID)
	return err
}

func (s *Store) ClipsCount(projectID int64) int {
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM clips WHERE project_id=?", projectID).Scan(&n); err != nil {
		return 0 // 查询失败视为无片段
	}
	return n
}

func (s *Store) MaxGroupID(projectID int64) int64 {
	var m int64
	if err := s.db.QueryRow("SELECT COALESCE(MAX(group_id),0) FROM clips WHERE project_id=?", projectID).Scan(&m); err != nil {
		log.Printf("MaxGroupID scan error: %v", err)
		return 0 // 查询失败返回 0，避免新建组 ID 冲突
	}
	return m
}

// WithLock 在 Store.mu 互斥锁保护下执行 fn，用于串行化读-改-写操作避免并发丢失更新 (P1-后端2)。
// groupNewHandler/groupDuplicateHandler 中的 ListClips→MaxGroupID→PushHistoryAndReplaceTx
// 三步非原子，并发请求会读到相同 MaxGroupID 导致重复 group_id 或后写覆盖前写导致组丢失。
// 用 WithLock 包裹整个 editWithHistory 调用确保串行执行。
func (s *Store) WithLock(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}

// CanUndoRedo 返回项目当前可撤销/可重做的快照数量是否大于零。
func (s *Store) CanUndoRedo(projectID int64) (canUndo, canRedo bool) {
	if err := s.db.QueryRow("SELECT COUNT(*) > 0 FROM snaps WHERE project_id=? AND stack='undo'", projectID).Scan(&canUndo); err != nil {
		log.Printf("CanUndoRedo undo scan error: %v", err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) > 0 FROM snaps WHERE project_id=? AND stack='redo'", projectID).Scan(&canRedo); err != nil {
		log.Printf("CanUndoRedo redo scan error: %v", err)
	}
	return
}

func snapshotClips(q historyQueryer, projectID int64) ([]ClipInput, error) {
	cs, err := listClips(q, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]ClipInput, len(cs))
	for i, c := range cs {
		out[i] = ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation,
			FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted,
			Brightness: c.Brightness, Contrast: c.Contrast, Saturation: c.Saturation, Temperature: c.Temperature, Tint: c.Tint,
			FadeInSec: c.FadeInSec, FadeOutSec: c.FadeOutSec, Reverse: c.Reverse, FreezeDurationSec: c.FreezeDurationSec}
	}
	return out, nil
}

func (s *Store) PushHistory(projectID int64) error {
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := s.pushCurrentHistory(tx, projectID); err != nil {
			return err
		}
		if err := advanceHistoryVersion(tx, projectID, false); err != nil {
			return err
		}
		return tx.Commit()
	})
}

// PushHistoryTx 把已序列化的快照写入 snaps 表，使用外部 tx，不自行提交 (H-2)。
// snapJSON 由调用方在事务外读取并序列化，避免 MaxOpenConns=1 时 snapshotProject
// 通过 s.db 查询与活动 tx 抢占唯一连接导致死锁。
// 调用方负责 Begin/Commit/Rollback，使 PushHistoryAndReplaceTx 可把快照写入与
// 片段替换放在同一事务内原子完成。
func (s *Store) PushHistoryTx(tx *sql.Tx, projectID int64, snapJSON []byte) error {
	var maxSeq int
	if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM snaps WHERE project_id=? AND stack='undo'", projectID).Scan(&maxSeq); err != nil {
		return fmt.Errorf("query maxSeq: %w", err)
	}
	if _, err := tx.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',?,?)", projectID, maxSeq+1, string(snapJSON)); err != nil {
		return fmt.Errorf("insert snap: %w", err)
	}
	if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=? AND stack='redo'", projectID); err != nil {
		return fmt.Errorf("delete redo: %w", err)
	}
	// P1-4 v3.7: 使用 maxHistoryStack 常量，公式：保留最近 N 条（含刚插入的），删除更早的
	if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=? AND stack='undo' AND seq <= ?", projectID, maxSeq-maxHistoryStack+1); err != nil {
		return fmt.Errorf("delete old undo: %w", err)
	}
	return nil
}

// ClipEditTail 把结构编辑产生的关键帧变化留在同一事务内。
type ClipEditTail func(*sql.Tx, []Clip) error

func (s *Store) PushHistoryAndReplaceTx(projectID int64, clips []ClipInput) error {
	_, err := s.EditClips(context.Background(), projectID, clips)
	return err
}

// EditClips 在调用方持有写锁时写入历史、片段和关键帧。
func (s *Store) EditClips(ctx context.Context, projectID int64, clips []ClipInput, tails ...ClipEditTail) ([]Clip, error) {
	return s.editClips(ctx, projectID, clips, splitKeyframes{}, tails...)
}

// EditClipsWithSplits persists the resulting clips and their keyframe ownership
// using the same history transaction and the original snapshot.
func (s *Store) EditClipsWithSplits(ctx context.Context, projectID int64, clips []ClipInput, refs []int64, cuts []ClipKeyframeSplit, tails ...ClipEditTail) ([]Clip, error) {
	return s.editClips(ctx, projectID, clips, splitKeyframes{refs: refs, cuts: cuts}, tails...)
}

func (s *Store) editClips(ctx context.Context, projectID int64, clips []ClipInput, splits splitKeyframes, tails ...ClipEditTail) ([]Clip, error) {
	ctx, cancel := context.WithTimeout(ctx, historySQLBudget)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	snapshot, err := snapshotProject(tx, projectID)
	if err != nil {
		return nil, err
	}
	if len(tails) == 0 && len(splits.cuts) == 0 && slices.Equal(snapshot.Clips, clips) {
		current, err := listClips(tx, projectID)
		if err != nil {
			return nil, err
		}
		return current, tx.Commit()
	}
	if err := s.pushHistorySnapshot(tx, projectID, snapshot); err != nil {
		return nil, err
	}
	if err := s.ReplaceClipsTx(tx, projectID, clips); err != nil {
		return nil, err
	}
	after, err := listClips(tx, projectID)
	if err != nil {
		return nil, err
	}
	if len(tails) > 0 || len(splits.cuts) > 0 {
		s.invokeLifecycleTestHook("editClipsBeforeTail")
	}
	if len(splits.cuts) > 0 {
		if err := splits.apply(tx, snapshot.Keyframes, after); err != nil {
			return nil, err
		}
	}
	for _, tail := range tails {
		if err := tail(tx, after); err != nil {
			return nil, err
		}
	}
	return after, tx.Commit()
}

func (s *Store) pushCurrentHistory(tx *sql.Tx, projectID int64) error {
	snapshot, err := snapshotProject(tx, projectID)
	if err != nil {
		return err
	}
	return s.pushHistorySnapshot(tx, projectID, snapshot)
}

func (s *Store) pushHistorySnapshot(tx *sql.Tx, projectID int64, snapshot SnapshotData) error {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return s.PushHistoryTx(tx, projectID, raw)
}

// ApplyPendingAIPlanInTx is called after its edits and before their commit.
func ApplyPendingAIPlanInTx(tx *sql.Tx, projectID, planID int64) error {
	changed, err := rowChanged(tx.Exec("UPDATE ai_plans SET status='applied' WHERE id=? AND project_id=? AND status='pending'", planID, projectID))
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("AI plan is no longer pending")
	}
	return nil
}

func (s *Store) Undo(projectID int64) error {
	return s.runLocalHistory(projectID, "undo")
}

// ---- 标记点 (L-16) ----

// Marker 表示时间线上的一个标记点。
type Marker struct {
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"project_id"`
	PositionSec float64 `json:"position_sec"`
	Label       string  `json:"label"`
	Color       string  `json:"color"`
	CreatedAt   string  `json:"created_at"`
}

// ListMarkers 返回项目下所有标记点，按位置升序。
func (s *Store) ListMarkers(projectID int64) ([]Marker, error) {
	return listMarkers(s.db, projectID)
}

func listMarkers(q historyQueryer, projectID int64) ([]Marker, error) {
	rows, err := q.Query("SELECT id,project_id,position_sec,label,color,created_at FROM markers WHERE project_id=? ORDER BY position_sec", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Marker, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var m Marker
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.PositionSec, &m.Label, &m.Color, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddMarker 在项目中添加一个标记点。
func (s *Store) AddMarker(projectID int64, pos float64, label, color string) (*Marker, error) {
	var marker *Marker
	err := s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		marker, err = AddMarkerInTx(tx, projectID, pos, label, color)
		if err != nil {
			return err
		}
		if err := advanceHistoryVersion(tx, projectID, false); err != nil {
			return err
		}
		return tx.Commit()
	})
	return marker, err
}

func AddMarkerInTx(tx *sql.Tx, projectID int64, pos float64, label, color string) (*Marker, error) {
	if color == "" {
		color = "#ff9500"
	}
	r, err := tx.Exec("INSERT INTO markers(project_id,position_sec,label,color) VALUES(?,?,?,?)",
		projectID, pos, label, color)
	if err != nil {
		return nil, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Marker{ID: id, ProjectID: projectID, PositionSec: pos, Label: label, Color: color}, nil
}

func DeleteMarkerInTx(tx *sql.Tx, id, projectID int64) (bool, error) {
	return rowChanged(tx.Exec("DELETE FROM markers WHERE id=? AND project_id=?", id, projectID))
}

// DeleteMarker 删除指定项目的标记点。
func (s *Store) DeleteMarker(id, projectID int64) error {
	return s.WithLock(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		changed, err := DeleteMarkerInTx(tx, id, projectID)
		if err != nil || !changed {
			return err
		}
		if err := advanceHistoryVersion(tx, projectID, false); err != nil {
			return err
		}
		return tx.Commit()
	})
}

func rowChanged(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// ---- 关键帧动画 (L-20) ----

// ListKeyframes 返回指定片段的所有关键帧，按 time_sec 升序。
func (s *Store) ListKeyframes(clipID int64) ([]Keyframe, error) {
	return listKeyframes(s.db, clipID)
}

func ListKeyframesInTx(tx *sql.Tx, clipID int64) ([]Keyframe, error) {
	return listKeyframes(tx, clipID)
}

func listKeyframes(q historyQueryer, clipID int64) ([]Keyframe, error) {
	rows, err := q.Query("SELECT id,clip_id,property,time_sec,value,easing,created_at FROM keyframes WHERE clip_id=? ORDER BY time_sec", clipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Keyframe, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var kf Keyframe
		if err := rows.Scan(&kf.ID, &kf.ClipID, &kf.Property, &kf.TimeSec, &kf.Value, &kf.Easing, &kf.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, kf)
	}
	return out, rows.Err()
}

// ListKeyframesByProject 返回项目下所有片段的关键帧（JOIN clips 过滤 project_id）。
func (s *Store) ListKeyframesByProject(projectID int64) ([]Keyframe, error) {
	return listProjectKeyframes(s.db, projectID)
}

func listProjectKeyframes(q historyQueryer, projectID int64) ([]Keyframe, error) {
	rows, err := q.Query(`SELECT k.id,k.clip_id,k.property,k.time_sec,k.value,k.easing,k.created_at
		FROM keyframes k JOIN clips c ON k.clip_id = c.id
		WHERE c.project_id=? ORDER BY k.clip_id, k.time_sec`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Keyframe, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var kf Keyframe
		if err := rows.Scan(&kf.ID, &kf.ClipID, &kf.Property, &kf.TimeSec, &kf.Value, &kf.Easing, &kf.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, kf)
	}
	return out, rows.Err()
}

// AddKeyframe 为片段添加一个关键帧。easing 为空时默认 linear。
func (s *Store) AddKeyframe(clipID int64, property string, timeSec, value float64, easing string) (*Keyframe, error) {
	var frame *Keyframe
	err := s.withClipKeyframeWrite(clipID, func(tx *sql.Tx) (bool, error) {
		var err error
		frame, err = AddKeyframeInTx(tx, clipID, property, timeSec, value, easing)
		return err == nil, err
	})
	return frame, err
}

func AddKeyframeInTx(tx *sql.Tx, clipID int64, property string, timeSec, value float64, easing string) (*Keyframe, error) {
	if easing == "" {
		easing = "linear"
	}
	r, err := tx.Exec("INSERT INTO keyframes(clip_id,property,time_sec,value,easing) VALUES(?,?,?,?,?)",
		clipID, property, timeSec, value, easing)
	if err != nil {
		return nil, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Keyframe{ID: id, ClipID: clipID, Property: property, TimeSec: timeSec, Value: value, Easing: easing}, nil
}

func (s *Store) GetKeyframe(id int64) (*Keyframe, error) {
	return getKeyframe(s.db, id)
}

func getKeyframe(q historyQueryer, id int64) (*Keyframe, error) {
	var kf Keyframe
	err := q.QueryRow("SELECT id,clip_id,property,time_sec,value,easing,created_at FROM keyframes WHERE id=?", id).
		Scan(&kf.ID, &kf.ClipID, &kf.Property, &kf.TimeSec, &kf.Value, &kf.Easing, &kf.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &kf, nil
}

// UpdateKeyframeInTx 校验调用方已确认归属的关键帧，仅写入真实变化。
func UpdateKeyframeInTx(tx *sql.Tx, id int64, value float64, easing string) (bool, error) {
	return rowChanged(tx.Exec(`UPDATE keyframes SET value=?,easing=COALESCE(NULLIF(?,''),easing)
		WHERE id=? AND (value<>? OR (?<>'' AND easing<>?))`, value, easing, id, value, easing, easing))
}

// RetimeKeyframeInTx changes only the timeline position within the same edit transaction.
func RetimeKeyframeInTx(tx *sql.Tx, id int64, timeSec float64) (bool, error) {
	return rowChanged(tx.Exec("UPDATE keyframes SET time_sec=? WHERE id=? AND time_sec<>?", timeSec, id, timeSec))
}

func DeleteKeyframeInTx(tx *sql.Tx, id int64) (bool, error) {
	return rowChanged(tx.Exec("DELETE FROM keyframes WHERE id=?", id))
}

func (s *Store) UpdateKeyframe(id int64, value float64, easing string) error {
	return s.withKeyframeWrite(id, func(tx *sql.Tx) (bool, error) {
		return UpdateKeyframeInTx(tx, id, value, easing)
	})
}

func (s *Store) DeleteKeyframe(id int64) error {
	return s.withKeyframeWrite(id, func(tx *sql.Tx) (bool, error) {
		return DeleteKeyframeInTx(tx, id)
	})
}

func (s *Store) withKeyframeWrite(id int64, write func(*sql.Tx) (bool, error)) error {
	return s.withKeyframeProjectWrite("SELECT c.project_id FROM clips c JOIN keyframes k ON k.clip_id=c.id WHERE k.id=?", id, write)
}

func (s *Store) DeleteKeyframesByClip(clipID int64) error {
	return s.withClipKeyframeWrite(clipID, func(tx *sql.Tx) (bool, error) {
		return rowChanged(tx.Exec("DELETE FROM keyframes WHERE clip_id=?", clipID))
	})
}

// ClipBelongsToProject 检查片段是否属于指定项目 (H-3 防越权)。
func (s *Store) ClipBelongsToProject(clipID, projectID int64) (bool, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM clips WHERE id=? AND project_id=?", clipID, projectID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// KeyframeBelongsToProject 检查关键帧是否属于指定项目（通过 JOIN clips）(H-3 防越权)。
func (s *Store) KeyframeBelongsToProject(kfID, projectID int64) (bool, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM keyframes kf JOIN clips c ON kf.clip_id=c.id WHERE kf.id=? AND c.project_id=?", kfID, projectID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// CopyKeyframes 复制源片段的所有关键帧到目标片段 (M-2 split/duplicate 转移)。
func (s *Store) CopyKeyframes(srcClipID, dstClipID int64) error {
	return s.withClipKeyframeWrite(dstClipID, func(tx *sql.Tx) (bool, error) {
		n, err := CopyKeyframesInTx(tx, srcClipID, dstClipID)
		return n > 0, err
	})
}

func CopyKeyframesInTx(tx *sql.Tx, srcClipID, dstClipID int64) (int64, error) {
	result, err := tx.Exec(`INSERT INTO keyframes(clip_id,property,time_sec,value,easing)
		SELECT ?,property,time_sec,value,easing FROM keyframes WHERE clip_id=?`, dstClipID, srcClipID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// TransferKeyframesTx 作为独立 Store 写入口。结构编辑通过 TransferKeyframesInTx 共享已有事务。
func (s *Store) TransferKeyframesTx(fromClipID, toClipID int64, shouldTransfer func(Keyframe) bool, timeShift func(Keyframe) float64) error {
	return s.withClipKeyframeWrite(fromClipID, func(tx *sql.Tx) (bool, error) {
		return TransferKeyframesInTx(tx, fromClipID, toClipID, shouldTransfer, timeShift)
	})
}

func TransferKeyframesInTx(tx *sql.Tx, fromClipID, toClipID int64, shouldTransfer func(Keyframe) bool, timeShift func(Keyframe) float64) (bool, error) {
	kfs, err := listKeyframes(tx, fromClipID)
	if err != nil {
		return false, err
	}
	changed := false
	for _, kf := range kfs {
		if !shouldTransfer(kf) {
			continue
		}
		changed = true
		if toClipID != 0 {
			if _, err := tx.Exec("UPDATE keyframes SET clip_id=?,time_sec=? WHERE id=?", toClipID, timeShift(kf), kf.ID); err != nil {
				return false, err
			}
		} else if _, err := tx.Exec("DELETE FROM keyframes WHERE id=?", kf.ID); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// SnapshotData 是 undo/redo 快照的完整数据（含关键帧和标记点）(H-2, 切片40)。
type SnapshotData struct {
	// 旧快照的字段缺失时保留当前项目属性。
	ProjectName *string     `json:"project_name,omitempty"`
	ProjectFPS  int         `json:"project_fps,omitempty"`
	AspectRatio *string     `json:"aspect_ratio,omitempty"`
	Clips       []ClipInput `json:"clips"`
	// P1-1 v3.5: 移除 omitempty，空切片序列化为 [] 而非省略字段，
	// 反序列化后为空切片（非 nil），区分旧格式快照（裸 []ClipInput，无 keyframes 字段，反序列化后 Keyframes == nil）。
	// restoreProjectTx 据此判断：nil=旧格式快照保留现有 keyframes，空切片=新格式快照清空 keyframes。
	Keyframes []Keyframe `json:"keyframes"`
	// P1-1 修复：移除 omitempty，空切片序列化为 [] 而非省略字段，
	// 反序列化后为空切片（非 nil），区分旧格式快照（裸 []ClipInput，无 markers 字段，反序列化后 Markers == nil）。
	// restoreProjectTx 据此判断：nil=旧格式快照保留现有 markers，空切片=新格式快照清空 markers。
	Markers []Marker `json:"markers"`
}

// snapshotProject 快照项目的完整状态（片段+关键帧+标记点）(H-2, 切片40)。
// MUST NOT be called within a tx — 会与 MaxOpenConns=1 的活动事务抢占唯一连接导致死锁。
// 调用方如需在事务内使用快照，应在事务外先调用本函数读取快照，再开启事务执行写操作。
func (s *Store) snapshotProject(projectID int64) (SnapshotData, error) {
	return snapshotProject(s.db, projectID)
}

func snapshotProject(q historyQueryer, projectID int64) (SnapshotData, error) {
	clips, err := snapshotClips(q, projectID)
	if err != nil {
		return SnapshotData{}, err
	}
	kfs, err := listProjectKeyframes(q, projectID)
	if err != nil {
		return SnapshotData{}, err
	}
	// P1-1 v3.5: 确保 Keyframes 为空切片而非 nil，与 Markers 对称。
	// 序列化为 [] 区分旧格式快照（裸 []ClipInput 无 keyframes 字段，反序列化为 nil）。
	// restoreProjectTx 据此判断：nil=旧格式快照保留现有 keyframes，空切片=新格式快照清空 keyframes。
	if kfs == nil {
		kfs = []Keyframe{}
	}
	markers, err := listMarkers(q, projectID)
	if err != nil {
		return SnapshotData{}, err
	}
	// P1-1 修复：确保 Markers 为空切片而非 nil，
	// 序列化为 [] 区分旧格式快照（裸 []ClipInput 无 markers 字段，反序列化为 nil）。
	// restoreProjectTx 据此判断：nil=旧格式快照保留现有 markers，空切片=新格式快照清空 markers。
	if markers == nil {
		markers = []Marker{}
	}
	var name, aspect string
	var fps int
	if err := q.QueryRow("SELECT name,aspect_ratio,project_fps FROM projects WHERE id=?", projectID).Scan(&name, &aspect, &fps); err != nil {
		return SnapshotData{}, err
	}
	return SnapshotData{Clips: clips, Keyframes: kfs, Markers: markers, ProjectName: &name, AspectRatio: &aspect, ProjectFPS: fps}, nil
}

// restoreProjectTx 恢复项目的完整状态（片段+关键帧），使用外部传入的 tx (T2)。
// 所有 DELETE/INSERT 均检查 error，保证事务内失败时整体回滚。
func (s *Store) restoreProjectTx(tx *sql.Tx, projectID int64, data SnapshotData) error {
	if data.ProjectName != nil || data.AspectRatio != nil {
		if _, err := updateProjectMetadata(tx, projectID, data.ProjectName, data.AspectRatio); err != nil {
			return err
		}
	}
	if data.ProjectFPS != 0 {
		if _, err := tx.Exec("UPDATE projects SET project_fps=? WHERE id=? AND project_fps<>?", data.ProjectFPS, projectID, data.ProjectFPS); err != nil {
			return err
		}
	}
	if err := s.ReplaceClipsTx(tx, projectID, data.Clips); err != nil {
		return err
	}
	// 恢复关键帧：先删除所有现有关键帧，再插入快照中的
	// ReplaceClipsTx 已处理被移除片段的级联删除，这里处理存活片段的关键帧恢复
	// D12 v3.4: 旧格式快照（pre-L-20 裸 []ClipInput）data.Keyframes == nil，
	// 此时跳过 keyframes 的 DELETE+INSERT，保留现有关键帧不变（与下方 markers nil 守卫对称）。
	// 修复前：无条件 DELETE 会清空现有关键帧，遍历 nil Keyframes（0 次迭代）→ 关键帧被清空且不恢复。
	if data.Keyframes != nil {
		if _, err := tx.Exec("DELETE FROM keyframes WHERE clip_id IN (SELECT id FROM clips WHERE project_id=?)", projectID); err != nil {
			return fmt.Errorf("delete keyframes: %w", err)
		}
	}
	// 获取当前所有片段 ID（用于过滤已不存在的片段）
	rows, err := tx.Query("SELECT id FROM clips WHERE project_id=?", projectID)
	if err != nil {
		return fmt.Errorf("query clip ids: %w", err)
	}
	clipExists := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		clipExists[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, kf := range data.Keyframes {
		if clipExists[kf.ClipID] {
			if err := insertSnapshotKeyframe(tx, kf); err != nil {
				return fmt.Errorf("insert keyframe: %w", err)
			}
		}
	}
	// 恢复标记点：先删除所有现有 markers，再插入快照中的 (切片40)
	// P1-1 修复：旧格式快照（裸 []ClipInput）data.Markers == nil，
	// 此时跳过 markers 的 DELETE+INSERT，保留现有 markers 不变（避免清空）
	// P1-3 修复：markers INSERT 前校验 position_sec 范围和 label/color 长度
	if data.Markers != nil {
		if _, err := tx.Exec("DELETE FROM markers WHERE project_id=?", projectID); err != nil {
			return fmt.Errorf("delete markers: %w", err)
		}
		for _, m := range data.Markers {
			// P1-3 修复：position_sec 范围校验（0 ~ MaxMarkerPositionSec）
			if m.PositionSec < 0 || m.PositionSec > MaxMarkerPositionSec {
				return fmt.Errorf("invalid marker position_sec: %f", m.PositionSec)
			}
			// P1-3 修复：label 长度校验（<=200 字符）
			if len(m.Label) > 200 {
				return fmt.Errorf("marker label too long: %d", len(m.Label))
			}
			// P1-3 修复：color 长度校验（<=32 字符，支持 #rgb/#rrggbb/rgba）
			if len(m.Color) > 32 {
				return fmt.Errorf("marker color too long: %d", len(m.Color))
			}
			if _, err := tx.Exec("INSERT INTO markers(id,project_id,position_sec,label,color,created_at) VALUES(NULLIF(?,0),?,?,?,?,COALESCE(NULLIF(?,''),CURRENT_TIMESTAMP))",
				m.ID, projectID, m.PositionSec, m.Label, m.Color, m.CreatedAt); err != nil {
				return fmt.Errorf("insert marker: %w", err)
			}
		}
	}
	return nil
}

// restoreProject 恢复项目的完整状态（片段+关键帧）(H-2)。
// 内部开启事务并委托给 restoreProjectTx (T2)。
func (s *Store) restoreProject(projectID int64, data SnapshotData) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.restoreProjectTx(tx, projectID, data); err != nil {
		return err
	}
	return tx.Commit()
}

// unmarshalSnapshot 从 JSON 解析快照，兼容旧格式（裸 []ClipInput）和新格式（SnapshotData）(H-2)。
func unmarshalSnapshot(jsonStr string) (SnapshotData, error) {
	var snap SnapshotData
	if err := json.Unmarshal([]byte(jsonStr), &snap); err == nil && snap.Clips != nil {
		var raw struct {
			Clips json.RawMessage `json:"clips"`
		}
		if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
			return SnapshotData{}, fmt.Errorf("unmarshal snap clips: %w", err)
		}
		if err := defaultMissingSnapshotVolumes(raw.Clips, snap.Clips); err != nil {
			return SnapshotData{}, err
		}
		return snap, nil
	}
	// 旧格式：裸 []ClipInput
	var inputs []ClipInput
	if err := json.Unmarshal([]byte(jsonStr), &inputs); err != nil {
		return SnapshotData{}, fmt.Errorf("unmarshal snap: %w", err)
	}
	if err := defaultMissingSnapshotVolumes([]byte(jsonStr), inputs); err != nil {
		return SnapshotData{}, err
	}
	return SnapshotData{Clips: inputs}, nil
}

func defaultMissingSnapshotVolumes(raw []byte, clips []ClipInput) error {
	var fields []struct {
		Volume *json.RawMessage `json:"volume"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("unmarshal snap volumes: %w", err)
	}
	for i := range clips {
		if fields[i].Volume == nil {
			clips[i].Volume = 1
		}
	}
	return nil
}

func (s *Store) Redo(projectID int64) error {
	return s.runLocalHistory(projectID, "redo")
}

// ---- 用户操作日志 (L-07) ----

// UserAction 记录用户的一次编辑操作，为后续 AI 学习剪辑策略提供数据基础。
type UserAction struct {
	ID            int64  `json:"id"`
	ProjectID     int64  `json:"project_id"`
	ActionType    string `json:"action_type"`
	ClipID        int64  `json:"clip_id"`
	ParamsJSON    string `json:"params_json"`
	CreatedAt     string `json:"created_at"`
	SessionID     string `json:"session_id"`      // 会话 ID，关联 AI 建议采纳 (L-05)
	SuggestedByAI bool   `json:"suggested_by_ai"` // 操作是否源自 AI 建议采纳 (L-05)
	// before_state/after_state 存储结构操作前后的 clips JSON 快照 (Task 4.1 Step 1)。
	// 仅 split/delete/merge/move/duplicate/batch_delete/freeze/reverse 等结构操作写入；
	// transform/speed/volume 等高频参数调整传空串避免数据库膨胀。
	BeforeState string `json:"before_state"`
	AfterState  string `json:"after_state"`
}

// LogAction 记录一条用户编辑操作 (L-07/L-05/Task 4.1 Step 1)。
// sessionID 用于关联 AI 建议采纳；suggestedByAI 标记操作是否源自 AI 建议采纳。
// beforeState/afterState 是结构操作前后的 clips JSON 快照；参数调整操作传空串。
func (s *Store) LogAction(projectID int64, actionType string, clipID int64, paramsJSON string, sessionID string, suggestedByAI bool, beforeState, afterState string) error {
	_, err := s.db.Exec("INSERT INTO user_actions(project_id,action_type,clip_id,params_json,session_id,suggested_by_ai,before_state,after_state) VALUES(?,?,?,?,?,?,?,?)",
		projectID, actionType, clipID, paramsJSON, sessionID, suggestedByAI, beforeState, afterState)
	return err
}

// ListActions 返回项目最近的用户操作历史，按时间倒序，最多 limit 条 (L-07)。
// limit<=0 时取默认 100。
// COALESCE 兼容历史记录中 ALTER TABLE 新增列的 NULL 值 (M-1 兼容性)。
//
// 索引匹配说明 (P1-性能6)：
// ORDER BY id DESC 无法直接利用 idx_user_actions_project_created(project_id, created_at, id) 的有序性
// （id 是该复合索引的第三列，仅在前两列等值条件下才能用于排序）。
// 但 user_actions 表每个项目通常 <1000 行，SQLite 在 WHERE project_id=? 命中索引后
// 对结果集做内存排序 + LIMIT 的开销可接受，故不新增 idx_user_actions_project_id(project_id, id DESC)
// 索引以避免索引膨胀。如未来单项目操作历史数量级增长到 10w+，再考虑追加专用索引。
func (s *Store) ListActions(projectID int64, limit int) ([]UserAction, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query("SELECT id,project_id,action_type,clip_id,params_json,created_at,COALESCE(session_id,''),suggested_by_ai,COALESCE(before_state,''),COALESCE(after_state,'') FROM user_actions WHERE project_id=? ORDER BY id DESC LIMIT ?", projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserAction, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var a UserAction
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ActionType, &a.ClipID, &a.ParamsJSON, &a.CreatedAt, &a.SessionID, &a.SuggestedByAI, &a.BeforeState, &a.AfterState); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListActionTimeline 返回项目操作历史按时间升序排列（最早在前），最多 limit 条 (Task 4.1 Step 2)。
// limit<=0 时取默认 200。用于操作时间线 UI 展示。
// COALESCE 兼容历史记录中 ALTER TABLE 新增列的 NULL 值 (M-1 兼容性)。
//
// D11 v3.4: SQL 不 SELECT before_state/after_state 大 JSON 字段——前端 ActionSummaryPanel
// 仅用 created_at + action_type，拉取这两列是纯内存放大（200 条 × 每条可能数 KB clips JSON）。
// BeforeState/AfterState 字段留空字符串，调用方需要时用 ListActions 取。
func (s *Store) ListActionTimeline(projectID int64) ([]UserAction, error) {
	const limit = 200
	rows, err := s.db.Query("SELECT id,project_id,action_type,clip_id,params_json,created_at,COALESCE(session_id,''),suggested_by_ai FROM user_actions WHERE project_id=? ORDER BY created_at ASC, id ASC LIMIT ?", projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserAction, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var a UserAction
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ActionType, &a.ClipID, &a.ParamsJSON, &a.CreatedAt, &a.SessionID, &a.SuggestedByAI); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListActionsByTypes 返回项目指定 action_type 集合的操作历史，按时间倒序，最多 limit 条 (H-2)。
// 用 WHERE action_type IN (...) 在 SQL 层过滤，避免拉取全部再在 Go 层筛选；命中 idx_user_actions_project_type 索引。
// types 为空时返回空切片。
// COALESCE 兼容历史记录中 ALTER TABLE 新增列的 NULL 值 (M-1 兼容性)。
//
// 索引匹配说明 (P1-性能6)：与 ListActions 同理，ORDER BY id DESC 无法直接利用
// idx_user_actions_project_created 的有序性。在 WHERE project_id=? AND action_type IN (...)
// 过滤后结果集较小，内存排序开销可接受，不新增专用索引。
func (s *Store) ListActionsByTypes(projectID int64, types []string, limit int) ([]UserAction, error) {
	if len(types) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	// 构造 IN 占位符：types 为硬编码常量集合（调用方传入），不接收外部输入，无注入风险
	placeholders := make([]string, len(types))
	args := make([]any, 0, len(types)+1)
	args = append(args, projectID)
	for i, t := range types {
		placeholders[i] = "?"
		args = append(args, t)
	}
	args = append(args, limit)
	q := "SELECT id,project_id,action_type,clip_id,params_json,created_at,COALESCE(session_id,''),suggested_by_ai,COALESCE(before_state,''),COALESCE(after_state,'') FROM user_actions WHERE project_id=? AND action_type IN (" + strings.Join(placeholders, ",") + ") ORDER BY id DESC LIMIT ?"
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserAction, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var a UserAction
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ActionType, &a.ClipID, &a.ParamsJSON, &a.CreatedAt, &a.SessionID, &a.SuggestedByAI, &a.BeforeState, &a.AfterState); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ActionSummary 是用户操作历史的摘要统计 (L-07)。
type ActionSummary struct {
	Total      int            `json:"total"`
	ByType     map[string]int `json:"by_type"`
	TopActions []UserAction   `json:"top_actions"` // 最近5条
}

// ActionSummary 返回项目用户操作的摘要统计 (L-07)：总数、按类型计数、最近5条。
func (s *Store) ActionSummary(projectID int64) (*ActionSummary, error) {
	sum := &ActionSummary{ByType: map[string]int{}, TopActions: []UserAction{}}
	// v4.3 BE-7: 合并 COUNT(*) 和 GROUP BY 为单次查询，减少一次 SQL 往返
	rows, err := s.db.Query("SELECT action_type, COUNT(*) FROM user_actions WHERE project_id=? GROUP BY action_type", projectID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at string
		var n int
		if err := rows.Scan(&at, &n); err != nil {
			rows.Close()
			return nil, err
		}
		sum.ByType[at] = n
		sum.Total += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if sum.Total == 0 {
		return sum, nil
	}
	top, err := s.ListActions(projectID, 5)
	if err != nil {
		return nil, err
	}
	sum.TopActions = top
	return sum, nil
}

// ---- AI 计划 (L-06) ----

// AIPlan 表示 LLM 生成的剪辑计划，用户可应用或拒绝 (L-06)。
// v5.20 P2-Perf-1: Status 新增 'generating'（异步生成中）/ 'failed'（生成失败）；
// LastError 记录异步生成失败原因，供前端展示「重试」提示。
type AIPlan struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	PlanJSON  string    `json:"plan_json"`
	Status    string    `json:"status"` // pending/applied/rejected/generating/failed
	CreatedAt time.Time `json:"created_at"`
	LastError string    `json:"last_error,omitempty"` // v5.20 P2-Perf-1: 异步生成失败原因
}

// CreateAIPlan 为项目创建一条 AI 计划记录，status 默认 pending (L-06)。
func (s *Store) CreateAIPlan(projectID int64, planJSON string) (int64, error) {
	r, err := s.db.Exec("INSERT INTO ai_plans(project_id,plan_json,status) VALUES(?,?, 'pending')",
		projectID, planJSON)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, nil
}

// CreateAIPlanWithStatus 创建指定 status 的 ai_plans 记录 (v5.20 P2-Perf-1)。
// 用于异步任务化：generateAIPlanHandler 预创建 status='generating' 记录后立即返回 202，
// 后台 goroutine 完成后调用 UpdateAIPlanResult 更新为 'pending' / 'failed'。
// status 取值：pending / generating / applied / rejected / failed。
func (s *Store) CreateAIPlanWithStatus(projectID int64, planJSON string, status string) (int64, error) {
	r, err := s.db.Exec("INSERT INTO ai_plans(project_id,plan_json,status,last_error) VALUES(?,?,?,'')",
		projectID, planJSON, status)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, nil
}

// CreateGeneratingAIPlanIfAbsent 原子创建 generating 计划。
// created=false 且 err=nil 表示同一项目已有 generating 计划；数据库错误单独返回。
func (s *Store) CreateGeneratingAIPlanIfAbsent(projectID int64, planJSON string) (id int64, created bool, err error) {
	r, err := s.db.Exec(`
		INSERT INTO ai_plans(project_id, plan_json, status, last_error)
		SELECT ?, ?, 'generating', ''
		WHERE NOT EXISTS (
			SELECT 1 FROM ai_plans WHERE project_id=? AND status='generating'
		)
	`, projectID, planJSON, projectID)
	if err != nil {
		return 0, false, err
	}
	affected, err := r.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if affected == 0 {
		return 0, false, nil
	}
	id, err = r.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// UpdateAIPlanResult 更新 plan_json + status + last_error (v5.20 P2-Perf-1)。
// 后台 goroutine 完成时调用：成功 → status='pending' + planJSON=LLM 输出 + lastError=”;
// 失败 → status='failed' + planJSON=” + lastError=错误描述。
func (s *Store) UpdateAIPlanResult(planID int64, planJSON string, status string, lastError string) error {
	_, err := s.db.Exec("UPDATE ai_plans SET plan_json=?, status=?, last_error=? WHERE id=?",
		planJSON, status, lastError, planID)
	return err
}

// GetAIPlan 根据 ID 读取单条 AI 计划，记录不存在时返回 (nil, nil) (L-06)。
// v5.20 P2-Perf-1: SELECT 扩展 last_error 列，前端可展示失败原因。
func (s *Store) GetAIPlan(id int64) (*AIPlan, error) {
	var p AIPlan
	var createdAt string
	err := s.db.QueryRow("SELECT id,project_id,plan_json,status,created_at,last_error FROM ai_plans WHERE id=?", id).
		Scan(&p.ID, &p.ProjectID, &p.PlanJSON, &p.Status, &createdAt, &p.LastError)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.CreatedAt = parseTime(createdAt)
	return &p, nil
}

// ListAIPlans 返回项目的所有 AI 计划，按 id 倒序（最新在前）(L-06)。
// v5.20 P2-Perf-1: SELECT 扩展 last_error 列。
func (s *Store) ListAIPlans(projectID int64) ([]AIPlan, error) {
	// v4.4 P2-3: 加 LIMIT 100 防止长期项目累积过多计划记录导致内存放大
	rows, err := s.db.Query("SELECT id,project_id,plan_json,status,created_at,last_error FROM ai_plans WHERE project_id=? ORDER BY id DESC LIMIT 100", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AIPlan, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var p AIPlan
		var createdAt string
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.PlanJSON, &p.Status, &createdAt, &p.LastError); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTime(createdAt)
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdateAIPlanStatus 更新 AI 计划状态（pending/applied/rejected）(L-06)。
func (s *Store) UpdateAIPlanStatus(id int64, status string) error {
	_, err := s.db.Exec("UPDATE ai_plans SET status=? WHERE id=?", status, id)
	return err
}

// RejectAIPlanIfPending 用 CAS 将 pending 计划更新为 rejected，并始终返回数据库真实状态。
// updated=false 且 plan!=nil 表示计划已进入其他状态，调用方不得伪造 rejected 响应。
func (s *Store) RejectAIPlanIfPending(id int64) (plan *AIPlan, updated bool, err error) {
	r, err := s.db.Exec("UPDATE ai_plans SET status='rejected' WHERE id=? AND status='pending'", id)
	if err != nil {
		return nil, false, err
	}
	affected, err := r.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	plan, err = s.GetAIPlan(id)
	if err != nil {
		return nil, false, err
	}
	return plan, affected == 1, nil
}

// RecoverStaleGeneratingPlans 启动期恢复：将残留 'generating' 记录升级为 'failed' (v5.20 P2-Perf-1)。
// 场景：进程崩溃重启后，'generating' 状态记录对应的 goroutine 已不存在，前端会无限轮询；
// 启动时同步调用此方法将这些记录置为 'failed' 并写入 last_error，前端展示「重试」按钮。
// 返回受影响行数。已 'failed' / 'pending' / 'applied' / 'rejected' 记录不受影响。
func (s *Store) RecoverStaleGeneratingPlans() (int, error) {
	r, err := s.db.Exec("UPDATE ai_plans SET status='failed', last_error='程序异常中断，请重试' WHERE status='generating'")
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// CountActiveGeneratingPlans 统计项目内活跃的 generating 记录数。
// 当前生成接口使用 CreateGeneratingAIPlanIfAbsent 的原子插入，不再依赖此查询做并发闸门；
// 保留该只读查询供历史兼容和存储层回归测试使用。
func (s *Store) CountActiveGeneratingPlans(projectID int64) (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM ai_plans WHERE project_id=? AND status='generating'", projectID).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// CleanupOldAIPlans v5.21 SEC-4 + PERF-3: 清理过期的 ai_plans 终态记录。
// 删除 status IN ('applied','rejected','failed') 且 created_at < now-keepDays*24h 的记录，
// 保留 'pending'（用户可 apply 的活跃计划）和 'generating'（由 RecoverStaleGeneratingPlans 处理）。
// 分批 LIMIT 100 删除，避免单次大事务锁表；循环至 affected=0 返回总删除数。
// v5.21 PERF-1: 加 maxIterations=100 上限（最坏 10000 行）防异常库无限循环阻塞启动。
// 启动期由 main.go 在 RecoverStaleGeneratingPlans 后调用一次（keepDays=7），
// 也可通过 POST /api/storage/cleanup-ai-plans 手动触发。
func (s *Store) CleanupOldAIPlans(keepDays int) (int, error) {
	if keepDays < 0 {
		keepDays = 0
	}
	totalDeleted := 0
	// v5.21 PERF-1: 防御性迭代上限。10000 条终态记录已远超单项目合理量级；
	// 异常情况（如外部脚本批量注入）下避免阻塞 main.go 启动或 HTTP 请求。
	const maxIterations = 100
	// v5.21 P2-4: 加批次日志便于诊断异常库场景（如外部脚本批量注入）。
	// 日志级别 log.Printf（非 logInternalError），因为清理是正常操作非错误。
	// 达到 maxIterations 上限时加 WARN 级别提示，剩余记录下次启动或手动触发清理。
	iterationsUsed := 0
	for i := 0; i < maxIterations; i++ {
		iterationsUsed = i + 1
		// datetime('now', '-N days') 计算截止时间；LIMIT 100 分批避免锁表
		res, err := s.db.Exec(`
			DELETE FROM ai_plans
			WHERE id IN (
				SELECT id FROM ai_plans
				WHERE status IN ('applied','rejected','failed')
				  AND created_at < datetime('now', ?)
				LIMIT 100
			)`,
			fmt.Sprintf("-%d days", keepDays))
		if err != nil {
			log.Printf("CleanupOldAIPlans: batch %d failed (deleted so far=%d): %v", i+1, totalDeleted, err)
			return totalDeleted, err
		}
		n, _ := res.RowsAffected()
		totalDeleted += int(n)
		if n == 0 {
			break
		}
	}
	// v5.21 P2-4: 达到迭代上限时加 WARN 提示，便于运维发现异常库
	// v5.23 P2-NEW-1 修复：iterationsUsed == maxIterations 不等价于「有剩余记录」。
	// 恰好 10000 条记录（100 批 * 100 条）时循环跑满 100 次，最后一次 n=100 != 0 不 break，
	// 但实际剩余 0 条。原日志 "remaining records will be cleaned next run" 误导运维。
	// 修复：打 WARN 前查 COUNT 确认是否真有剩余，仅在 remaining > 0 时打 WARN。
	if iterationsUsed == maxIterations {
		var remaining int
		if qerr := s.db.QueryRow(`
			SELECT COUNT(*) FROM ai_plans
			WHERE status IN ('applied','rejected','failed')
			  AND created_at < datetime('now', ?)`,
			fmt.Sprintf("-%d days", keepDays)).Scan(&remaining); qerr == nil && remaining > 0 {
			log.Printf("CleanupOldAIPlans: reached maxIterations=%d (deleted=%d), %d remaining records will be cleaned next run", maxIterations, totalDeleted, remaining)
		} else if qerr != nil {
			log.Printf("CleanupOldAIPlans: reached maxIterations=%d (deleted=%d), failed to query remaining: %v", maxIterations, totalDeleted, qerr)
		}
		// remaining == 0 时不打 WARN（恰好 10000 条删完，无剩余）
	} else if totalDeleted > 0 {
		log.Printf("CleanupOldAIPlans: completed in %d batches, deleted=%d", iterationsUsed, totalDeleted)
	}
	return totalDeleted, nil
}

// v5.23 SEC-22-1: DBExecForTest/DBQueryRowForTest 已移至 store_test_helpers.go
// （//go:build test build tag），防止编译进生产二进制。
// 测试运行时需加 -tags test：go test -tags test ./... -short

// ---- AI 建议 (L-05) ----

// AISuggestion 表示一条 AI 个性化剪辑建议。
type AISuggestion struct {
	ID             int64   `json:"id"`
	ProjectID      int64   `json:"project_id"`
	ClipID         int64   `json:"clip_id"`
	SuggestionType string  `json:"suggestion_type"` // suggest_split/suggest_delete/suggest_keep/suggest_rotate/suggest_zoom
	TimeSec        float64 `json:"time_sec"`
	Status         string  `json:"status"` // pending/accepted/rejected
	CreatedAt      string  `json:"created_at"`
}

// validAISuggestionTypes 是允许的建议类型白名单 (L-2)。
var validAISuggestionTypes = map[string]bool{
	"suggest_split": true, "suggest_delete": true, "suggest_keep": true,
	"suggest_rotate": true, "suggest_zoom": true,
}

// CreateAISuggestion 创建一条 AI 建议记录，返回新记录 ID (L-05)。
// suggestionType 须经白名单校验，防止任意值写入 (L-2)。
func (s *Store) CreateAISuggestion(projectID, clipID int64, suggestionType string, timeSec float64) (int64, error) {
	if !validAISuggestionTypes[suggestionType] {
		return 0, fmt.Errorf("invalid suggestion_type: %q", suggestionType)
	}
	r, err := s.db.Exec("INSERT INTO ai_suggestions(project_id,clip_id,suggestion_type,time_sec,status) VALUES(?,?,?,?, 'pending')",
		projectID, clipID, suggestionType, timeSec)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, nil
}

// GetAISuggestion 根据 ID 读取单条 AI 建议 (L-05)。
func (s *Store) GetAISuggestion(id int64) (*AISuggestion, error) {
	var sug AISuggestion
	err := s.db.QueryRow("SELECT id,project_id,clip_id,suggestion_type,time_sec,status,created_at FROM ai_suggestions WHERE id=?", id).
		Scan(&sug.ID, &sug.ProjectID, &sug.ClipID, &sug.SuggestionType, &sug.TimeSec, &sug.Status, &sug.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sug, nil
}

// ListAISuggestions 返回项目所有 AI 建议，按 id 倒序（最新在前）(L-05)。
func (s *Store) ListAISuggestions(projectID int64) ([]AISuggestion, error) {
	rows, err := s.db.Query("SELECT id,project_id,clip_id,suggestion_type,time_sec,status,created_at FROM ai_suggestions WHERE project_id=? ORDER BY id DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AISuggestion, 0, 64) // v4.4 P2-4: 预分配容量
	for rows.Next() {
		var sug AISuggestion
		if err := rows.Scan(&sug.ID, &sug.ProjectID, &sug.ClipID, &sug.SuggestionType, &sug.TimeSec, &sug.Status, &sug.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sug)
	}
	return out, rows.Err()
}

// GetPendingAISuggestion 查询项目下指定片段+类型的 pending 建议，存在则返回，否则返回 nil (M-4)。
// 用于 GET /ai-suggestion 复用 pending 记录，避免每次调用都新建导致采纳率分母稀释。
func (s *Store) GetPendingAISuggestion(projectID, clipID int64, suggestionType string) (*AISuggestion, error) {
	var sug AISuggestion
	err := s.db.QueryRow("SELECT id,project_id,clip_id,suggestion_type,time_sec,status,created_at FROM ai_suggestions WHERE project_id=? AND clip_id=? AND suggestion_type=? AND status='pending' ORDER BY id DESC LIMIT 1",
		projectID, clipID, suggestionType).
		Scan(&sug.ID, &sug.ProjectID, &sug.ClipID, &sug.SuggestionType, &sug.TimeSec, &sug.Status, &sug.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sug, nil
}

// validAISuggestionStatus 是允许的状态值白名单 (L-3)。
var validAISuggestionStatus = map[string]bool{"pending": true, "accepted": true, "rejected": true}

// UpdateAISuggestionStatus 更新建议状态（pending/accepted/rejected）(L-05)。
// status 须经白名单校验，防止任意值写入 (L-3)。
func (s *Store) UpdateAISuggestionStatus(id int64, status string) error {
	if !validAISuggestionStatus[status] {
		return fmt.Errorf("invalid status: %q", status)
	}
	_, err := s.db.Exec("UPDATE ai_suggestions SET status=? WHERE id=?", status, id)
	return err
}

// GetAdoptionRate 返回项目 AI 建议的采纳统计：总数、已采纳、已拒绝、待定 (L-05)。
// 用单条 SQL 聚合，避免全表拉取后 Go 循环统计 (H-1)。
func (s *Store) GetAdoptionRate(projectID int64) (total, accepted, rejected, pending int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN status='accepted' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status='rejected' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END), 0)
		FROM ai_suggestions WHERE project_id=?`, projectID).Scan(&total, &accepted, &rejected, &pending)
	return total, accepted, rejected, pending, err
}

// ActionTimeRange 返回项目 user_actions 的首末 created_at 时间戳字符串，
// 用于计算编辑时长，避免拉取完整记录（含 before_state/after_state 大 JSON 字段）(L-3 性能优化)。
// 用 MIN/MAX 聚合查询，命中 idx_user_actions_project_created 索引。
// 注意：聚合函数返回的字符串格式可能是 SQLite 原生格式 "2006-01-02 15:04:05" 或
// modernc 驱动转换的 RFC3339 格式，调用方需用 parseActionTime 兼容解析。
// 无记录时 first/last 返回空串。
func (s *Store) ActionTimeRange(projectID int64) (first, last string, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(MIN(created_at),''), COALESCE(MAX(created_at),'')
		FROM user_actions WHERE project_id=?`, projectID).Scan(&first, &last)
	return first, last, err
}

// ---- AI 策略权重 (L-05) ----

// StrategyWeights 表示项目级策略权重（指数移动平均更新）。
type StrategyWeights struct {
	ProjectID int64
	Weights   map[string]float64 // split/delete/keep/rotate/zoom
	UpdatedAt time.Time
}

// defaultStrategyWeights 返回均匀分布的默认权重。
func defaultStrategyWeights() map[string]float64 {
	return map[string]float64{
		"split": 0.2, "delete": 0.2, "keep": 0.2, "rotate": 0.2, "zoom": 0.2,
	}
}

// GetStrategyWeights 读取项目策略权重；不存在时返回默认权重 (L-05)。
func (s *Store) GetStrategyWeights(projectID int64) (*StrategyWeights, error) {
	var weightsJSON, updatedAt string
	err := s.db.QueryRow("SELECT weights_json,updated_at FROM ai_strategy_weights WHERE project_id=?", projectID).
		Scan(&weightsJSON, &updatedAt)
	if err == sql.ErrNoRows {
		return &StrategyWeights{ProjectID: projectID, Weights: defaultStrategyWeights()}, nil
	}
	if err != nil {
		return nil, err
	}
	w := make(map[string]float64)
	if err := json.Unmarshal([]byte(weightsJSON), &w); err != nil || len(w) == 0 {
		w = defaultStrategyWeights()
	}
	// 补全缺失的维度（保证向前兼容）
	for k, v := range defaultStrategyWeights() {
		if _, ok := w[k]; !ok {
			w[k] = v
		}
	}
	return &StrategyWeights{ProjectID: projectID, Weights: w, UpdatedAt: parseTime(updatedAt)}, nil
}

// UpdateStrategyWeights 用指数移动平均更新权重：weights[k] = weights[k]*0.9 + delta[k]*0.1 (L-05)。
// 通过 mu 锁串行化读-改-写（SELECT→计算→UPSERT），避免并发 goroutine 丢失更新 (H-3)。
// 事务保证 SELECT 与 UPSERT 之间的原子性；mu 锁保证多 goroutine 串行进入临界区。
// 项目无权重记录时先以默认值初始化再更新。delta 是 5 维 one-hot 向量。
func (s *Store) UpdateStrategyWeights(projectID int64, delta map[string]float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var weightsJSON string
	err = tx.QueryRow("SELECT weights_json FROM ai_strategy_weights WHERE project_id = ?", projectID).Scan(&weightsJSON)
	if err == sql.ErrNoRows {
		// 初始化为均匀分布
		weights := defaultStrategyWeights()
		for k := range weights {
			weights[k] = weights[k]*0.9 + delta[k]*0.1
		}
		b, mErr := json.Marshal(weights)
		if mErr != nil {
			return mErr
		}
		_, err = tx.Exec("INSERT INTO ai_strategy_weights(project_id, weights_json, updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)", projectID, string(b))
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if err != nil {
		return err
	}

	var cur map[string]float64
	if err := json.Unmarshal([]byte(weightsJSON), &cur); err != nil || len(cur) == 0 {
		cur = defaultStrategyWeights()
	}
	// 补全缺失维度（保证向前兼容）
	for k, v := range defaultStrategyWeights() {
		if _, ok := cur[k]; !ok {
			cur[k] = v
		}
	}
	for k, d := range delta {
		cur[k] = cur[k]*0.9 + d*0.1
	}
	b, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE ai_strategy_weights SET weights_json = ?, updated_at = CURRENT_TIMESTAMP WHERE project_id = ?", string(b), projectID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// parseTime 把 SQLite DATETIME 字符串解析为 time.Time。
// SQLite CURRENT_TIMESTAMP 返回 "YYYY-MM-DD HH:MM:SS"（UTC）；解析失败时返回零值。
func parseTime(s string) time.Time {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
