package api

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"
	"videoeditor/internal/ai"
	"videoeditor/internal/auth"
	"videoeditor/internal/cleanup"
	"videoeditor/internal/diskstat"
	"videoeditor/internal/jobs"
	"videoeditor/internal/llm"
	"videoeditor/internal/media"
	"videoeditor/internal/relink"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
	"videoeditor/internal/wshub"
)

// lowSpaceThreshold 磁盘剩余比例告警阈值（20%），低于此值 storageHandler 返回 low=true (P2-5)。
const lowSpaceThreshold = 0.2

type Deps struct {
	Store         *store.Store
	Auth          *auth.Auth
	FFmpegBin     string
	FFprobe       string
	Encoders      media.Encoders
	DataDir       string
	DataDirectory DataDirectoryStatus
	MediaRoots    []string
	FPS           int
	Jobs          *jobs.Queue
	WS            *wshub.Hub
	SessionLocker SessionLocker
	LLMClient     llm.Client // LLM 客户端，nil 时 generate 返回 503 (L-06)
	// ProbeFn 用于测试时注入 mock probe 函数（替换 media.Probe），nil 时使用 media.Probe (Task 4.2 Step 2)
	ProbeFn func(ctx context.Context, ffprobe, in string) (media.Meta, error)
	// RelinkSourceFn 用于测试注入重链数据库更新，nil 时调用 Store.RelinkSource。
	// 生产路径保持单次 Store 更新，测试可验证数据库失败时旧文件仍被保留。
	RelinkSourceFn func(id int64, newPath string, meta store.SourceMeta) error
	// RunExportFn v5.21 TC-3: 用于测试时注入 mock ffmpeg 执行函数（替换 runFFmpegWithProgress），
	// nil 时使用 runFFmpegWithProgress。允许端到端测试在不依赖真实 ffmpeg 的前提下验证 retry_count 递增路径。
	RunExportFn func(ctx context.Context, pid, eid int64, args []string, totalSec float64, cancelCh chan struct{}) error
	// ContentHashFn 用于测试注入完整内容 hash；nil 时使用 media.ContentHash。
	ContentHashFn func(path string) (string, error)
	// ContentHashFileFn 用于测试注入已打开句柄的完整 hash；必须监听 ctx 取消；nil 时使用 media.ContentHashFileContext。
	ContentHashFileFn func(ctx context.Context, file *os.File) (string, error)
	// ScheduleImportFn 用于测试注入导入调度，返回 admission 错误；生产环境为 nil 时使用 Jobs/后台 goroutine。
	ScheduleImportFn func(srcID int64, run func()) error
	// TransferFileHook 用于测试在转移单个文件前注入可控阻塞；生产环境为 nil，不改变转移行为。
	TransferFileHook func(path string)
	// S1 故障注入点：生产为 nil；不改变运行配置或对外契约。
	TransferPhaseHook func(phase, jobID string)
	TransferCopyFn    func(context.Context, <-chan struct{}, io.Writer, io.Reader) (int64, error)

	// CORSAllowedOrigins：CORS 回显和 unsafe request Origin gate 的明确信任来源；空时保持 PWA 同源。
	CORSAllowedOrigins []string
	// CookieSameSite v1.5 新增：Cookie SameSite 策略 lax|none|strict，空=lax（保持 PWA 同源行为）。
	CookieSameSite string
	// v5.10: 存储配额与 LRU 清理配置（全部为 0 时禁用自动清理，保持向后兼容）
	// StorageQuotaBytes 存储配额上限字节数，0=不限制
	StorageQuotaBytes int64
	// MinFreeBytes 最小剩余空间阈值，低于此值触发紧急清理
	MinFreeBytes int64
	// CleanupThresholdBytes 清理触发阈值，dataDir 占用超过此值触发 LRU 清理
	CleanupThresholdBytes int64
	// DiskAlertThresholdBytes v5.11 新增：磁盘剩余空间告警阈值字节数，0=禁用告警 banner。
	// 前端 DiskAlertBanner 据此判断是否显示告警，提示用户手动清理或转移 proxy/缓存到 HDD。
	DiskAlertThresholdBytes int64
	// ExternalStorageDirs v5.12.1 新增：外部存储目录白名单（绝对路径）。
	// serveFile/stripHandler/waveformHandler 读取转移后的文件时，pathInAllowedDirs 同时校验
	// DataDir 与 ExternalStorageDirs；空列表仍仅允许读取 DataDir，存储转移接口会拒绝未配置白名单的写入请求。
	ExternalStorageDirs []string
}

// uploadTempFile 是上传临时文件的最小操作接口，便于按 server 实例注入故障测试。
// 生产实现使用 *os.File；测试实现不得在返回错误时同时返回非 nil 资源。
type uploadTempFile interface {
	io.Writer
	Name() string
	Sync() error
	Close() error
}

type uploadFileOps struct {
	open       func(io.ReadCloser) (io.ReadCloser, error)
	createTemp func(string, string) (uploadTempFile, error)
	copy       func(io.Writer, io.Reader) (int64, error)
	remove     func(string) error
}

// uploadHandlerHooks 在 server 构造期间固定；运行中的 server 不允许修改这些 hook。
// 生产默认实现仍调用标准库、真实输入校验和 Store。
type uploadHandlerHooks struct {
	fileOps      uploadFileOps
	openInput    func(string) (*importInput, error)
	createSource func(int64, string, string, string) (*store.Source, error)
	updateSource func(int64, string) error
}

// SessionLocker 抽象会话锁接口，便于测试用 mock 替换 (H-1)。
// 真实实现 *session.Lock 隐式满足该接口。
type SessionLocker interface {
	Acquire(projectID int64, token string) (bool, time.Time)
	Conflict(projectID int64, token string) (bool, time.Time)
	Release(projectID int64, token string)
	Refresh(projectID int64, token string)
	ForceAcquire(projectID int64, token string)
}

type expState struct {
	ProjectID    int64   `json:"project_id,omitempty"`
	Status       string  `json:"status"`
	File         string  `json:"file,omitempty"`
	Progress     float64 `json:"progress,omitempty"` // 0-1，导出进度百分比
	ETA          string  `json:"eta,omitempty"`      // 剩余时间估算，如 "约 2 分 30 秒"
	Preparing    bool    `json:"preparing"`
	ExportID     int64   `json:"export_id,omitempty"`     // v5.15 P-07: 导出记录 ID（用于 goroutine 退出时 ExportID guard 防覆盖）
	RetryCount   int     `json:"retry_count,omitempty"`   // v5.15 P-07: 自动重试次数（首次=0，重试一次=1）
	ErrorCode    string  `json:"error_code,omitempty"`    // v5.15 P-07: 错误分类（cancelled/oom/codec/io/probe/timeout/panic/interrupted/unknown）
	ErrorMessage string  `json:"error_message,omitempty"` // v5.15 P-07: 中文友好错误文案
	LastError    string  `json:"last_error,omitempty"`    // v5.16 P0-2: 脱敏后的技术详情（≤500），供「查看详情」展开
}

type server struct {
	projectAccess sync.Map // project ID → *sync.RWMutex
	// Serialize explicit export-file changes, including rename.
	exportFileMu            sync.Mutex
	pendingExportResults    map[int64]exportFinalization              // guarded by exportFileMu
	removeExportForDeletion func(*os.Root, string, os.FileInfo) error // fixture override
	writeExportOwner        func(*os.Root, string, string, string, os.FileInfo) error
	exportFreeBytes         func(string) (int64, error)

	d       Deps
	mu      sync.Mutex
	exports map[int64]*expState
	// diagnosticTiming 只在显式开启时创建，两个目标路由共享观测额度。
	diagnosticTiming *diagnosticTiming
	// aiSessions 记录已采纳 AI 建议的 sessionID → 采纳时间，后续操作标记 suggested_by_ai=true。
	// value 为 time.Time 用于定期清理过期条目，避免 NAS 24/7 长期运行内存累积 (V33 P2-6)。
	aiSessions sync.Map
	// cookieSameSite v1.5 新增：login/logout 设置 cookie 时使用的 SameSite 模式，从 Deps 注入。
	cookieSameSite string
	// wsOriginPatterns v1.5 新增：WS 握手 OriginPatterns，从 CORSAllowedOrigins 派生；
	// 空列表时不回退 ["*"]，由 websocket 库做默认同源校验（比通配更严）。
	wsOriginPatterns []string
	// loginFails 记录各用户名登录失败计数与锁定截止时间，防暴力破解 (F14 安全)。
	// 使用独立 mutex 避免与导出状态锁 s.mu 竞争；map 在 login 内惰性初始化以支持测试直接构造 server。
	loginMu    sync.Mutex
	loginFails map[string]*loginFailInfo
	// importWG 追踪所有 processImport（含队列 done 与队列满 fallback goroutine），
	// 优雅关闭时 WaitImports 须在 Store.Close 之前等待，避免写已关库 (v5.1 P1-JOB-1)。
	importWG sync.WaitGroup
	// bgWG 追踪导出 ffmpeg goroutine 与 AI 权重更新等后台写库任务 (v5.2 P1-JOB-1)。
	bgWG sync.WaitGroup
	// aiPlanWg v5.21 CORR-8: 追踪 runAIPlanGeneration goroutine。
	// 进程关闭时 WaitBackgroundTimeout 内部并行 wait bgWG + aiPlanWg，确保 goroutine 完成
	// 或被 shutdownCtx 取消后才关闭 store，避免 st.Close() 之后写已关 DB 触发 panic。
	aiPlanWg sync.WaitGroup
	// shutdownCtx 在 BeginShutdown 时取消，使导入/导出 ffmpeg 尽快退出，避免 Wait* 阻塞至硬超时 (v5.3 P1-JOB-1)。
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	// cleanupMu v5.10 P1 修复：cleanup 互斥锁，防止启动/导入/导出/手动 POST 四路并发触发清理。
	// 使用 TryLock 避免手动触发端点长时间阻塞；占用方释放后其他触发点自然跳过本次。
	cleanupMu sync.Mutex
	// transferMu v5.12.1 P1-be-2 修复：转移操作互斥锁，防止并发转移冲突（与 cleanupMu 模式一致）。
	// TryLock 失败时返回 409 + skipped:true，避免长时间阻塞用户请求。
	transferMu sync.Mutex
	// relinkMu v5.39 P2：串行化共享代理的 Count→DB 更新→清理临界区，
	// 避免两个并发重链分别判断旧产物无人引用后交叉删除。
	relinkMu sync.Mutex
	// importArtifactMu 串行化导入任务产物发布/清理与用户主动存储转移，
	// 防止 transfer 在任务最终 CAS 前移动刚发布的文件。
	importArtifactMu importArtifactGate
	// quotaCheckMu v5.12.1 P1-be-2 修复：配额校验互斥锁，串行化 checkQuotaExceeded 调用缩小 TOCTOU 窗口。
	// 并发写操作（如同时导入两个源）可能同时通过校验，导致双倍写入超配额；加锁后串行化检查。
	quotaCheckMu     sync.Mutex
	reversePreviewMu sync.Mutex
	frameStripSlots  chan struct{}
	// quotaReservedBytes 记录正在写入 staging 的源文件预留字节；由 quotaCheckMu 保护，
	// 避免多个导入在“检查通过→复制”窗口内共同突破 storage_quota_gb。
	quotaReservedBytes int64
	// transferCancelCh + transferCancelMu v5.13 P2-5: 转移任务取消机制。
	// storageTransferHandler 进入时（持有 transferMu 后）创建新 channel 并存到 transferCancelCh；
	// storageTransferCancelHandler 调用 close(transferCancelCh) 发出取消信号；
	// Walk 回调中 select { case <-ch: return filepath.SkipAll } 中断遍历。
	// transferCancelMu 保护 transferCancelCh 字段的并发读写（cancel 端点与 transfer 入口/退出均需加锁）。
	// nil 表示当前无转移进行中，cancel 端点返回 409；非 nil（含已关闭）表示有转移进行中，cancel 返回 200。
	// 多次 cancel 幂等：channel 已关闭时再次 cancel 返回 200（idempotent），不重复 close 避免 panic。
	transferCancelMu    sync.Mutex
	transferCancelCh    chan struct{}
	transferOperationID string
	// v5.15 P-07: 导出任务取消机制（per-export，参考 v5.13 transferCancelCh 模式但用 map 支持未来并发多导出）。
	// exportCancelChs: key=export_id（rec.ID），value=close 信号 channel。goroutine 启动时创建，defer 中删除。
	// exportCmds: key=export_id，value=运行中的 ffmpeg *exec.Cmd 指针，用于 cancel 端点发送 SIGTERM/SIGKILL。
	// exportMu: 同时保护 exportCancelChs 与 exportCmds 两个 map 的并发读写。
	// 设计参考 v5.13 transferCancelCh（幂等 close + mutex 保护 + defer 清理），但扩展为 per-export map。
	exportMu        sync.Mutex
	exportCancelChs map[int64]chan struct{}
	exportCmds      map[int64]*exec.Cmd
	// contentHashMu/contentHashSem 限制异步导入请求基线 hash 的并发，避免批量导入一次性把 NAS 读满。
	contentHashMu  sync.Mutex
	contentHashSem chan struct{}
	// importLifecycleMu 串行化 API 导入建源/登记与项目删除，避免删除快照后又有新导入进入同一项目。
	importLifecycleMu sync.Mutex
	// importTasks 管理 Source/Project 维度的导入取消与等待，不持有 Store.mu。
	importTasksInitMu sync.Mutex
	importTasks       *importTaskRegistry
	// uploadHandlerHooks 只在构造时安装，上传 handler 不得绕过其资源和 Store 操作边界。
	uploadHandlerHooks    uploadHandlerHooks
	uploadStagingMu       sync.RWMutex // manual cleanup excludes active uploads
	unpublishedMediaFiles sync.Map     // *os.File -> os.FileInfo until registration or cleanup
}

const importTaskWaitTimeout = 5 * time.Second
const minImportProcessingTime = 30 * time.Minute

type importTask struct {
	taskID              uint64
	sourceID            int64
	projectID           int64
	generation          int64
	ctx                 context.Context
	cancelFunc          context.CancelCauseFunc
	processingStarted   time.Time
	processingTimer     *time.Timer
	processingLimit     time.Duration
	hashProcessingTime  time.Duration
	input               *importInput
	artifactRoot        string
	done                chan struct{}
	started             chan struct{}
	hashDone            <-chan struct{}
	stage               *ownedStagingDir
	publishedArtifacts  map[string]os.FileInfo
	unpublishedMedia    []*os.File
	mediaReservations   *sync.Map
	inputCleanup        func()
	inputCleanupOnce    sync.Once
	artifactCleanupOnce sync.Once
	startOnce           sync.Once
	finishOnce          sync.Once
	stateMu             sync.Mutex
	cancelRequested     bool
}

type importTaskRegistry struct {
	mu        sync.Mutex
	nextID    uint64
	bySource  map[int64]map[*importTask]struct{}
	byProject map[int64]map[*importTask]struct{}
}

func (s *server) importTaskRegistry() *importTaskRegistry {
	s.importTasksInitMu.Lock()
	defer s.importTasksInitMu.Unlock()
	if s.importTasks == nil {
		s.importTasks = &importTaskRegistry{
			bySource:  make(map[int64]map[*importTask]struct{}),
			byProject: make(map[int64]map[*importTask]struct{}),
		}
	}
	return s.importTasks
}

func (task *importTask) cancel() {
	if task == nil {
		return
	}
	task.stateMu.Lock()
	task.cancelRequested = true
	if task.cancelFunc != nil {
		task.cancelFunc(context.Canceled)
	}
	task.stateMu.Unlock()
}

func (s *server) newImportTask(sourceID, projectID, generation int64, input *importInput) *importTask {
	parent := context.Background()
	if s.shutdownCtx != nil {
		parent = s.shutdownCtx
	}
	ctx, cancel := context.WithCancelCause(parent)
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	registry.nextID++
	taskID := registry.nextID
	task := &importTask{
		taskID:            taskID,
		sourceID:          sourceID,
		projectID:         projectID,
		generation:        generation,
		ctx:               ctx,
		cancelFunc:        cancel,
		input:             input,
		mediaReservations: &s.unpublishedMediaFiles,
		artifactRoot:      filepath.Join(s.d.DataDir, "import-tasks", strconv.FormatInt(sourceID, 10), fmt.Sprintf("%d-%d", time.Now().UnixNano(), taskID)),
		done:              make(chan struct{}),
		started:           make(chan struct{}),
	}
	hashDone := make(chan struct{})
	close(hashDone)
	task.hashDone = hashDone
	if registry.bySource[sourceID] == nil {
		registry.bySource[sourceID] = make(map[*importTask]struct{})
	}
	if registry.byProject[projectID] == nil {
		registry.byProject[projectID] = make(map[*importTask]struct{})
	}
	registry.bySource[sourceID][task] = struct{}{}
	registry.byProject[projectID][task] = struct{}{}
	registry.mu.Unlock()
	return task
}

func (task *importTask) setInputCleanup(cleanup func()) {
	if task == nil || cleanup == nil {
		return
	}
	task.inputCleanup = cleanup
}

func (task *importTask) cleanupInput() {
	if task == nil || task.inputCleanup == nil {
		return
	}
	task.inputCleanupOnce.Do(func() { task.inputCleanup() })
}

func (s *server) finishImportTask(task *importTask) {
	if task == nil {
		return
	}
	task.finishOnce.Do(func() {
		task.cancel()
		go func() {
			if task.hashDone != nil {
				<-task.hashDone
			}
			if task.input != nil {
				if err := task.input.close(); err != nil {
					log.Printf("finishImportTask: close input failed task=%d source=%d: %v", task.taskID, task.sourceID, err)
				}
			}
			task.cleanupInput()
			registry := s.importTaskRegistry()
			registry.mu.Lock()
			if tasks := registry.bySource[task.sourceID]; tasks != nil {
				delete(tasks, task)
				if len(tasks) == 0 {
					delete(registry.bySource, task.sourceID)
				}
			}
			if tasks := registry.byProject[task.projectID]; tasks != nil {
				delete(tasks, task)
				if len(tasks) == 0 {
					delete(registry.byProject, task.projectID)
				}
			}
			registry.mu.Unlock()
			close(task.done)
		}()
	})
}

func (s *server) cancelImportTasks(sourceIDs []int64, projectID int64) bool {
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	seen := make(map[*importTask]struct{})
	var tasks []*importTask
	add := func(task *importTask) {
		if _, ok := seen[task]; ok {
			return
		}
		seen[task] = struct{}{}
		tasks = append(tasks, task)
	}
	for _, sourceID := range sourceIDs {
		for task := range registry.bySource[sourceID] {
			add(task)
		}
	}
	if projectID != 0 {
		for task := range registry.byProject[projectID] {
			add(task)
		}
	}
	registry.mu.Unlock()
	for _, task := range tasks {
		task.cancel()
		if task.input != nil {
			task.input.close()
		}
		select {
		case <-task.started:
		default:
			s.finishImportTask(task)
		}
	}
	deadline := time.NewTimer(importTaskWaitTimeout)
	defer deadline.Stop()
	for _, task := range tasks {
		select {
		case <-task.done:
		case <-deadline.C:
			log.Printf("cancelImportTasks: timed out source=%d project=%d", task.sourceID, task.projectID)
			return false
		}
	}
	return true
}

func (s *server) cancelAllImportTasks() {
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	seen := make(map[*importTask]struct{})
	var tasks []*importTask
	for _, sourceTasks := range registry.bySource {
		for task := range sourceTasks {
			if _, ok := seen[task]; !ok {
				seen[task] = struct{}{}
				tasks = append(tasks, task)
			}
		}
	}
	registry.mu.Unlock()
	for _, task := range tasks {
		task.cancel()
		if task.input != nil {
			task.input.close()
		}
	}
}

type importContentHashResult struct {
	hash string
	err  error
}

func (s *server) contentHashFileContext(ctx context.Context, file *os.File) (string, error) {
	if s.d.ContentHashFileFn != nil {
		return s.d.ContentHashFileFn(ctx, file)
	}
	return media.ContentHashFileContext(ctx, file)
}

func (s *server) contentHashContext(ctx context.Context, path string) (string, error) {
	if s.d.ContentHashFn != nil {
		return s.d.ContentHashFn(path)
	}
	return media.ContentHashContext(ctx, path)
}

// loginFailInfo 记录单用户名的登录失败状态 (F14 安全)。
type loginFailInfo struct {
	count       int       // 当前连续失败次数，达到阈值后置 0 并进入锁定
	firstTime   time.Time // 首次失败时间（用于滑动窗口统计，预留）
	lockedUntil time.Time // 锁定截止时间，之前拒绝登录
}

// 登录暴力防护参数 (F14 安全)。
const (
	loginMaxFails     = 5               // 连续失败次数上限
	loginLockDuration = 5 * time.Minute // 达到上限后的锁定时长
)

const cookieName = "vsession"

func New(d Deps) http.Handler {
	_, r := newServerWithRoutes(d)
	return r
}

// Server 是 server 的公开别名，供外部（如 main.go）持有引用以调用清理方法 (V33 P2-6)。
type Server = server

// NewWithServer 创建 server 实例并返回 http.Handler 与 *Server，供 main.go 调用定期清理方法 (V33 P2-6)。
func NewWithServer(d Deps) (*Server, http.Handler) {
	return newServerWithRoutes(d)
}

// newServerWithRoutes 创建 server 实例并注册路由，返回 server 实例和 http.Handler (P1-后端5)。
// New 仅返回 http.Handler；newServerWithRoutes 额外返回 *server 供测试访问内部状态（如 aiSessions）。
func newServerWithRoutes(d Deps) (*server, http.Handler) {
	return newServerWithRoutesAndHooks(d, uploadHandlerHooks{})
}

// newServerWithRoutesAndHooks 创建带构造级上传 hook 的 server；hook 在返回前固定，仅供本包故障测试使用。
func newServerWithRoutesAndHooks(d Deps, hooks uploadHandlerHooks) (*server, http.Handler) {
	if d.Encoders.Export == "" {
		d.Encoders = media.Encoders{Export: media.SoftwareEncoder, Export4K: media.SoftwareEncoder, Proxy: media.SoftwareEncoder}
	}
	if d.FPS <= 0 {
		d.FPS = 30
	}
	// v1.5 切片50：CookieSameSite 空值默认 lax，保持 PWA 同源行为 (P1-2 修复)
	if d.CookieSameSite == "" {
		d.CookieSameSite = "lax"
	}
	// 空 origins = PWA 同源场景，让 websocket 库执行默认同源校验 (Origin == Host)，
	// 比 ["*"] 通配符更严格，作为 SameSite cookie 之外的第二层防御 (审核 P1 安全修复)
	var wsOriginPatterns []string
	if len(d.CORSAllowedOrigins) > 0 {
		wsOriginPatterns = d.CORSAllowedOrigins
	}
	s := &server{
		frameStripSlots:  make(chan struct{}, 1),
		d:                d,
		exports:          map[int64]*expState{},
		cookieSameSite:   d.CookieSameSite,
		wsOriginPatterns: wsOriginPatterns,
		loginFails:       make(map[string]*loginFailInfo),
		exportCancelChs:  map[int64]chan struct{}{},
		exportCmds:       map[int64]*exec.Cmd{},
		importTasks: &importTaskRegistry{
			bySource:  make(map[int64]map[*importTask]struct{}),
			byProject: make(map[int64]map[*importTask]struct{}),
		},
	}
	s.uploadHandlerHooks = hooks
	if os.Getenv("VIDEOEDITOR_DIAGNOSTIC_TIMING") == "1" {
		s.diagnosticTiming = &diagnosticTiming{started: time.Now()}
	}
	s.uploadHandlerHooks.fileOps = normalizeUploadFileOps(s.uploadHandlerHooks.fileOps)
	if s.uploadHandlerHooks.openInput == nil {
		s.uploadHandlerHooks.openInput = s.openDataImportInput
	}
	if s.uploadHandlerHooks.createSource == nil {
		s.uploadHandlerHooks.createSource = s.d.Store.CreateUploadedSource
	}
	if s.uploadHandlerHooks.updateSource == nil {
		s.uploadHandlerHooks.updateSource = func(sourceID int64, status string) error {
			return s.d.Store.UpdateSourceProxy(sourceID, "", 0, status)
		}
	}
	s.shutdownCtx, s.shutdownCancel = context.WithCancel(context.Background())
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	// 所有 unsafe 请求先经过 Origin gate；合法请求再进入 CORS 与业务 handler。
	r.Use(UnsafeRequestOriginMiddleware(d.CORSAllowedOrigins))
	// v1.5 切片50：CORS 中间件在 gin 层注入（非 mux.Use），仅当配置了允许的 origin 时启用 (P0-1 修复)
	if len(d.CORSAllowedOrigins) > 0 {
		r.Use(CORSMiddleware(d.CORSAllowedOrigins))
	}
	s.registerRoutes(r)
	return s, r
}

// UnsafeRequestOriginMiddleware 在业务 handler 前拒绝来源不可信的状态修改请求。
// 无 Origin 的受控非浏览器客户端保持兼容；WebSocket GET 继续由独立 OriginPatterns 校验。
func UnsafeRequestOriginMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = struct{}{}
	}
	return func(c *gin.Context) {
		c.Header("Vary", "Origin, Sec-Fetch-Site")
		if isSafeRequestMethod(c.Request.Method) || unsafeRequestOriginAllowed(c.Request, allowed) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	}
}

func isSafeRequestMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func unsafeRequestOriginAllowed(r *http.Request, allowed map[string]struct{}) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return !strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site")
	}
	if len(origins) != 1 {
		return false
	}
	origin := origins[0]
	if origin == "" || origin == "null" || strings.TrimSpace(origin) != origin {
		return false
	}
	if _, ok := allowed[origin]; ok {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	requestScheme := "http"
	if r.TLS != nil {
		requestScheme = "https"
	}
	if !strings.EqualFold(parsed.Host, r.Host) {
		return false
	}
	fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if strings.EqualFold(fetchSite, "cross-site") {
		return false
	}
	if strings.EqualFold(fetchSite, "same-origin") || strings.EqualFold(fetchSite, "same-site") {
		return true
	}
	return strings.EqualFold(parsed.Scheme, requestScheme)
}

// CORSMiddleware 返回 gin 中间件，处理 CORS 预检与响应头 (v1.5 切片50)。
// 预构建 origin 集合加速查找；始终添加 Vary: Origin 防止缓存串域响应 (P1-2 修复)。
// OPTIONS 预检短路必须在 requireAuth 之前 abort，否则预检被 401 拦截 (P0-4 修复)。
func CORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		// Origin gate 还依赖 Sec-Fetch-Site，两个请求头都必须进入缓存键。
		c.Header("Vary", "Origin, Sec-Fetch-Site")
		// 仅当 origin 非空且非 "null" 且在白名单内时回显（回显具体值，非通配符 "*"）
		if origin != "" && origin != "null" && allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, X-History-Epoch")
			c.Header("Access-Control-Max-Age", "3600")
		}
		// OPTIONS 预检短路，必须在 requireAuth 之前 abort (P0-4 修复)
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// setAuthCookie 统一设置鉴权 cookie，消除 login/logout 重复 (P1-1 修复)。
// secure 由 sameSite=="none" 派生：SameSite=None 要求 Secure=true，否则浏览器拒绝设置 (P0-1 修复)。
func setAuthCookie(c *gin.Context, name, value string, maxAge int, sameSite string) {
	secure := sameSite == "none"
	switch sameSite {
	case "lax":
		c.SetSameSite(http.SameSiteLaxMode)
	case "none":
		c.SetSameSite(http.SameSiteNoneMode)
	case "strict":
		c.SetSameSite(http.SameSiteStrictMode)
	default:
		c.SetSameSite(http.SameSiteLaxMode) // 防御性兜底 (审核 P2 修复)
	}
	c.SetCookie(name, value, maxAge, "/", "", secure, true)
}

// registerRoutes 在 *server 上注册所有路由（从 New 提取，便于测试复用）。
func (s *server) registerRoutes(r *gin.Engine) {
	r.POST("/api/login", s.login)
	r.POST("/api/logout", s.logout)
	authed := r.Group("/api", s.requireAuth, s.guardProjectWrite)
	authed.POST("/projects", s.createProject)
	authed.GET("/projects", s.listProjects)
	authed.GET("/projects/:id", s.getProjectHandler)
	authed.POST("/projects/:id/sources/import", s.importSource)
	authed.POST("/projects/:id/sources/import-batch", s.importBatchHandler)
	authed.POST("/projects/:id/sources/upload", s.uploadSourceHandler)
	if s.diagnosticTiming != nil {
		authed.GET("/projects/:id/sources", s.diagnosticTiming.middleware("sources"), s.listSources)
	} else {
		authed.GET("/projects/:id/sources", s.listSources)
	}
	authed.POST("/projects/:id/clips", s.appendClip)
	if s.diagnosticTiming != nil {
		authed.GET("/projects/:id/clips", s.diagnosticTiming.middleware("clips"), s.listClips)
	} else {
		authed.GET("/projects/:id/clips", s.listClips)
	}
	authed.POST("/projects/:id/clips/split", s.splitHandler)
	authed.POST("/projects/:id/clips/:cid/delete", s.deleteHandler)
	authed.POST("/projects/:id/clips/:cid/move-dir", s.moveDirHandler)
	authed.POST("/projects/:id/clips/:cid/reorder", s.reorderClipHandler)
	authed.GET("/projects/:id/missing", s.missingHandler)
	authed.GET("/storage", s.storageHandler)
	// v5.10: 存储详情（分类统计 + 配额信息）与手动清理触发
	authed.GET("/storage/details", s.storageDetailsHandler)
	authed.POST("/storage/cleanup", s.storageCleanupHandler)
	// v5.21 SEC-4 + PERF-3: 手动触发 ai_plans 表清理（删除 applied/rejected/failed 终态记录）
	authed.POST("/storage/cleanup-ai-plans", s.cleanupAIPlansHandler)
	// v5.12 P-06: 转移功能（手动转移 proxy/strip/waveform/frames 到 HDD）
	authed.POST("/storage/transfer", s.storageTransferHandler)
	// v5.13 P2-5: 转移任务取消（用户主动中止长耗时转移，已转移文件保留）
	authed.POST("/storage/transfer/cancel", s.storageTransferCancelHandler)
	authed.POST("/projects/:id/clips/:cid/merge-next", s.mergeHandler)
	authed.POST("/projects/:id/clips/:cid/duplicate", s.duplicateHandler)
	authed.POST("/projects/:id/clips/paste", s.pasteHandler)
	authed.POST("/projects/:id/groups/new", s.groupNewHandler)
	authed.POST("/projects/:id/groups/join", s.groupJoinHandler)
	authed.POST("/projects/:id/clips/:cid/leave-group", s.groupLeaveHandler)
	authed.POST("/projects/:id/groups/:gid/delete", s.groupDeleteHandler)
	authed.POST("/projects/:id/groups/:gid/duplicate", s.groupDuplicateHandler)
	authed.POST("/projects/:id/groups/:gid/move", s.groupMoveHandler)
	authed.POST("/projects/:id/groups/:gid/dissolve", s.groupDissolveHandler)
	authed.POST("/projects/:id/open", s.openHandler)
	authed.POST("/projects/:id/close", s.closeHandler)
	authed.PATCH("/projects/:id/clips/:cid/transform", s.transformHandler)
	authed.PUT("/projects/:id/aspect", s.aspectHandler)
	authed.PUT("/projects/:id/fps", s.projectFPSHandler)
	authed.POST("/projects/:id/clips/:cid/copy-attrs-to", s.copyAttrsHandler)
	authed.POST("/projects/:id/clips/:cid/replace", s.replaceHandler)
	authed.PATCH("/projects/:id/clips/:cid/speed", s.setClipSpeed)
	authed.PATCH("/projects/:id/clips/:cid/volume", s.setClipVolume)
	authed.POST("/projects/:id/clips/:cid/freeze", s.freezeHandler)
	authed.PATCH("/projects/:id/clips/:cid/reverse", s.reverseHandler)
	authed.POST("/projects/:id/clips/:cid/reverse-preview", s.reversePreview)
	authed.GET("/projects/:id/markers", s.listMarkersHandler)
	authed.POST("/projects/:id/markers", s.addMarkerHandler)
	authed.DELETE("/projects/:id/markers/:mid", s.deleteMarkerHandler)
	// 用户操作日志 (L-07)
	authed.GET("/projects/:id/actions", s.listActionsHandler)
	authed.GET("/projects/:id/actions/summary", s.actionSummaryHandler)
	// 操作时间线/聚合报告 (Task 4.1 Step 2/3)
	authed.GET("/projects/:id/actions/timeline", s.actionTimelineHandler)
	authed.GET("/projects/:id/actions/report", s.actionReportHandler)
	// AI 计划 (L-06)
	authed.POST("/projects/:id/ai-plans/generate", s.generateAIPlanHandler)
	authed.POST("/projects/:id/ai-plans/:pid/apply", s.applyAIPlanHandler)
	authed.POST("/projects/:id/ai-plans/:pid/reject", s.rejectAIPlanHandler)
	authed.GET("/projects/:id/ai-plans", s.listAIPlansHandler)
	authed.GET("/projects/:id/ai-plans/:pid", s.getAIPlanStatusHandler) // v5.20 P2-Perf-1: 异步生成进度查询
	// v5.21 PERF-4: 轻量状态轮询端点（仅 status + last_error，不含 plan_json，< 100 字节）
	authed.GET("/projects/:id/ai-plans/:pid/status", s.getAIPlanLightweightStatusHandler)
	// 关键帧动画 (L-20)
	authed.GET("/projects/:id/clips/:cid/keyframes", s.listKeyframesHandler)
	authed.POST("/projects/:id/clips/:cid/keyframes", s.addKeyframeHandler)
	authed.PATCH("/projects/:id/keyframes/:kid", s.updateKeyframeHandler)
	authed.DELETE("/projects/:id/keyframes/:kid", s.deleteKeyframeHandler)
	authed.POST("/projects/:id/clips/batch-delete", s.batchDeleteClips)
	authed.POST("/projects/:id/undo", s.undoHandler)
	authed.POST("/projects/:id/redo", s.redoHandler)
	authed.POST("/projects/:id/export", s.export)
	authed.GET("/projects/:id/export", s.exportStatus)
	// AI 学习剪辑策略 (L-05)
	authed.GET("/projects/:id/ai-suggestion", s.getAISuggestionHandler)
	authed.GET("/projects/:id/ai-suggestion/adoption", s.getAdoptionRateHandler)
	authed.POST("/projects/:id/ai-suggestion/:sid/accept", s.acceptAISuggestionHandler)
	authed.POST("/projects/:id/ai-suggestion/:sid/reject", s.rejectAISuggestionHandler)

	authed.PUT("/projects/:id/rename", s.renameProjectHandler)
	authed.POST("/projects/:id/duplicate", s.duplicateProjectHandler)
	authed.DELETE("/projects/:id", s.deleteProjectHandler)
	authed.GET("/projects/archived", s.listArchivedProjects)
	authed.POST("/projects/:id/restore", s.restoreProjectHandler)
	authed.PUT("/exports/:eid/rename", s.renameExportHandler)
	authed.POST("/exports/:eid/cancel", s.cancelExportHandler)
	authed.GET("/projects/:id/exports", s.listExportsHandler)
	authed.DELETE("/projects/:id/exports", s.deleteAllExportsHandler)
	authed.DELETE("/projects/:id/orphans/:sid", s.deleteOrphanSourceHandler) // 切片42 孤儿源清理
	authed.DELETE("/exports/:eid", s.deleteExportHandler)
	authed.GET("/browse", s.browseHandler)
	authed.GET("/media-roots", s.mediaRootsHandler)
	authed.GET("/projects/:id/export/check", s.exportCheckHandler)
	authed.GET("/probe-file", s.probeFileHandler)
	authed.GET("/preview-network-sample", s.previewNetworkSampleHandler)
	// 预览未导入的文件：复用 pathAllowed 校验防路径穿越，c.File 支持 Range 请求
	authed.GET("/preview-file", s.previewFileHandler)
	authed.GET("/file-frame", s.fileFrameHandler)
	authed.GET("/projects/:id/sources/:sid/frame", s.frameHandler)
	authed.GET("/projects/:id/sources/:sid/frame-strip/:page", s.frameStrip)
	authed.GET("/projects/:id/sources/:sid/strip/*n", s.stripHandler)
	authed.GET("/projects/:id/sources/:sid/waveform", s.waveformHandler)
	// F-07 源重链：检测新路径与原源规格匹配后更新源路径
	authed.POST("/projects/:id/sources/:sid/relink", s.relinkHandler)
	// main.go mux 把 /files/ 转发给 Gin handler，因此这里注册根路径。
	// 仍必须挂 requireAuth：serveFile 内部只校验文件归属，不能替代登录态校验。
	r.GET("/files/*path", s.requireAuth, s.serveFile)
	r.GET("/health", s.healthHandler)
	r.GET("/ws/progress", s.wsProgressHandler)
}

// StaticCacheControl 包装静态文件处理器：内容哈希资源(/assets/)长缓存(immutable)，
// 其余(index.html 等)始终 no-cache，避免浏览器缓存旧 index.html 加载到过期 bundle。
func StaticCacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) requireAuth(c *gin.Context) {
	tok, err := c.Cookie(cookieName)
	if err != nil || !s.d.Auth.ValidSession(tok) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	c.Next()
}

func (s *server) login(c *gin.Context) {
	var body struct{ Username, Password string }
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// v3.8 SEC-3: 限制用户名长度，防止超长用户名作为 map key 导致内存膨胀
	if len(body.Username) > 256 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username too long"})
		return
	}
	// F14 安全：登录暴力防护。惰性初始化 loginFails（测试可能直接构造 server 未初始化），
	// 锁定期内直接拒绝，无需校验凭据即可避免凭据探测。
	s.loginMu.Lock()
	if s.loginFails == nil {
		s.loginFails = make(map[string]*loginFailInfo)
	}
	// v3.8 SEC-3: loginFails map 无界增长防护——超过上限时清理已过期的条目
	if len(s.loginFails) > 10000 {
		now := time.Now()
		for u, fi := range s.loginFails {
			if !now.Before(fi.lockedUntil) {
				delete(s.loginFails, u)
			}
		}
	}
	if fi, ok := s.loginFails[body.Username]; ok && time.Now().Before(fi.lockedUntil) {
		s.loginMu.Unlock()
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many failed attempts, try later"})
		return
	}
	s.loginMu.Unlock()

	if !s.d.Auth.Check(body.Username, body.Password) {
		s.loginMu.Lock()
		fi := s.loginFails[body.Username]
		if fi == nil {
			fi = &loginFailInfo{firstTime: time.Now()}
			s.loginFails[body.Username] = fi
		}
		fi.count++
		if fi.count >= loginMaxFails {
			fi.lockedUntil = time.Now().Add(loginLockDuration)
			fi.count = 0
			log.Printf("login locked for user %q until %v (F14 brute-force protection)", body.Username, fi.lockedUntil)
		}
		s.loginMu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	// 登录成功：清除该用户名失败计数与锁定。
	s.loginMu.Lock()
	delete(s.loginFails, body.Username)
	s.loginMu.Unlock()
	tok := s.d.Auth.NewSession()
	setAuthCookie(c, cookieName, tok, 7*24*3600, s.cookieSameSite)
	c.JSON(http.StatusOK, gin.H{"username": body.Username})
}

func (s *server) logout(c *gin.Context) {
	if tok, err := c.Cookie(cookieName); err == nil {
		s.d.Auth.DropSession(tok)
		// 清理 aiSessions 中该 session 的条目，避免内存泄漏 (P1-后端5)。
		// key 与 logAction/acceptAISuggestionHandler 一致：SHA-256(token) 前 16 位 hex。
		h := sha256.Sum256([]byte(tok))
		s.aiSessions.Delete(hex.EncodeToString(h[:])[:16])
	}
	setAuthCookie(c, cookieName, "", -1, s.cookieSameSite)
	c.Status(http.StatusOK)
}

// CleanupExpiredAISessions 清理 aiSessions 中超过 SessionTTL 的条目 (V33 P2-6)。
// 由 main.go 定期调用（与 auth.CleanupExpiredSessions 同频），避免 NAS 24/7 长期运行内存累积。
// sync.Map.Range 允许并发 Delete，最坏情况下漏删一轮，下一轮 ticker 会补上，语义可接受。
func (s *server) CleanupExpiredAISessions() {
	now := time.Now()
	s.aiSessions.Range(func(key, val any) bool {
		if t, ok := val.(time.Time); ok && now.Sub(t) > auth.SessionTTL {
			s.aiSessions.Delete(key)
		}
		return true
	})
}

// scheduleImport 调度素材导入：优先入队；队列满/已关闭/无 Jobs 时降级为受控 goroutine。
// 所有路径均计入 importWG，优雅关闭时 WaitImports 等待完成后再关库 (v5.1 P1-JOB-1)。
func (s *server) scheduleImport(srcID int64, run func()) error {
	// Add 必须在 go/入队之前，避免 WaitImports 与启动之间的竞态
	s.importWG.Add(1)
	wrapped := func() {
		defer s.importWG.Done()
		run()
	}
	if s.d.ScheduleImportFn != nil {
		if err := s.d.ScheduleImportFn(srcID, wrapped); err != nil {
			s.importWG.Done()
			return err
		}
		return nil
	}
	if s.d.Jobs != nil {
		if s.d.Jobs.TrySubmit(jobs.Job{ID: srcID, Kind: "import"}, wrapped) {
			return nil
		}
		log.Printf("scheduleImport: job queue full or closed, fallback goroutine src=%d", srcID)
	}
	go wrapped()
	return nil
}

// scheduleImportTask 创建并登记一个带 Source/Project/代次的导入任务。
// 任务登记先于调度，确保删除入口不会漏掉已经进入队列但尚未开始运行的任务。
func (s *server) scheduleImportTask(srcID, projectID, generation int64, input *importInput, run func(*importTask)) error {
	return s.scheduleImportTaskWithCleanup(srcID, projectID, generation, 0, input, nil, run)
}

func (s *server) scheduleImportTaskWithCleanup(srcID, projectID, generation int64, durationSec float64, input *importInput, cleanup func(), run func(*importTask)) error {
	task := s.newImportTask(srcID, projectID, generation, input)
	task.processingLimit = importProcessingLimit(durationSec)
	task.setInputCleanup(cleanup)
	if input != nil {
		task.hashDone = s.startImportContentHashContext(task.ctx, input, task)
	}
	execute := func() {
		task.startOnce.Do(func() {
			close(task.started)
			defer func() {
				s.failTimedOutImport(task)
				s.finishImportTask(task)
				<-task.done
			}()
			// The asynchronous fingerprint preserves the request's input baseline.
			// Its actual reading time counts, but waiting for either queue does not.
			select {
			case <-task.hashDone:
			case <-task.ctx.Done():
				return
			}
			if task.ctx.Err() != nil {
				return
			}
			task.processingLimit = max(task.processingLimit, minImportProcessingTime)
			remaining := task.processingLimit - task.hashProcessingTime
			if remaining <= 0 {
				task.cancelFunc(context.DeadlineExceeded)
				return
			}
			task.processingStarted = time.Now().Add(-task.hashProcessingTime)
			task.processingTimer = time.AfterFunc(remaining, func() {
				task.cancelFunc(context.DeadlineExceeded)
			})
			defer task.processingTimer.Stop()
			run(task)
		})
	}
	if err := s.scheduleImport(srcID, execute); err != nil {
		s.cleanupImportTaskArtifacts(task)
		s.finishImportTask(task)
		<-task.done
		return err
	}
	// 读取耗尽预算或上层到达截止时间时，即使尚未出队也要收尾。
	context.AfterFunc(task.ctx, func() {
		if errors.Is(context.Cause(task.ctx), context.DeadlineExceeded) {
			select {
			case <-task.started:
			default:
				execute()
			}
		}
	})
	return nil
}

func (task *importTask) setProcessingDuration(seconds float64) {
	if task == nil || task.processingTimer == nil || seconds <= 0 {
		return
	}
	limit := importProcessingLimit(seconds)
	if limit != task.processingLimit && task.processingTimer.Stop() {
		task.processingLimit = limit
		remaining := time.Until(task.processingStarted.Add(limit))
		if remaining <= 0 {
			task.cancelFunc(context.DeadlineExceeded)
			return
		}
		task.processingTimer.Reset(remaining)
	}
}

func importProcessingLimit(seconds float64) time.Duration {
	return max(minImportProcessingTime, time.Duration(seconds*4*float64(time.Second)))
}

// The snapshot and transcode locks are queues. Only the work between them consumes the processing budget.
func (task *importTask) waitForImportLock(acquire func() (func(), error)) (func(), error) {
	timer := task.processingTimer
	if timer == nil {
		return acquire()
	}
	waitStart := time.Now()
	remaining := task.processingStarted.Add(task.processingLimit).Sub(waitStart)
	if !timer.Stop() || remaining <= 0 {
		task.cancelFunc(context.DeadlineExceeded)
		return nil, context.DeadlineExceeded
	}
	release, err := acquire()
	if err != nil {
		return nil, err
	}
	if err := task.ctx.Err(); err != nil {
		release()
		return nil, err
	}
	task.processingStarted = task.processingStarted.Add(time.Since(waitStart))
	timer.Reset(remaining)
	return release, nil
}

func (s *server) failTimedOutImport(task *importTask) {
	task.stateMu.Lock()
	defer task.stateMu.Unlock()
	if task.cancelRequested || !errors.Is(context.Cause(task.ctx), context.DeadlineExceeded) {
		return
	}
	updated, err := s.d.Store.FailPendingSourceImport(task.sourceID, task.projectID, task.generation)
	if err != nil {
		log.Printf("import timeout: failed to update source=%d task=%d: %v", task.sourceID, task.taskID, err)
		return
	}
	if !updated {
		return
	}
	if current, err := s.d.Store.IsSourceImportCurrent(task.sourceID, task.projectID, task.generation); err == nil && current {
		s.pubProgress(task.projectID, task.sourceID, "import", "failed")
	}
}

func (s *server) scheduleSourceImport(src *store.Source, input *importInput, run func(*importTask)) error {
	return s.scheduleSourceImportWithCleanup(src, input, nil, run)
}

func (s *server) scheduleSourceImportWithCleanup(src *store.Source, input *importInput, cleanup func(), run func(*importTask)) error {
	if src == nil {
		if cleanup != nil {
			cleanup()
		}
		return errors.New("source unavailable")
	}
	generation, err := s.d.Store.GetSourceImportGeneration(src.ID)
	if err != nil {
		if cleanup != nil {
			cleanup()
		}
		return fmt.Errorf("read source import generation: %w", err)
	}
	return s.scheduleImportTaskWithCleanup(src.ID, src.ProjectID, generation, src.ProcessingDuration(), input, cleanup, run)
}

// WaitImports 等待所有在途导入（含队列满 fallback）完成，须在 Store.Close 之前调用。
func (s *server) WaitImports() {
	s.importWG.Wait()
}

// WaitImportsTimeout 同 WaitImports，但超过 d 后打日志并返回，避免 ffmpeg 无视取消时关停永久挂起 (v5.4 P1-JOB-1)。
// 返回值表示是否在超时前全部完成；调用方若为 false，不应关闭仍可能被后台任务使用的 Store。
func (s *server) WaitImportsTimeout(d time.Duration) bool {
	done := make(chan struct{})
	go func() {
		s.importWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		log.Printf("WaitImportsTimeout: timed out after %v; caller must keep shared resources open", d)
		return false
	}
}

// goBackground 启动受控后台任务（导出/权重更新等），计入 bgWG。
func (s *server) goBackground(fn func()) {
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		fn()
	}()
}

// WaitBackground 等待导出与其它后台写库任务完成，须在 Store.Close 之前调用 (v5.2)。
func (s *server) WaitBackground() {
	s.bgWG.Wait()
}

// WaitBackgroundTimeout 同 WaitBackground，带超时兜底 (v5.4 P1-JOB-1)。
// v5.21 CORR-8: 内部并行 wait bgWG + aiPlanWg，确保 AI 计划 goroutine 也被等待。
// 返回值表示是否在超时前全部完成；调用方若为 false，不应关闭仍可能被后台任务使用的 Store。
func (s *server) WaitBackgroundTimeout(d time.Duration) bool {
	done := make(chan struct{})
	go func() {
		// 并行等待两个 WaitGroup（任一未完成都阻塞）
		var inner sync.WaitGroup
		inner.Add(2)
		go func() { defer inner.Done(); s.bgWG.Wait() }()
		go func() { defer inner.Done(); s.aiPlanWg.Wait() }()
		inner.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		log.Printf("WaitBackgroundTimeout: timed out after %v; caller must keep shared resources open", d)
		return false
	}
}

// BeginShutdown 取消后台导入/导出 context，使 ffmpeg 尽快退出以便 Wait* 返回 (v5.3 P1-JOB-1)。
func (s *server) BeginShutdown() {
	if s.shutdownCancel != nil {
		s.shutdownCancel()
	}
	s.cancelAllImportTasks()
}

// jobContext 返回受优雅关闭取消的超时 context；测试构造的空 server 回退 Background。
func (s *server) jobContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	parent := context.Background()
	if s.shutdownCtx != nil {
		parent = s.shutdownCtx
	}
	return context.WithTimeout(parent, timeout)
}

func (s *server) createProject(c *gin.Context) {
	var body struct{ Name string }
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.Name == "" {
		body.Name = "Untitled"
	}
	// v3.9 P2-NAME-1: 限制项目名长度 ≤256 字符，与 loginHandler 用户名限制一致，
	// 防止 UI 溢出和潜在的 DoS 风险。
	if len(body.Name) > 256 {
		c.JSON(400, gin.H{"error": "项目名过长"})
		return
	}
	p, err := s.d.Store.CreateProject(body.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (s *server) renameProjectHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.Name == "" {
		c.JSON(400, gin.H{"error": "name required"})
		return
	}
	// v3.9 P2-NAME-1: 与 createProject 对齐，限制重命名长度 ≤256 字符
	if len(body.Name) > 256 {
		c.JSON(400, gin.H{"error": "项目名过长"})
		return
	}
	if err := s.editProjectMetadata(c, pid, &body.Name, nil); err != nil {
		writeHistoryError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *server) duplicateProjectHandler(c *gin.Context) {
	pid := pathID(c)
	dup, err := s.d.Store.DuplicateProject(c.Request.Context(), pid)
	if err != nil {
		writeHistoryError(c, err)
		return
	}
	c.JSON(http.StatusOK, dup)
}

func (s *server) deleteProjectHandler(c *gin.Context) {
	s.changeProjectArchive(c, true)
}

func (s *server) restoreProjectHandler(c *gin.Context) {
	s.changeProjectArchive(c, false)
}

func (s *server) listArchivedProjects(c *gin.Context) {
	list, err := s.d.Store.ListArchivedProjects()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("list archived projects", err)})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"projects": list})
}

func (s *server) changeProjectArchive(c *gin.Context, archived bool) {
	pid := pathID(c)
	if archived {
		s.importLifecycleMu.Lock()
		defer s.importLifecycleMu.Unlock()
		registry := s.importTaskRegistry()
		registry.mu.Lock()
		importing := len(registry.byProject[pid]) > 0
		registry.mu.Unlock()
		if importing {
			c.JSON(http.StatusConflict, gin.H{"error": "素材仍在导入，请在导入结束后移出项目"})
			return
		}
	}
	err := s.d.Store.SetProjectArchived(pid, archived)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
	case errors.Is(err, store.ErrProjectSourceReferencedExternally):
		c.JSON(http.StatusConflict, gin.H{"error": "project sources are referenced by another project"})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("archive project", err)})
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true, "archived": archived})
	}
}

func (s *server) renameExportHandler(c *gin.Context) {
	eid := pathIDFromParam(c, "eid")
	var body struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入成片名称"})
		return
	}
	if len(name) > 256 || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "成片名称过长或包含无效字符"})
		return
	}
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	rec, ok := s.exportBelongsToUser(eid)
	if !ok {
		c.JSON(404, gin.H{"error": "export not found"})
		return
	}
	if deletion, err := s.d.Store.GetExportDeletion(eid); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read export deletion", err)})
		return
	} else if deletion != nil && deletion.File == rec.File && deletion.Outcome == "pending" {
		c.JSON(http.StatusConflict, gin.H{"error": "成片正在等待删除恢复"})
		return
	}
	if rec.Status != "done" || rec.File == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "export has no file to rename"})
		return
	}
	if _, ok := exportStoredFilename(rec.File); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid export filename"})
		return
	}
	displayName := name + ".mp4"
	updated, err := s.d.Store.UpdateExportDisplayName(eid, rec.File, displayName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("rename export", err)})
		return
	}
	if !updated {
		c.JSON(http.StatusConflict, gin.H{"error": "成片已变化，请刷新后重试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"file": exportPlaybackURL(eid), "display_name": displayName})
}

func (s *server) listProjects(c *gin.Context) {
	list, err := s.d.Store.ListProjects()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"projects": list})
}

func (s *server) getProjectHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (P1-5)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	p, err := s.d.Store.GetProject(pid)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	c.JSON(http.StatusOK, p)
}

func (s *server) importSource(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	var body struct{ Path string }
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if !s.pathAllowed(body.Path) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not under media_roots"})
		return
	}
	// v5.12 P-06: 配额写拒绝 — 导入新源前校验是否超配额
	if exceeded, qerr := s.checkQuotaExceeded(); qerr != nil {
		log.Printf("importSource: checkQuotaExceeded error: %v (conservatively allow)", qerr)
	} else if exceeded {
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "存储配额已超限，请手动清理或调整 storage_quota_gb 配置"})
		return
	}
	// 先通过 pathAllowed + openImportInput 固定受控文件句柄，再在句柄上计算 quick_hash；
	// 不把可被符号链接替换的原始路径直接交给 QuickHash。
	input, inputErr := s.openImportInput(body.Path)
	if inputErr != nil {
		log.Printf("importSource: open input failed stage=request")
		c.JSON(http.StatusBadRequest, gin.H{"error": "source unavailable"})
		return
	}
	// QuickHash 只用于候选去重；失败时跳过去重。完整 ContentHash 在后台计算，
	// 不把大文件/NAS 读取放在 HTTP 请求线程。
	hash, err := media.QuickHashFile(input.file)
	if err == nil && hash != "" {
		// 检查 DB 错误，避免锁超时/磁盘 I/O 错误时 existing 为 nil 导致重复创建 source (P2-3)
		existing, ferr := s.d.Store.FindSourceByHash(pid, hash)
		if ferr != nil {
			log.Printf("importSource: dedup check failed for %s: %v", body.Path, ferr)
		} else if existing != nil && existing.Status == "ready" {
			s.importLifecycleMu.Lock()
			src, createErr := s.d.Store.CreateSourceWithImportLocation(pid, body.Path, hash, input.originalLocation)
			if createErr != nil {
				s.importLifecycleMu.Unlock()
				input.close()
				c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", createErr)})
				return
			}
			// QuickHash 只定位候选；内容相同的临时 source 仍在后台 staging 后删除。
			input.useCandidateDuration(existing)
			scheduleErr := s.scheduleSourceImport(src, input, func(task *importTask) {
				s.processQuickHashCandidateTask(task, src, existing, input, pid)
			})
			s.importLifecycleMu.Unlock()
			if scheduleErr != nil {
				input.close()
				_ = s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
				c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", scheduleErr)})
				return
			}
			c.JSON(http.StatusAccepted, src)
			return
		}
	}
	// 请求阶段已打开并固定输入文件句柄；完整 hash 在后台作为内容基线，
	// 完整 staging 复制延后到后台。
	// 后台 staging 再次校验基线，避免同 inode 原地改写且恢复 mtime 时放行变更内容。
	s.importLifecycleMu.Lock()
	src, err := s.d.Store.CreateSourceWithImportLocation(pid, body.Path, hash, input.originalLocation)
	if err != nil {
		s.importLifecycleMu.Unlock()
		input.close()
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	scheduleErr := s.scheduleSourceImport(src, input, func(task *importTask) {
		s.processQueuedImportFromHandleTask(task, src, input, pid)
	})
	s.importLifecycleMu.Unlock()
	if scheduleErr != nil {
		input.close()
		_ = s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", scheduleErr)})
		return
	}
	c.JSON(http.StatusAccepted, src)
}

func (s *server) importBatchHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	// 续期会话锁，与 importSource/uploadSourceHandler 保持一致 (打磨项 1)。
	// 批量导入可能持续 30 分钟+，TTL 过期会被其他会话抢占该项目。
	s.refreshSessionLock(c, pid)
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// 路径数量上限，防止单次请求提交过多路径导致长时间阻塞 (P2)
	if len(body.Paths) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "too many paths (max 100)"})
		return
	}
	// v5.12.2 P0 修复：P-06 配额写拒绝 — 批量导入前校验是否超配额
	// （规格文档 §2.3 第 4 处写操作集成 checkQuotaExceeded，与 importSource L727 / export L1096 / uploadSourceHandler L2306 对齐）。
	if exceeded, qerr := s.checkQuotaExceeded(); qerr != nil {
		log.Printf("importBatch: checkQuotaExceeded error: %v (conservatively allow)", qerr)
	} else if exceeded {
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "存储配额已超限，请手动清理或调整 storage_quota_gb 配置"})
		return
	}
	// v4.4 P1-2: 并行 QuickHash（文件 IO 密集），DB 操作保持串行（SQLite MaxOpenConns=1）
	// 100 路径从 ~400-700ms 降到 ~50-90ms（8 并发）
	allowedPaths := make([]string, 0, len(body.Paths))
	for _, p := range body.Paths {
		if s.pathAllowed(p) {
			allowedPaths = append(allowedPaths, p)
		}
	}
	type pathHash struct {
		path, hash string
		input      *importInput
		openErr    error
	}
	hashes := make([]pathHash, len(allowedPaths))
	g := new(errgroup.Group)
	g.SetLimit(8)
	for i, p := range allowedPaths {
		i, p := i, p
		g.Go(func() error {
			input, openErr := s.openImportInput(p)
			if input != nil {
				hash, qerr := media.QuickHashFile(input.file)
				if qerr != nil {
					log.Printf("importBatch: quickhash failed for %s: %v", p, qerr)
				}
				// 批量请求不长期持有最多 100 个文件句柄；后台完整 hash 重新打开时
				// 以 SameFile + size/mtime + ContentHash 做身份校验。
				input.close()
				hashes[i] = pathHash{path: p, hash: hash, input: input, openErr: openErr}
				return nil
			}
			hashes[i] = pathHash{path: p, input: input, openErr: openErr}
			return nil
		})
	}
	_ = g.Wait()

	// DB 操作串行（FindSourceByHash + CreateSource）
	var results []map[string]any
	// 同一批次可能重复提交同一路径；quick_hash 命中 ready 源前，先按受控解析路径合并
	// in-flight 请求，避免 pending 源尚未 ready 时重复排队转码。不同路径仍走完整 hash 校验。
	batchInFlight := make(map[string]*store.Source)
	// 先完成整批 source/result 绑定，再启动后台任务；否则候选快速完成并删除临时 source
	// 时，后续重复路径可能复用已删除的 source ID。
	var batchJobs []func()
	s.importLifecycleMu.Lock()
	defer s.importLifecycleMu.Unlock()
	defer func() {
		for _, start := range batchJobs {
			start()
		}
	}()
	for _, ph := range hashes {
		p, hash := ph.path, ph.hash
		if ph.openErr != nil || ph.input == nil {
			if ph.input != nil {
				ph.input.close()
			}
			log.Printf("importBatch: open input failed stage=request")
			results = append(results, map[string]any{"path": p, "status": "error", "error": "source unavailable"})
			continue
		}
		batchKey := filepath.Clean(ph.input.resolvedPath)
		if batchKey != "." {
			if queued := batchInFlight[batchKey]; queued != nil {
				ph.input.close()
				results = append(results, map[string]any{"id": queued.ID, "path": p, "status": "importing"})
				continue
			}
		}
		// QuickHash 文件读取错误不阻塞请求（hash 为空时跳过请求阶段去重直接创建）；异步准备阶段会对空 hash fail-closed。
		// FindSourceByHash DB 错误记录日志但不阻塞（继续走创建流程，可能产生重复 source 记录） (P2-3)。
		if hash != "" {
			existing, ferr := s.d.Store.FindSourceByHash(pid, hash)
			if ferr != nil {
				log.Printf("importBatch: dedup check failed for %s: %v", p, ferr)
			} else if existing != nil && existing.Status == "ready" {
				src, err := s.d.Store.CreateSourceWithImportLocation(pid, p, hash, ph.input.originalLocation)
				if err != nil {
					ph.input.close()
					log.Printf("importBatch: create source failed for %s: %v", p, err)
					results = append(results, map[string]any{"path": p, "status": "error", "error": "create failed"})
					continue
				}
				queuedSource, queuedInput, candidate := src, ph.input, existing
				queuedInput.useCandidateDuration(candidate)
				if batchKey != "." {
					batchInFlight[batchKey] = queuedSource
				}
				scheduledSource, scheduledCandidate, scheduledInput := queuedSource, candidate, queuedInput
				batchJobs = append(batchJobs, func() {
					if err := s.scheduleSourceImport(scheduledSource, scheduledInput, func(task *importTask) {
						s.processQuickHashCandidateTask(task, scheduledSource, scheduledCandidate, scheduledInput, pid)
					}); err != nil {
						log.Printf("importBatch: schedule source %d failed: %v", scheduledSource.ID, err)
						_ = s.d.Store.UpdateSourceProxy(scheduledSource.ID, "", 0, "failed")
					}
				})
				results = append(results, map[string]any{"id": src.ID, "path": p, "status": "importing"})
				continue
			}
		}
		src, err := s.d.Store.CreateSourceWithImportLocation(pid, p, hash, ph.input.originalLocation)
		if err != nil {
			ph.input.close()
			// CreateSource 失败记录日志并在 results 中追加错误项 (P2-3)。
			// v4.6: 不回传 err.Error()（可能含内部路径/SQL），仅返回通用文案。
			log.Printf("importBatch: create source failed for %s: %v", p, err)
			results = append(results, map[string]any{"path": p, "status": "error", "error": "create failed"})
			continue
		}
		queuedSource, queuedInput := src, ph.input
		if batchKey != "." {
			batchInFlight[batchKey] = queuedSource
		}
		scheduledSource, scheduledInput := queuedSource, queuedInput
		batchJobs = append(batchJobs, func() {
			if err := s.scheduleSourceImport(scheduledSource, scheduledInput, func(task *importTask) {
				s.processQueuedImportFromHandleTask(task, scheduledSource, scheduledInput, pid)
			}); err != nil {
				log.Printf("importBatch: schedule source %d failed: %v", scheduledSource.ID, err)
				_ = s.d.Store.UpdateSourceProxy(scheduledSource.ID, "", 0, "failed")
			}
		})
		results = append(results, map[string]any{"id": src.ID, "path": p, "status": "importing"})
	}
	c.JSON(202, gin.H{"sources": results})
}

type importInput struct {
	file                *os.File
	resolvedPath        string
	size                int64
	modTime             time.Time
	durationHint        float64
	durationHintHash    string
	identity            os.FileInfo
	originalLocation    string
	receivedContentHash string // uploaded bytes, set before handing the file to a worker
	expectedContentHash string
	contentHashMu       sync.Mutex
	contentHashOnce     sync.Once
	contentHashReady    chan importContentHashResult
	contentHashDone     bool
	contentHashErr      error
	contentHashFinished chan struct{}
	fileMu              sync.Mutex
	closeOnce           sync.Once
	closeErr            error
	// closeFn 仅供构造级测试 input 注入；生产 input 为空并直接关闭 *os.File。
	closeFn func(*os.File) error
}

// A candidate's duration may be reused after its full fingerprint is confirmed.
func (in *importInput) useCandidateDuration(src *store.Source) {
	if src.ContentHash == "" || src.FileModTimeNS != in.modTime.UnixNano() || src.FileSize != in.size {
		return
	}
	if path, err := filepath.Abs(src.Path); err == nil && resolveExistingPrefix(path) == in.resolvedPath {
		in.durationHint, in.durationHintHash = src.ProcessingDuration(), src.ContentHash
	}
}

func (in *importInput) openedFile() *os.File {
	if in == nil {
		return nil
	}
	in.fileMu.Lock()
	defer in.fileMu.Unlock()
	return in.file
}

func (in *importInput) close() error {
	if in == nil {
		return nil
	}
	in.closeOnce.Do(func() {
		in.fileMu.Lock()
		file := in.file
		in.file = nil
		in.fileMu.Unlock()
		if in.closeFn != nil {
			in.closeErr = in.closeFn(file)
		} else if file != nil {
			in.closeErr = file.Close()
		}
	})
	return in.closeErr
}

// openImportInput 在 HTTP 202 前打开并固定输入文件句柄；完整副本复制延后到后台任务。
func (s *server) openImportInput(path string) (*importInput, error) {
	return s.openImportInputAtPath(path, true)
}

// openDataImportInput 打开服务端已保存的上传文件；上传路径由服务端生成并受 DataDir 约束。
func (s *server) openDataImportInput(path string) (*importInput, error) {
	if !s.pathInDataDir(path) {
		return nil, errors.New("upload path is outside data directory")
	}
	return s.openImportInputAtPath(path, false)
}

func (s *server) openImportInputAtPath(path string, requireMediaRoot bool) (*importInput, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve source path: %w", err)
	}
	resolvedPath := resolveExistingPrefix(absPath)
	if requireMediaRoot && !s.pathAllowed(resolvedPath) {
		return nil, errors.New("source path is no longer under media_roots")
	}
	var srcFile *os.File
	if requireMediaRoot {
		srcFile, err = os.Open(resolvedPath)
	} else {
		// os.Root 的文件句柄在 Windows 上允许安全重命名已打开的上传文件。
		parent, rootErr := os.OpenRoot(filepath.Dir(resolvedPath))
		if rootErr != nil {
			return nil, rootErr
		}
		defer parent.Close()
		srcFile, err = parent.Open(filepath.Base(resolvedPath))
	}
	if err != nil {
		return nil, fmt.Errorf("open source: %w", err)
	}
	srcInfo, err := srcFile.Stat()
	if err != nil {
		_ = srcFile.Close()
		return nil, fmt.Errorf("stat source: %w", err)
	}
	if !srcInfo.Mode().IsRegular() {
		_ = srcFile.Close()
		return nil, errors.New("source is not a regular file")
	}
	if requireMediaRoot && s.isUnpublishedMediaFile(srcInfo) {
		_ = srcFile.Close()
		return nil, errors.New("source is media that has not been published")
	}
	return &importInput{
		file: srcFile, resolvedPath: resolvedPath, size: srcInfo.Size(), modTime: srcInfo.ModTime(),
		identity: srcInfo, originalLocation: store.SourceFileLocation(resolvedPath, srcInfo),
	}, nil
}

const importContentHashConcurrency = 4

var errQuotaReservationExceeded = errors.New("storage quota reservation exceeded")

// acquireImportContentHashSlot 限制完整内容哈希的并发度。批量导入仍可在响应后并行排队，
// 但最多只有固定数量的完整读取同时访问 NAS，避免一次请求把远端存储读满。
func (s *server) acquireImportContentHashSlot(ctx context.Context) (func(), error) {
	s.contentHashMu.Lock()
	if s.contentHashSem == nil {
		s.contentHashSem = make(chan struct{}, importContentHashConcurrency)
	}
	sem := s.contentHashSem
	s.contentHashMu.Unlock()
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// validateImportInputState 在完整 hash 前后校验请求阶段记录的文件身份，
// 让路径替换、大小变化、mtime 变化等请求后变更 fail-closed。
func validateImportInputState(input *importInput, srcFile *os.File) error {
	if input == nil || srcFile == nil || input.resolvedPath == "" {
		return errors.New("import input handle unavailable")
	}
	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("stat source: %w", err)
	}
	pathInfo, err := os.Stat(input.resolvedPath)
	if err != nil {
		return fmt.Errorf("stat source path: %w", err)
	}
	if !srcInfo.Mode().IsRegular() || !os.SameFile(srcInfo, pathInfo) ||
		(input.identity != nil && !os.SameFile(input.identity, srcInfo)) ||
		srcInfo.Size() != input.size || !srcInfo.ModTime().Equal(input.modTime) {
		return errors.New("source changed before content hash")
	}
	return nil
}

// computeImportContentHashContext 在受控句柄上计算请求基线 hash。普通导入复用已打开句柄，
// 批量导入若已释放句柄则重新打开同一路径并重新校验身份；两种路径都不会把原始路径
// 直接交给后续媒体处理。hash 前后都做状态检查，避免读期间的替换/截断被误接收。
func (s *server) computeImportContentHashContext(hashCtx context.Context, input *importInput, task *importTask) (string, error) {
	if input == nil {
		return "", errors.New("import input unavailable")
	}
	release, err := s.acquireImportContentHashSlot(hashCtx)
	if err != nil {
		return "", err
	}
	defer release()
	started := time.Now()
	if task != nil {
		defer func() { task.hashProcessingTime = time.Since(started) }()
	}
	srcFile := input.openedFile()
	closeFile := false
	if srcFile == nil {
		var openErr error
		srcFile, openErr = os.Open(input.resolvedPath)
		if openErr != nil {
			return "", fmt.Errorf("open source for content hash: %w", openErr)
		}
		closeFile = true
	}
	if closeFile {
		defer srcFile.Close()
	}
	if err := validateImportInputState(input, srcFile); err != nil {
		return "", err
	}
	var durationKnown bool
	if task != nil {
		// Give the current file's media duration priority. A quick hash match
		// can be a different video and cannot extend a blocked read.
		limit := task.processingLimit
		if s.d.FFprobe != "" {
			probeCtx, cancel := context.WithDeadline(hashCtx, started.Add(limit))
			meta, err := media.ProbeMetadata(probeCtx, s.d.FFprobe, input.resolvedPath)
			if err != nil && probeCtx.Err() == nil {
				meta, err = media.ProbeMetadata(probeCtx, s.d.FFprobe, input.resolvedPath)
			}
			cancel()
			if seconds := meta.ProcessingDuration(); err == nil && seconds > 0 {
				durationKnown = true
				limit = importProcessingLimit(seconds)
			}
		}
		task.processingLimit = limit
		var cancel context.CancelFunc
		hashCtx, cancel = context.WithDeadline(hashCtx, started.Add(limit))
		defer func() {
			if errors.Is(hashCtx.Err(), context.DeadlineExceeded) {
				task.cancelFunc(context.DeadlineExceeded)
			}
			cancel()
		}()
		if err := hashCtx.Err(); err != nil {
			return "", err
		}
	}
	hash, err := s.contentHashFileContext(hashCtx, srcFile)
	if err != nil {
		return "", fmt.Errorf("content hash: %w", err)
	}
	if err := hashCtx.Err(); err != nil {
		return "", err
	}
	if hash == "" {
		return "", errors.New("empty content hash")
	}
	if _, err := srcFile.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("rewind source after content hash: %w", err)
	}
	if err := validateImportInputState(input, srcFile); err != nil {
		return "", errors.New("source changed during content hash")
	}
	if task != nil && !durationKnown && hash == input.durationHintHash {
		task.processingLimit = max(task.processingLimit, importProcessingLimit(input.durationHint))
	}
	return hash, nil
}

// startImportContentHash 启动一次异步请求基线 hash。它在 HTTP 202 前只创建 goroutine，
// 不等待完整文件读取；worker 通过 awaitImportContentHash 取得结果后再进入 staging。
func (s *server) startImportContentHash(input *importInput) {
	hashCtx := context.Background()
	if s.shutdownCtx != nil {
		hashCtx = s.shutdownCtx
	}
	s.startImportContentHashContext(hashCtx, input, nil)
}

func (s *server) startImportContentHashContext(hashCtx context.Context, input *importInput, task *importTask) <-chan struct{} {
	if input == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	if hashCtx == nil {
		hashCtx = context.Background()
	}
	input.contentHashMu.Lock()
	if input.expectedContentHash != "" || input.contentHashDone {
		done := input.contentHashFinished
		input.contentHashMu.Unlock()
		if done == nil {
			done = make(chan struct{})
			close(done)
		}
		return done
	}
	if input.contentHashFinished == nil {
		input.contentHashFinished = make(chan struct{})
	}
	done := input.contentHashFinished
	input.contentHashMu.Unlock()
	input.contentHashOnce.Do(func() {
		ready := make(chan importContentHashResult, 1)
		input.contentHashMu.Lock()
		input.contentHashReady = ready
		input.contentHashMu.Unlock()
		s.importWG.Add(1)
		go func() {
			defer s.importWG.Done()
			defer close(done)
			hash, err := s.computeImportContentHashContext(hashCtx, input, task)
			input.contentHashMu.Lock()
			input.contentHashDone = true
			input.contentHashErr = err
			if err == nil {
				input.expectedContentHash = hash
			}
			input.contentHashMu.Unlock()
			ready <- importContentHashResult{hash: hash, err: err}
		}()
	})
	return done
}

// awaitImportContentHash 等待异步基线 hash。兼容旧的直接 worker 调用：如果调用方
// 没有预先启动 future，则在这里启动一次，而不是回退到请求线程同步读取。
func (s *server) awaitImportContentHash(input *importInput) error {
	waitCtx := context.Background()
	if s.shutdownCtx != nil {
		waitCtx = s.shutdownCtx
	}
	return s.awaitImportContentHashContext(waitCtx, input)
}

func (s *server) awaitImportContentHashContext(waitCtx context.Context, input *importInput) error {
	if input == nil {
		return errors.New("import input unavailable")
	}
	if waitCtx == nil {
		waitCtx = context.Background()
	}
	input.contentHashMu.Lock()
	if input.expectedContentHash != "" || input.contentHashDone {
		err := input.contentHashErr
		input.contentHashMu.Unlock()
		return err
	}
	ready := input.contentHashReady
	input.contentHashMu.Unlock()
	if ready == nil {
		s.startImportContentHashContext(waitCtx, input, nil)
		input.contentHashMu.Lock()
		ready = input.contentHashReady
		input.contentHashMu.Unlock()
	}
	if ready == nil {
		return errors.New("content hash future unavailable")
	}
	select {
	case <-ready:
	case <-waitCtx.Done():
		input.close()
		return waitCtx.Err()
	}
	input.contentHashMu.Lock()
	err := input.contentHashErr
	input.contentHashMu.Unlock()
	if err == nil {
		err = waitCtx.Err()
	}
	return err
}

func (s *server) importTaskCurrent(task *importTask) bool {
	if task == nil {
		return true
	}
	if err := task.ctx.Err(); err != nil {
		return false
	}
	current, err := s.d.Store.IsSourceImportCurrent(task.sourceID, task.projectID, task.generation)
	return err == nil && current
}

func (s *server) publishImportProgress(task *importTask, pid, sid int64, phase, status string) bool {
	if !s.importTaskCurrent(task) {
		return false
	}
	s.pubProgress(pid, sid, phase, status)
	return true
}

// completeDuplicateImport 把临时源删除与 exists 发布放在同一任务取消边界内。
func (s *server) completeDuplicateImport(task *importTask, candidateID int64, contentHash string) bool {
	if task == nil {
		return false
	}
	task.stateMu.Lock()
	defer task.stateMu.Unlock()
	if task.cancelRequested || task.ctx.Err() != nil {
		return false
	}
	deleted, err := s.d.Store.DeleteDuplicateSourceIfCurrent(task.sourceID, task.projectID, task.generation, candidateID, contentHash)
	if err != nil {
		log.Printf("processQuickHashCandidate: duplicate delete failed src=%d: %v", task.sourceID, err)
		return false
	}
	if !deleted {
		return false
	}
	s.pubProgress(task.projectID, task.sourceID, "import", "exists")
	return true
}

func (s *server) importTaskSource(src *store.Source, task *importTask) *store.Source {
	if src == nil || task == nil {
		return src
	}
	copy := *src
	// 每个任务始终写自己的 staging，不能复用/覆盖既有有效或共享代理。
	copy.ProxyPath = filepath.Join(task.artifactRoot, "proxy.mp4")
	copy.Proxy480 = filepath.Join(task.artifactRoot, "proxy480.mp4")
	copy.StripDir = filepath.Join(task.artifactRoot, "strip")
	copy.WaveformPath = filepath.Join(task.artifactRoot, "waveform.json")
	return &copy
}

func (s *server) importTaskFinalArtifactPath(task *importTask, category string) string {
	// artifactRoot 使用纳秒时间戳和进程内序号组成跨重启仍唯一的任务标识，
	// 避免仅依赖 taskID 导致服务重启后覆盖旧的共享产物。
	base := fmt.Sprintf("%d-import-%s", task.sourceID, filepath.Base(task.artifactRoot))
	switch category {
	case "proxy":
		return filepath.Join(s.d.DataDir, "proxy", base+".mp4")
	case "proxy480":
		return filepath.Join(s.d.DataDir, "proxy", base+"_480.mp4")
	case "strip":
		return filepath.Join(s.d.DataDir, "strip", base)
	case "waveform":
		return filepath.Join(s.d.DataDir, "waveform", base+".json")
	default:
		return ""
	}
}

func (s *server) publishImportTaskArtifacts(task *importTask, m store.SourceMeta) (store.SourceMeta, error) {
	if task == nil {
		return m, nil
	}
	move := func(path *string, category string, required bool) error {
		if *path == "" {
			if required {
				return errors.New("required task artifact unavailable")
			}
			return nil
		}
		source := filepath.Base(*path)
		stage := task.stage
		if stage == nil || filepath.Dir(*path) != task.artifactRoot {
			return errCleanupIdentity
		}
		expected := stage.entries[source].info
		actual, err := stage.root.Lstat(source)
		if err != nil || expected == nil || !os.SameFile(expected, actual) {
			return errors.Join(errCleanupIdentity, err)
		}
		destination := s.importTaskFinalArtifactPath(task, category)
		if destination == "" || !s.pathInDataDir(destination) {
			return errors.New("task artifact destination is outside data directory")
		}
		if err := s.publishOwnedImportArtifact(task, source, destination, actual); err != nil {
			return err
		}

		*path = destination
		return nil
	}
	if err := move(&m.Proxy720, "proxy", true); err != nil {
		return m, err
	}
	if err := move(&m.Proxy480, "proxy480", false); err != nil {
		return m, err
	}
	if err := move(&m.StripDir, "strip", false); err != nil {
		return m, err
	}
	if err := move(&m.WaveformPath, "waveform", false); err != nil {
		return m, err
	}
	return m, nil
}

func (s *server) markImportFailed(task *importTask, src *store.Source, pid int64, phase, status string, guard *importCommitGuard) bool {
	if !s.importTaskCurrent(task) {
		return false
	}
	updated := false
	var err error
	if task == nil {
		if guard == nil {
			err = s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
			updated = err == nil
		} else {
			updated, err = s.d.Store.UpdateSourceProxyIfCurrent(src.ID, guard.expectedPath, guard.expectedContentHash, "", 0, "failed")
		}
	} else if guard == nil {
		updated, err = s.d.Store.FailPendingSourceImport(src.ID, task.projectID, task.generation)
	} else {
		updated, err = s.d.Store.UpdateSourceProxyIfGenerationAndCurrent(src.ID, task.projectID, task.generation, guard.expectedPath, guard.expectedContentHash, "", 0, "failed")
	}
	if err != nil {
		log.Printf("processImport: mark failed failed src=%d stage=%s: %v", src.ID, phase, err)
		return false
	}
	if updated {
		s.publishImportProgress(task, pid, src.ID, phase, status)
	}
	return updated
}

// commitImportMeta 将任务取消与最终元数据 CAS 放入同一临界区，避免取消发生在
// ctx 检查和 SQL 更新之间时仍提交 ready。谁先取得临界区，谁就是该任务的最终状态线性化点。
func (s *server) commitImportMeta(ctx context.Context, task *importTask, src *store.Source, m store.SourceMeta, pid int64, guard *importCommitGuard) bool {
	commit := func() bool {
		if guard != nil {
			var updated bool
			var err error
			if task == nil {
				updated, err = s.d.Store.UpdateSourceMetaIfCurrent(src.ID, guard.expectedPath, guard.expectedContentHash, m)
			} else {
				updated, err = s.d.Store.UpdateSourceMetaIfGenerationAndCurrent(src.ID, task.projectID, task.generation, guard.expectedPath, guard.expectedContentHash, m)
			}
			if err != nil {
				log.Printf("processImport: conditional UpdateSourceMeta failed src=%d: %v", src.ID, err)
				s.markImportFailed(task, src, pid, "complete", "failed", guard)
				return false
			}
			if !updated {
				s.removeUnreferencedRelinkArtifacts([]string{m.Proxy720, m.Proxy480, m.StripDir, m.WaveformPath})
				log.Printf("processImport: stale relink result discarded src=%d", src.ID)
				return false
			}
			return true
		}

		var updated bool
		var err error
		if task == nil {
			err = s.d.Store.UpdateSourceMeta(src.ID, m)
			updated = err == nil
		} else {
			updated, err = s.d.Store.UpdateSourceMetaIfGeneration(src.ID, task.projectID, task.generation, m)
		}
		if err != nil || !updated {
			if err != nil {
				log.Printf("processImport: UpdateSourceMeta failed src=%d: %v", src.ID, err)
			}
			s.markImportFailed(task, src, pid, "complete", "failed", nil)
			return false
		}
		return true
	}

	if task == nil {
		return commit()
	}
	task.stateMu.Lock()
	defer task.stateMu.Unlock()
	if task.cancelRequested || (ctx != nil && ctx.Err() != nil) {
		return false
	}
	return commit()
}

func (s *server) processQueuedImportFromHandleTask(task *importTask, src *store.Source, input *importInput, pid int64) {
	s.processQueuedImportFromHandleContext(task.ctx, task, src, input, pid)
}

func (s *server) processQueuedImportFromHandleContext(ctx context.Context, task *importTask, src *store.Source, input *importInput, pid int64) {
	committed := false
	defer func() {
		if task != nil && !committed {
			s.cleanupImportTaskArtifacts(task)
		}
	}()
	if err := s.awaitImportContentHashContext(ctx, input); err != nil {
		input.close()
		log.Printf("processQueuedImport: content hash failed src=%d stage=content_hash: %v", src.ID, err)
		s.markImportFailed(task, src, pid, "import", "failed", nil)
		s.cleanupImportTaskArtifacts(task)
		return
	}
	inputPath, inputHash, contentHash, cleanup, err := s.snapshotImportInputFromHandleContext(ctx, task, input)
	if err != nil {
		log.Printf("processQueuedImport: prepare input failed src=%d stage=prepare_input", src.ID)
		s.markImportFailed(task, src, pid, "import", "failed", nil)
		s.cleanupImportTaskArtifacts(task)
		return
	}
	defer cleanup()
	committed = s.processImportWithContentHashContext(ctx, task, s.importTaskSource(src, task), inputPath, inputHash, contentHash, pid, nil)
}

// processQuickHashCandidateContext 在后台完成候选源的完整 hash 校验。
// 内容相同则删除本次请求创建的 pending source；碰撞或旧记录无 ContentHash 则继续正常导入。
func (s *server) processQuickHashCandidateTask(task *importTask, src, candidate *store.Source, input *importInput, pid int64) {
	s.processQuickHashCandidateContext(task.ctx, task, src, candidate, input, pid)
}

func (s *server) processQuickHashCandidateContext(ctx context.Context, task *importTask, src, candidate *store.Source, input *importInput, pid int64) {
	committed := false
	defer func() {
		if task != nil && !committed {
			s.cleanupImportTaskArtifacts(task)
		}
	}()
	if err := s.awaitImportContentHashContext(ctx, input); err != nil {
		input.close()
		log.Printf("processQuickHashCandidate: content hash failed src=%d stage=content_hash: %v", src.ID, err)
		s.markImportFailed(task, src, pid, "import", "failed", nil)
		s.cleanupImportTaskArtifacts(task)
		return
	}
	inputPath, inputHash, contentHash, cleanup, err := s.snapshotImportInputFromHandleContext(ctx, task, input)
	if err != nil {
		log.Printf("processQuickHashCandidate: prepare input failed src=%d stage=prepare_input", src.ID)
		s.markImportFailed(task, src, pid, "import", "failed", nil)
		s.cleanupImportTaskArtifacts(task)
		return
	}
	defer cleanup()
	if candidate != nil && candidate.Status == "ready" && candidate.ContentHash != "" && candidate.ContentHash == contentHash {
		if s.completeDuplicateImport(task, candidate.ID, contentHash) {
			return
		}
		log.Printf("processQuickHashCandidate: duplicate source %d retained after delete guard", src.ID)
	}
	committed = s.processImportWithContentHashContext(ctx, task, s.importTaskSource(src, task), inputPath, inputHash, contentHash, pid, nil)
}

// prepareImportInput 将源文件复制到受控 staging，并校验完整内容 hash。
// 该兼容入口保留给已有同步调用和回归测试；HTTP 导入不再在排队前读取完整文件。
func (s *server) prepareImportInput(path, expectedContentHash string) (inputPath, inputHash string, cleanup func(), err error) {
	cleanup = func() {}
	if expectedContentHash == "" {
		return "", "", cleanup, errors.New("source content hash unavailable before asynchronous import")
	}
	inputPath, inputHash, inputContentHash, cleanup, err := s.snapshotImportInputWithContentHash(path)
	if err != nil {
		return "", "", cleanup, err
	}
	if inputContentHash != expectedContentHash {
		cleanup()
		return "", "", func() {}, errors.New("source changed before asynchronous import")
	}
	return inputPath, inputHash, cleanup, nil
}

func (s *server) snapshotImportInputWithContentHash(path string) (inputPath, inputHash, contentHash string, cleanup func(), err error) {
	input, err := s.openImportInput(path)
	if err != nil {
		return "", "", "", func() {}, err
	}
	snapshotCtx := context.Background()
	if s.shutdownCtx != nil {
		snapshotCtx = s.shutdownCtx
	}
	return s.snapshotImportInputFromHandleContext(snapshotCtx, nil, input)
}

// copyReaderWithContext 在读取已阻塞时仍能响应关停/取消：读取放到单独 goroutine，
// 取消时关闭可关闭的源句柄。关闭是否能打断底层网络 Read 仍取决于操作系统/文件系统，
// 真实 SMB/NAS 需现场测量；本 helper 只保证调用方不再等待下一块数据。
func copyReaderWithContext(ctx context.Context, cancelCh <-chan struct{}, dst io.Writer, src io.Reader) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	type readResult struct {
		buf      []byte
		n        int
		err      error
		consumed chan struct{}
	}
	readResults := make(chan readResult)
	stopReader := make(chan struct{})
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 128*1024)
		for {
			n, readErr := src.Read(buf)
			consumed := make(chan struct{})
			select {
			case readResults <- readResult{buf: buf, n: n, err: readErr, consumed: consumed}:
			case <-stopReader:
				return
			}
			select {
			case <-consumed:
			case <-stopReader:
				return
			}
			if readErr != nil {
				return
			}
		}
	}()

	closeSource := func() {
		if closer, ok := src.(io.Closer); ok {
			_ = closer.Close()
		}
	}
	completed := false
	defer func() {
		// 目标写入失败或其他异常返回时，必须关闭源句柄，避免后台读取线程
		// 继续占用普通文件/SMB 句柄；成功读完则由调用方保留原有所有权。
		if !completed {
			closeSource()
		}
		close(stopReader)
	}()
	cancellationErr := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if cancelCh != nil {
			select {
			case <-cancelCh:
				return context.Canceled
			default:
			}
		}
		return nil
	}

	var written int64
	for {
		if err := cancellationErr(); err != nil {
			return written, err
		}
		select {
		case <-ctx.Done():
			return written, ctx.Err()
		case <-cancelCh:
			return written, context.Canceled
		case result := <-readResults:
			if err := cancellationErr(); err != nil {
				return written, err
			}
			if result.n > 0 {
				count, writeErr := dst.Write(result.buf[:result.n])
				written += int64(count)
				close(result.consumed)
				if writeErr != nil {
					return written, writeErr
				}
				if count != result.n {
					return written, io.ErrShortWrite
				}
			} else {
				close(result.consumed)
			}
			if result.err == io.EOF {
				completed = true
				return written, nil
			}
			if result.err != nil {
				return written, result.err
			}
		}
	}
}

// copyImportSnapshotWithContext 用共享 helper 复制导入 staging。
func copyImportSnapshotWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	return copyReaderWithContext(ctx, nil, dst, src)
}

func (s *server) snapshotImportInputFromHandle(input *importInput) (inputPath, inputHash, contentHash string, cleanup func(), err error) {
	snapshotCtx := context.Background()
	if s.shutdownCtx != nil {
		snapshotCtx = s.shutdownCtx
	}
	return s.snapshotImportInputFromHandleContext(snapshotCtx, nil, input)
}

func (s *server) snapshotImportInputFromHandleContext(snapshotCtx context.Context, task *importTask, input *importInput) (inputPath, inputHash, contentHash string, cleanup func(), err error) {
	cleanup = func() {}
	if input == nil || input.resolvedPath == "" {
		return "", "", "", cleanup, errors.New("import input handle unavailable")
	}
	srcFile := input.openedFile()
	closeSnapshotFile := false
	if srcFile == nil {
		// 批量导入在请求返回前释放句柄；后台重新打开并校验原始 FileInfo，
		// 避免批量请求长期占用最多 100 个 SMB/NAS 文件句柄。
		srcFile, err = os.Open(input.resolvedPath)
		if err != nil {
			return "", "", "", cleanup, fmt.Errorf("open source snapshot: %w", err)
		}
		closeSnapshotFile = true
	}
	if closeSnapshotFile {
		defer srcFile.Close()
	} else {
		defer input.close()
	}
	srcInfo, err := srcFile.Stat()
	if err != nil {
		return "", "", "", cleanup, fmt.Errorf("stat source: %w", err)
	}
	pathInfo, pathErr := os.Stat(input.resolvedPath)
	if pathErr != nil || !os.SameFile(srcInfo, pathInfo) || (input.identity != nil && !os.SameFile(input.identity, srcInfo)) || !srcInfo.Mode().IsRegular() || srcInfo.Size() != input.size || !srcInfo.ModTime().Equal(input.modTime) {
		return "", "", "", cleanup, errors.New("source changed before snapshot")
	}
	if snapshotCtx == nil {
		snapshotCtx = context.Background()
	}
	var releaseLock func()
	var lockErr error
	if task == nil {
		releaseLock, lockErr = acquireStagingProcessLock(snapshotCtx, s.d.DataDir)
	} else {
		releaseLock, lockErr = task.waitForImportLock(func() (func(), error) {
			return waitStagingProcessLock(snapshotCtx, s.d.DataDir)
		})
	}
	if lockErr != nil {
		return "", "", "", cleanup, lockErr
	}
	defer releaseLock()
	releaseQuota, quotaErr := s.reserveStagingQuota(input.size)
	if quotaErr != nil {
		return "", "", "", cleanup, quotaErr
	}
	defer releaseQuota()
	parentDir := s.d.DataDir
	if parentDir != "" {
		if err := ensureDir(parentDir); err != nil {
			return "", "", "", cleanup, fmt.Errorf("create import staging parent: %w", err)
		}
	}
	stagingDir, err := os.MkdirTemp(parentDir, ".import-")
	if err != nil {
		return "", "", "", cleanup, fmt.Errorf("create import staging: %w", err)
	}
	stage, ownershipErr := openOwnedStagingDir(stagingDir, "import")
	if ownershipErr != nil {
		return "", "", "", cleanup, ownershipErr
	}
	stage.recordOwner()
	cleanupNow := func() { stage.cleanup(s.d.DataDir, s.d.Store, false) }
	cleanup = func() { stage.cleanup(s.d.DataDir, s.d.Store, true) }
	ext := filepath.Ext(input.resolvedPath)
	dstFile, err := os.CreateTemp(stagingDir, "source-*"+ext)
	if err != nil {
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("create import snapshot: %w", err)
	}
	inputPath = dstFile.Name()
	snapshotName := filepath.Base(inputPath)
	if err := stage.noteSnapshot(dstFile, snapshotName); err != nil {
		_ = dstFile.Close()
		cleanupNow()
		return "", "", "", func() {}, err
	}
	hasher := sha256.New()
	written, copyErr := copyImportSnapshotWithContext(snapshotCtx, io.MultiWriter(dstFile, hasher), srcFile)
	contentHash = hex.EncodeToString(hasher.Sum(nil))
	stage.noteSnapshotDigest(snapshotName, contentHash)
	if copyErr != nil {
		_ = dstFile.Close()
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("copy import snapshot: %w", copyErr)
	}
	if written != input.size {
		_ = dstFile.Close()
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("source changed during snapshot: copied=%d want=%d", written, input.size)
	}
	finalInfo, statErr := srcFile.Stat()
	finalPathInfo, finalPathErr := os.Stat(input.resolvedPath)
	if statErr != nil || finalPathErr != nil || !os.SameFile(finalInfo, finalPathInfo) || finalInfo.Size() != input.size || !finalInfo.ModTime().Equal(input.modTime) {
		_ = dstFile.Close()
		cleanupNow()
		return "", "", "", func() {}, errors.New("source changed during snapshot")
	}
	if err := dstFile.Sync(); err != nil {
		_ = dstFile.Close()
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("sync import snapshot: %w", err)
	}
	if err := dstFile.Close(); err != nil {
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("close import snapshot: %w", err)
	}
	if (input.expectedContentHash != "" && contentHash != input.expectedContentHash) ||
		(input.receivedContentHash != "" && contentHash != input.receivedContentHash) {
		cleanupNow()
		return "", "", "", func() {}, errors.New("source changed since request")
	}
	if input.expectedContentHash == "" {
		// relink/兼容调用没有请求阶段基线；再从同一受控句柄读取一次源，
		// 防止源在 snapshot 复制期间被原地改写后仍以混合内容继续处理。
		stableHash, stableErr := s.contentHashFileContext(snapshotCtx, srcFile)
		if stableErr != nil || stableHash != contentHash {
			cleanupNow()
			return "", "", "", func() {}, errors.New("source changed during snapshot")
		}
	}
	inputHash, err = media.QuickHash(inputPath)
	if err != nil {
		cleanupNow()
		return "", "", "", func() {}, fmt.Errorf("hash import snapshot: %w", err)
	}
	stage.saveSnapshotReceipt(map[string]string{snapshotName: contentHash})
	return inputPath, inputHash, contentHash, cleanup, nil
}

func (s *server) processImport(src *store.Source, path, hash string, pid int64) {
	s.processImportWithContentHash(src, path, hash, "", pid)
}

func (s *server) processImportWithContentHash(src *store.Source, path, hash, contentHash string, pid int64) {
	ctx, cancel := s.jobContext(30 * time.Minute)
	defer cancel()
	s.processImportWithContentHashContext(ctx, nil, src, path, hash, contentHash, pid, nil)
}

type importCommitGuard struct {
	expectedPath        string
	expectedContentHash string
}

// processImportWithContentHashGuard 为重链后台任务提供 source 路径/hash CAS 提交边界。
// 普通导入传 nil，保持原有更新语义；重链任务在新请求覆盖 source 后不会再写回旧元数据。
func (s *server) processImportWithContentHashGuard(src *store.Source, path, hash, contentHash string, pid int64, guard *importCommitGuard) {
	ctx, cancel := s.jobContext(30 * time.Minute)
	defer cancel()
	s.processImportWithContentHashContext(ctx, nil, src, path, hash, contentHash, pid, guard)
}

func (s *server) processImportWithContentHashTask(task *importTask, src *store.Source, path, hash, contentHash string, pid int64, guard *importCommitGuard) bool {
	return s.processImportWithContentHashContext(task.ctx, task, s.importTaskSource(src, task), path, hash, contentHash, pid, guard)
}

func (s *server) processImportWithContentHashContext(ctx context.Context, task *importTask, src *store.Source, path, hash, contentHash string, pid int64, guard *importCommitGuard) (committed bool) {
	markFailed := func(phase, status string) {
		s.markImportFailed(task, src, pid, phase, status, guard)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if task != nil {
		releaseLock, err := task.waitForImportLock(func() (func(), error) {
			if err := s.importArtifactMu.LockContext(ctx); err != nil {
				return nil, err
			}
			return s.importArtifactMu.Unlock, nil
		})
		if err != nil {
			return false
		}
		defer releaseLock()
		if ctx.Err() != nil {
			return false
		}
		stage, err := createImportTaskStaging(s.d.DataDir, task.artifactRoot)
		if err != nil {
			log.Printf("processImport: task staging unavailable src=%d: %v", src.ID, err)
			markFailed("import", "failed")
			return false
		}
		task.stage = stage
		defer func() {
			if committed {
				task.publishedArtifacts = nil
			}
			s.cleanupImportTaskArtifacts(task)
		}()
	}
	// 异步 goroutine panic 保护 (P2-2)：processImport 内部已有错误处理，
	// 但外部命令/驱动调用存在理论 panic 风险，缺 recover 会拖垮整个 HTTP 服务进程。
	// panic 时标记 source 为 failed 并广播进度，避免前端永久 loading。
	defer func() {
		if r := recover(); r != nil {
			log.Printf("processImport: panic src=%d path=%s: %v", src.ID, path, r)
			markFailed("import", "failed")
		}
	}()
	// 1. probe (v2.6 P2-1: 使用 ProbeFn 注入模式，与 export handler line 880 一致，便于测试 mock)
	probeFn := s.d.ProbeFn
	if probeFn == nil {
		probeFn = media.ProbeImportMetadata
	}
	meta, err := probeFn(ctx, s.d.FFprobe, path)
	if err != nil {
		markFailed("probe", "failed")
		return
	}
	task.setProcessingDuration(meta.ProcessingDuration())
	if err := ctx.Err(); err != nil {
		return false
	}
	if !media.Supported(meta.Codec) {
		markFailed("codec", "unsupported: "+meta.Codec)
		return
	}
	if !s.publishImportProgress(task, pid, src.ID, "probe", "done") {
		return false
	}

	// 2. generate 720p proxy + strips simultaneously
	// 重链跨项目浅拷贝时，src 可能带有本次重链预先分配的版本化路径；普通导入仍使用稳定的 source ID 路径。
	proxy720 := src.ProxyPath
	if proxy720 == "" {
		proxy720 = filepath.Join(s.d.DataDir, "proxy", strconv.FormatInt(src.ID, 10)+".mp4")
	}
	if err := ensureDir(filepath.Dir(proxy720)); err != nil {
		markFailed("proxy720", "failed")
		return
	}
	// hdr detection from probe meta
	fps := meta.Fps
	if fps <= 0 {
		fps = float64(s.d.FPS)
	}

	if err := task.reserveArtifact(proxy720, false); err != nil {
		markFailed("proxy720", "failed")
		return false
	}
	args720 := media.ColorProxyVariantArgs(path, proxy720, 720, fps, meta.SourceColor(), s.d.Encoders.Proxy)
	if s.d.ProbeFn == nil {
		args720, err = media.ProbedColorProxyVariantArgs(ctx, s.d.FFprobe, path, proxy720, 720, fps, meta, s.d.Encoders.Proxy)
		if err != nil {
			markFailed("probe", "failed")
			return false
		}
	}
	if err := media.Run(ctx, s.d.FFmpegBin, args720); err != nil {
		markFailed("proxy720", "failed")
		return
	}
	proxyDuration, err := s.inspectImportProxy(ctx, proxy720)
	if err != nil {
		markFailed("proxy720", "failed")
		return false
	}
	playableDuration := meta.PlayableDuration()
	if proxyDuration > 0 {
		if meta.HasVideoDuration() && proxyDuration+2/fps < playableDuration {
			// A recording may end on a valid packet boundary while retaining
			// an index or header that claims the missing tail is present.
			markFailed("proxy720", "failed")
			return false
		}
		if !meta.HasVideoDuration() {
			playableDuration = proxyDuration
		}
	}
	if !s.publishImportProgress(task, pid, src.ID, "proxy720", "done") {
		return false
	}

	// 3. 用已转为 SDR 的 720p 代理生成弱网版本，原片只需为代理解码一次。
	proxy480 := src.Proxy480
	if proxy480 == "" {
		proxy480 = filepath.Join(s.d.DataDir, "proxy", strconv.FormatInt(src.ID, 10)+"_480.mp4")
	}
	proxy480Path := ""
	optionalErr := task.reserveArtifact(proxy480, false)
	if optionalErr == nil {
		optionalErr = media.Run(ctx, s.d.FFmpegBin, media.ProxyVariantArgs(proxy720, proxy480, 480, fps, false, s.d.Encoders.Proxy))
	}
	if optionalErr == nil {
		optionalErr = s.validateImportProxy(ctx, proxy480)
	}
	if optionalErr == nil && ctx.Err() == nil {
		proxy480Path = proxy480
		s.publishImportProgress(task, pid, src.ID, "proxy480", "done")
	} else {
		log.Printf("optional proxy unavailable source=%d", src.ID)
	}
	if ctx.Err() != nil {
		return false
	}

	// 4. generate strips
	stripDir := src.StripDir
	if stripDir == "" {
		stripDir = filepath.Join(s.d.DataDir, "strip", strconv.FormatInt(src.ID, 10))
	}
	// 非致命降级策略：strips 失败时降级为无条带（源仍可编辑，仅时间线缩略图缺失）。
	// proxy720 是必需的（编辑/预览依赖），strips/waveform 是增强体验，失败不阻塞导入流程。
	var stripErr error
	if task == nil {
		stripErr = ensureDir(stripDir)
	} else {
		stripErr = task.reserveArtifact(stripDir, true)
	}
	if stripErr == nil {
		stripErr = media.Run(ctx, s.d.FFmpegBin, media.StripArgs(proxy720, filepath.Join(stripDir, "strip_%03d.jpg"), 10, 10, 160, 1.0))
	}
	if stripErr != nil {
		log.Printf("strips failed for source %d", src.ID)
		stripDir = ""
	} else {
		s.publishImportProgress(task, pid, src.ID, "strips", "done")
	}
	if err := ctx.Err(); err != nil {
		return false
	}

	// 6. generate waveform (L-04)
	waveformPath := ""
	if meta.HasAudio {
		wp := src.WaveformPath
		if wp == "" {
			wp = filepath.Join(s.d.DataDir, "waveform", strconv.FormatInt(src.ID, 10)+".json")
		}
		// 非致命降级策略：waveform 失败时降级为无波形（源仍可编辑，仅音频波形不显示）。
		waveErr := ensureDir(filepath.Dir(wp))
		if waveErr == nil {
			waveErr = task.reserveArtifact(wp, false)
		}
		if waveErr == nil {
			waveErr = media.ExtractWaveform(ctx, s.d.FFmpegBin, path, wp, 200)
		}
		if waveErr != nil {
			log.Printf("waveform failed for source %d: %v", src.ID, err)
		} else {
			waveformPath = wp
			s.publishImportProgress(task, pid, src.ID, "waveform", "done")
		}
	}
	if err := ctx.Err(); err != nil {
		return false
	}

	// 5. update source meta with all info
	sm := store.SourceMeta{
		QuickHash:        hash,
		ContentHash:      contentHash,
		Codec:            meta.Codec,
		Width:            meta.Width,
		Height:           meta.Height,
		Fps:              meta.Fps,
		Rotation:         meta.Rotation,
		IsHDR:            meta.IsHDR,
		HasAudio:         &meta.HasAudio,
		DurationSec:      playableDuration,
		InputDurationSec: meta.ProcessingDuration(),
		Bitrate:          meta.Bitrate,
		FrameCount:       meta.FrameCount,
		FileSize:         meta.FileSize,
		FileModTimeNS:    src.FileModTimeNS,
		Proxy720:         proxy720,
		Proxy480:         proxy480Path,
		StripDir:         stripDir,
		Status:           "ready",
		WaveformPath:     waveformPath,
	}
	if task != nil {
		if task.input != nil {
			sm.FileModTimeNS = task.input.modTime.UnixNano()
			sm.OriginalLocation = task.input.originalLocation
		}
		if !s.importTaskCurrent(task) {
			return false
		}
		var publishErr error
		sm, publishErr = s.publishImportTaskArtifacts(task, sm)
		if publishErr != nil {
			log.Printf("processImport: publish task artifacts failed src=%d: %v", src.ID, publishErr)
			markFailed("complete", "failed")
			return false
		}
		if err := ctx.Err(); err != nil {
			return false
		}
	}
	// v4.2 E1: UpdateSourceMeta 失败时标记 source 为 failed，否则前端收到 "ready" 但无 proxy/缩略图，用户卡死。
	// 重链任务使用 CAS 版本，旧任务提交失败时只清理自身版本化产物，不改变新 source 状态。
	if !s.commitImportMeta(ctx, task, src, sm, pid, guard) {
		return false
	}
	committed = true
	s.publishImportProgress(task, pid, src.ID, "complete", "ready")

	return true
}

func (s *server) pubProgress(pid, sid int64, phase, status string) {
	if s.d.WS == nil {
		return
	}
	msg, _ := json.Marshal(map[string]any{"source_id": sid, "phase": phase, "status": status})
	s.d.WS.Publish(pid, msg)
}

// pubExportProgress v5.16 P0-1: 导出进度/终态 WS 推送（扩展 payload）。
// 与导入 pubProgress 三字段分离：显式 export_id，source_id 固定 0，避免与素材 source_id 语义混淆。
// progress 节流推送与 UpdateExportProgress 同节奏（每 5% 或 10s）；终态必推。
func (s *server) pubExportProgress(pid, exportID int64, status string, progress float64, eta string, retryCount int, errorCode, errorMessage string) {
	if s.d.WS == nil {
		return
	}
	msg := map[string]any{
		"source_id":  0,
		"project_id": pid,
		"phase":      "export",
		"status":     status,
		"export_id":  exportID,
		"progress":   progress,
	}
	if eta != "" {
		msg["eta"] = eta
	}
	if status == "running" {
		s.mu.Lock()
		if cur := s.exports[pid]; cur != nil && cur.ExportID == exportID {
			msg["preparing"] = cur.Preparing
		}
		s.mu.Unlock()
	}
	if retryCount > 0 {
		msg["retry_count"] = retryCount
	}
	if errorCode != "" {
		msg["error_code"] = errorCode
	}
	if errorMessage != "" {
		msg["error_message"] = errorMessage
	}
	b, _ := json.Marshal(msg)
	s.d.WS.Publish(pid, b)
}

func (s *server) listSources(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (P1-5)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	list, err := s.d.Store.ListSources(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sources": list})
}

func (s *server) appendClip(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	var body struct {
		SourceID int64 `json:"source_id"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// P0-1 v3.7 R3: 用 WithLock 串行化「读 clips 算 sort_order → AppendClip → 推送 undo 快照」整段临界区，
	// 防止并发 append 读到相同 MAX(sort_order) 导致片段顺序错乱、undo 栈相互覆盖（TOCTOU 丢失更新）
	var clips []store.Clip
	var src *store.Source
	var validationErr *httpError
	if werr := s.withEditLock(c, pid, func() error {
		// Source 读取、ready/duration/ownership 校验必须在同一生命周期锁内，
		// 不能依赖锁外快照再写入 clips。
		var sourceErr error
		src, sourceErr = s.d.Store.GetSource(body.SourceID)
		if sourceErr != nil || src == nil || src.Status != "ready" {
			validationErr = &httpError{code: http.StatusBadRequest, msg: "source not ready"}
			return fmt.Errorf("source not ready")
		}
		if src.ProjectID != pid {
			validationErr = &httpError{code: http.StatusBadRequest, msg: "source not in project"}
			return fmt.Errorf("source not in project")
		}
		if src.DurationSec <= 0 {
			validationErr = &httpError{code: http.StatusBadRequest, msg: "source has zero duration, cannot append"}
			return fmt.Errorf("source has zero duration, cannot append")
		}
		fps := effectiveFPS(src.Fps, s.d.FPS)
		outFrame := timeline.SecondsToFrames(src.DurationSec, fps)
		// v5.6 P1-BE-1: 先读当前 clips，再 PushHistoryAndReplaceTx 追加新片段。
		// 旧逻辑先 AppendClipWithFPS 再 PushHistoryAndReplaceTx，快照会拍到「已含新片段」的状态，
		// undo 无法移除刚追加的片段。
		before, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			return lerr
		}
		inputs := clipsToInputs(before)
		inputs = append(inputs, store.ClipInput{
			SourceID: body.SourceID, InFrame: 0, OutFrame: outFrame, FrameFPS: fps,
			Scale: 1, FitMode: "contain", Speed: 1, Volume: 1, Contrast: 1, Saturation: 1,
		})
		if perr := s.d.Store.PushHistoryAndReplaceTx(pid, inputs); perr != nil {
			return perr
		}
		var lerr2 error
		clips, lerr2 = s.d.Store.ListClips(pid)
		return lerr2
	}); werr != nil {
		if writeHistoryFenceError(c, werr) {
			return
		}
		if validationErr != nil {
			c.JSON(validationErr.code, gin.H{"error": validationErr.msg})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"clips": clips})
}

func (s *server) listClips(c *gin.Context) {
	pid := pathID(c)
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid history query"})
		return
	}
	ids, confirming := query["operation_id"]
	var operationID string
	if confirming {
		if len(ids) != 1 || !validHistoryOperationID(ids[0]) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid operation_id"})
			return
		}
		operationID = ids[0]
	}
	if pid <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	state, err := s.d.Store.ReadHistoryState(c.Request.Context(), pid, operationID)
	if err != nil {
		writeHistoryError(c, err)
		return
	}
	if !state.Exists && !confirming {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, state)
}

// v5.15 P-07: 导出错误分类枚举（持久化到 exports.error_code 字段，前端可做文案映射）。
// 与 friendlyExportErrMsg 的文案保持一致；新增枚举需同步更新 friendlyExportErrMsg 与前端 ExportErrorCodeMsg。
const (
	ExportErrCancelled     = "cancelled" // 用户主动取消
	ExportErrTimeout       = "timeout"   // 60min jobContext 超时
	ExportErrOOM           = "oom"       // ffmpeg 被 OOM killer 终止（signal 9）
	ExportErrCodec         = "codec"     // 编码不支持/参数错误
	ExportErrIO            = "io"        // 文件读写失败（磁盘满/权限）
	ExportErrSpace         = "insufficient_space"
	ExportErrProbe         = "probe"       // ffprobe 失败（源文件损坏）
	ExportErrPanic         = "panic"       // panic recovered
	ExportErrInterrupted   = "interrupted" // 进程崩溃/异常中断（RecoverStaleStatus 恢复用）
	ExportErrRegistration  = "registration_pending"
	ExportErrProxyConsent  = "proxy_consent_required"
	ExportErrSourceChanged = "source_changed"
	ExportErrUnknown       = "unknown" // 其他未分类错误
)

const exportAudioUnknownMessage = "无法确认原视频是否有声音，请检查原视频能否播放，或重新导入后再导出。"
const exportColorUnknownMessage = "无法确认视频的色彩信息，请检查视频能否播放后再试。"
const exportProxyConsentMessage = "部分原视频已变化或不可用。请先确认是否使用代理视频继续导出。"
const exportSourceChangedMessage = "原视频内容已变化，请重新关联原视频后再导出。"
const exportSpaceMessage = "数据盘剩余空间不足，无法准备导出素材。请腾出空间后重试。"

var errExportAudioUnknown = errors.New(exportAudioUnknownMessage)
var errExportColorUnknown = errors.New(exportColorUnknownMessage)
var errExportProxyConsent = errors.New(exportProxyConsentMessage)
var errExportSourceChanged = errors.New(exportSourceChangedMessage)
var errExportSpace = errors.New(exportSpaceMessage)

// maxExportLastErrorLen v5.15 P-07: last_error 字段持久化长度上限（保留末尾关键错误）。
const maxExportLastErrorLen = 500

// truncateErr v5.15 P-07: 截取字符串末尾 n 个字符（ffmpeg stderr 末尾通常含关键错误信息）。
// 若 s 长度 ≤ n，原样返回；否则返回末尾 n 字符（按字节截断，UTF-8 可能不完整，但 last_error 仅用于展示）。
func truncateErr(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// classifyExportErr v5.15 P-07: 根据 ffmpeg 返回的 error 分类错误原因。
// 返回 (code, friendlyMessage)：
//   - code: 持久化到 exports.error_code，前端可做文案映射
//   - friendlyMessage: 中文友好文案，前端可直接展示
//
// 分类规则（按优先级）：
//  1. context.Canceled / "signal: terminated"（且未走用户 cancelCh 路径）→ interrupted（v5.16 P1-1：关机/外部终止）
//     用户主动取消由 isCancelled()+finalize(cancelled) 短路，不会进入本函数。
//  2. context.DeadlineExceeded → timeout（60min 超时）
//  3. "signal: killed" 或 "out of memory" → oom（OOM killer）
//  4. "Invalid data found" 或 "moov atom not found" → probe（源文件损坏）
//  5. 文件系统或 FFmpeg 报满盘 → insufficient_space，权限错误 → io
//  6. "Invalid argument" 或 "codec" → codec（编码参数错误）
//  7. 其他 → unknown（截断 200 字符原始错误）
//
// errStr 是 ffmpeg stderr 输出（runFFmpegWithProgress 已拼接 err+stderr），用于分类判定。
func classifyExportErr(err error, errStr string) (code, message string) {
	if err == nil {
		return "", ""
	}
	// errStr 已包含 err.Error() + stderr；同时检查 err 的类型
	switch {
	case errors.Is(err, context.Canceled), strings.Contains(errStr, "signal: terminated"):
		// v5.16 P1-1: 非用户 cancelCh 的取消（关机 BeginShutdown / 外部 SIGTERM）标 interrupted
		return ExportErrInterrupted, "程序异常中断，请重新导出"
	case errors.Is(err, context.DeadlineExceeded):
		return ExportErrTimeout, "导出超时（超过60分钟）"
	case strings.Contains(errStr, "signal: killed"), strings.Contains(errStr, "out of memory"):
		return ExportErrOOM, "内存不足，请尝试降低分辨率或关闭其他应用"
	case errors.Is(err, errExportAudioUnknown):
		return ExportErrProbe, exportAudioUnknownMessage
	case errors.Is(err, errExportColorUnknown):
		return ExportErrProbe, exportColorUnknownMessage
	case errors.Is(err, errExportProxyConsent):
		return ExportErrProxyConsent, exportProxyConsentMessage
	case errors.Is(err, errExportSourceChanged):
		return ExportErrSourceChanged, exportSourceChangedMessage
	case errors.Is(err, errExportSpace), errors.Is(err, syscall.ENOSPC),
		strings.Contains(strings.ToLower(err.Error()), "no space left on device"),
		strings.Contains(strings.ToLower(errStr), "no space left on device"):
		return ExportErrSpace, exportSpaceMessage
	case strings.Contains(errStr, "Invalid data found"), strings.Contains(errStr, "moov atom not found"):
		return ExportErrProbe, "源文件损坏或格式不支持"
	case strings.Contains(errStr, "Permission denied"):
		return ExportErrIO, "磁盘空间不足或无写入权限"
	case strings.Contains(errStr, "Invalid argument"), strings.Contains(errStr, "codec"):
		return ExportErrCodec, "编码参数错误，请尝试更换编码器"
	default:
		return ExportErrUnknown, truncateErr(errStr, 200)
	}
}

// exportTerminalOutcome v5.16.1 EXP-P1-1: RunWithRetry 返回后决定终态分支。
// err==nil 表示成片已写完 → 优先 done（忽略晚到的 cancel，避免误删成功文件）；
// 否则若 cancelCh 已关闭 → cancelled；其余 → failed（再经 classifyExportErr）。
func exportTerminalOutcome(err error, cancelled bool) string {
	if err == nil {
		return "done"
	}
	if cancelled {
		return "cancelled"
	}
	return "failed"
}

func (s *server) resolveExportSourcePath(src *store.Source) (path string, usingProxy bool, err error) {
	return s.resolveExportSourcePathWithContext(context.Background(), src)
}

func hasExportSourceHash(src *store.Source) bool {
	return src.ContentHash != "" || src.QuickHash != ""
}

// 原片完整指纹优先。只有快速指纹的旧项目仍可排除被替换的原片。
func (s *server) matchesExportOriginal(ctx context.Context, src *store.Source) bool {
	if ctx.Err() != nil {
		return false
	}
	if src.ContentHash != "" {
		current, err := s.contentHashContext(ctx, src.Path)
		return err == nil && current == src.ContentHash
	}
	if src.QuickHash != "" {
		current, err := media.QuickHash(src.Path)
		return err == nil && current == src.QuickHash
	}
	return true
}

func matchesExportPreflight(src *store.Source, info os.FileInfo) bool {
	if src.FileSize > 0 && src.FileSize != info.Size() {
		return false
	}
	if src.QuickHash == "" {
		return true
	}
	file, err := os.Open(src.Path)
	if err != nil {
		return false
	}
	defer file.Close()
	// 地址或内容变化要重新核对。单独改过修改时间的原片仍由后台验证完整指纹。
	return matchesQuickFingerprint(file, info, src.QuickHash)
}

func (s *server) resolveExportSourcePathWithContext(ctx context.Context, src *store.Source) (path string, usingProxy bool, err error) {
	if src == nil || src.Path == "" {
		return "", false, errors.New("export source missing")
	}
	rawAllowed := s.exportRawPathAllowed(src.Path)
	originalChanged := false
	if !rawAllowed {
		log.Printf("export: source path outside allowed dirs source=%d, trying proxy", src.ID)
	} else if info, statErr := os.Stat(src.Path); statErr == nil && info.Mode().IsRegular() {
		if s.matchesExportOriginal(ctx, src) {
			return src.Path, false, nil
		}
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		originalChanged = true
		log.Printf("export: source fingerprint unverified source=%d, trying proxy", src.ID)
	}
	if !hasExportSourceHash(src) {
		// 对没有任何指纹的历史素材，保留原有的探测错误传播。
		if src.ProxyPath == "" {
			if rawAllowed {
				return src.Path, false, nil
			}
			// 旧数据库/测试替身可能只提供一个尚不存在的占位路径；让后续
			// probe/导出层继续传播原有错误，但绝不放行真实存在的越界文件。
			if _, statErr := os.Stat(src.Path); statErr != nil {
				return src.Path, false, nil
			}
			return "", false, errors.New("export source unavailable")
		}
	}
	if src.ProxyPath == "" {
		if originalChanged {
			return "", false, errExportSourceChanged
		}
		return "", false, errors.New("export source unavailable")
	}
	if !s.pathInAllowedDirs(src.ProxyPath) {
		return "", false, fmt.Errorf("export: proxy path outside allowed dirs: %s", src.ProxyPath)
	}
	if info, proxyErr := os.Stat(src.ProxyPath); proxyErr != nil || !info.Mode().IsRegular() {
		if originalChanged {
			return "", false, errExportSourceChanged
		}
		return "", false, errors.New("export source unavailable")
	}
	return src.ProxyPath, true, nil
}

// resolveExportSourcePathForRequest 只做请求阶段的轻量路径选择。
// 已有 ContentHash 的源把完整 hash 校验延后到导出后台任务，避免 HTTP 202 前同步读取原始大文件；
// 旧 source 没有 ContentHash 时保留原有同步兼容路径。
func (s *server) resolveExportSourcePathForRequest(src *store.Source) (path string, usingProxy bool, err error) {
	if src == nil || !hasExportSourceHash(src) {
		return s.resolveExportSourcePath(src)
	}
	if s.exportRawPathAllowed(src.Path) {
		if info, err := os.Stat(src.Path); err == nil && info.Mode().IsRegular() {
			return src.Path, false, nil
		}
	}
	if src.ProxyPath != "" {
		if !s.pathInAllowedDirs(src.ProxyPath) {
			return "", false, fmt.Errorf("export: proxy path outside allowed dirs: %s", src.ProxyPath)
		}
		if info, proxyErr := os.Stat(src.ProxyPath); proxyErr == nil && info.Mode().IsRegular() {
			return src.ProxyPath, true, nil
		}
	}
	return "", false, errors.New("export source unavailable")
}

type exportSourceProbe struct {
	path            string
	width, height   int
	rotation        int
	hasAudio        bool
	color           media.VideoColor
	leadingFrameSec *float64
}

type exportProbeKey struct {
	sourceID int64
	startSec float64
}

func (s *server) probeExportSource(ctx context.Context, src *store.Source, path string, usingProxy bool, startSec float64) (exportSourceProbe, error) {
	r := exportSourceProbe{path: path, width: src.Width, height: src.Height, rotation: src.Rotation}
	knownAudio := !usingProxy && src.HasAudio != nil
	if knownAudio {
		r.hasAudio = *src.HasAudio
	}
	probeFn := s.d.ProbeFn
	if probeFn == nil {
		probeFn = func(ctx context.Context, ffprobe, path string) (media.Meta, error) {
			return media.ProbeRenderMetadataAt(ctx, ffprobe, path, startSec)
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	meta, err := probeFn(probeCtx, s.d.FFprobe, path)
	if err != nil && probeCtx.Err() == nil {
		meta, err = media.ProbeRenderMetadataAt(probeCtx, s.d.FFprobe, path, startSec)
	}
	if err != nil {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if usingProxy {
			return r, errors.New("导出代理视频探测失败")
		}
		if !knownAudio {
			return r, errExportAudioUnknown
		}
		return r, errExportColorUnknown
	}
	r.color = meta.SourceColor()
	r.leadingFrameSec = meta.LeadingFrameSec
	if !knownAudio {
		r.hasAudio = meta.HasAudio
	}
	if usingProxy || r.width <= 0 || r.height <= 0 {
		r.width, r.height = meta.Width, meta.Height
	}
	if usingProxy || r.rotation == 0 {
		r.rotation = meta.Rotation
	}
	return r, nil
}

// revalidateExportSources 在后台校验完整指纹。同一 source 被多个片段引用时只读一次。
func (s *server) revalidateExportSources(ctx context.Context, sources []*store.Source, ec []media.ExportClipV2, allowProxyFallback bool) error {
	type verifiedInput struct {
		path  string
		proxy bool
	}
	inputs := make(map[int64]verifiedInput, len(sources))
	probes := make(map[exportProbeKey]exportSourceProbe, len(sources))
	for i, src := range sources {
		input, ok := inputs[src.ID]
		if !ok {
			path, usingProxy, err := s.resolveExportSourcePathWithContext(ctx, src)
			if err != nil {
				return err
			}
			if usingProxy && !allowProxyFallback {
				return errExportProxyConsent
			}
			input = verifiedInput{path: path, proxy: usingProxy}
			inputs[src.ID] = input
		}
		key := exportProbeKey{sourceID: src.ID, startSec: ec[i].InSec}
		r, ok := probes[key]
		if !ok {
			var err error
			r, err = s.probeExportSource(ctx, src, input.path, input.proxy, key.startSec)
			if err != nil {
				return err
			}
			probes[key] = r
		}
		ec[i].SrcPath = r.path
		ec[i].SrcW, ec[i].SrcH = media.DisplayDims(r.width, r.height, r.rotation)
		ec[i].HasAudio = r.hasAudio
		ec[i].Color = r.color
		ec[i].LeadingFrameSec = r.leadingFrameSec
	}
	return nil
}

// stageExportSources 为导出建立稳定快照，避免完整 hash 校验结束后原始文件再次被替换。
// 快照复制同时监听任务 context 和导出取消 channel；原始源有 ContentHash 时，复制结果必须匹配该指纹。
func (s *server) stageExportSources(ctx context.Context, cancelCh <-chan struct{}, sources []*store.Source, ec []media.ExportClipV2, exportID int64) (string, func(), error) {
	if len(sources) != len(ec) {
		return "", func() {}, errors.New("export source/clip count mismatch")
	}
	releaseLock, lockErr := waitStagingProcessLock(ctx, s.d.DataDir)
	if lockErr != nil {
		return "", func() {}, lockErr
	}
	defer releaseLock()
	if err := exportTaskCancelled(ctx, cancelCh); err != nil {
		return "", func() {}, err
	}
	var required int64
	originals := make(map[int64]os.FileInfo, len(sources))
	for i, src := range sources {
		if src == nil || ec[i].SrcPath == "" {
			return "", func() {}, errors.New("export source unavailable")
		}
		if originals[src.ID] != nil {
			continue
		}
		info, err := os.Stat(ec[i].SrcPath)
		if err != nil {
			return "", func() {}, err
		}
		required += info.Size()
		originals[src.ID] = info
	}
	if err := s.checkExportSpace(required); err != nil {
		return "", func() {}, err
	}
	stageRoot := filepath.Join(s.d.DataDir, "export-staging")
	if err := ensureDir(stageRoot); err != nil {
		return "", func() {}, fmt.Errorf("create export staging root: %w", err)
	}
	stageDir, err := os.MkdirTemp(stageRoot, fmt.Sprintf("%d-", exportID))
	if err != nil {
		return "", func() {}, fmt.Errorf("create export staging: %w", err)
	}
	stage, ownershipErr := openOwnedStagingDir(stageDir, "export")
	if ownershipErr != nil {
		return "", func() {}, ownershipErr
	}
	stage.recordOwner()
	cleanupNow := func() { stage.cleanup(s.d.DataDir, s.d.Store, false) }
	cleanup := func() { stage.cleanup(s.d.DataDir, s.d.Store, true) }
	stagedBySource := make(map[int64]string, len(sources))
	copies := make(map[string]string, len(sources))
	for i, src := range sources {
		if stagedPath, ok := stagedBySource[src.ID]; ok {
			ec[i].SrcPath = stagedPath
			continue
		}
		ext := filepath.Ext(ec[i].SrcPath)
		if ext == "" {
			ext = ".bin"
		}
		dstName := fmt.Sprintf("source-%d%s", src.ID, ext)
		dstPath := filepath.Join(stageDir, dstName)
		expectedHash := ""
		isOriginal := sameExportPath(ec[i].SrcPath, src.Path)
		if isOriginal {
			expectedHash = src.ContentHash
		}
		digest, err := stage.copyExportSource(ctx, cancelCh, ec[i].SrcPath, dstName, expectedHash, originals[src.ID])
		if err != nil {
			cleanupNow()
			return "", func() {}, err
		}
		if isOriginal && expectedHash == "" && src.QuickHash != "" {
			current, err := media.QuickHash(dstPath)
			if err != nil || current != src.QuickHash {
				cleanupNow()
				return "", func() {}, errExportSourceChanged
			}
		}
		stagedBySource[src.ID] = dstPath
		copies[dstName] = digest
		ec[i].SrcPath = dstPath
	}
	stage.saveSnapshotReceipt(copies)
	return stageDir, cleanup, nil
}

func (s *server) checkExportSpace(required int64) error {
	if required == 0 {
		return nil
	}
	var free int64
	var err error
	if s.exportFreeBytes != nil {
		free, err = s.exportFreeBytes(s.d.DataDir)
	} else {
		free, _, err = diskstat.DiskStats(s.d.DataDir)
	}
	if err != nil {
		return fmt.Errorf("check export free space: %w", err)
	}
	if free < required {
		log.Printf("export preparation space: required=%d available=%d", required, free)
		return errExportSpace
	}
	return nil
}

func sameExportPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return resolveExistingPrefix(filepath.Clean(aa)) == resolveExistingPrefix(filepath.Clean(bb))
}

func (stage *ownedStagingDir) copyExportSource(ctx context.Context, cancelCh <-chan struct{}, sourcePath, dstName, expectedHash string, expected os.FileInfo) (string, error) {
	if err := exportTaskCancelled(ctx, cancelCh); err != nil {
		return "", err
	}
	src, err := os.Open(sourcePath)
	if err != nil {
		return "", fmt.Errorf("open export source: %w", err)
	}
	defer src.Close()
	if info, err := src.Stat(); err != nil || !sameUnchangedExportFile(expected, info) {
		return "", errExportSourceChanged
	}
	dst, err := stage.root.OpenFile(dstName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("create export snapshot: %w", err)
	}
	if err := stage.noteSnapshot(dst, dstName); err != nil {
		_ = dst.Close()
		return "", err
	}
	digest, err := copyExportSourceReader(ctx, cancelCh, src, dst, expectedHash)
	stage.noteSnapshotDigest(dstName, digest)
	if err != nil {
		_ = dst.Close()
		return "", err
	}
	copied, copyErr := dst.Stat()
	current, statErr := src.Stat()
	named, pathErr := os.Stat(sourcePath)
	if copyErr != nil || statErr != nil || pathErr != nil || copied.Size() != expected.Size() ||
		!sameUnchangedExportFile(expected, current) || !sameUnchangedExportFile(expected, named) {
		_ = dst.Close()
		return "", errExportSourceChanged
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return "", fmt.Errorf("sync export snapshot: %w", err)
	}
	if err := dst.Close(); err != nil {
		return "", fmt.Errorf("close export snapshot: %w", err)
	}
	return digest, nil
}

func copyExportSourceReader(ctx context.Context, cancelCh <-chan struct{}, src io.Reader, dst io.Writer, expectedHash string) (string, error) {
	hasher := sha256.New()
	_, err := copyReaderWithContext(ctx, cancelCh, io.MultiWriter(dst, hasher), src)
	digest := hex.EncodeToString(hasher.Sum(nil))
	if err != nil {
		return digest, fmt.Errorf("copy export source: %w", err)
	}
	if expectedHash != "" && digest != expectedHash {
		return digest, errors.New("export source changed while staging")
	}
	return digest, nil
}

func exportTaskCancelled(ctx context.Context, cancelCh <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if cancelCh != nil {
		select {
		case <-cancelCh:
			return context.Canceled
		default:
		}
	}
	return nil
}

func contextWithExportCancel(parent context.Context, cancelCh <-chan struct{}) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	if cancelCh == nil {
		return ctx, cancel
	}
	go func() {
		select {
		case <-cancelCh:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// exportRawPathAllowed 限制导出原始源只能来自 MediaRoots、DataDir 或外部白名单。
// 源路径可能在入库后被 symlink 置换，不能仅依赖历史 DB 记录信任它。
func (s *server) exportRawPathAllowed(path string) bool {
	return s.pathAllowed(path) || s.pathInAllowedDirs(path)
}

// export 从源按时间裁剪并应用每片段变换，拼接原音，按参数编码导出成片。
// 失败自动重试 3 次（指数退避）。导出记录持久化到 exports 表。
func (s *server) export(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // (P1-2) 续期会话锁，避免长导出期间 TTL 过期被抢占
	var body struct {
		Resolution         string `json:"resolution"`
		ShortSide          int    `json:"short_side"`
		Fps                int    `json:"fps"`
		Bitrate            string `json:"bitrate"`
		VCodec             string `json:"vcodec"`
		AllowProxyFallback bool   `json:"allow_proxy_fallback"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if c.Query("downscale") == "1080" {
		body.Resolution = "1080p"
		body.ShortSide = 0
	}
	switch strings.ToLower(body.Resolution) {
	case "custom":
		if body.ShortSide < 480 || body.ShortSide > 2160 || body.ShortSide%2 != 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "自定义短边应为 480–2160 之间的偶数"})
			return
		}
	case "", "480p", "480", "720p", "720", "1080p", "1080", "2k", "1440p", "1440", "4k", "2160p", "2160":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported resolution"})
		return
	}
	if body.Fps != 0 && !store.ValidProjectFPS(body.Fps) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fps must be between 20 and 60"})
		return
	}
	// v5.12 P-06: 配额写拒绝 — 开始导出前校验是否超配额（导出文件可能很大）
	if exceeded, qerr := s.checkQuotaExceeded(); qerr != nil {
		log.Printf("export: checkQuotaExceeded error: %v (conservatively allow)", qerr)
	} else if exceeded {
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "存储配额已超限，请手动清理或调整 storage_quota_gb 配置"})
		return
	}

	snapshot, err := s.d.Store.ReadExportTimeline(c.Request.Context(), pid)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read export timeline", err)})
		return
	}
	clips := snapshot.Clips
	if len(clips) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no clips"})
		return
	}
	fps := snapshot.Project.ProjectFPS
	if body.Fps != 0 && body.Fps != fps {
		c.JSON(http.StatusConflict, gin.H{"error": "导出帧率须与项目帧率一致", "code": "project_fps_locked", "project_fps": fps})
		return
	}
	shortSide := resolutionShortSide(body.Resolution)
	if strings.EqualFold(body.Resolution, "custom") {
		shortSide = body.ShortSide
	}
	outW, outH := outputDims(snapshot.Project.AspectRatio, shortSide)
	bitrate := body.Bitrate
	if bitrate == "" {
		bitrate = defaultBitrate(shortSide)
	}
	vcodec := body.VCodec
	if vcodec == "" {
		vcodec = s.d.Encoders.Export
		if shortSide >= 2160 {
			vcodec = s.d.Encoders.Export4K
		}
	}
	// F4 安全：导出 vcodec/bitrate 白名单与格式校验。
	// 二者最终以单参数形式传给 ffmpeg 的 -c:v / -b:v（argv 非 shell，无命令注入风险），
	// 但历史值未加限制，攻击者可传入异常编码参数触发资源耗尽或加载异常 bsf/codec。
	if !allowedVideoCodecs[vcodec] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported vcodec"})
		return
	}
	if !validBitrate(bitrate, 1_000_000, 50_000_000) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid bitrate"})
		return
	}

	// 每个片段使用独立 10s 超时，并行执行 probe 避免多片段串行耗时累加 (B10/Task 4.2 Step 2)
	// 批量查询项目所有 source（一次 SQL），内存按 ID 匹配，避免 N+1 查询 (V33 P2-7)
	allSources := snapshot.Sources
	srcMap := make(map[int64]*store.Source, len(allSources))
	for i := range allSources {
		srcMap[allSources[i].ID] = &allSources[i]
	}
	sources := make([]*store.Source, len(clips))
	requiresExportRevalidation := false
	for i, cl := range clips {
		src, ok := srcMap[cl.SourceID]
		if !ok || src.Path == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source missing"})
			return
		}
		sources[i] = src
		if hasExportSourceHash(src) {
			requiresExportRevalidation = true
		}
	}
	results := make([]exportSourceProbe, len(clips))
	type probeCacheEntry struct {
		once   sync.Once
		result exportSourceProbe
		err    error
	}
	probeCache := make(map[exportProbeKey]*probeCacheEntry, len(srcMap))
	probeKeys := make([]exportProbeKey, len(clips))
	for i, src := range sources {
		key := exportProbeKey{sourceID: src.ID}
		if !hasExportSourceHash(src) {
			clip := clips[i]
			key.startSec = timeline.FramesToSeconds(clip.InFrame, clipEffectiveFPS(clip, src.Fps, s.d.FPS))
		}
		probeKeys[i] = key
		if _, ok := probeCache[key]; !ok {
			probeCache[key] = &probeCacheEntry{}
		}
	}
	g, gctx := errgroup.WithContext(c.Request.Context())
	g.SetLimit(4) // 限制并发 probe 数为 4，避免高峰期同时启动过多 ffprobe 子进程耗尽内存
	for i := range clips {
		i, src := i, sources[i]
		key := probeKeys[i]
		g.Go(func() error {
			entry := probeCache[key]
			entry.once.Do(func() {
				exportPath, usingProxy, pathErr := s.resolveExportSourcePathForRequest(src)
				if pathErr != nil {
					entry.err = pathErr
					return
				}
				if usingProxy && !body.AllowProxyFallback {
					entry.err = errExportProxyConsent
					return
				}
				if hasExportSourceHash(src) {
					// 后台先核对原片指纹，再探测真正用于导出的输入。
					entry.result = exportSourceProbe{path: exportPath, width: src.Width, height: src.Height, rotation: src.Rotation}
					return
				}
				entry.result, entry.err = s.probeExportSource(gctx, src, exportPath, usingProxy, key.startSec)
			})
			if entry.err != nil {
				return entry.err
			}
			results[i] = entry.result
			return nil
		})
	}
	// P1-BE-1/2 (v5.9): probe goroutine 现在可能返回 error（pathInAllowedDirs 校验失败 / proxy probe 失败）
	if werr := g.Wait(); werr != nil {
		if errors.Is(werr, errExportProxyConsent) {
			c.JSON(http.StatusConflict, gin.H{"error": exportProxyConsentMessage, "code": ExportErrProxyConsent})
			return
		}
		if errors.Is(werr, errExportAudioUnknown) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": exportAudioUnknownMessage})
			return
		}
		if errors.Is(werr, errExportColorUnknown) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": exportColorUnknownMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("export probe", werr)})
		return
	}

	var ec []media.ExportClipV2
	for i, cl := range clips {
		r := results[i]
		// 旋转 90/270 源：ffmpeg 解码已按显示朝向自动旋转，故用显示维度算 scale，避免竖屏被拉伸成横屏(issue)
		srcW, srcH := media.DisplayDims(r.width, r.height, r.rotation)
		// 优先使用 clip 自身记录的 frame_fps 换算帧号→秒（relink 后 source.Fps 可能变化）
		clipFps := clipEffectiveFPS(cl, sources[i].Fps, s.d.FPS)
		ec = append(ec, media.ExportClipV2{
			SrcPath: r.path, SrcW: srcW, SrcH: srcH, Color: r.color, LeadingFrameSec: r.leadingFrameSec,
			InSec:  timeline.FramesToSeconds(cl.InFrame, clipFps),
			OutSec: timeline.FramesToSeconds(cl.OutFrame, clipFps),
			TX:     cl.TX, TY: cl.TY, Scale: cl.Scale, Rotation: cl.Rotation,
			FitMode: cl.FitMode, FlipH: cl.FlipH, FlipV: cl.FlipV, HasAudio: r.hasAudio,
			Speed: cl.Speed, Volume: cl.Volume, Muted: cl.Muted,
			Brightness: cl.Brightness, Contrast: cl.Contrast, Saturation: cl.Saturation, Temperature: cl.Temperature, Tint: cl.Tint,
			FadeInSec: cl.FadeInSec, FadeOutSec: cl.FadeOutSec,
			Reverse: cl.Reverse, FreezeDurationSec: cl.FreezeDurationSec,
		})
	}

	// 加载项目所有关键帧并分配到对应片段 (L-20)。
	// 关键帧读取失败时拒绝导出，避免动画静默丢失后生成错误成片。
	clipKfs := make(map[int64][]media.ExportKeyframe)
	for _, kf := range snapshot.Keyframes {
		if !validateKeyframeValue(kf.Property, kf.Value) {
			continue
		}
		clipKfs[kf.ClipID] = append(clipKfs[kf.ClipID], media.ExportKeyframe{
			Property: kf.Property, TimeSec: kf.TimeSec, Value: kf.Value, Easing: kf.Easing,
		})
	}
	for i := range ec {
		if kfs, ok := clipKfs[clips[i].ID]; ok {
			ec[i].Keyframes = kfs
		}
	}

	params, _ := json.Marshal(map[string]any{
		"resolution": body.Resolution, "short_side": shortSide, "out_w": outW, "out_h": outH,
		"fps": fps, "bitrate": bitrate, "vcodec": vcodec,
	})
	s.exportFileMu.Lock()
	rec, err := s.d.Store.CreateExport(pid, "", string(params), "running")
	s.exportFileMu.Unlock()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	out := filepath.Join(s.d.DataDir, "export", strconv.FormatInt(rec.ID, 10)+".mp4")
	if err := ensureDir(filepath.Dir(out)); err != nil {
		s.finalizeSynchronousExportFailure(pid, rec.ID, "", "failed", ExportErrIO, err.Error(), 0)
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("create export dir", err)})
		return
	}
	cmdDir := filepath.Join(s.d.DataDir, "sendcmd", strconv.FormatInt(rec.ID, 10))
	opts := media.ExportOpts{OutW: outW, OutH: outH, Fps: fps, Bitrate: bitrate, VCodec: vcodec, Out: out, CmdDir: cmdDir}

	if err := media.GenerateSendcmdFiles(ec, cmdDir, fps); err != nil {
		log.Printf("export %d generate sendcmd files failed: %v", rec.ID, err)
		_ = os.RemoveAll(cmdDir)
		s.finalizeSynchronousExportFailure(pid, rec.ID, "", "failed", ExportErrIO, err.Error(), 0)
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("generate sendcmd files", err)})
		return
	}
	output, err := s.reserveExportOutput(rec.ID, pid)
	if err != nil {
		_ = os.RemoveAll(cmdDir)
		const conflict = "这个位置已有成片，请重新导出。已有文件已保留。"
		if errors.Is(err, os.ErrExist) {
			s.finalizeSynchronousExportFailure(pid, rec.ID, "", "failed", ExportErrIO, conflict, 0)
			c.JSON(http.StatusConflict, gin.H{"error": conflict})
		} else {
			s.finalizeSynchronousExportFailure(pid, rec.ID, "", "failed", ExportErrIO, err.Error(), 0)
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reserve export output", err)})
		}
		return
	}

	cancelCh := make(chan struct{})
	previous, active := s.activateExport(pid, rec.ID, cancelCh)
	if !active {
		output.release(false)
		_ = os.RemoveAll(cmdDir)
		s.finalizeExportState(pid, rec.ID, "", "cancelled", ExportErrCancelled, "导出已被较新任务替换", 0)
		c.JSON(http.StatusConflict, gin.H{"error": "导出已被较新任务替换", "export_id": rec.ID})
		return
	}
	if previous != 0 {
		s.cancelExportByID(previous, "auto")
	}

	// v3.8 P0-1: 修复 v3.7 P1-2 引入的回归——c.Request.Context() 在 handler
	// 返回（ServeHTTP 结束）时即被取消，会导致 goroutine 内 ffmpeg 立即被 SIGKILL。
	// v5.3: 改用 jobContext（父为 shutdownCtx），HTTP 返回不取消；优雅关闭时 BeginShutdown 取消。
	totalSec := media.ExportDurationSec(ec, fps)
	thisExportID := rec.ID
	startExportReady := make(chan struct{})
	s.goBackground(func() {
		<-startExportReady
		// v5.15 P-07: defer 清理 cancel map 条目，防止内存泄漏与 cancel 端点误命中已退出的 eid
		defer func() {
			s.exportMu.Lock()
			delete(s.exportCancelChs, thisExportID)
			delete(s.exportCmds, thisExportID)
			s.exportMu.Unlock()
		}()
		defer os.RemoveAll(cmdDir)
		keepOutput := false
		defer func() { output.release(keepOutput) }()
		finish := func(status, code, message string, progress float64) {
			// 和取消接口使用同一把锁。已经接受的取消优先于准备阶段晚到的失败。
			s.exportMu.Lock()
			if status == "failed" {
				select {
				case <-cancelCh:
					status, code, message = "cancelled", ExportErrCancelled, "导出已取消"
				default:
				}
			}
			delete(s.exportCancelChs, thisExportID)
			s.exportMu.Unlock()
			if s.finalizeExportState(pid, thisExportID, "", status, code, message, progress) {
				s.pubExportProgress(pid, thisExportID, status, progress, "", 0, code, friendlyExportErrMsg(code, message))
			}
		}
		defer func() {
			if r := recover(); r != nil {
				log.Printf("export %d panic: %v", thisExportID, r)
				raw := truncateErr(fmt.Sprintf("导出异常崩溃: %v", r), maxExportLastErrorLen)
				finish("failed", ExportErrPanic, raw, s.exportTaskProgress(pid, thisExportID))
			}
		}()
		// v5.3: 派生自 shutdownCtx，优雅关闭时取消以尽快结束 WaitBackground
		jobCtx, jobCancel := s.jobContext(60 * time.Minute)
		defer jobCancel()
		ctx, cancel := contextWithExportCancel(jobCtx, cancelCh)
		defer cancel()
		s.pubExportProgress(pid, thisExportID, "running", 0, "", 0, "", "")
		isCancelled := func() bool {
			select {
			case <-cancelCh:
				return true
			default:
				return false
			}
		}
		if requiresExportRevalidation {
			if revalidateErr := s.revalidateExportSources(ctx, sources, ec, body.AllowProxyFallback); revalidateErr != nil {
				log.Printf("export %d background source validation failed: %v", thisExportID, revalidateErr)
				if isCancelled() {
					prog := s.exportTaskProgress(pid, thisExportID)
					finish("cancelled", ExportErrCancelled, "导出已取消", prog)
					return
				}
				raw := truncateErr(revalidateErr.Error(), maxExportLastErrorLen)
				code, _ := classifyExportErr(revalidateErr, raw)
				prog := s.exportTaskProgress(pid, thisExportID)
				finish("failed", code, raw, prog)
				return
			}
		}
		needsReverse := slices.ContainsFunc(ec, func(clip media.ExportClipV2) bool {
			return clip.Reverse && clip.FreezeDurationSec == 0
		})
		var exportWorkDir string
		if requiresExportRevalidation || needsReverse {
			stageDir, stageCleanup, stageErr := s.stageExportSources(ctx, cancelCh, sources, ec, thisExportID)
			if stageErr != nil {
				log.Printf("export %d source staging failed: %v", thisExportID, stageErr)
				if isCancelled() || errors.Is(stageErr, context.Canceled) {
					prog := s.exportTaskProgress(pid, thisExportID)
					finish("cancelled", ExportErrCancelled, "导出已取消", prog)
					return
				}
				raw := truncateErr(stageErr.Error(), maxExportLastErrorLen)
				code, _ := classifyExportErr(stageErr, raw)
				prog := s.exportTaskProgress(pid, thisExportID)
				finish("failed", code, raw, prog)
				return
			}
			defer stageCleanup()
			exportWorkDir = stageDir
		}
		if s.d.ProbeFn == nil {
			if err := media.PrepareExportColors(ctx, s.d.FFprobe, ec); err != nil {
				if isCancelled() {
					finish("cancelled", ExportErrCancelled, "导出已取消", 0)
				} else {
					log.Printf("export %d color preparation failed (%T)", thisExportID, err)
					finish("failed", ExportErrProbe, exportColorUnknownMessage, 0)
				}
				return
			}
		}
		if err := s.checkExportSpace(media.ReverseExportTemporaryBytes(ec, opts)); err != nil {
			code, message := classifyExportErr(err, err.Error())
			finish("failed", code, message, 0)
			return
		}
		if err := media.PrepareReverseExport(ctx, s.d.FFmpegBin, s.d.FFprobe, ec, opts, exportWorkDir, s.checkExportSpace); err != nil {
			prog := s.exportTaskProgress(pid, thisExportID)
			if isCancelled() {
				finish("cancelled", ExportErrCancelled, "导出已取消", prog)
				return
			}
			log.Printf("export %d reverse preparation failed (%T)", thisExportID, err)
			code, message := classifyExportErr(err, err.Error())
			if code != ExportErrSpace {
				message = "倒放片段处理失败，请检查原视频和数据盘剩余空间后重试。"
			}
			finish("failed", code, message, prog)
			return
		}
		if _, active := s.updateActiveExportProgress(pid, thisExportID, 0, ""); active {
			s.pubExportProgress(pid, thisExportID, "running", 0, "", 0, "", "")
		}
		args := media.ExportArgsV2(ec, opts)
		args = append(args, "-progress", "pipe:1")
		// v5.15.1 P-07 对抗性修复：
		// 1) 用户取消后不得再 RunWithRetry（否则会重启 ffmpeg，取消形同失效）
		// 2) 取消终态 status 必须为 cancelled（非 failed），与前端橙色「导出已取消」UI 对齐
		// 3) 自动重试时持久化并推送 retry_count，供前端展示「第 N 次重试中…」
		var lastErrStr string
		attempt := 0
		// 取消感知 sleep：取消后立即返回，避免 1s/2s 退避拖慢取消响应
		cancelAwareSleep := func(d time.Duration) {
			timer := time.NewTimer(d)
			defer timer.Stop()
			select {
			case <-cancelCh:
			case <-timer.C:
			}
		}
		err := media.RunWithRetry(1+3, func() error {
			if isCancelled() {
				return context.Canceled
			}
			attempt++
			if attempt > 1 {
				// retry_count=attempt-1：第 2 次执行为第 1 次重试
				rc := attempt - 1
				if uerr := s.d.Store.UpdateExportRetryCount(thisExportID, rc); uerr != nil {
					log.Printf("export %d: UpdateExportRetryCount failed: %v", thisExportID, uerr)
				}
				// 内存同步 retry_count，供轮询立刻展示
				s.mu.Lock()
				if cur := s.exports[pid]; cur != nil && cur.ExportID == thisExportID {
					cur.RetryCount = rc
				}
				s.mu.Unlock()
			}
			rc := 0
			if attempt > 1 {
				rc = attempt - 1
			}
			s.pubExportProgress(pid, thisExportID, "running", s.exportTaskProgress(pid, thisExportID), "", rc, "", "")
			retryErr := s.runExport(ctx, pid, thisExportID, args, totalSec, cancelCh)
			if retryErr != nil {
				lastErrStr = retryErr.Error()
			}
			return retryErr
		}, cancelAwareSleep)
		switch exportTerminalOutcome(err, isCancelled()) {
		case "cancelled":
			// cancelCh 关闭可能来自用户取消或 auto-cancel 顶替；具体 reason 已由 cancelExportByID 记录
			log.Printf("export %d cancelled (cancelCh closed)\nargs: %v", thisExportID, args)
			prog := s.exportTaskProgress(pid, thisExportID)
			finish("cancelled", ExportErrCancelled, "导出已取消", prog)
			return
		case "failed":
			log.Printf("export %d failed: %v\nargs: %v", thisExportID, err, args)
			code, msg := classifyExportErr(err, lastErrStr)
			// last_error 先保留完整内容用于分类，再由 finalize 统一脱敏；error_message 由 finalize 内 friendly 映射
			raw := truncateErr(lastErrStr, maxExportLastErrorLen)
			if raw == "" {
				raw = msg
			}
			prog := s.exportTaskProgress(pid, thisExportID)
			finish("failed", code, raw, prog)
			return
		default: // done：成片已成功，忽略晚到 cancel（EXP-P1-1）
			receipt, err := output.completion(pid)
			if err != nil {
				log.Printf("export %d: output could not be verified (%T)", thisExportID, err)
				finish("failed", ExportErrIO, "无法确认成片已经写入，请检查数据盘后重试。", 0)
				return
			}
			keepOutput = true
			if err := s.completeExport(output, thisExportID, receipt); err != nil {
				log.Printf("export %d: completion receipt could not be written (%T)", thisExportID, err)
				finish("failed", ExportErrRegistration, exportCompletionFailure, 0)
			}
		}
		// v5.10.1: 移除导出后自动触发清理（回归 P-06 "系统不自动删除任何文件"）
	})
	c.JSON(http.StatusAccepted, gin.H{"status": "running", "export_id": rec.ID})
	// 先提交 202 响应，再启动可能读取 NAS 的后台任务；Flush 让真实 HTTP 客户端先收到接受结果。
	c.Writer.Flush()
	close(startExportReady)
}

// cancelExportByID v5.15 P-07: 内部复用的按 eid 取消导出函数。
// 用于 export handler 的 auto-cancel 旧导出场景与 cancelExportHandler 端点共用核心逻辑。
// reason: "user"（用户点取消）| "auto"（新导出顶替旧导出）；写入结构化日志 reason= 字段（v5.16 P1-2）。
// 行为幂等：channel 已关闭时再次调用不会 panic，无活跃导出时返回 false。
// 返回值：true 表示成功发出取消信号；false 表示无活跃导出（map 中无此 eid 条目）。
//
// v5.19 P1-1 修复：close(ch) 移入 exportMu 锁内。
// 旧实现 close 在 Unlock() 之后执行，两个并发调用（auto-cancel + user cancel）
// 可能同时进入 select-default 分支并 close 同一 channel，触发 "close of closed channel" panic。
// 现将 close 整个收敛到锁内，因 close 不阻塞不会死锁；cmd 终止在锁外异步执行避免长时间持锁。
func (s *server) cancelExportByID(eid int64, reason string) bool {
	s.exportMu.Lock()
	ch, ok := s.exportCancelChs[eid]
	cmd := s.exportCmds[eid]
	if !ok || ch == nil {
		s.exportMu.Unlock()
		return false
	}
	// 幂等 close channel（select default 防止重复 close panic）
	// v5.19 P1-1: close 在锁内执行，消除并发双 close race
	select {
	case <-ch:
		// channel 已关闭，幂等返回 true
	default:
		close(ch)
	}
	s.exportMu.Unlock()
	// 终止 ffmpeg 进程：SIGTERM → 3s → SIGKILL（Windows 直接 Kill）
	if cmd != nil && cmd.Process != nil {
		go terminateFFmpegCmd(cmd)
	}
	if reason == "" {
		reason = "unknown"
	}
	log.Printf("export cancel: eid=%d reason=%s", eid, reason)
	return true
}

// terminateFFmpegCmd v5.15 P-07: 优雅终止 ffmpeg 进程。
// Unix: 先发送 SIGTERM，等待 3 秒，若仍存活则发送 SIGKILL 强制终止。
// Windows: 不支持 POSIX 信号，直接调用 Kill()（等价于 SIGKILL）。
// 所有错误仅记录日志，不影响后续流程（cmd.Wait 无论如何都会返回）。
func terminateFFmpegCmd(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" {
		// Windows 不支持 SIGTERM/SIGINT，直接 Kill（TerminateProcess）
		if err := cmd.Process.Kill(); err != nil {
			log.Printf("export cancel: windows Kill failed: %v", err)
		}
		return
	}
	// Unix: 先 SIGTERM 提示 ffmpeg 正常退出（刷新文件头等清理）
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		log.Printf("export cancel: SIGTERM failed: %v, trying Kill", err)
		_ = cmd.Process.Kill()
		return
	}
	// 等待 3 秒，若 ffmpeg 仍未退出则 SIGKILL 强制终止
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	<-timer.C
	if err := cmd.Process.Kill(); err != nil {
		// 进程可能已正常退出，Kill 返回 "process already finished" 等错误，仅 debug 日志
		log.Printf("export cancel: SIGKILL after 3s: %v (process may have exited cleanly)", err)
	}
}

// resolutionShortSide 把分辨率档位映射为输出短边像素（默认 1080）。
func resolutionShortSide(res string) int {
	switch strings.ToLower(res) {
	case "480p", "480":
		return 480
	case "720p", "720":
		return 720
	case "2k", "1440p", "1440":
		return 1440
	case "4k", "2160p", "2160":
		return 2160
	default:
		return 1080
	}
}

// allowedVideoCodecs 是导出接口允许的视频编码器白名单 (F4 安全)。
// 防止客户端传入任意 ffmpeg -c:v 字符串（如加载异常 bsf/codec 造成资源耗尽或服务异常）。
var allowedVideoCodecs = map[string]bool{
	"h264_qsv": true,
	"hevc_qsv": true,
	"libx264":  true,
	"libx265":  true,
	"mpeg4":    true,
	"vp9":      true,
	"av1":      true,
}

// bitrateRe 校验导出码率格式：纯数字（单位 bps）或数字 + k/K/M/m 后缀（单位 kbps/Mbps）(F4 安全)。
var bitrateRe = regexp.MustCompile(`^\d{1,9}[kKmM]?$`)

// validBitrate 校验码率表示并按 bps 比较上下限。
func validBitrate(s string, minBits, maxBits int64) bool {
	if !bitrateRe.MatchString(s) {
		return false
	}
	suffix := s[len(s)-1]
	multiplier := int64(1)
	switch suffix {
	case 'k', 'K':
		multiplier = 1000
	case 'm', 'M':
		multiplier = 1000000
	}
	if multiplier > 1 {
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	bits := n * multiplier
	return err == nil && bits >= minBits && bits <= maxBits
}

func defaultBitrate(shortSide int) string {
	switch {
	case shortSide >= 2160:
		return "35000k"
	case shortSide >= 1080:
		return "8000k"
	default:
		return "4000k"
	}
}

// outputDims 由宽高比(如 "9:16")与短边像素计算输出宽高（均取偶数）。
func outputDims(aspect string, shortSide int) (int, int) {
	a, b := 16.0, 9.0
	if parts := strings.SplitN(aspect, ":", 2); len(parts) == 2 {
		if x, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err == nil && x > 0 {
			a = x
		}
		if y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil && y > 0 {
			b = y
		}
	}
	hi, lo := a, b
	if b > a {
		hi, lo = b, a
	}
	even := func(n int) int {
		if n%2 != 0 {
			n++
		}
		return n
	}
	short := even(shortSide)
	long := even(int(math.Round(float64(short) * hi / lo)))
	if a >= b { // 横屏：宽为长边
		return long, short
	}
	return short, long // 竖屏：高为长边
}

// effectiveFPS 返回用于帧↔秒换算的 fps：优先源真实 fps(四舍五入取整)，无效时回退默认。
// 帧号(in_frame/out_frame)按此 fps 存取，导出按秒裁剪，故创建与导出须用同一 fps 才能往返一致。
func effectiveFPS(srcFps float64, fallback int) int {
	if srcFps >= 1 {
		return int(math.Round(srcFps))
	}
	return fallback
}

// aiPlanClipMeta 返回 AI 计划使用的片段时间轴元数据。
// split 的 at_sec 在生成校验和 apply 阶段都按播放时间解释；speed<=0 与 apply 保持一致回退为 1。
func aiPlanClipMeta(cl store.Clip, fallbackFPS int) llm.ClipMeta {
	fps := effectiveFPS(float64(cl.FrameFPS), fallbackFPS)
	meta := llm.ClipMeta{
		ID: cl.ID, FrameLength: cl.OutFrame - cl.InFrame, FrameFPS: fps,
		Speed: cl.Speed, FreezeDurationSec: cl.FreezeDurationSec,
	}
	meta.DurationSec = meta.PlaybackDurationSec()
	return meta
}

// clipEffectiveFPS 优先使用 clip 自身记录的 frame_fps，回退到 source fps。
// 与前端 timelineMath::fpsOfClip 逻辑一致，保证 relink 后前后端换算一致。
func clipEffectiveFPS(cl store.Clip, srcFps float64, fallback int) int {
	if cl.FrameFPS >= 1 {
		return cl.FrameFPS
	}
	return effectiveFPS(srcFps, fallback)
}

func (s *server) listExportsHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (P1-3)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	list, err := s.d.Store.ListExports(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	root, err := openExportRoot(s.d.DataDir)
	if err == nil {
		defer root.Close()
	}
	for i := range list {
		if exportMayNeedRegistration(&list[i]) {
			if finalized := s.reconcileExportResult(root, pid, list[i].ID); finalized != nil {
				list[i] = *finalized
			}
		}
	}
	type exportListing struct {
		store.Export
		UnregisteredFile bool   `json:"unregistered_file,omitempty"`
		FileIssue        string `json:"file_issue,omitempty"`
	}
	items := make([]exportListing, len(list))
	exportsByID := make(map[int64]*store.Export, len(list))
	for i := range list {
		exportsByID[list[i].ID] = &list[i]
	}
	deletions, err := s.d.Store.ListExportDeletions(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("list export deletions", err)})
		return
	}
	verifiedManual := make(map[int64]bool, len(deletions))
	for i, deletion := range deletions {
		deletions[i] = s.currentExportDeletion(root, exportsByID[deletion.ExportID], deletion)
		verifiedManual[deletion.ExportID] = deletions[i].RelativePath != ""
	}
	for i := range list {
		row := &list[i]
		row.LastError = sanitizeClientError(row.LastError)
		items[i].Export = *row
		if row.Status == "done" && row.File != "" {
			if verifiedManual[row.ID] {
				continue // The receipt above already verified this file version.
			}
			file, _, issue := openRegisteredExport(root, row)
			items[i].FileIssue = issue
			if file != nil {
				file.Close()
			}
		} else if root != nil {
			inspection := inspectUnregisteredExport(root, row)
			items[i].UnregisteredFile = inspection.outcome == ""
			if inspection.reason == exportFileChanged {
				items[i].FileIssue = exportFileChanged
			}
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"exports": items, "deletions": deletions})
}

// exportBelongsToUser 校验 export 是否属于当前用户的某个项目。
// 当前为单用户系统，所有项目均属于唯一登录用户；此校验确保 export 的 project_id 有效，
// 并为未来多用户场景预留归属校验入口 (B17)。
// 使用 GetProject 单行查询替代 ListProjects 全表扫描 (P2-4)。
func (s *server) exportBelongsToUser(eid int64) (*store.Export, bool) {
	e, err := s.d.Store.GetExport(eid)
	if err != nil || e == nil {
		return nil, false
	}
	if _, err := s.d.Store.GetProject(e.ProjectID); err != nil {
		return nil, false
	}
	return e, true
}

// projectBelongsToUser 校验项目是否属于当前登录用户（单用户系统等价于项目存在）(M-安全)。
// 参照 exportBelongsToUser 模式，为 AI 建议 handler 提供归属校验入口，防越权操作他人项目。
func (s *server) projectBelongsToUser(pid int64) (*store.Project, bool) {
	p, err := s.d.Store.GetProject(pid)
	if err != nil || p == nil {
		return nil, false
	}
	return p, true
}

// cancelExportHandler v5.15 P-07: POST /api/exports/:eid/cancel 取消运行中的导出。
// 流程：
//  1. 校验 export 归属当前用户（防越权取消他人导出）
//  2. 查找 exportCancelChs map 中的 cancelCh；不存在返回 409 (no export in progress)
//  3. 幂等 close channel（已关闭则直接返回 200）
//  4. 异步调用 terminateFFmpegCmd 终止 ffmpeg 进程（SIGTERM → 3s → SIGKILL）
//  5. goroutine 检测到 cancelCh 信号后通过 finalizeExportState 写入 cancelled 终态
//  6. 文件清理由 goroutine defer 自动完成（与现有失败逻辑一致）
//
// 并发安全：cancelExportByID 内部加 exportMu 锁保护 map 读写；
// ExportID guard 保证 cancel 后旧 goroutine 退出不会覆盖新启动的导出状态。
func (s *server) cancelExportHandler(c *gin.Context) {
	eid := pathIDFromParam(c, "eid")
	// 校验 export 归属当前用户（防越权）
	if _, ok := s.exportBelongsToUser(eid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "export not found"})
		return
	}
	if !s.cancelExportByID(eid, "user") {
		// map 中无此 eid 条目：无活跃导出可取消
		c.JSON(http.StatusConflict, gin.H{"error": "no export in progress", "export_id": eid})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "export_id": eid, "status": "cancelled"})
}

func (s *server) exportStatus(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防止枚举他人导出进度
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.mu.Lock()
	st := s.exports[pid]
	var snapshot *expState
	if st != nil {
		// JSON 序列化在锁外执行；复制快照避免后台重试/进度更新与响应编码竞争。
		copy := *st
		snapshot = &copy
	}
	s.mu.Unlock()
	if snapshot == nil {
		// v5.15 P-07: 内存无活跃导出时，从 DB 查询最近一条终态记录返回。
		// 服务重启或前端刷新后，内存 map 已空，但 DB 仍保留上次导出结果。
		// 这样前端刷新页面后仍能看到上次导出的最终状态（done/failed/cancelled），不会回到 idle。
		// running 状态已被 RecoverStaleStatus 标记为 failed+interrupted，DB 中无 running 记录。
		last, err := s.d.Store.GetLastExport(pid)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("load export status", err)})
			return
		}
		if last == nil {
			c.JSON(http.StatusOK, gin.H{"status": "idle"})
			return
		}
		if exportMayNeedRegistration(last) {
			if completed := s.retryExportResult(pid, last.ID); completed != nil {
				last = completed
			}
		}
		// 将 DB 记录转换为 expState 响应（含 error_code/error_message/retry_count/export_id/progress）
		c.JSON(http.StatusOK, expStateFromExport(last))
		return
	}
	if exportMayNeedRegistration(&store.Export{File: snapshot.File, Status: snapshot.Status, ErrorCode: snapshot.ErrorCode}) {
		if completed := s.retryExportResult(pid, snapshot.ExportID); completed != nil {
			result := expStateFromExport(completed)
			snapshot = &result
		}
	}
	snapshot.ProjectID = pid
	snapshot.LastError = sanitizeClientError(snapshot.LastError)
	snapshot.ErrorMessage = friendlyExportErrMsg(snapshot.ErrorCode, snapshot.LastError)
	c.JSON(http.StatusOK, snapshot)
}

// expStateFromExport v5.15 P-07: 将 DB Export 记录转换为 expState 响应（用于从 DB 恢复终态）。
// 包含 error_code → 友好中文文案映射（与 classifyExportErr 的 message 一致）。
func expStateFromExport(e *store.Export) expState {
	lastError := sanitizeClientError(e.LastError)
	file := e.File
	if e.Status == "done" && file != "" {
		file = exportPlaybackURL(e.ID)
	}
	st := expState{
		ProjectID:    e.ProjectID,
		Status:       e.Status,
		File:         file,
		Progress:     e.Progress,
		ExportID:     e.ID,
		RetryCount:   e.RetryCount,
		ErrorCode:    e.ErrorCode,
		ErrorMessage: friendlyExportErrMsg(e.ErrorCode, lastError),
		LastError:    lastError,
	}
	return st
}

// friendlyExportErrMsg v5.15 P-07: 将 error_code 映射为中文友好文案。
// 若 error_code 为空或未知，回退到 lastError 脱敏详情（截断 200 字符）。
func friendlyExportErrMsg(code, lastError string) string {
	switch code {
	case ExportErrCancelled:
		return "导出已取消"
	case ExportErrTimeout:
		return "导出超时（超过60分钟）"
	case ExportErrOOM:
		return "内存不足，请尝试降低分辨率或关闭其他应用"
	case ExportErrCodec:
		return "编码参数错误，请尝试更换编码器"
	case ExportErrIO:
		return "磁盘空间不足或无写入权限"
	case ExportErrSpace:
		return exportSpaceMessage
	case ExportErrProbe:
		if lastError == exportAudioUnknownMessage || lastError == exportColorUnknownMessage {
			return lastError
		}
		return "源文件损坏或格式不支持"
	case ExportErrPanic:
		return "导出过程异常崩溃"
	case ExportErrInterrupted:
		return "程序异常中断，请重新导出"
	case ExportErrRegistration:
		return exportCompletionFailure
	case ExportErrProxyConsent:
		return exportProxyConsentMessage
	case ExportErrSourceChanged:
		return exportSourceChangedMessage
	case ExportErrUnknown, "":
		if lastError == "" {
			return ""
		}
		return truncateErr(sanitizeClientError(lastError), 200)
	}
	return sanitizeClientError(lastError)
}

// activateExport 发布状态前注册取消通道，较早准备完成的请求也不能接管较新的任务。
func (s *server) activateExport(pid, eid int64, cancelCh chan struct{}) (previous int64, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.exports[pid]; cur != nil {
		if cur.ExportID >= eid {
			return 0, false
		}
		if cur.Status == "running" {
			previous = cur.ExportID
		}
	}
	s.exportMu.Lock()
	s.exportCancelChs[eid] = cancelCh
	s.exportMu.Unlock()
	s.exports[pid] = &expState{Status: "running", ExportID: eid, Preparing: true}
	return previous, true
}

type exportFinalization struct {
	state       expState
	finishedAt  string
	synchronous bool
}

func (s *server) finalizeExportState(pid, id int64, file, status, errorCode, message string, progress float64) bool {
	return s.finalizeExport(pid, id, file, status, errorCode, message, progress, false)
}

// 同步准备失败发生在新导出接管项目状态之前，不应盖掉仍在运行的旧任务。
func (s *server) finalizeSynchronousExportFailure(pid, id int64, file, status, errorCode, message string, progress float64) {
	s.finalizeExport(pid, id, file, status, errorCode, message, progress, true)
}

func (s *server) finalizeExport(pid, id int64, file, status, errorCode, message string, progress float64, synchronous bool) bool {
	message = truncateErr(sanitizeClientError(message), maxExportLastErrorLen)
	result := exportFinalization{
		state: expState{
			ProjectID: pid, ExportID: id, File: file, Status: status, Progress: progress,
			ErrorCode: errorCode, ErrorMessage: friendlyExportErrMsg(errorCode, message), LastError: message,
		},
		finishedAt:  time.Now().UTC().Format(time.RFC3339),
		synchronous: synchronous,
	}
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	updated, err := s.persistExportResult(result)
	if err != nil && (status == "cancelled" || status == "failed") {
		if s.pendingExportResults == nil {
			s.pendingExportResults = make(map[int64]exportFinalization)
		}
		s.pendingExportResults[id] = result
	}
	return updated
}

func (s *server) persistExportResult(result exportFinalization) (bool, error) {
	state := result.state
	updated, err := s.d.Store.FinishRunningExport(state.ProjectID, state.ExportID, state.File, state.Status,
		state.ErrorCode, state.LastError, result.finishedAt, state.Progress)
	if err != nil {
		log.Printf("export %d: terminal database write deferred (%T)", state.ExportID, err)
	}
	if err != nil || !updated {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.exports[state.ProjectID]
	if current == nil || current.ExportID == state.ExportID ||
		(!result.synchronous && current.ExportID == 0) ||
		(result.synchronous && current.Status != "running" && current.ExportID < state.ExportID) {
		if current != nil && current.ExportID == state.ExportID {
			state.RetryCount = current.RetryCount
		}
		s.exports[state.ProjectID] = &state
	}
	return true, nil
}

func (s *server) retryExportResult(projectID, id int64) *store.Export {
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	root, err := openExportRoot(s.d.DataDir)
	if err == nil {
		defer root.Close()
	}
	return s.reconcileExportResult(root, projectID, id)
}

// 调用方持有 exportFileMu。成功成片优先于进程退出前尚未写入的错误。
func (s *server) reconcileExportResult(root *os.Root, projectID, id int64) *store.Export {
	if root != nil {
		if completed := s.replayCompletedExport(root, id, projectID); completed != nil {
			delete(s.pendingExportResults, id)
			return completed
		}
	}
	result, ok := s.pendingExportResults[id]
	if !ok || result.state.ProjectID != projectID {
		return nil
	}
	updated, err := s.persistExportResult(result)
	if err != nil {
		return nil
	}
	delete(s.pendingExportResults, id)
	row, err := s.d.Store.GetExport(id)
	if err != nil || row == nil || row.ProjectID != projectID {
		return nil
	}
	if updated {
		s.pubExportProgress(projectID, id, row.Status, row.Progress, "", row.RetryCount,
			row.ErrorCode, friendlyExportErrMsg(row.ErrorCode, row.LastError))
	}
	return row
}

// exportTaskProgress 只读取请求任务自己的进度，旧任务可用已持久化的值收尾。
func (s *server) exportTaskProgress(pid, eid int64) float64 {
	s.mu.Lock()
	st := s.exports[pid]
	if st != nil && st.ExportID == eid {
		progress := st.Progress
		s.mu.Unlock()
		return progress
	}
	s.mu.Unlock()
	if e, err := s.d.Store.GetExport(eid); err == nil && e != nil && e.ProjectID == pid {
		return e.Progress
	}
	return 0
}

func (s *server) updateActiveExportProgress(pid, eid int64, progress float64, eta string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.exports[pid]
	if cur == nil || cur.ExportID != eid || cur.Status != "running" || progress < cur.Progress {
		return 0, false
	}
	cur.Progress = progress
	cur.ETA = eta
	cur.Preparing = false
	return cur.RetryCount, true
}

// runExport v5.21 TC-3: RunWithRetry 闭包内调用的导出执行入口。
// 优先使用 Deps.RunExportFn（测试 mock 注入点），nil 时回退到 runFFmpegWithProgress。
// 抽离此 helper 是为了让端到端测试能注入会失败 N 次后成功的 mock，验证 retry_count 真实递增路径。
func (s *server) runExport(ctx context.Context, pid, eid int64, args []string, totalSec float64, cancelCh chan struct{}) error {
	if s.d.RunExportFn != nil {
		return s.d.RunExportFn(ctx, pid, eid, args, totalSec, cancelCh)
	}
	return s.runFFmpegWithProgress(ctx, pid, eid, args, totalSec, cancelCh)
}

// runFFmpegWithProgress 启动 ffmpeg 子进程并通过 stdout 解析 progress 事件。
// v5.15 P-07: 新增 eid（export_id）与 cancelCh 参数：
//   - eid 用于将运行中的 *exec.Cmd 注册到 s.exportCmds map，供 cancel 端点查找并发送信号
//   - eid 用于 progress 节流持久化（每5%或每10s写一次 DB exports.progress 字段）
//   - cancelCh 用于在 ffmpeg 主循环中快速检测用户取消（避免 stdout 阻塞读取导致响应延迟）
func (s *server) runFFmpegWithProgress(ctx context.Context, pid, eid int64, args []string, totalSec float64, cancelCh chan struct{}) error {
	cmd := exec.CommandContext(ctx, s.d.FFmpegBin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}
	// stderr 保留给 RunWithRetry 的错误信息（CombinedOutput 已弃用，改用 Stderr）
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg start: %w", err)
	}
	// v5.15 P-07: 注册 cmd 到 exportCmds map，供 cancel 端点查找并发送 SIGTERM/SIGKILL。
	// 注册需在 Start 成功后立即完成，避免 cancel 端点先于注册到达导致 cmd 为 nil。
	s.exportMu.Lock()
	s.exportCmds[eid] = cmd
	s.exportMu.Unlock()
	// v5.15 P-07: progress 节流持久化——每5%或每10s写一次 DB，避免高频写库（ffmpeg 每0.5s输出一次进度）。
	// 崩溃恢复时前端可见最后进度；正常完成时由 finalizeExportState 写入终态 progress=1.0。
	var lastPersistedProgress float64
	lastPersistAt := time.Now()
	persistProgress := func(p float64, eta string, retryCount int) {
		if p-lastPersistedProgress < 0.05 && time.Since(lastPersistAt) < 10*time.Second {
			return
		}
		if err := s.d.Store.UpdateExportProgress(eid, p); err != nil {
			log.Printf("export %d: UpdateExportProgress failed: %v", eid, err)
		}
		lastPersistedProgress = p
		lastPersistAt = time.Now()
		s.pubExportProgress(pid, eid, "running", p, eta, retryCount, "", "")
	}
	// 解析 -progress 输出：每秒一组 key=value，最后一行 progress=continue/end
	scanner := bufio.NewScanner(stdout)
	var processedSec, speed float64
	for scanner.Scan() {
		// 取消后停止发布进度，同时让当前读取者排空 stdout 后再 Wait。
		select {
		case <-cancelCh:
			continue
		default:
		}
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "out_time_us="):
			us, _ := strconv.ParseInt(strings.TrimPrefix(line, "out_time_us="), 10, 64)
			processedSec = float64(us) / 1e6
		case strings.HasPrefix(line, "speed="):
			v := strings.TrimSuffix(strings.TrimPrefix(line, "speed="), "x")
			speed, _ = strconv.ParseFloat(v, 64)
		case strings.HasPrefix(line, "progress="):
			// 每组进度输出结束，更新 expState
			if totalSec > 0 && processedSec > 0 {
				p := processedSec / totalSec
				if p > 0.99 {
					p = 0.99
				}
				eta := ""
				if speed > 0 && processedSec < totalSec {
					remaining := (totalSec - processedSec) / speed
					secs := int(remaining)
					if secs < 60 {
						eta = "约 " + strconv.Itoa(secs) + " 秒"
					} else {
						eta = "约 " + strconv.Itoa(secs/60) + " 分 " + strconv.Itoa(secs%60) + " 秒"
					}
				}
				if retryCount, active := s.updateActiveExportProgress(pid, eid, p, eta); active {
					persistProgress(p, eta, retryCount)
				}
			}
		}
	}
	// v4.2 E3: 检查 scanner 错误（如 bufio.ErrTooLong），否则可能 pipe 未排空导致 cmd.Wait 失败或 ffmpeg SIGPIPE
	if err := scanner.Err(); err != nil {
		log.Printf("export: progress scanner error pid=%d eid=%d: %v", pid, eid, err)
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg failed: %v\n%s", err, stderr.String())
	}
	return nil
}

func (s *server) serveFile(c *gin.Context) {
	rel := filepath.Clean(c.Param("path"))
	// 路由通配符 *path 返回的值带前导斜杠（如 "/proxy/1.mp4"），filepath.Join 当第二参数是绝对路径时会
	// 忽略第一参数，导致 abs = "/proxy/1.mp4" 而非 "/app/data/proxy/1.mp4"，代理视频预览 404 黑屏。
	// 统一剥离前导斜杠，使 Join 正确拼接到 DataDir 下 (P0 真机测试修复)。
	rel = strings.TrimPrefix(rel, string(filepath.Separator))
	// 防路径穿越：确保清理后的路径不以 .. 开头或包含 .. 段
	if strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	// 按路径前缀分发归属校验 (P1-1)：
	// 按规范化后实际读取的路径分发，并统一 OS 路径分隔符。
	// export/<id>.mp4 使用固定导出 ID，其他媒体按所属素材校验。
	relSlash := filepath.ToSlash(rel)
	segs := strings.SplitN(relSlash, "/", 3)
	category := strings.ToLower(segs[0])
	if category == "uploads" || category == "import-tasks" || category == "export-staging" || strings.HasPrefix(category, ".import-") {
		// 上传原件和暂存产物不走通用文件路由。
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if category == "export" {
		if len(segs) != 2 {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		s.serveExportFile(c, segs[1])
		return
	}
	// resolvedAbs 表示最终读盘的绝对路径，默认按 dataDir/<rel> 拼接（向后兼容未转移场景）。
	// 对 proxy/strip/waveform 三类，若 DB 中 source 已记录转移后的路径，则使用 DB 路径 (v5.12.1 P0-1 修复)。
	resolvedAbs := filepath.Join(s.d.DataDir, rel)
	if len(segs) >= 2 {
		switch category {
		case "proxy", "strip", "frames", "waveform":
			// segs[1] 可能是 "<sid>.mp4" / "<sid>.json" / "<sid>_480.mp4"（480p 代理）/ "<sid>"（目录），
			// 取第一个 '.' 或 '_' 前的部分作为 sid 解析（_480 后缀需剥离，否则 ParseInt 失败导致归属校验被静默绕过）。
			sidStr := segs[1]
			if dot := strings.IndexAny(sidStr, "._"); dot >= 0 {
				sidStr = sidStr[:dot]
			}
			sid, err := strconv.ParseInt(sidStr, 10, 64)
			if err != nil {
				// 文件名非数字：归属校验无法执行，直接拒绝 (P2-1)
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return
			}
			src, err := s.d.Store.GetSource(sid)
			if err != nil || src == nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
				return
			}
			if _, ok := s.projectBelongsToUser(src.ProjectID); !ok {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return
			}
			// v5.12.1 P0-1 修复：转移后的文件路径从 DB 读取，避免 serveFile 硬编码 DataDir 导致 404。
			// 仅当 DB 中有对应路径时才覆盖 resolvedAbs；DB 路径为空时保持 dataDir/<rel> 兜底（新建未转移的源）。
			switch category {
			case "proxy":
				// proxy/<sid>.mp4 → src.ProxyPath；proxy/<sid>_480.mp4 → src.Proxy480
				if strings.HasSuffix(segs[1], "_480.mp4") && src.Proxy480 != "" {
					resolvedAbs = src.Proxy480
				} else if src.ProxyPath != "" && !strings.HasSuffix(segs[1], "_480.mp4") {
					resolvedAbs = src.ProxyPath
				}
			case "strip":
				// strip/<sid>/<filename> → src.StripDir + base(filename)
				// segs[2] 是 <filename>（如 "strip_001.jpg"）；StripDir 是目录路径
				if src.StripDir != "" && len(segs) >= 3 {
					resolvedAbs = filepath.Join(src.StripDir, filepath.Base(segs[2]))
				}
			case "waveform":
				// waveform/<sid>.json → src.WaveformPath
				if src.WaveformPath != "" {
					resolvedAbs = src.WaveformPath
				}
			}
		}
	}
	// 二次校验：解析后的绝对路径必须在 DataDir 或 ExternalStorageDirs 下 (v5.12.1 P0-1 修复)。
	// v5.12 前仅校验 DataDir，导致转移后的文件（位于 HDD）被拒绝 → 404。
	// v5.12.1 升级为 pathInAllowedDirs，同时校验 DataDir 与 ExternalStorageDirs。
	if !s.pathInAllowedDirs(resolvedAbs) {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	c.File(resolvedAbs)
}

func exportPlaybackURL(id int64) string {
	return fmt.Sprintf("/files/export/%d.mp4", id)
}

func exportStoredFilename(file string) (string, bool) {
	name, ok := strings.CutPrefix(file, "/files/export/")
	if runtime.GOOS == "windows" && strings.ContainsRune(name, ':') {
		return "", false
	}
	return name, ok && filepath.IsLocal(name) && !strings.ContainsAny(name, `/\`) && strings.EqualFold(filepath.Ext(name), ".mp4")
}

func openExportRoot(dataDir string) (*os.Root, error) {
	data, err := os.OpenRoot(filepath.Clean(dataDir))
	if err != nil {
		return nil, err
	}
	defer data.Close()
	return walkTransferSubroot(data, "export", false)
}

// reserveExportOutput prevents an old numeric filename from being reused by a new export.
func (s *server) reserveExportOutput(id, projectID int64) (*reservedExportOutput, error) {
	playback := exportPlaybackURL(id)
	if exists, err := s.d.Store.ExportFileReferencedExcept(playback, id); err != nil {
		return nil, err
	} else if exists {
		return nil, os.ErrExist
	}
	parent, err := openExportRoot(s.d.DataDir)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{exportCompletionName(id), exportCompletionPendingName(id)} {
		if _, err := parent.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			parent.Close()
			if err == nil {
				err = os.ErrExist
			}
			return nil, err
		}
	}
	name := filepath.Base(playback)
	file, err := parent.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		parent.Close()
		return nil, err
	}
	reserved, err := file.Stat()
	if err != nil {
		file.Close()
		parent.Close()
		return nil, err
	}
	output := &reservedExportOutput{parent: parent, file: file, name: name, info: reserved, store: s.d.Store}
	if confirmedCleanupSupported {
		owner := rand.Text()
		writeOwner := s.writeExportOwner
		if writeOwner == nil {
			writeOwner = writeStagingOwnerAt
		}
		if err := writeOwner(parent, name, exportReservationKind(projectID, owner), name, reserved); err != nil {
			log.Printf("export %d: optional file attribute unavailable (%T)", id, err)
		} else {
			set, err := s.d.Store.SetExportOutputOwner(id, projectID, owner)
			if err != nil || !set {
				output.release(false)
				return nil, errors.Join(errCleanupIdentity, err)
			}
		}
	}
	if err := errors.Join(file.Sync(), syncTransferDir(parent, ".")); err != nil {
		output.release(false)
		return nil, err
	}
	return output, nil
}

func (s *server) serveExportFile(c *gin.Context, requestName string) {
	id, err := strconv.ParseInt(strings.TrimSuffix(requestName, ".mp4"), 10, 64)
	if err != nil || id <= 0 || requestName != strconv.FormatInt(id, 10)+".mp4" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	row, ok := s.exportBelongsToUser(id)
	if !ok || row.Status != "done" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	parent, err := openExportRoot(s.d.DataDir)
	if err == nil {
		defer parent.Close()
	}
	file, expected, issue := openRegisteredExport(parent, row)
	if file == nil {
		status := http.StatusForbidden
		if issue == exportFileAbsent {
			status = http.StatusNotFound
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(status, gin.H{"error": exportFileChangedMessage})
		return
	}
	defer file.Close()
	c.Header("Cache-Control", "private, no-cache")
	http.ServeContent(c.Writer, c.Request, filepath.Base(row.File), expected.ModTime(), file)
}

// resolveExistingPrefix 解析路径中真实存在的父目录(跟随符号链接)，
// 对尚不存在的末端文件仅追加，用于路径归属校验的纵深防御：
// 若 media_root 内存在指向目录外的软链接，EvalSymlinks 会展开真实路径，
// 使越界路径在归属校验时失败(对抗 review-v3.0 F3：pathAllowed 原仅用 filepath.Abs 不解析软链接，可被软链接穿越)。
func resolveExistingPrefix(p string) string {
	p = filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	dir := filepath.Dir(p)
	if dir == p {
		return p
	}
	return filepath.Join(resolveExistingPrefix(dir), filepath.Base(p))
}

// isPathWithinDir 检查 fileAbs 是否在 dataAbs 目录内 (P2-2)。
// 必须用 dataAbs + 分隔符前缀匹配，否则 DataDir=/app/data 会匹配 /app/dataevil/x.mp4。
// 提取为独立纯函数便于测试边界逻辑。
// review-v3.0 F3：增加符号链接解析，避免 media_root 内软链接指向目录外导致越界(P0 纵深防御)。
func isPathWithinDir(fileAbs, dataAbs string) bool {
	dataReal, err := filepath.EvalSymlinks(dataAbs)
	if err != nil {
		dataReal = filepath.Clean(dataAbs)
	}
	fileReal := resolveExistingPrefix(fileAbs)
	return fileReal == dataReal || strings.HasPrefix(fileReal, dataReal+string(filepath.Separator))
}

// pathInDataDir 判断路径是否落在 DataDir 内（纵深防御：DB 中 strip/waveform/proxy 被污染时拒绝读盘）(v4.8)。
// DataDir 未配置时返回 true（兼容未注入 DataDir 的单测）；生产环境 main 始终注入 DataDir。
// v5.12.1 P0 修复：转移后的文件位于 ExternalStorageDirs 时也允许读取，但 pathInDataDir 保持原语义
// （仅校验 DataDir）；新增 pathInAllowedDirs 同时校验 DataDir 与 ExternalStorageDirs。
// 调用方应优先使用 pathInAllowedDirs，pathInDataDir 仅保留用于不涉及转移文件的场景（如 exportCheckHandler）。
func (s *server) pathInDataDir(p string) bool {
	if s.d.DataDir == "" || p == "" {
		return true
	}
	dataAbs, err := filepath.Abs(s.d.DataDir)
	if err != nil {
		return false
	}
	fileAbs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	return isPathWithinDir(fileAbs, dataAbs)
}

// pathInAllowedDirs 判断路径是否落在 DataDir 或 ExternalStorageDirs 之内 (v5.12.1 P0 修复)。
// 用于 serveFile/stripHandler/waveformHandler 读取转移后文件的场景：
//   - 转移前：文件在 DataDir 内（如 dataDir/proxy/1.mp4）→ pathInDataDir 返回 true
//   - 转移后：文件在 ExternalStorageDirs 内（如 /mnt/hdd/proxy/1.mp4）→ 需 pathInAllowedDirs 校验
//
// 空字符串路径返回 true（兼容无路径场景）；空 DataDir 且空 ExternalStorageDirs 返回 true（兼容单测）。
// 任意一个允许目录校验通过即返回 true；全部失败返回 false。
// v5.13 P2-2: method 改为委托 helpers.go 中的 pathInAllowedDirs 纯函数，消除重复实现。
func (s *server) pathInAllowedDirs(p string) bool {
	return pathInAllowedDirs(p, s.d.DataDir, s.d.ExternalStorageDirs)
}

// pathID 从路由 :id 参数解析项目 ID (P2-8)。
// ParseInt 错误时不阻塞（返回 0 让下游归属校验兜底），但记录日志便于排查
// "source not found" / "project not found" 类错误是否因 id 非数字导致。
func pathID(c *gin.Context) int64 {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil && c.Param("id") != "" {
		log.Printf("pathID: invalid id param %q: %v", c.Param("id"), err)
	}
	return id
}

func (s *server) pathAllowed(p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	// review-v3.0 F3：解析符号链接，避免 media_root 内软链接指向目录外导致越界读取。
	abs = resolveExistingPrefix(abs)
	if s.isStagedUploadPath(abs) || isInternalMediaStagingPath(s.resolvedDataRoot(), abs) || s.isUnpublishedImportProxy(abs) {
		return false
	}
	if s.isExportBrowseDir(filepath.Dir(abs)) && s.hideUnregisteredExport(filepath.Base(abs)) {
		return false
	}
	for _, root := range s.d.MediaRoots {
		rabs, _ := filepath.Abs(root)
		rReal, err := filepath.EvalSymlinks(rabs)
		if err != nil {
			rReal = filepath.Clean(rabs)
		}
		if rel, err := filepath.Rel(rReal, abs); err == nil && !startsWithDotDot(rel) {
			return true
		}
	}
	return false
}

func (s *server) exportCheckHandler(c *gin.Context) {
	pid := pathID(c)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	clips, err := s.d.Store.ListClips(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "load clips failed"})
		return
	}
	allSources, err := s.d.Store.ListSources(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "load sources failed"})
		return
	}
	srcMap := make(map[int64]*store.Source, len(allSources))
	for i := range allSources {
		srcMap[allSources[i].ID] = &allSources[i]
	}
	missing := 0
	fallbackProxy := 0
	type exportCheckSource struct {
		rawReady   bool
		proxyReady bool
	}
	checkCache := make(map[int64]exportCheckSource, len(srcMap))
	for _, cl := range clips {
		src, ok := srcMap[cl.SourceID]
		if !ok {
			missing++
			continue
		}
		// P1-BE-3 (v5.9): 空 Path 直接计 missing，与 export handler 行为对齐（export 对空 Path 直接 400，不尝试 proxy 回退）
		if src.Path == "" {
			missing++
			continue
		}
		check, cached := checkCache[src.ID]
		if !cached {
			// v5.12.2 P1 修复：pathInDataDir → pathInAllowedDirs（与 exportHandler probe / frameHandler 对齐）。
			// src.Path 是用户原始文件，可能位于 media_root 而非 DataDir，不强制校验。
			if s.exportRawPathAllowed(src.Path) {
				if info, statErr := os.Stat(src.Path); statErr == nil && info.Mode().IsRegular() {
					check.rawReady = matchesExportPreflight(src, info)
				}
			}
			if !check.rawReady && src.ProxyPath != "" && s.pathInAllowedDirs(src.ProxyPath) {
				if info, perr := os.Stat(src.ProxyPath); perr == nil && info.Mode().IsRegular() {
					check.proxyReady = true
				}
			}
			checkCache[src.ID] = check
		}
		if check.rawReady {
			continue
		}
		if check.proxyReady {
			fallbackProxy++
			continue
		}
		missing++
	}
	c.JSON(http.StatusOK, gin.H{
		"missing":        missing,
		"fallback_proxy": fallbackProxy,
		"ok":             missing == 0,
	})
}

func (s *server) mediaRootsHandler(c *gin.Context) {
	roots := make([]map[string]string, 0, len(s.d.MediaRoots))
	for _, r := range s.d.MediaRoots {
		abs, err := filepath.Abs(r)
		if err != nil {
			abs = r
		}
		name := filepath.Base(abs)
		if name == "." || name == "" {
			name = abs
		}
		roots = append(roots, map[string]string{"name": name, "path": abs})
	}
	c.JSON(http.StatusOK, gin.H{"roots": roots})
}

func (s *server) browseHandler(c *gin.Context) {
	path := c.Query("path")
	if !s.pathAllowed(path) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not allowed"})
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		// v4.5 P1-SEC-1: 不回传 OS 错误（可能含绝对路径）
		log.Printf("browseHandler: ReadDir %q: %v", path, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not readable"})
		return
	}
	var out []map[string]any
	abs, _ := filepath.Abs(path)
	resolved := resolveExistingPrefix(abs)
	dataRoot := s.resolvedDataRoot()
	isExportDir := s.isExportBrowseDir(resolved)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		name := e.Name()
		full := filepath.Join(path, name)
		real := filepath.Join(resolved, name)
		if e.Type()&os.ModeSymlink != 0 {
			real = resolveExistingPrefix(real)
		}
		if isInternalMediaStagingPath(dataRoot, real) || s.isStagedUploadPath(real) || s.isUnpublishedMediaFile(info) ||
			s.isUnpublishedImportProxy(real) || (isExportDir && s.hideUnregisteredExport(name)) {
			continue
		}
		// v2.8 切片93 O-19: mod_time 用于前端按日期排序（Unix 秒，int64）
		modTime := info.ModTime().Unix()
		if e.IsDir() {
			out = append(out, map[string]any{"name": name, "path": full, "is_dir": true, "mod_time": modTime})
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		// 视频格式白名单与前端 SourceBrowser isVideo 正则一致
		switch ext {
		case ".mp4", ".mov", ".avi", ".mkv", ".webm", ".m4v", ".flv", ".wmv", ".ts", ".mts", ".3gp":
			out = append(out, map[string]any{"name": name, "path": full, "is_dir": false, "size": info.Size(), "mod_time": modTime})
		}
	}
	c.JSON(http.StatusOK, gin.H{"entries": out})
}

// previewFileHandler 预览未导入的文件（复用 pathAllowed 校验防路径穿越）。
// c.File 支持 Range 请求，video 标签可拖动 seek。
func (s *server) previewFileHandler(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path required"})
		return
	}
	if !s.pathAllowed(path) {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	c.File(path)
}

// fileFrameHandler 从未导入文件提取第 1 秒的缩略图帧。
// 缓存到 dataDir/file_frames/<hash>.jpg 避免重复提取。
func (s *server) fileFrameHandler(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path required"})
		return
	}
	if !s.pathAllowed(path) {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	h, err := media.QuickHash(path)
	if err != nil || h == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "hash failed"})
		return
	}
	dir := filepath.Join(s.d.DataDir, "file_frames")
	if err := ensureDir(dir); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("create file_frames dir", err)})
		return
	}
	fpath := filepath.Join(dir, h+".jpg")
	if _, err := os.Stat(fpath); os.IsNotExist(err) {
		// 探测时长，短视频用中点而非第 1 秒避免 seek 越界
		atSec := 1.0
		pctx, pcancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		duration, perr := media.ProbeDuration(pctx, s.d.FFprobe, path)
		pcancel()
		if perr == nil && duration > 0 && duration < 1 {
			atSec = duration / 2
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		temp, err := os.CreateTemp(dir, ".frame-*.jpg")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
			return
		}
		tempPath := temp.Name()
		defer os.Remove(tempPath)
		if err := temp.Close(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
			return
		}
		if err := media.Run(ctx, s.d.FFmpegBin, media.FrameArgs(path, tempPath, atSec)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
			return
		}
		info, err := os.Stat(tempPath)
		if err != nil || info.Size() == 0 || os.Rename(tempPath, fpath) != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
			return
		}
	}
	c.File(fpath)
}

func (s *server) frameHandler(c *gin.Context) {
	pid := pathID(c)
	// v4.7: 与 strip 对齐，先做项目归属校验
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	sid := pathIDFromParam(c, "sid")
	secStr := c.Query("sec")
	if secStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing sec param"})
		return
	}
	// 检查 ParseFloat 错误，避免非法 sec=abc 静默回退到第 0 秒提取错误帧 (P2-6)
	sec, perr := strconv.ParseFloat(secStr, 64)
	if perr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid sec param"})
		return
	}
	// 拒绝负数 sec，防止抽取到不存在的时间点 (P2)
	if sec < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sec must be >= 0"})
		return
	}
	src, err := s.d.Store.GetSource(sid)
	// 校验 source 存在且属于当前项目，防止跨项目越权访问 (B18)
	if err != nil || src == nil || src.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
		return
	}
	if src.Status != "ready" || src.ProxyPath == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "source not ready"})
		return
	}
	// v5.12.2 P0 修复：proxy 转移到 ExternalStorageDirs 后需用 pathInAllowedDirs 校验
	// （与 stripHandler L2120 / waveformHandler L2145 / serveFile L1744 对齐）。
	if !s.pathInAllowedDirs(src.ProxyPath) {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	// 上限校验：sec 超过源时长时拒绝，避免 ffmpeg seek 到源末尾产生空帧或异常 (P2-4)
	if src.DurationSec > 0 && sec > src.DurationSec {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sec exceeds source duration"})
		return
	}
	dir := filepath.Join(s.d.DataDir, "frames", strconv.FormatInt(sid, 10))
	if err := ensureDir(dir); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("create frames dir", err)})
		return
	}
	fpath := filepath.Join(dir, strconv.FormatFloat(sec, 'f', -1, 64)+".jpg")
	if _, err := os.Stat(fpath); os.IsNotExist(err) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		defer cancel()
		if err := media.Run(ctx, s.d.FFmpegBin, media.FrameArgs(src.ProxyPath, fpath, sec)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "frame extraction failed"})
			return
		}
	}
	c.File(fpath)
}

func (s *server) stripHandler(c *gin.Context) {
	pid := pathID(c)
	// v4.6: 与 frame/waveform 对齐，先做项目归属校验
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	sid := pathIDFromParam(c, "sid")
	n := strings.TrimPrefix(c.Param("n"), "/")
	src, err := s.d.Store.GetSource(sid)
	// P1-3 v3.7: GetSource 出错返回 500（而非静默 404），便于排查 DB 异常
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("strip get source", err)})
		return
	}
	if src == nil || src.ProjectID != pid || src.StripDir == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "strips not available"})
		return
	}
	abs := filepath.Join(src.StripDir, filepath.Base(n))
	// v5.12.1 P0-2 修复：strip 文件转移后位于 ExternalStorageDirs，校验升级为 pathInAllowedDirs。
	// v4.8 原仅校验 DataDir，导致转移后的 StripDir 指向 HDD 时返回 403。
	if !s.pathInAllowedDirs(abs) {
		c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
		return
	}
	c.File(abs)
}

// waveformHandler 返回源音频波形 JSON 数据 (L-19)。
// 无波形文件时返回空数组，前端据此判断是否显示波形。
func (s *server) waveformHandler(c *gin.Context) {
	pid := pathID(c)
	// v4.7: 与 strip/frame 对齐，先做项目归属校验
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	sid := pathIDFromParam(c, "sid")
	src, err := s.d.Store.GetSource(sid)
	// 校验 source 存在且属于当前项目，防止跨项目越权访问 (B18)
	if err != nil || src == nil || src.ProjectID != pid || src.WaveformPath == "" {
		c.JSON(200, gin.H{"data": []float32{}, "buckets": 0})
		return
	}
	// v5.12.1 P0-4 修复：waveform 文件转移后位于 ExternalStorageDirs，校验升级为 pathInAllowedDirs。
	// v4.8 原仅校验 DataDir，导致转移后的 WaveformPath 指向 HDD 时静默返回空数据（前端误以为无波形）。
	if !s.pathInAllowedDirs(src.WaveformPath) {
		c.JSON(200, gin.H{"data": []float32{}, "buckets": 0})
		return
	}
	data, err := os.ReadFile(src.WaveformPath)
	if err != nil {
		c.JSON(200, gin.H{"data": []float32{}, "buckets": 0})
		return
	}
	c.Data(200, "application/json", data)
}

// relinkHandler 将源指向新路径，校验新文件规格与原源匹配后更新 (F-07)。
// 匹配规则：hash 相同直接通过；否则要求分辨率严格相等、帧率/时长在 5% 容差内。
// 匹配失败返回 409；跨项目访问返回 404；新路径不在 MediaRoots 下返回 400。
func (s *server) relinkHandler(c *gin.Context) {
	pid := pathID(c)
	sid := pathIDFromParam(c, "sid")
	// 校验项目归属当前用户
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	// 续期会话锁，与 uploadSourceHandler/importBatchHandler 保持一致
	s.refreshSessionLock(c, pid)
	src, err := s.d.Store.GetSource(sid)
	if err != nil || src == nil || src.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
		return
	}
	var body struct {
		NewPath string `json:"new_path"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.NewPath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "new_path required"})
		return
	}
	if !s.pathAllowed(body.NewPath) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not under media_roots"})
		return
	}
	// 先建立受控快照，再用快照完成探测和 hash；原始 NAS 路径只保留在 source.Path。
	input, prepErr := s.openImportInput(body.NewPath)
	if prepErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("relink input", prepErr)})
		return
	}
	inputPath, hash, contentHash, cleanup, prepErr := s.snapshotImportInputFromHandle(input)
	if prepErr != nil {
		if errors.Is(prepErr, errStagingBusy) {
			c.JSON(http.StatusConflict, gin.H{"error": stagingBusyMessage, "code": stagingBusyCode})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("relink input", prepErr)})
		return
	}
	defer func() { cleanup() }()
	// 探测新文件元数据
	probeFn := s.d.ProbeFn
	if probeFn == nil {
		probeFn = media.ProbeImportMetadata
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	meta, err := probeFn(ctx, s.d.FFprobe, inputPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("probe", err)})
		return
	}
	// 构建规格并匹配判定（D1 v3.4: 新增 Codec 字段，防止 h264→hevc 同规格误匹配后 proxy 错误复用）
	oldSpec := relinkSpecFromSource(src)
	newSpec := relink.Spec{
		Hash:        contentHash,
		Codec:       meta.Codec,
		Width:       meta.Width,
		Height:      meta.Height,
		Fps:         meta.Fps,
		DurationSec: meta.PlayableDuration(),
	}
	if !relink.Match(oldSpec, newSpec, 0.05) {
		c.JSON(http.StatusConflict, gin.H{"error": "new file does not match source spec"})
		return
	}
	// 匹配通过：更新源路径+元数据；代理需重生成时先置 pending，完成后由任务置 ready。
	// D1 (v3.4): hash 不匹配（不同文件，即使规格匹配）必须强制重新生成 proxy，
	// 否则会复用基于旧源生成的代理 → 预览与源不符（hash 不匹配即内容不同，proxy 必失效）。
	// hash 完全相同（同一文件，仅路径变化）则保留 proxy。
	s.importLifecycleMu.Lock()
	defer s.importLifecycleMu.Unlock()
	// 与删除入口保持同一锁顺序：先生命周期锁，再 relinkMu。
	// 否则删除等待重链任务，而重链请求持有 relinkMu 等待生命周期锁时会形成环路。
	s.relinkMu.Lock()
	defer s.relinkMu.Unlock()
	// 请求前的规格探测可能与另一条重链并发；锁内重新读取 source，确保旧任务已生成的
	// 版本化产物也会进入本次清理集合，避免 orphan proxy/strip/waveform。
	latest, latestErr := s.d.Store.GetSource(sid)
	if latestErr != nil || latest == nil || latest.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "source not found"})
		return
	}
	src = latest
	// 探测完成后另一条重链可能已经更新了源规格；锁内重新匹配，避免过期快照覆盖最新源。
	if !relink.Match(relinkSpecFromSource(src), newSpec, 0.05) {
		c.JSON(http.StatusConflict, gin.H{"error": "new file does not match latest source spec"})
		return
	}
	forceRegenProxy := src.ContentHash == "" || src.ContentHash != contentHash
	proxy720 := src.ProxyPath
	proxy480 := src.Proxy480
	stripDir := src.StripDir
	waveformPath := src.WaveformPath
	oldArtifacts := []string{src.ProxyPath, src.Proxy480, src.StripDir, src.WaveformPath}
	if forceRegenProxy {
		proxy720 = ""
		proxy480 = ""
		stripDir = ""
		waveformPath = ""
	}
	// 重生成期间不再把 source 标成 ready，避免 UI/导出在代理尚未落盘时抢先消费。
	proxyMissing := proxy720 == "" || forceRegenProxy
	if !proxyMissing {
		if _, statErr := os.Stat(proxy720); statErr != nil {
			proxyMissing = true
		}
	}
	status := "ready"
	if proxyMissing {
		status = "pending"
	}
	sm := store.SourceMeta{
		QuickHash:        hash,
		ContentHash:      contentHash,
		Codec:            meta.Codec,
		Width:            meta.Width,
		Height:           meta.Height,
		Fps:              meta.Fps,
		Rotation:         meta.Rotation,
		IsHDR:            meta.IsHDR,
		HasAudio:         &meta.HasAudio,
		DurationSec:      meta.PlayableDuration(),
		InputDurationSec: meta.ProcessingDuration(),
		Bitrate:          meta.Bitrate,
		FrameCount:       meta.FrameCount,
		FileSize:         meta.FileSize,
		FileModTimeNS:    input.modTime.UnixNano(),
		OriginalLocation: input.originalLocation,
		Proxy720:         proxy720,
		Proxy480:         proxy480,
		StripDir:         stripDir,
		Status:           status,
		WaveformPath:     waveformPath,
	}
	relinkSourceFn := s.d.RelinkSourceFn
	if relinkSourceFn == nil {
		relinkSourceFn = s.d.Store.RelinkSource
	}
	if err := relinkSourceFn(sid, body.NewPath, sm); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if forceRegenProxy {
		// 只有数据库成功指向新源后才清理旧产物；失败时旧 DB 与旧文件保持一致。
		s.removeUnreferencedRelinkArtifactsLocked(oldArtifacts)
	}
	// 代理文件缺失（或 D1 强制重生成）时异步重新生成（不阻塞响应）
	if proxyMissing {
		st, _ := s.d.Store.GetSource(sid)
		if st != nil {
			// 重链任务也统一写入 task.artifactRoot；最终发布再进入受管目录，
			// 这样进程崩溃后的启动扫描可以恢复清理，且不会覆盖共享旧资产。
			st.ProxyPath, st.Proxy480, st.StripDir, st.WaveformPath = "", "", "", ""
			expectedPath, expectedContentHash := st.Path, st.ContentHash
			queuedPath := inputPath
			queuedCleanup := cleanup
			cleanup = func() {}
			if scheduleErr := s.scheduleSourceImportWithCleanup(st, nil, queuedCleanup, func(task *importTask) {
				s.processImportWithContentHashTask(task, st, queuedPath, hash, contentHash, pid, &importCommitGuard{
					expectedPath: expectedPath, expectedContentHash: expectedContentHash,
				})
			}); scheduleErr != nil {
				log.Printf("relink: schedule import failed src=%d: %v", sid, scheduleErr)
			}
		}
	}
	s.logAction(c, pid, "relink", sid, mustJSON(map[string]any{"new_path": body.NewPath}))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// relinkSpecFromSource 将数据库源转换为重链匹配规格，确保锁外和锁内使用同一规则。
func relinkSpecFromSource(src *store.Source) relink.Spec {
	if src == nil {
		return relink.Spec{}
	}
	return relink.Spec{
		Hash:        src.ContentHash,
		Codec:       src.Codec,
		Width:       src.Width,
		Height:      src.Height,
		Fps:         src.Fps,
		DurationSec: src.DurationSec,
	}
}

// hasSharedRelinkArtifact 判断重链前的代理/条带/波形是否被其他 source 共享。
// 该检查发生在 RelinkSource 更新前，避免浅拷贝 source 在异步重生成时覆盖兄弟 source 的资产。
func (s *server) hasSharedRelinkArtifact(paths []string) bool {
	for _, path := range paths {
		if path == "" || !s.pathInAllowedDirs(path) {
			continue
		}
		refs, err := s.d.Store.CountSourcesByPath(path)
		if err != nil {
			// 查询失败时不复用稳定路径，宁可生成独立资产，避免潜在覆盖。
			log.Printf("relink: use versioned artifacts path=%s reason=reference_check_failed", path)
			return true
		}
		if refs > 1 {
			return true
		}
	}
	return false
}

// removeUnreferencedRelinkArtifacts 仅清理当前 source 已不再引用、且没有其他 source
// 共享的旧代理资产。DuplicateSourceToProject 为跨项目浅拷贝，多个 source 可能共享同一
// proxy/strip/waveform 路径；引用查询失败或路径不在允许目录时一律保守保留。
func (s *server) removeUnreferencedRelinkArtifacts(paths []string) {
	s.relinkMu.Lock()
	defer s.relinkMu.Unlock()
	s.removeUnreferencedRelinkArtifactsLocked(paths)
}

// removeUnreferencedRelinkArtifactsLocked 要求调用方已持有 relinkMu。
// 重链提交路径需要把数据库更新与旧产物清理放在同一临界区，避免与旧任务清理交叉。
func (s *server) removeUnreferencedRelinkArtifactsLocked(paths []string) {
	if s.d.Store == nil {
		return
	}
	candidates := make([]store.SourceCleanupPath, 0, len(paths))
	for _, path := range paths {
		if path != "" && s.pathInAllowedDirs(path) {
			candidates = append(candidates, store.SourceCleanupPath{Path: path})
		}
	}
	lease := s.d.Store.AcquireSourcePathWrite(candidates)
	defer lease.Release()
	for i := range candidates {
		// Relink 旧产物中只有已确认的受管条带目录允许递归处理。
		path := candidates[i].Path
		candidates[i].IsDir = filepath.Base(filepath.Dir(path)) == "strip"
	}
	bound := bindSourceCleanupPaths(candidates, s.d.DataDir, s.d.ExternalStorageDirs)
	if result := cleanupSourcePaths(s.d.Store, bound, s.d.DataDir, s.d.ExternalStorageDirs, nil); result.Pending || result.Protected {
		log.Printf("relink: old artifacts retained reason=%s", result.Reason)
	}
}

// saveUploadedFileAtomic 为每次上传创建独立的排他文件，并在关闭前完成流式复制。
// Source 建立前的失败只清理本次创建的临时文件，避免影响其他请求。
func saveUploadedFileAtomic(file io.ReadCloser, uploadDir, ext string) (path string, err error) {
	return saveUploadedFileAtomicWithOps(defaultUploadFileOps(), file, uploadDir, ext)
}

func defaultUploadFileOps() uploadFileOps {
	return uploadFileOps{
		open: func(file io.ReadCloser) (io.ReadCloser, error) {
			return file, nil
		},
		createTemp: func(dir, pattern string) (uploadTempFile, error) {
			return os.CreateTemp(dir, pattern)
		},
		copy:   io.Copy,
		remove: os.Remove,
	}
}

func normalizeUploadFileOps(ops uploadFileOps) uploadFileOps {
	defaults := defaultUploadFileOps()
	if ops.open == nil {
		ops.open = defaults.open
	}
	if ops.createTemp == nil {
		ops.createTemp = defaults.createTemp
	}
	if ops.copy == nil {
		ops.copy = defaults.copy
	}
	if ops.remove == nil {
		ops.remove = defaults.remove
	}
	return ops
}

func appendUploadError(primary error, context string, secondary error) error {
	if secondary == nil {
		return primary
	}
	wrapped := fmt.Errorf("%s: %w", context, secondary)
	if primary == nil {
		return wrapped
	}
	return errors.Join(primary, wrapped)
}

// saveUploadedFileAtomicWithOps 保存上传文件；ops 由 server 构造时固定，避免测试使用包级可变替换。
func saveUploadedFileAtomicWithOps(ops uploadFileOps, file io.ReadCloser, uploadDir, ext string) (path string, err error) {
	ops = normalizeUploadFileOps(ops)
	if file == nil {
		return "", errors.New("upload file unavailable")
	}
	src, err := ops.open(file)
	if err != nil {
		if src != nil {
			err = appendUploadError(err, "close upload source after open failure", src.Close())
		}
		return "", fmt.Errorf("open upload source: %w", err)
	}
	if src == nil {
		return "", errors.New("open upload source returned nil")
	}
	var dst uploadTempFile
	defer func() {
		if closeErr := src.Close(); closeErr != nil {
			err = appendUploadError(err, "close upload source", closeErr)
		}
		if dst != nil {
			if closeErr := dst.Close(); closeErr != nil {
				err = appendUploadError(err, "close upload destination", closeErr)
			}
		}
		if err != nil && path != "" {
			if removeErr := ops.remove(path); removeErr != nil {
				err = appendUploadError(err, "remove upload temporary file", removeErr)
			}
			path = ""
		}
	}()
	created, createErr := ops.createTemp(uploadDir, "source-*"+ext)
	if createErr != nil {
		if created != nil {
			createErr = appendUploadError(createErr, "close upload destination after create failure", created.Close())
		}
		return "", fmt.Errorf("create upload temporary file: %w", createErr)
	}
	dst = created
	if dst == nil {
		return "", errors.New("create upload temporary file returned nil")
	}
	path = dst.Name()
	limited := &io.LimitedReader{R: src, N: maxUploadSize + 1}
	if _, err = ops.copy(dst, limited); err != nil {
		err = fmt.Errorf("copy upload: %w", err)
		return path, err
	}
	if limited.N == 0 {
		return path, errUploadTooLarge
	}
	if err = dst.Sync(); err != nil {
		err = fmt.Errorf("sync upload: %w", err)
		return path, err
	}
	return path, nil
}

const maxUploadSize int64 = 2 << 30
const maxUploadRequest = maxUploadSize + 64<<10 // multipart 头及边界空间
const uploadTooLargeMessage = "文件过大，上传上限为 2 GB。"

var errUploadTooLarge = errors.New(uploadTooLargeMessage)

func uploadSizeExceeded(err error) bool {
	var maxBytes *http.MaxBytesError
	return errors.Is(err, errUploadTooLarge) || errors.As(err, &maxBytes)
}

func drainUploadForm(form *multipart.Reader, body io.Reader) error {
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			_, err = io.Copy(io.Discard, body)
			return err
		}
		if err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, part); err != nil {
			return err
		}
	}
}

// uploadSourceHandler 接收手机端上传的视频文件，保存后走完整导入流水线 (L-19)。
func (s *server) uploadSourceHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	if c.Request.ContentLength > maxUploadRequest {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": uploadTooLargeMessage})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadRequest)
	// v5.12 P-06: 配额写拒绝 — 上传新源前校验是否超配额
	if exceeded, qerr := s.checkQuotaExceeded(); qerr != nil {
		log.Printf("uploadSource: checkQuotaExceeded error: %v (conservatively allow)", qerr)
	} else if exceeded {
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "存储配额已超限，请手动清理或调整 storage_quota_gb 配置"})
		return
	}
	form, err := c.Request.MultipartReader()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请重新选择要上传的视频文件。"})
		return
	}
	var file *multipart.Part
	for {
		part, readErr := form.NextPart()
		if readErr != nil {
			if uploadSizeExceeded(readErr) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": uploadTooLargeMessage})
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请重新选择要上传的视频文件。"})
			}
			return
		}
		if part.FormName() == "file" && part.FileName() != "" {
			file = part
			break
		}
	}
	filename := filepath.Base(strings.ReplaceAll(file.FileName(), `\`, "/"))
	// 扩展名白名单
	ext := strings.ToLower(filepath.Ext(filename))
	if !uploadExtensionAllowed(ext) {
		c.JSON(400, gin.H{"error": "不支持该文件格式，请选择常见的视频文件。"})
		return
	}
	// 在上传目录流式写入带归属的暂存文件，完整接收后再登记和发布。
	s.uploadStagingMu.RLock()
	defer s.uploadStagingMu.RUnlock()
	uploadDir := filepath.Join(s.d.DataDir, "uploads")
	uploadRoot, err := openUploadRoot(s.d.DataDir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "上传目录不可用。"})
		return
	}
	defer uploadRoot.Close()
	var owned os.FileInfo
	var stagingFile *os.File
	fileOps := uploadStagingFileOps(uploadRoot, s.uploadHandlerHooks.fileOps, ext, func(file *os.File, info os.FileInfo) {
		owned, stagingFile = info, file
		s.unpublishedMediaFiles.Store(file, info)
	})
	defer func() {
		if stagingFile != nil {
			s.unpublishedMediaFiles.Delete(stagingFile)
		}
	}()
	contentHash := sha256.New()
	savePath, saveErr := saveUploadedFileAtomicWithOps(fileOps, io.NopCloser(io.TeeReader(file, contentHash)), uploadDir, ext)
	if saveErr != nil {
		if uploadSizeExceeded(saveErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": uploadTooLargeMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("save upload", saveErr)})
		return
	}
	if err := drainUploadForm(form, c.Request.Body); err != nil {
		if removeErr := s.uploadHandlerHooks.fileOps.remove(savePath); removeErr != nil {
			log.Printf("upload: incomplete upload cleanup failed (%T)", removeErr)
		}
		if uploadSizeExceeded(err) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": uploadTooLargeMessage})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "上传中断，请重新上传。"})
		}
		return
	}
	// 走完整导入流水线；后台 staging 复制时一次计算 quick_hash 与完整 content_hash。
	input, inputErr := s.uploadHandlerHooks.openInput(savePath)
	if inputErr != nil {
		inputErr = appendUploadError(inputErr, "close upload input after open failure", input.close())
		cleanupErr := s.uploadHandlerHooks.fileOps.remove(savePath)
		inputErr = appendUploadError(inputErr, "remove upload after input open failure", cleanupErr)
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("open upload", inputErr)})
		return
	}
	displayName := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, filename)
	stagedName := filepath.Base(savePath)
	digest := hex.EncodeToString(contentHash.Sum(nil))
	s.importLifecycleMu.Lock()
	previous, err := s.reuseReceivedUpload(c.Request.Context(), uploadRoot, pid, stagedName, displayName, digest)
	if previous != nil || err != nil {
		s.importLifecycleMu.Unlock()
		err = appendUploadError(err, "close retry upload", input.close())
		removeUploadPublication(uploadRoot, stagedName, owned)
		if err != nil {
			if errors.Is(err, errAmbiguousUploadSource) {
				c.JSON(http.StatusConflict, gin.H{"error": "多条素材共用这个原片，请先在素材列表核对。原片已保留。"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("check previous upload", err)})
			return
		}
		c.JSON(http.StatusAccepted, previous)
		return
	}
	finalName := "source-" + rand.Text() + ext
	finalPath := filepath.Join(uploadDir, finalName)
	publication := uploadPublication{ProjectID: pid, FinalName: finalName, ContentHash: digest, Generation: 1, SourceKey: finalName}
	receipt, err := saveUploadPublication(uploadRoot, stagedName, publication)
	if err != nil {
		s.importLifecycleMu.Unlock()
		err = appendUploadError(err, "close upload input", input.close())
		err = appendUploadError(err, "remove upload before publication", s.uploadHandlerHooks.fileOps.remove(savePath))
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("save upload receipt", err)})
		return
	}
	keepReceipt := false
	defer func() {
		if !keepReceipt {
			removeUploadPublication(uploadRoot, uploadPublicationName(stagedName), receipt)
		}
	}()
	src, err := s.uploadHandlerHooks.createSource(pid, finalPath, displayName, digest)
	if err != nil {
		s.importLifecycleMu.Unlock()
		err = appendUploadError(err, "close upload input after source creation failure", input.close())
		err = appendUploadError(err, "remove upload after source creation failure", s.uploadHandlerHooks.fileOps.remove(savePath))
		c.JSON(500, gin.H{"error": logInternalError("create upload source", err)})
		return
	}
	published, err := publishUploadedFile(uploadRoot, stagedName, finalName, owned, input.openedFile())
	if err != nil {
		if published {
			keepReceipt = true
			err = appendUploadError(err, "mark upload source failed", s.uploadHandlerHooks.updateSource(src.ID, "failed"))
		} else {
			err = appendUploadError(err, "discard unpublished upload", s.d.Store.DiscardUnpublishedUpload(src.ID, pid, finalPath))
			err = appendUploadError(err, "remove temporary upload", s.uploadHandlerHooks.fileOps.remove(savePath))
		}
		s.importLifecycleMu.Unlock()
		err = appendUploadError(err, "close upload input after publication failure", input.close())
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("publish upload", err)})
		return
	}
	input.resolvedPath = filepath.Join(filepath.Dir(input.resolvedPath), finalName)
	input.originalLocation = store.SourceFileLocation(input.resolvedPath, input.identity)
	// Acknowledgement hands the upload to the import worker, including across restarts.
	keepReceipt = true
	scheduleErr := s.scheduleReceivedUpload(src, input, stagedName, receipt, publication)
	if scheduleErr != nil {
		scheduleErr = appendUploadError(scheduleErr, "close upload input after schedule failure", input.close())
		scheduleErr = appendUploadError(scheduleErr, "mark upload source failed", s.uploadHandlerHooks.updateSource(src.ID, "failed"))
		s.importLifecycleMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("schedule upload import", scheduleErr)})
		return
	}
	s.importLifecycleMu.Unlock()
	c.JSON(202, src)
}

func (s *server) wsProgressHandler(c *gin.Context) {
	pidStr := c.Query("project_id")
	pid, _ := strconv.ParseInt(pidStr, 10, 64)
	if pid == 0 {
		c.String(http.StatusBadRequest, "missing project_id")
		return
	}
	// Copy auth cookie to WS context
	tok, err := c.Cookie(cookieName)
	if err != nil || !s.d.Auth.ValidSession(tok) {
		c.String(http.StatusUnauthorized, "unauthorized")
		return
	}
	// 校验项目归属当前用户 (P1-4)，防越权订阅他人项目进度
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.String(http.StatusNotFound, "project not found")
		return
	}
	// 移除 InsecureSkipVerify，改用 OriginPatterns 进行来源校验 (B8)。
	// v1.5：OriginPatterns 从 CORSAllowedOrigins 派生；空切片时由库做默认同源校验（非 ["*"]）。
	// 公网部署需配置具体 Origin 列表（如 ["https://editor.example.com"]）。
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{OriginPatterns: s.wsOriginPatterns})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ch := s.d.WS.Subscribe(pid)
	defer s.d.WS.Unsubscribe(pid, ch)

	// 用 cancelable context 控制 goroutine 生命周期
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()

	// read 循环：检测客户端断开
	// v4.1 P2-SSE-1: defer recover 保护，极端网络异常时防止 goroutine 静默崩溃
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("SSE read loop panic: %v", r)
			}
			cancel()
		}()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if err := conn.Write(ctx, websocket.MessageText, msg); err != nil {
				return
			}
		}
	}
}

// pathIDFromParam 从指定路由参数解析 ID (P2-8)。同 pathID 错误处理策略。
func pathIDFromParam(c *gin.Context, name string) int64 {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil && c.Param(name) != "" {
		log.Printf("pathIDFromParam: invalid %s param %q: %v", name, c.Param(name), err)
	}
	return id
}

// ---------------------------------------------------------------------------
// Editing helpers

func toTClips(clips []store.Clip) []timeline.TClip {
	out := make([]timeline.TClip, len(clips))
	for i, c := range clips {
		out[i] = timeline.TClip{ID: c.ID, SourceID: c.SourceID, In: c.InFrame, Out: c.OutFrame,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted,
			Brightness: c.Brightness, Contrast: c.Contrast, Saturation: c.Saturation, Temperature: c.Temperature, Tint: c.Tint,
			FadeInSec: c.FadeInSec, FadeOutSec: c.FadeOutSec, Reverse: c.Reverse, FreezeDurationSec: c.FreezeDurationSec}
	}
	return out
}

func toClipInputs(tcs []timeline.TClip) []store.ClipInput {
	out := make([]store.ClipInput, len(tcs))
	for i, c := range tcs {
		out[i] = store.ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.In, OutFrame: c.Out,
			TX: c.TX, TY: c.TY, Scale: c.Scale, Rotation: c.Rotation, FitMode: c.FitMode, FlipH: c.FlipH, FlipV: c.FlipV, GroupID: c.GroupID, FrameFPS: c.FrameFPS,
			Speed: c.Speed, Volume: c.Volume, Muted: c.Muted,
			Brightness: c.Brightness, Contrast: c.Contrast, Saturation: c.Saturation, Temperature: c.Temperature, Tint: c.Tint,
			FadeInSec: c.FadeInSec, FadeOutSec: c.FadeOutSec, Reverse: c.Reverse, FreezeDurationSec: c.FreezeDurationSec}
	}
	return out
}

func clipsToInputs(clips []store.Clip) []store.ClipInput {
	out := make([]store.ClipInput, len(clips))
	for i, c := range clips {
		out[i] = store.ClipInput{
			ID:                c.ID,
			SourceID:          c.SourceID,
			InFrame:           c.InFrame,
			OutFrame:          c.OutFrame,
			TX:                c.TX,
			TY:                c.TY,
			Scale:             c.Scale,
			Rotation:          c.Rotation,
			FitMode:           c.FitMode,
			FlipH:             c.FlipH,
			FlipV:             c.FlipV,
			GroupID:           c.GroupID,
			FrameFPS:          c.FrameFPS,
			Speed:             c.Speed,
			Volume:            c.Volume,
			Muted:             c.Muted,
			Brightness:        c.Brightness,
			Contrast:          c.Contrast,
			Saturation:        c.Saturation,
			Temperature:       c.Temperature,
			Tint:              c.Tint,
			FadeInSec:         c.FadeInSec,
			FadeOutSec:        c.FadeOutSec,
			Reverse:           c.Reverse,
			FreezeDurationSec: c.FreezeDurationSec,
		}
	}
	return out
}

// errNoMatchingClips 是 batchDeleteClips 在锁内发现无匹配片段时返回的哨兵错误 (P1-2 v3.5)。
var errNoMatchingClips = errors.New("no matching clips found")

// errClipNotFound 是 transformHandler 在锁内未找到目标片段时返回的哨兵错误 (P1-3 v3.5)。
var errClipNotFound = errors.New("clip not found")

// editWithHistorySnapshot 同 editWithHistory，但额外返回编辑前的 clips 快照 (v4.4 P2-1)。
// 消除 6 个结构编辑 handler 在调用前单独 ListClips 获取 before 的冗余 DB 往返。
func (s *server) editWithHistorySnapshot(c *gin.Context, pid int64, fn func([]timeline.TClip) ([]timeline.TClip, error), tails ...store.ClipEditTail) (after, before []store.Clip, err error) {
	return s.editWithSplitsSnapshot(c, pid, func(clips []timeline.TClip, _ *timelineSplits) ([]timeline.TClip, error) {
		return fn(clips)
	}, tails...)
}

func (s *server) editWithSplitsSnapshot(c *gin.Context, pid int64, fn func([]timeline.TClip, *timelineSplits) ([]timeline.TClip, error), tails ...store.ClipEditTail) (after, before []store.Clip, err error) {

	// 入口处续期会话锁，防止长编辑操作期间 TTL 过期被他人抢占 (H-1)
	s.refreshSessionLock(c, pid)
	// F4-conc 并发安全：用 Store.mu 串行化「读 clips → 内存变换 → 事务写回」整段临界区，
	// 防止同项目并发两次编辑读到相同片段列表、各自变换后最后一次写覆盖前一次
	// （丢失更新 / 片段状态撕裂）。原仅 group_new/group_duplicate 在外层包裹 WithLock，
	// 其余编辑入口未串行化；此处集中到 editWithHistory 内部，使全部编辑入口获得一致语义。
	if err = s.withEditLock(c, pid, func() error {
		cs, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			return fmt.Errorf("%w: %w", errEditStorage, lerr)
		}
		before = cs // 捕获编辑前快照（锁内，比锁外读更一致）
		tcs := toTClips(cs)
		var splits timelineSplits
		result, ferr := fn(tcs, &splits)
		if ferr != nil {
			return ferr
		}
		ctx := context.Background()
		if c.Request != nil {
			ctx = c.Request.Context()
		}
		after, lerr = splits.save(ctx, s.d.Store, pid, result, tails...)
		if lerr != nil {
			return fmt.Errorf("%w: %w", errEditStorage, lerr)
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	return after, before, nil
}

func (s *server) editWithHistory(c *gin.Context, pid int64, fn func([]timeline.TClip) ([]timeline.TClip, error)) ([]store.Clip, error) {
	after, _, err := s.editWithHistorySnapshot(c, pid, fn)
	return after, err
}

// refreshSessionLock 从 cookie 取 token 续期会话锁，失败不阻塞主流程 (H-1)。
// locker 未配置或 cookie 缺失时静默跳过。
func (s *server) refreshSessionLock(c *gin.Context, pid int64) {
	if s.d.SessionLocker == nil {
		return
	}
	if cookie, err := c.Cookie(cookieName); err == nil && cookie != "" {
		s.d.SessionLocker.Refresh(pid, cookie)
	}
}

// logAction 记录用户编辑操作到 user_actions 表，失败不阻塞主操作 (L-07/L-05)。
// sessionID 存储 cookie token 的 SHA-256 哈希前 16 位（不可逆），避免数据库泄露导致会话劫持 (M-安全)。
// suggestedByAI 在该 session 已采纳 AI 建议时为 true，否则 false。
// 写入后失效模式缓存，并异步更新策略权重（fire-and-forget，失败仅记录日志）(L-05)。
func (s *server) logAction(c *gin.Context, projectID int64, actionType string, clipID int64, paramsJSON string) {
	s.logActionSnapshot(c, projectID, actionType, clipID, paramsJSON, "", "")
}

// logActionSnapshot 同 logAction，但附带结构操作前后 clips JSON 快照 (Task 4.1 Step 1)。
// before/after 为空串时等价于 logAction（参数操作）。
func (s *server) logActionSnapshot(c *gin.Context, projectID int64, actionType string, clipID int64, paramsJSON, before, after string) {
	// sessionID 存储 token 的 SHA-256 哈希前 16 位，仅用于关联，不可反查原 token (M-安全)
	// 若该 session 已采纳 AI 建议，标记 suggested_by_ai=true
	sessionID := ""
	suggestedByAI := false
	if cookie, err := c.Cookie(cookieName); err == nil && cookie != "" {
		h := sha256.Sum256([]byte(cookie))
		sessionID = hex.EncodeToString(h[:])[:16]
		if _, ok := s.aiSessions.Load(sessionID); ok {
			suggestedByAI = true
		}
	}
	if err := s.d.Store.LogAction(projectID, actionType, clipID, paramsJSON, sessionID, suggestedByAI, before, after); err != nil {
		log.Printf("log action %q failed: %v", actionType, err)
		return
	}
	// 失效模式缓存（user_actions 变更后模式画像需重算）(H-2)
	ai.InvalidatePatternCache(projectID)
	// 异步更新策略权重（不阻塞主流程）；计入 bgWG 以便优雅关闭等待 (L-05 / v5.2)
	s.goBackground(func() { s.updateWeightsForAction(projectID, actionType, paramsJSON) })
}

// clipsSnapshotJSON 将 clips 列表序列化为 JSON 字符串，失败返回空串 (Task 4.1 Step 1)。
func clipsSnapshotJSON(clips []store.Clip) string {
	b, err := json.Marshal(clips)
	if err != nil {
		return ""
	}
	return string(b)
}

// updateWeightsForAction 根据编辑操作类型映射到 5 维权重并异步更新 (L-05)。
// split → split；delete/batch_delete → delete；
// merge/duplicate/paste/speed/move/freeze/reverse/volume → keep (M-1 补全)；
// transform(含rotation) → rotate 或 zoom（根据 fields 判断）；transform 无 rotation/scale → keep。
// goroutine 顶部 recover 防 panic 崩溃进程 (L-7)。失败仅记录日志，不影响主流程。
// P2-7 修复：移除 "trim" case（trim handler 已被 V35 删除，不再触发 updateWeightsForAction）。
//   - 如未来恢复 trim handler，应在 case 中添加 "trim" → "split" 映射（trim 属结构调整，与 split 语义最近），
//     否则 trim 会命中 default 分支静默 no-op，导致策略权重不更新。
func (s *server) updateWeightsForAction(projectID int64, actionType, paramsJSON string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("updateWeightsForAction panic: %v", r)
		}
	}()
	delta := map[string]float64{"split": 0, "delete": 0, "keep": 0, "rotate": 0, "zoom": 0}
	switch actionType {
	case "split":
		delta["split"] = 1
	case "delete", "batch_delete":
		delta["delete"] = 1
	case "merge", "duplicate", "paste", "speed", "move", "freeze", "reverse", "volume":
		delta["keep"] = 1
	case "transform":
		// 解析 params 判断是 rotate 还是 zoom
		var p map[string]any
		if err := json.Unmarshal([]byte(paramsJSON), &p); err == nil {
			if _, ok := p["rotation"]; ok {
				delta["rotate"] = 1
			} else if _, ok := p["scale"]; ok {
				delta["zoom"] = 1
			} else {
				delta["keep"] = 1
			}
		} else {
			delta["keep"] = 1
		}
	default:
		// group_new/group_join/group_leave/group_delete/group_duplicate/group_move/group_dissolve/aspect/copy_attrs/replace/apply_ai_plan
		// 这些操作不影响策略权重，跳过
		return
	}
	if err := s.d.Store.UpdateStrategyWeights(projectID, delta); err != nil {
		log.Printf("update strategy weights for %q failed: %v", actionType, err)
	}
}

// mustJSON 把任意值序列化为 JSON 字符串，失败时返回空字符串 (L-07)。
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// parseActionTime 兼容解析 user_actions.created_at 时间字符串 (L-3)。
// modernc 驱动对 DATETIME 列直接 SELECT 返回 RFC3339 ("2006-01-02T15:04:05Z")，
// 但 MIN/MAX 聚合返回 SQLite 原生格式 ("2006-01-02 15:04:05")，需兼容两种。
func parseActionTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err == nil {
		return t, nil
	}
	// SQLite CURRENT_TIMESTAMP 原生格式
	return time.Parse("2006-01-02 15:04:05", s)
}

// ---------------------------------------------------------------------------
// Editing handlers

func (s *server) splitHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		ClipID int64 `json:"clip_id"`
		Offset int   `json:"offset"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	clips, before, err := s.editWithSplitsSnapshot(c, pid, func(tcs []timeline.TClip, splits *timelineSplits) ([]timeline.TClip, error) {
		index := slices.IndexFunc(tcs, func(clip timeline.TClip) bool { return clip.ID == body.ClipID })
		if index < 0 {
			return nil, errClipNotFound
		}
		fps, err := s.clipFrameFPS(tcs[index])
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errEditStorage, err)
		}
		return splits.apply(tcs, index, body.Offset, fps)
	})

	if err != nil {
		if !writeHistoryFenceError(c, err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": sanitizeClientError(err.Error())})
		}
		return
	}

	s.logActionSnapshot(c, pid, "split", body.ClipID, mustJSON(map[string]any{"offset": body.Offset}), clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) deleteHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.Delete(tcs, cid)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logActionSnapshot(c, pid, "delete", cid, "", clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

var previewNetworkSample = sync.OnceValue(func() []byte {
	payload := make([]byte, 512*1024)
	_, _ = rand.Read(payload)
	return payload
})

func (s *server) previewNetworkSampleHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-transform")
	c.Data(http.StatusOK, "application/octet-stream", previewNetworkSample())
}

// healthHandler 返回服务健康状态。
func (s *server) healthHandler(c *gin.Context) {
	dataDirectory := s.d.DataDirectory
	if c.Query("check_storage") == "1" && s.d.Auth != nil {
		if token, err := c.Cookie(cookieName); err == nil && s.d.Auth.ValidSession(token) {
			dataDirectory = CheckDataDirectory(s.d.DataDir)
			c.Header("Cache-Control", "no-store")
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "version": "v1.0.0-rc1", "encoder": s.d.Encoders.Export,
		"encoder_4k": s.d.Encoders.Export4K, "proxy_encoder": s.d.Encoders.Proxy,
		"data_directory": dataDirectory,
	})
}

// missingHandler 检测并标记项目内源文件缺失的源。
func (s *server) missingHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	srcs, err := s.d.Store.ListSources(pid)
	if err != nil {
		c.JSON(500, gin.H{"error": logInternalError("api", err)})
		return
	}
	// v4.3 BE-6: 并行 os.Stat（8 并发），100 个 source 从 ~1s 降到 ~125ms
	// 对抗性复审：用 map 收集结果后按 srcs 原顺序输出，保持 API 响应顺序确定性
	missingMap := make(map[int64]store.Source)
	var mu sync.Mutex
	g := new(errgroup.Group)
	g.SetLimit(8)
	for _, src := range srcs {
		g.Go(func() error {
			// 检测所有 IO 错误（不仅限文件不存在），包括权限不足等
			if _, err := os.Stat(src.Path); err != nil {
				mu.Lock()
				missingMap[src.ID] = src
				mu.Unlock()
			}
			return nil
		})
	}
	_ = g.Wait()
	// 按 srcs 原顺序收集，保持 API 响应顺序确定性
	var missing []store.Source
	var missingIDs []int64
	for _, src := range srcs {
		if _, ok := missingMap[src.ID]; ok {
			missing = append(missing, src)
			missingIDs = append(missingIDs, src.ID)
		}
	}
	// v4.2 P1-DB-3: 批量 UPDATE 替代 N+1 逐条写入
	if len(missingIDs) > 0 {
		s.d.Store.MarkSourcesMissingBatch(missingIDs)
	}
	c.JSON(200, gin.H{"missing": missing})
}

// storageHandler 返回磁盘剩余比例与孤儿源列表。
// P2-4 修复：FreeRatio 错误时记录日志并返回 free_ratio=-1 + low=false，避免 free=0 触发 LowSpace 误报低空间。
//   - free_ratio=-1 表示未知，前端 fmtPct(-1) 显示"未知"，避免 0.0% 误导用户
//
// P2-5 修复：阈值提取为常量 lowSpaceThreshold。
// P2-6 修复：project_id ParseInt 失败时记录日志便于排查；ParseInt 失败时跳过 orphans 查询，
//
//	仅返回 free_ratio/low，不进入 projectBelongsToUser 归属校验。
//
// v5.11: 响应新增 disk_alert_threshold_bytes / disk_free_low / disk_free_percent 三字段，
//
//	供前端 DiskAlertBanner 在 30s 健康检查轮询中读取（无需额外拉 /storage/details）。
func (s *server) storageHandler(c *gin.Context) {
	pidStr := c.Query("project_id")
	resp := gin.H{}
	ratio, ferr := diskstat.FreeRatio(s.d.DataDir)
	if ferr != nil {
		log.Printf("storageHandler FreeRatio error: %v", ferr)
		resp["free_ratio"] = -1
		resp["low"] = false
	} else {
		resp["free_ratio"] = ratio
		resp["low"] = ratio < lowSpaceThreshold
	}
	// v5.11: 磁盘空间告警字段（前端 DiskAlertBanner 据此渲染）
	resp["disk_alert_threshold_bytes"] = s.d.DiskAlertThresholdBytes
	resp["disk_free_low"] = diskstat.IsDiskFreeLow(s.d.DataDir, s.d.DiskAlertThresholdBytes)
	// disk_free_percent 复用 FreeRatio 结果（已 [0,1]），转换为百分比保留 2 位
	if ferr == nil && ratio >= 0 {
		pct := ratio * 100.0
		resp["disk_free_percent"] = float64(int(pct*100+0.5)) / 100.0
	} else {
		resp["disk_free_percent"] = 0
	}
	if pidStr != "" {
		pid, perr := strconv.ParseInt(pidStr, 10, 64)
		if perr != nil {
			log.Printf("storageHandler parse pid=%q error: %v", pidStr, perr)
		}
		if perr == nil {
			// 校验项目归属当前用户，防止枚举他人孤儿源元数据
			if _, ok := s.projectBelongsToUser(pid); !ok {
				c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
				return
			}
			orphans, receipts, err := s.d.Store.OrphansAndCleanupReceipts(pid)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("list orphan cleanup receipts", err)})
				return
			}
			if orphans == nil {
				orphans = []store.Source{}
			}
			resp["orphans"] = orphans
			resp["orphan_cleanup"] = receipts
			c.Header("Cache-Control", "no-store")
		}
	}
	c.JSON(200, resp)
}

// v5.10: 存储配额管理 — 分类统计详情 + 手动清理触发 + 自动清理钩子

// checkQuotaExceeded 校验 dataDir 当前占用是否超过配额 (v5.12 P-06)。
// 返回 (true, nil) 表示超配额，写操作应拒绝；(false, nil) 表示未超或配额禁用；
// (false, err) 表示查询失败，调用方应保守放行（避免 stats 故障阻断所有写入）。
//
// 设计：
//   - StorageQuotaBytes <= 0 时跳过校验（向后兼容，storage_quota_gb=0 默认禁用）
//   - 占用查询失败时返回 (false, err)：保守放行，避免 stats 故障阻断所有写入；
//     调用方记录日志即可。这与"读取失败不阻断写入"原则一致（与 IsDiskFreeLow 一致）。
//   - usage.Total >= StorageQuotaBytes 时视为超配额（含等号：已达上限即拒绝新写入）
//
// v5.12.1 P1-be-2 修复：添加 quotaCheckMu 互斥锁串行化配额校验，缩小 TOCTOU 窗口。
// 原实现无锁，并发写操作（如同时导入两个源）可能同时通过校验，导致双倍写入超配额。
// 加锁后并发检查串行化，但仍存在「检查通过→写入」间的窗口（无法完全消除，因为写入包含 ffmpeg 长耗时操作）。
// 完全消除 TOCTOU 需将检查+写入包裹在同一锁内，但会严重降低并发性能，与单用户 NAS 场景不匹配。
// 当前实现是「性能 vs 严格性」的合理取舍：极端情况下可能超配额一个文件，由后续 checkQuotaExceeded 拒绝后续写入。
func (s *server) checkQuotaExceeded() (bool, error) {
	if s.d.StorageQuotaBytes <= 0 {
		return false, nil // 配额未配置，跳过校验
	}
	s.quotaCheckMu.Lock()
	defer s.quotaCheckMu.Unlock()
	usage, err := diskstat.GetDataDirUsage(s.d.DataDir)
	if err != nil {
		// 查询失败时保守放行，避免 stats 故障阻断所有写入
		return false, err
	}
	if usage.Total >= s.d.StorageQuotaBytes {
		return true, nil
	}
	remaining := s.d.StorageQuotaBytes - usage.Total
	return s.quotaReservedBytes >= remaining, nil
}

// reserveStagingQuota 为一次 staging 复制预留源文件大小，防止并发任务都通过
// checkQuotaExceeded 后再同时写入 dataDir。预留只覆盖 staging 复制窗口，复制完成
// 或失败即释放；最终代理/导出写入仍需走各自的配额检查。
func (s *server) reserveStagingQuota(bytes int64) (func(), error) {
	if bytes <= 0 || s.d.StorageQuotaBytes <= 0 {
		return func() {}, nil
	}
	s.quotaCheckMu.Lock()
	defer s.quotaCheckMu.Unlock()
	usage, err := diskstat.GetDataDirUsage(s.d.DataDir)
	if err != nil {
		return nil, fmt.Errorf("reserve staging quota: %w", err)
	}
	if usage.Total >= s.d.StorageQuotaBytes {
		return nil, errQuotaReservationExceeded
	}
	remaining := s.d.StorageQuotaBytes - usage.Total
	if s.quotaReservedBytes >= remaining || bytes >= remaining-s.quotaReservedBytes {
		return nil, errQuotaReservationExceeded
	}
	s.quotaReservedBytes += bytes
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() {
			s.quotaCheckMu.Lock()
			if bytes >= s.quotaReservedBytes {
				s.quotaReservedBytes = 0
			} else {
				s.quotaReservedBytes -= bytes
			}
			s.quotaCheckMu.Unlock()
		})
	}, nil
}

// storageDetailsHandler 返回 dataDir 各分类占用详情与配额信息 (v5.10)。
// 前端 StoragePanel 据此渲染分类饼图、配额进度条与低空间告警。
// v5.11: 响应新增 disk_alert_threshold_bytes / disk_free_low / disk_free_percent 三字段，
// 供前端 DiskAlertBanner 判断是否显示告警 banner。
func (s *server) storageDetailsHandler(c *gin.Context) {
	usage, err := diskstat.GetDataDirUsage(s.d.DataDir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("storage details", err)})
		return
	}
	pendingTransfers, pendingErr := s.d.Store.PendingStorageTransfers()
	if pendingErr != nil {
		c.JSON(500, gin.H{"error": "读取存储恢复状态失败"})
		return
	}
	resp := gin.H{
		"transfer_recovery_pending": len(pendingTransfers),
		"total_bytes":               usage.Total,
		"free_bytes":                usage.Free,
		"disk_total_bytes":          usage.TotalDisk,
		"by_category":               usage.ByCategory,
		"count_by_category":         usage.CountByCat,
		"storage_quota_bytes":       s.d.StorageQuotaBytes,
		"min_free_bytes":            s.d.MinFreeBytes,
		"cleanup_threshold_bytes":   s.d.CleanupThresholdBytes,
		// v5.11: 磁盘空间告警字段（前端 DiskAlertBanner 据此渲染）
		"disk_alert_threshold_bytes": s.d.DiskAlertThresholdBytes,
		"disk_free_low":              diskstat.IsDiskFreeLow(s.d.DataDir, s.d.DiskAlertThresholdBytes),
		"disk_free_percent":          usage.DiskFreePercent,
	}
	// 紧急空间告警：剩余 < MinFreeBytes 时标记
	if s.d.MinFreeBytes > 0 && usage.Free < s.d.MinFreeBytes {
		resp["emergency"] = true
	}
	// 配额使用率（仅配额启用时返回）
	if s.d.StorageQuotaBytes > 0 {
		resp["quota_usage_ratio"] = float64(usage.Total) / float64(s.d.StorageQuotaBytes)
	}
	c.JSON(http.StatusOK, resp)
}

// storageCleanupHandler 手动触发 LRU 清理 (v5.10)。
// 请求体可选：{"target_gb": 50} — 清理到目标占用 GB；未指定则用配置的 cleanup_threshold。
// 同步执行（用户主动触发，等待结果返回），2 分钟超时兜底。
func (s *server) storageCleanupHandler(c *gin.Context) {
	var body struct {
		TargetGB *int64 `json:"target_gb"`
		Confirm  bool   `json:"confirm"`
	}
	if c.ShouldBindJSON(&body) != nil || !body.Confirm {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请确认永久清理无引用的文件"})
		return
	}

	cleanupThreshold := s.d.CleanupThresholdBytes
	if body.TargetGB != nil && *body.TargetGB > 0 {
		// P1-1 修复（v5.11.1 对抗性审核）：防止 target_gb * 1024^3 在大值时溢出为负数，
		// 导致 cleanupThreshold 变为负值→触发全量删除。
		// 上界 1<<20 GB ≈ 10^6 GB = 10^9 TB ≈ 1EB，远超任何合理存储配置。
		const maxTargetGB int64 = 1 << 20
		if *body.TargetGB > maxTargetGB {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("target_gb too large (max %d GB)", maxTargetGB)})
			return
		}
		cleanupThreshold = *body.TargetGB * 1024 * 1024 * 1024
	}
	cfg := cleanup.Config{
		DataDir:               s.d.DataDir,
		MinFreeBytes:          s.d.MinFreeBytes,
		CleanupThresholdBytes: cleanupThreshold,
		// v5.10.1: cleanup.Config.StorageQuotaBytes 字段已删除（Run() 从未引用，死代码）。
		// 配额由 api.Deps.StorageQuotaBytes 在 storage stats 端点单独报告。
		Remove: s.removeCleanupFile,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	// v5.13 P3-1: 清理开始时间，用于结束时输出 elapsed_ms 结构化日志
	cleanupStart := time.Now()
	// P1 修复：手动触发与后台触发共用互斥锁；占用中返回 skipped
	result, err := s.tryRunCleanup(ctx, cfg, "manual")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("cleanup", err), "result": result})
		return
	}
	if cleanupThreshold == 0 && s.d.MinFreeBytes == 0 && s.d.StorageQuotaBytes == 0 &&
		result != nil && !result.Skipped && !result.UploadStagingDeferred &&
		result.DeletedFiles+result.ProtectedFiles+result.PendingFiles+result.FailedFiles == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前没有过期的未完成上传。", "code": "cleanup_not_configured"})
		return
	}
	// v5.13 P3-1: 结构化日志 key=value 格式（ELK/Loki 友好，便于告警与解析）
	// 字段：deleted / freed_bytes / emergency_mode / skipped / reason / elapsed_ms
	// skipped=true 时 reason 含跳过原因（如 "already running"）；deleted/freed_bytes 在 skipped 时为 0
	if result != nil {
		log.Printf("cleanup deleted=%d freed_bytes=%d emergency_mode=%t skipped=%t reason=%s elapsed_ms=%d",
			result.DeletedFiles, result.FreedBytes, result.EmergencyMode, result.Skipped, result.Reason,
			time.Since(cleanupStart).Milliseconds())
	}
	c.JSON(http.StatusOK, result)
}

// tryRunCleanup 用互斥锁串行化清理执行 (v5.10 P1 修复)。
// TryLock 失败时返回 Skipped=true，避免手动触发端点长时间阻塞。
// v5.10.1: 仅手动 POST /api/storage/cleanup 调用（回归 P-06，移除自动触发）。
func (s *server) tryRunCleanup(ctx context.Context, cfg cleanup.Config, reason string) (*cleanup.Result, error) {
	if !s.cleanupMu.TryLock() {
		log.Printf("tryRunCleanup (%s): already running, skipping", reason)
		return &cleanup.Result{Skipped: true, Reason: "already running"}, nil
	}
	defer s.cleanupMu.Unlock()
	if cfg.Remove == nil {
		cfg.Remove = s.removeCleanupFile
	}
	var uploads StagingCleanupResult
	uploadStagingDeferred := false
	if reason == "manual" {
		if s.uploadStagingMu.TryLock() {
			err := s.cleanExpiredUploadStages(ctx, cfg.DataDir, &uploads)
			s.uploadStagingMu.Unlock()
			if err != nil {
				log.Printf("manual upload staging cleanup deferred (%T)", err)
				uploads.Failed++
			}
		} else {
			uploadStagingDeferred = true
		}
	}
	var result *cleanup.Result
	var err error
	if reason == "manual" && cfg.CleanupThresholdBytes == 0 && cfg.MinFreeBytes == 0 && s.d.StorageQuotaBytes == 0 {
		result = &cleanup.Result{Categories: make(map[string]cleanup.CategoryStats)}
	} else {
		result, err = cleanup.Run(ctx, cfg)
	}
	if result != nil {
		result.DeletedFiles += uploads.Removed
		result.FreedBytes += uploads.FreedBytes
		result.ProtectedFiles += uploads.Protected
		result.PendingFiles += uploads.Pending
		result.FailedFiles += uploads.Failed
		result.UploadStagingDeferred = uploadStagingDeferred
		if uploads.Removed > 0 {
			result.Categories["upload_partials"] = cleanup.CategoryStats{Deleted: uploads.Removed, Bytes: uploads.FreedBytes}
			result.Skipped, result.Reason = false, ""
		}
	}
	return result, err
}

func (s *server) cleanExpiredUploadStages(ctx context.Context, dataDir string, result *StagingCleanupResult) error {
	release, err := acquireStagingProcessLock(ctx, dataDir)
	if err != nil {
		return err
	}
	defer release()
	root, abs, err := openStagingDataRoot(dataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	return scanUploadStaging(ctx, root, dataDir, abs, s.d.Store, DefaultStagingCleanupAge, time.Now(), false, result)
}

// storageTransferHandler 手动转移 dataDir/<category> 下文件到 target_dir/<category>/ (v5.12 P-06)。
//
// 设计：
//   - 用户主动触发（符合 P-06「手动清理」要求）
//   - 转移非删除，文件保留在 target_dir（与 cleanup 删除语义不同）
//   - DB 中 source 的 proxy_path/proxy480/strip_dir/waveform_path 需更新到新路径，避免后续 cleanup 误删
//   - 单个文件转移失败不中断，记录到 failed_files 数组
//   - 跨磁盘时 os.Rename 可能失败（cross-device link not allowed），自动回退 copy+delete
//
// v5.12.1 修复：
//   - P1-doc-1: allowedCategory 对齐规格文档 4 类（proxy|strip|waveform|frames），不含 file_frames
//   - P1-be-1: target_dir 校验使用 EvalSymlinks 解析后比较，并要求在 ExternalStorageDirs 白名单内
//   - P1-be-2: 串行化保护（transferMu 互斥锁），与 cleanupMu 模式一致
//   - 文件和目录完整校验后发布，数据库切换与恢复记录在同一事务提交
//   - 响应体新增 updated_sources / db_update_error 字段（对齐规格文档 §2.4）
//
// 请求体：{"category":"proxy|strip|waveform|frames", "target_dir":"/path/to/hdd"}
// 响应体：{"transferred_files":N, "transferred_bytes":M, "failed_files":[...], "updated_sources":K, "db_update_error":false}
func (s *server) storageTransferHandler(c *gin.Context) { s.transferStorage(c) }

// storageTransferCancelHandler v5.13 P2-5: 用户主动取消进行中的转移任务。
//
// 设计：
//   - 取消信号通过 server.transferCancelCh channel 传递（由 storageTransferHandler 创建）
//   - 收到请求时 close(transferCancelCh)，Walk 回调检测到 channel 关闭后 return filepath.SkipAll
//   - 已转移文件保留在 target_dir，不回滚；未转移文件保留在源位置
//   - 取消信号不持久化（下次转移开始时由 storageTransferHandler 重建 channel）
//
// 响应：
//   - 200: 取消成功（或已取消，幂等）
//   - 409: 当前无转移进行中（transferCancelCh == nil）
//
// 并发安全：
//   - transferCancelMu 保护 transferCancelCh 字段读写
//   - 多次 cancel 幂等：channel 已关闭时再次 cancel 返回 200（不重复 close 避免 panic）
//   - cancel 与 transfer 入口互不阻塞（cancel 不获取 transferMu，避免长时间阻塞用户请求）
func (s *server) storageTransferCancelHandler(c *gin.Context) {
	var body struct {
		OperationID string `json:"operation_id"`
	}
	_ = c.ShouldBindJSON(&body)
	if len(body.OperationID) > 128 {
		c.JSON(400, gin.H{"error": "invalid operation id"})
		return
	}
	s.transferCancelMu.Lock()
	defer s.transferCancelMu.Unlock()
	id := body.OperationID
	if id == "" {
		id = s.transferOperationID
	}
	// 带操作 ID 的取消允许发生在类别间，并持久化防止重启或迟到请求重新启动后续类别。
	if id != "" {
		if err := s.d.Store.CancelStorageTransferOperation(id); err != nil {
			c.JSON(500, gin.H{"error": "取消状态未能保存"})
			return
		}
	}
	if s.transferCancelCh == nil {
		if id != "" {
			c.JSON(200, gin.H{"ok": true, "canceled": true})
			return
		}
		c.JSON(409, gin.H{"error": "no transfer in progress"})
		return
	}
	if body.OperationID != "" && body.OperationID != s.transferOperationID {
		c.JSON(200, gin.H{"ok": true, "canceled": true})
		return
	}
	select {
	case <-s.transferCancelCh:
	default:
		close(s.transferCancelCh)
	}
	c.JSON(200, gin.H{"ok": true, "canceled": true})
}

// removeCleanupFile 在路径写 lease 内重查真实引用并删除，阻止检查后新增 Source 引用。
func (s *server) removeCleanupFile(category, path string, expected os.FileInfo) (cleanup.Disposition, error) {
	switch category {
	case diskstat.CategoryProxy, diskstat.CategoryStrip, diskstat.CategoryWaveform:
		// 导入先发布文件再更新元数据，持有相同的锁才可判定文件无引用。
		if !s.importArtifactMu.TryLock() {
			return cleanup.Protected, nil
		}
		defer s.importArtifactMu.Unlock()
	}
	lease := s.d.Store.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: path}})
	defer lease.Release()
	if allowed, retained, err := s.cleanupFilePolicy(category, path); !allowed {
		return retained, err
	}
	err := removeBoundCleanupPath(path, s.d.DataDir, nil, expected)
	switch {
	case err == nil:
		return cleanup.Removed, nil
	case errors.Is(err, errCleanupQuarantined):
		return cleanup.Pending, err
	case errors.Is(err, errCleanupIdentity), errors.Is(err, errCleanupUnsupported), errors.Is(err, os.ErrNotExist):
		return cleanup.Protected, err
	default:
		return cleanup.Failed, err
	}
}

func (s *server) shouldDeleteCleanupFile(category, absPath string) bool {
	allowed, _, _ := s.cleanupFilePolicy(category, absPath)
	return allowed
}

func (s *server) cleanupFilePolicy(category, absPath string) (bool, cleanup.Disposition, error) {
	// 实际引用覆盖共享 Source、历史及目录成员，待恢复转移单独报告。
	count, err := s.d.Store.CheckSourcePathReferences([]store.SourceCleanupPath{{Path: absPath}})
	if errors.Is(err, store.ErrSourceReferencesUnavailable) {
		return false, cleanup.Protected, nil
	}
	if err != nil || count > 0 {
		return false, cleanup.Protected, err
	}
	pending, err := pendingTransferProtectsPath(s.d.Store, s.d.DataDir, absPath)
	if err != nil {
		return false, cleanup.Protected, err
	}
	if pending {
		return false, cleanup.Pending, nil
	}
	switch category {
	case diskstat.CategoryExport:
		name := filepath.Base(absPath)
		if strings.HasPrefix(name, exportCompletionPrefix) || strings.HasPrefix(name, exportCompletionPendingPrefix) {
			return false, cleanup.Pending, nil
		}
		if id, err := strconv.ParseInt(strings.TrimSuffix(name, ".mp4"), 10, 64); err == nil && id > 0 && name == filepath.Base(exportPlaybackURL(id)) {
			for _, marker := range []string{exportCompletionName(id), exportCompletionPendingName(id)} {
				_, err := os.Lstat(filepath.Join(filepath.Dir(absPath), marker))
				if !errors.Is(err, os.ErrNotExist) {
					return false, cleanup.Pending, err
				}
			}
			row, err := s.d.Store.GetExport(id)
			if err != nil {
				return false, cleanup.Protected, err
			}
			if row != nil && row.File == "" {
				// 没有登记的输出由对应导出记录进行确认清理。
				return false, cleanup.Protected, nil
			}
		}
		referenced, err := s.d.Store.ExportFileReferencedExcept("/files/export/"+name, 0)
		return err == nil && !referenced, cleanup.Protected, err
	case diskstat.CategoryProxy, diskstat.CategoryStrip, diskstat.CategoryWaveform:
		sid := cleanup.ExtractSourceID(absPath, s.d.DataDir)
		if sid <= 0 {
			return false, cleanup.Protected, nil
		}
		src, err := s.d.Store.GetSource(sid)
		if errors.Is(err, sql.ErrNoRows) {
			return true, cleanup.Protected, nil
		}
		if err != nil || src == nil {
			return false, cleanup.Protected, err
		}
		refs, err := s.d.Store.GetSourceRefCount(sid)
		if err != nil || refs > 0 {
			return false, cleanup.Protected, err
		}
		retained, err := s.d.Store.SourceHasHistory(sid)
		return err == nil && !retained, cleanup.Protected, err
	default:
		return true, cleanup.Protected, nil
	}
}

// v5.10.1: RunStartupCleanup 已移除（回归 P-06 "系统不自动删除任何文件"）
// 清理仅通过手动 POST /api/storage/cleanup 端点触发

func (s *server) projectAccessGate(projectID int64) *sync.RWMutex {
	if gate, ok := s.projectAccess.Load(projectID); ok {
		return gate.(*sync.RWMutex)
	}
	gate, _ := s.projectAccess.LoadOrStore(projectID, &sync.RWMutex{})
	return gate.(*sync.RWMutex)
}

// guardProjectWrite 持有项目访问门直到写入完成，接管需等已接受的请求完成。
func (s *server) guardProjectWrite(c *gin.Context) {
	if s.d.SessionLocker == nil || c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
		c.Next()
		return
	}
	route := c.FullPath()
	var pid int64
	switch {
	case route == "/api/projects/:id/open", route == "/api/projects/:id/close",
		route == "/api/projects/:id/clips/:cid/reverse-preview":
		c.Next()
		return
	case strings.HasPrefix(route, "/api/projects/:id"):
		pid = pathID(c)
	case strings.HasPrefix(route, "/api/exports/:eid"):
		if export, ok := s.exportBelongsToUser(pathIDFromParam(c, "eid")); ok {
			pid = export.ProjectID
		}
	}
	if pid <= 0 {
		c.Next()
		return
	}
	gate := s.projectAccessGate(pid)
	gate.RLock()
	defer gate.RUnlock()
	token, _ := c.Cookie(cookieName)
	if blocked, startedAt := s.d.SessionLocker.Conflict(pid, token); blocked {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": "另一台设备正在编辑，这台设备只能查看。", "code": "project_read_only",
			"holder": "另一台设备", "started_at": startedAt,
		})
		return
	}
	c.Next()
}

// openHandler 检测项目是否被其他会话打开。force=true 时强制占用（覆盖他人锁）。
func (s *server) openHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	tok, _ := c.Cookie(cookieName)
	force := c.Query("force") == "true"
	if s.d.SessionLocker != nil {
		gate := s.projectAccessGate(pid)
		gate.Lock()
		defer gate.Unlock()
		if c.Request.Context().Err() != nil {
			c.Status(http.StatusRequestTimeout)
			return
		}
		if force {
			s.d.SessionLocker.ForceAcquire(pid, tok)
		} else {
			ok, startedAt := s.d.SessionLocker.Acquire(pid, tok)
			if !ok {
				c.JSON(409, gin.H{"holder": "另一台设备", "started_at": startedAt})
				return
			}
		}
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s *server) closeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	tok, _ := c.Cookie(cookieName)
	if s.d.SessionLocker != nil {
		gate := s.projectAccessGate(pid)
		gate.Lock()
		defer gate.Unlock()
		s.d.SessionLocker.Release(pid, tok)
	}
	c.JSON(200, gin.H{"ok": true})
}

// moveDirHandler 按方向移动未分组片段，相邻视频组会被整体跨越(bug6)。

func (s *server) moveDirHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	var body struct {
		Dir int `json:"dir"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.MoveClipDir(tcs, cid, body.Dir)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logActionSnapshot(c, pid, "move", cid, mustJSON(map[string]any{"dir": body.Dir}), clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

// reorderClipHandler 在一次历史事务内持久化拖动结果。
func (s *server) reorderClipHandler(c *gin.Context) {
	pid, cid := pathID(c), pathIDFromParam(c, "cid")
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		BeforeClipID *int64 `json:"before_clip_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.BeforeClipID == nil || *body.BeforeClipID < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid target gap"})
		return
	}
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.MoveBlockBefore(tcs, cid, *body.BeforeClipID)
	})
	if err != nil {
		if !writeHistoryFenceError(c, err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		}
		return
	}
	s.logActionSnapshot(c, pid, "move", cid, mustJSON(body), clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(http.StatusOK, gin.H{"clips": clips})
}

func (s *server) mergeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.MergeWithNext(tcs, cid)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logActionSnapshot(c, pid, "merge", cid, "", clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) duplicateHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.Duplicate(tcs, cid)
	}, func(tx *sql.Tx, after []store.Clip) error {
		for i, clip := range after {
			if clip.ID == cid && i+1 < len(after) {
				_, err := store.CopyKeyframesInTx(tx, cid, after[i+1].ID)
				return err
			}
		}
		return nil
	})

	if err != nil {
		if !writeHistoryFenceError(c, err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": sanitizeClientError(err.Error())})
		}
		return
	}

	s.logActionSnapshot(c, pid, "duplicate", cid, "", clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) pasteHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		SourceID          int64   `json:"source_id"`
		InFrame           int     `json:"in_frame"`
		OutFrame          int     `json:"out_frame"`
		AfterClipID       int64   `json:"after_clip_id"`
		FreezeDurationSec float64 `json:"freeze_duration_sec"`
		Reverse           bool    `json:"reverse"`
		QuickHash         string  `json:"quick_hash,omitempty"`
		TX                float64 `json:"tx"`
		TY                float64 `json:"ty"`
		Scale             float64 `json:"scale"`
		Rotation          float64 `json:"rotation"`
		FitMode           string  `json:"fit_mode"`
		FlipH             bool    `json:"flip_h"`
		FlipV             bool    `json:"flip_v"`
		TargetProjectID   int64   `json:"target_project_id,omitempty"` // O-08 跨项目粘贴：在该项目内按 quick_hash 查找源
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.FreezeDurationSec != 0 && (body.FreezeDurationSec < 0.04 || body.FreezeDurationSec > 30 ||
		body.InFrame < 0 || body.OutFrame != body.InFrame+1 || body.Reverse) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid held frame"})
		return
	}
	sid := body.SourceID
	crossProject := body.TargetProjectID != 0 && body.TargetProjectID != pid
	// newDupSid 记录本轮跨项目粘贴新复制的源 ID，editWithHistory 失败时用于补偿清理 (P1-A)。
	// 0 表示未复制（复用已有源或非跨项目场景），无需清理。
	var newDupSid int64
	if sid == 0 && body.QuickHash != "" {
		// O-08: target_project_id 存在且 != pid 时，在 target_project_id 项目查找匹配源；
		// 否则按原逻辑在当前项目查找。
		searchPid := pid
		if crossProject {
			searchPid = body.TargetProjectID
			// 校验目标项目归属当前用户（防越权探测他人项目源）(P0 安全)
			if _, ok := s.projectBelongsToUser(body.TargetProjectID); !ok {
				c.JSON(http.StatusNotFound, gin.H{"error": "target project not found"})
				return
			}
		}
		found, err := s.d.Store.FindSourceByHash(searchPid, body.QuickHash)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
			return
		}
		if found == nil {
			if crossProject {
				c.JSON(http.StatusNotFound, gin.H{"error": "source not found in target project, please import first"})
			} else {
				c.JSON(409, gin.H{"error": "source not found in target project, please import it first"})
			}
			return
		}
		if crossProject {
			// P1-A: 跨项目粘贴时在当前项目(pid)创建源副本，避免目标项目删除后产生孤儿引用。
			// 先检查当前项目是否已有同 quick_hash 的源，有则复用，无则复制源记录到当前项目。
			existing, err := s.d.Store.FindSourceByHash(pid, body.QuickHash)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
				return
			}
			if existing != nil {
				sid = existing.ID
			} else {
				newSid, err := s.d.Store.DuplicateSourceToProject(found.ID, pid)
				if err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "duplicate source failed"})
					return
				}
				sid = newSid
				newDupSid = newSid // 标记本轮新复制，失败时需补偿清理
			}
		} else {
			sid = found.ID
		}
	}
	// 始终获取源信息以计算 frame_fps
	src, err := s.d.Store.GetSource(sid)
	if err != nil || src == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not found"})
		return
	}
	// 校验 source 归属当前项目，防止跨项目引用（F1 安全修复）。
	// 原逻辑在 crossProject 为 true 时跳过校验，攻击者可通过直传 source_id + target_project_id
	// 引用他人项目的源（IDOR），进而把受害者媒体文件贴入自己项目/触发导出读取。
	// 合法的跨项目粘贴（O-08）一律经 quick_hash 分支在当前项目内复制源（sid 最终归属 pid），
	// 因此此处无论 crossProject 与否均强制校验 src.ProjectID == pid。
	if src.ProjectID != pid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not in project"})
		return
	}
	clipFps := effectiveFPS(src.Fps, s.d.FPS)
	outFrame := body.OutFrame
	if outFrame <= 0 {
		// out_frame<=0 表示取源全时长，由后端按源真实 fps 计算(bug5)，避免前端硬编码 fps 估算偏差。
		if src.DurationSec <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source has zero duration, cannot paste"})
			return
		}
		outFrame = timeline.SecondsToFrames(src.DurationSec, clipFps)
	}
	if body.InFrame < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "in_frame must be >= 0"})
		return
	}
	if outFrame <= body.InFrame {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clip must have positive duration"})
		return
	}
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.InsertAfter(tcs, body.AfterClipID, timeline.TClip{
			SourceID: sid, In: body.InFrame, Out: outFrame, FrameFPS: clipFps,
			Volume: 1, Reverse: body.Reverse, FreezeDurationSec: body.FreezeDurationSec,
			TX: body.TX, TY: body.TY, Scale: body.Scale, Rotation: body.Rotation,
			FitMode: body.FitMode, FlipH: body.FlipH, FlipV: body.FlipV,
		})
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		// P1-A 补偿：editWithHistory 失败时（如 PushHistoryAndReplaceTx 回滚），
		// 清理本轮跨项目粘贴新复制的源，避免孤儿残留。复用已有源或非跨项目场景不清理。
		if newDupSid != 0 {
			if deleted, delErr := s.d.Store.DeleteSourceIfUnreferenced(newDupSid); delErr != nil {
				// 清理失败仅记录日志，不影响主错误响应
				log.Printf("pasteHandler cleanup orphan source %d failed: %v", newDupSid, delErr)
			} else if !deleted {
				log.Printf("pasteHandler cleanup source %d skipped: source is referenced", newDupSid)
			}
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "paste", 0, mustJSON(map[string]any{"source_id": sid, "in_frame": body.InFrame, "out_frame": outFrame, "after_clip_id": body.AfterClipID, "target_project_id": body.TargetProjectID, "cross_project": crossProject}))
	c.JSON(200, gin.H{"clips": clips})
}

// ---------------------------------------------------------------------------
// Group handlers

func (s *server) groupNewHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		ClipID int64 `json:"clip_id"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// F4-conc：editWithHistory 内部已用 Store.mu 串行化整段临界区（含 MaxGroupID 读），
	// 此处不再重复包裹，避免非可重入锁双重加锁死锁。
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		newID := s.d.Store.MaxGroupID(pid) + 1
		return timeline.NewGroup(tcs, body.ClipID, newID)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_new", body.ClipID, mustJSON(map[string]any{"clip_id": body.ClipID}))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupJoinHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		ClipID  int64 `json:"clip_id"`
		GroupID int64 `json:"group_id"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.JoinGroup(tcs, body.ClipID, body.GroupID)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_join", body.ClipID, mustJSON(map[string]any{"group_id": body.GroupID}))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupLeaveHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.LeaveGroup(tcs, cid)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_leave", cid, "")
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDeleteHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	gid := pathIDFromParam(c, "gid")
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.DeleteGroup(tcs, gid)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_delete", 0, mustJSON(map[string]any{"group_id": gid}))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDuplicateHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	gid := pathIDFromParam(c, "gid")
	// F4-conc：editWithHistory 内部已用 Store.mu 串行化整段临界区（含 MaxGroupID 读），
	// 此处不再重复包裹，避免非可重入锁双重加锁死锁。
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		newID := s.d.Store.MaxGroupID(pid) + 1
		return timeline.DuplicateGroup(tcs, gid, newID)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_duplicate", 0, mustJSON(map[string]any{"group_id": gid}))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupMoveHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	gid := pathIDFromParam(c, "gid")
	var body struct {
		Dir int `json:"dir"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.MoveGroup(tcs, gid, body.Dir)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_move", 0, mustJSON(map[string]any{"group_id": gid, "dir": body.Dir}))
	c.JSON(200, gin.H{"clips": clips})
}

func (s *server) groupDissolveHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	gid := pathIDFromParam(c, "gid")
	clips, err := s.editWithHistory(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		return timeline.Dissolve(tcs, gid)
	})
	if err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	s.logAction(c, pid, "group_dissolve", 0, mustJSON(map[string]any{"group_id": gid}))
	c.JSON(200, gin.H{"clips": clips})
}

func validHistoryOperationID(id string) bool {
	if len(id) < 16 || len(id) > 128 {
		return false
	}
	for _, b := range id {
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') ||
			(b >= '0' && b <= '9') || b == '-' || b == '_' {
			continue
		}
		return false
	}
	return true
}

func parseHistoryCounter(raw string) (int64, bool) {
	n, err := strconv.ParseInt(raw, 10, 64)
	return n, err == nil && n >= 0 && strconv.FormatInt(n, 10) == raw
}

func (s *server) undoHandler(c *gin.Context) { s.historyCommandHandler(c, "undo") }
func (s *server) redoHandler(c *gin.Context) { s.historyCommandHandler(c, "redo") }

func (s *server) historyCommandHandler(c *gin.Context, action string) {
	pid := pathID(c)
	if pid <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	invalid := func() {
		if _, ok := s.projectBelongsToUser(pid); !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid history command"})
	}
	var body struct {
		Protocol int    `json:"protocol"`
		ID       string `json:"operation_id"`
		Version  string `json:"expected_version"`
		Epoch    string `json:"expected_history_epoch"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		invalid()
		return
	}
	version, validVersion := parseHistoryCounter(body.Version)
	epoch, validEpoch := parseHistoryCounter(body.Epoch)
	if body.Protocol != store.HistoryProtocol || !validHistoryOperationID(body.ID) || !validVersion || !validEpoch {
		invalid()
		return
	}
	// 系统只有一个认证用户，项目 ID 与命令绑定由数据库事务确定，已删除项目的回执仍可确认。
	s.refreshSessionLock(c, pid)
	state, err := s.d.Store.RunHistoryCommand(c.Request.Context(), store.HistoryCommand{
		ID: body.ID, Protocol: body.Protocol, ProjectID: pid, Action: action, ExpectedVersion: version, ExpectedEpoch: epoch,
	})
	if err != nil {
		writeHistoryError(c, err)
		return
	}
	if state.Receipt.Outcome == "applied" {
		ai.InvalidatePatternCache(pid)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, state)
}

func writeHistoryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrHistoryOperationConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "history operation ID conflict"})
	case writeHistoryFenceError(c, err):
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("history", err)})
	}
}

const historyEpochHeader = "X-History-Epoch"

var (
	errInvalidHistoryEpoch = errors.New("invalid history epoch")
	errEditStorage         = errors.New("edit storage failed")
)

func writeHistoryFenceError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, store.ErrHistoryEpochConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "history epoch changed", "code": "history_epoch_conflict"})
	case errors.Is(err, errInvalidHistoryEpoch):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid history epoch"})
	case errors.Is(err, store.ErrProjectNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
	case errors.Is(err, errEditStorage), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("edit", err)})
	default:
		return false
	}
	return true
}

func historyEditEpoch(c *gin.Context) (int64, error) {
	if c.Request == nil {
		return 0, nil
	}
	headers := c.Request.Header.Values(historyEpochHeader)
	// S2 permits a legacy request without a header only in the initial epoch.
	if len(headers) == 0 {
		return 0, nil
	}
	epoch, ok := parseHistoryCounter(headers[0])
	if len(headers) != 1 || !ok {
		return 0, errInvalidHistoryEpoch
	}
	return epoch, nil
}

func (s *server) editProjectMetadata(c *gin.Context, pid int64, name, aspect *string) error {
	epoch, err := historyEditEpoch(c)
	if err != nil {
		return err
	}
	return s.d.Store.WithLock(func() error {
		return s.d.Store.EditProjectMetadata(c.Request.Context(), pid, epoch, name, aspect)
	})
}

func (s *server) withEditLock(c *gin.Context, pid int64, edit func() error) error {
	epoch, err := historyEditEpoch(c)
	if err != nil {
		return err
	}
	return s.d.Store.WithLock(func() error {
		if c.Request != nil {
			if err := c.Request.Context().Err(); err != nil {
				return err
			}
		}
		meta, err := s.d.Store.HistoryMeta(pid)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrProjectNotFound
		}
		if err != nil {
			return err
		}
		// 旧客户端只允许在尚未建立历史屏障的初始代际保存。
		if meta.Epoch != epoch {
			return store.ErrHistoryEpochConflict
		}
		return edit()
	})
}

// ---------------------------------------------------------------------------
// Transform / Aspect / Copy-Attrs / Replace handlers

func (s *server) transformHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		TX       *float64 `json:"tx"`
		TY       *float64 `json:"ty"`
		Scale    *float64 `json:"scale"`
		Rotation *float64 `json:"rotation"`
		FitMode  *string  `json:"fit_mode"`
		FlipH    *bool    `json:"flip_h"`
		FlipV    *bool    `json:"flip_v"`
		// 色彩调色 (L-02)
		Brightness  *float64 `json:"brightness"`
		Contrast    *float64 `json:"contrast"`
		Saturation  *float64 `json:"saturation"`
		Temperature *float64 `json:"temperature"`
		Tint        *float64 `json:"tint"`
		// 音频淡入淡出 (L-10)
		FadeInSec  *float64 `json:"fade_in_sec"`
		FadeOutSec *float64 `json:"fade_out_sec"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// 色彩/淡入淡出字段范围校验
	if body.Brightness != nil && (*body.Brightness < -1 || *body.Brightness > 1) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "brightness must be -1 to 1"})
		return
	}
	if body.Contrast != nil && (*body.Contrast < 0 || *body.Contrast > 3) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "contrast must be 0 to 3"})
		return
	}
	if body.Saturation != nil && (*body.Saturation < 0 || *body.Saturation > 3) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "saturation must be 0 to 3"})
		return
	}
	if body.Temperature != nil && (*body.Temperature < -1 || *body.Temperature > 1) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "temperature must be -1 to 1"})
		return
	}
	if body.Tint != nil && (*body.Tint < -1 || *body.Tint > 1) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tint must be -1 to 1"})
		return
	}
	if body.FadeInSec != nil && (*body.FadeInSec < 0 || *body.FadeInSec > 60) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fade_in_sec must be 0 to 60"})
		return
	}
	if body.FadeOutSec != nil && (*body.FadeOutSec < 0 || *body.FadeOutSec > 60) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fade_out_sec must be 0 to 60"})
		return
	}

	// P1-3 v3.5: 用 WithLock 串行化「读 clips → 修改字段 → 写回」整段临界区，防 TOCTOU 丢失更新（与 editWithHistory 对齐）。
	var result []store.Clip
	changed := false
	if err := s.withEditLock(c, pid, func() error {
		clips, err := s.d.Store.ListClips(pid)
		if err != nil {
			return err
		}
		idx := -1
		for i, cl := range clips {
			if cl.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return errClipNotFound
		}

		before := clips[idx]
		manualChanged := body.Scale != nil || body.Rotation != nil || body.TX != nil || body.TY != nil
		if body.TX != nil {
			clips[idx].TX = *body.TX
		}
		if body.TY != nil {
			clips[idx].TY = *body.TY
		}
		if body.Scale != nil {
			clips[idx].Scale = *body.Scale
		}
		if body.Rotation != nil {
			clips[idx].Rotation = *body.Rotation
		}
		if body.FlipH != nil {
			clips[idx].FlipH = *body.FlipH
		}
		if body.FlipV != nil {
			clips[idx].FlipV = *body.FlipV
		}
		if body.FitMode != nil {
			clips[idx].FitMode = *body.FitMode
		} else if manualChanged {
			clips[idx].FitMode = "custom"
		}
		// 色彩调色字段 (L-02)
		if body.Brightness != nil {
			clips[idx].Brightness = *body.Brightness
		}
		if body.Contrast != nil {
			clips[idx].Contrast = *body.Contrast
		}
		if body.Saturation != nil {
			clips[idx].Saturation = *body.Saturation
		}
		if body.Temperature != nil {
			clips[idx].Temperature = *body.Temperature
		}
		if body.Tint != nil {
			clips[idx].Tint = *body.Tint
		}
		// 音频淡入淡出字段 (L-10)
		if body.FadeInSec != nil {
			clips[idx].FadeInSec = *body.FadeInSec
		}
		if body.FadeOutSec != nil {
			clips[idx].FadeOutSec = *body.FadeOutSec
		}
		// 与 ReplaceClipsTx 保持一致：比较持久化值而不是未归一化的请求值。
		if clips[idx].Scale == 0 {
			clips[idx].Scale = 1
		}
		if clips[idx].FitMode == "" {
			clips[idx].FitMode = "contain"
		}
		changed = clips[idx] != before
		if !changed {
			result = clips
			return nil
		}

		// 推送历史快照 + 替换片段在事务内原子完成 (H-2)
		if err := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); err != nil {
			return err
		}
		var lerr error
		result, lerr = s.d.Store.ListClips(pid)
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	if !changed {
		c.JSON(200, gin.H{"clips": result, "changed": false})
		return
	}
	// 把 transform 字段变更打包到 params，供策略权重判断 rotate/zoom 维度 (L-05)
	transformParams := map[string]any{}
	if body.Rotation != nil {
		transformParams["rotation"] = *body.Rotation
	}
	if body.Scale != nil {
		transformParams["scale"] = *body.Scale
	}
	if body.TX != nil {
		transformParams["tx"] = *body.TX
	}
	if body.TY != nil {
		transformParams["ty"] = *body.TY
	}
	s.logAction(c, pid, "transform", cid, mustJSON(transformParams))
	c.JSON(200, gin.H{"clips": result, "changed": true})
}

func (s *server) aspectHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	var body struct {
		Ratio string `json:"ratio"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	parts := strings.Split(body.Ratio, ":")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ratio must be W:H format"})
		return
	}
	w, e1 := strconv.Atoi(parts[0])
	h, e2 := strconv.Atoi(parts[1])
	// v3.8 SEC-1: 限制比例分量上界，防止 100000:1 等极端值导致导出 OOM（4K 短边 2160 × 100000 = 216M 像素/帧）
	if e1 != nil || e2 != nil || w <= 0 || h <= 0 || w > 32 || h > 32 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ratio components must be positive integers 1-32"})
		return
	}
	if err := s.editProjectMetadata(c, pid, nil, &body.Ratio); err != nil {
		if !writeHistoryFenceError(c, err) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("aspect", err)})
		}
		return
	}
	s.logAction(c, pid, "aspect", 0, mustJSON(map[string]any{"ratio": body.Ratio}))
	c.JSON(200, gin.H{"ok": true})
}

func (s *server) projectFPSHandler(c *gin.Context) {
	pid := pathID(c)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	var body struct {
		FPS int `json:"fps"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || !store.ValidProjectFPS(body.FPS) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "项目帧率须为 20–60 之间的整数"})
		return
	}
	s.refreshSessionLock(c, pid)
	err := s.withEditLock(c, pid, func() error {
		return s.d.Store.SetProjectFPS(c.Request.Context(), pid, body.FPS)
	})
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"project_fps": body.FPS})
	case errors.Is(err, store.ErrProjectFPSLocked):
		c.JSON(http.StatusConflict, gin.H{"error": "项目已有片段，帧率已锁定", "code": "project_fps_locked"})
	case writeHistoryFenceError(c, err):
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("set project frame rate", err)})
	}
}

func (s *server) copyAttrsHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		TargetClipIDs []int64 `json:"target_clip_ids"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}

	// P1-1 v3.6: 用 WithLock 串行化「读 clips → 拷贝属性到 targets → 写回」整段临界区
	var result []store.Clip
	if err := s.withEditLock(c, pid, func() error {
		clips, err := s.d.Store.ListClips(pid)
		if err != nil {
			return err
		}

		var srcClip *store.Clip
		for i := range clips {
			if clips[i].ID == cid {
				srcClip = &clips[i]
				break
			}
		}
		if srcClip == nil {
			return errClipNotFound
		}

		targetSet := make(map[int64]bool, len(body.TargetClipIDs))
		for _, tid := range body.TargetClipIDs {
			targetSet[tid] = true
		}
		for i := range clips {
			if targetSet[clips[i].ID] {
				clips[i].TX = srcClip.TX
				clips[i].TY = srcClip.TY
				clips[i].Scale = srcClip.Scale
				clips[i].Rotation = srcClip.Rotation
				clips[i].FitMode = srcClip.FitMode
				clips[i].FlipH = srcClip.FlipH
				clips[i].FlipV = srcClip.FlipV
				clips[i].Brightness = srcClip.Brightness
				clips[i].Contrast = srcClip.Contrast
				clips[i].Saturation = srcClip.Saturation
				clips[i].Temperature = srcClip.Temperature
				clips[i].Tint = srcClip.Tint
				clips[i].Volume = srcClip.Volume
				clips[i].Muted = srcClip.Muted
				clips[i].FadeInSec = srcClip.FadeInSec
				clips[i].FadeOutSec = srcClip.FadeOutSec
				clips[i].Speed = srcClip.Speed
				clips[i].Reverse = srcClip.Reverse
			}
		}

		if err := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); err != nil {
			return err
		}
		var lerr error
		result, lerr = s.d.Store.ListClips(pid)
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) {
			c.JSON(400, gin.H{"error": "source clip not found"})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	s.logAction(c, pid, "copy_attrs", cid, mustJSON(map[string]any{"target_ids": body.TargetClipIDs}))
	c.JSON(200, gin.H{"clips": result})
}

func (s *server) replaceHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		SourceID int64 `json:"source_id"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}

	src, err := s.d.Store.GetSource(body.SourceID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not found"})
		return
	}
	if src.Status != "ready" {
		c.JSON(400, gin.H{"error": "source not ready"})
		return
	}
	// 校验 source 归属当前项目，防止跨项目引用
	if src.ProjectID != pid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not in project"})
		return
	}

	// P1-1 v3.6: 用 WithLock 串行化「读 clips → 替换 source → 写回」整段临界区
	// GetSource 和源校验在锁外完成（source 元数据 ready 后不可变，无需锁保护）
	var result []store.Clip
	if err := s.withEditLock(c, pid, func() error {
		clips, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			return lerr
		}
		idx := -1
		for i, cl := range clips {
			if cl.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return errClipNotFound
		}

		newSrcFps := effectiveFPS(src.Fps, s.d.FPS)
		clips[idx].SourceID = body.SourceID
		clips[idx].FrameFPS = newSrcFps
		maxFrame := timeline.SecondsToFrames(src.DurationSec, newSrcFps)
		if clips[idx].InFrame >= maxFrame {
			clips[idx].InFrame = 0
		}
		if clips[idx].OutFrame > maxFrame || clips[idx].OutFrame <= clips[idx].InFrame {
			clips[idx].OutFrame = maxFrame
		}

		if perr := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); perr != nil {
			return perr
		}
		var rlerr error
		result, rlerr = s.d.Store.ListClips(pid)
		return rlerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	s.logAction(c, pid, "replace", cid, mustJSON(map[string]any{"source_id": body.SourceID}))
	c.JSON(200, gin.H{"clips": result})
}

// setClipSpeed 设置片段调速（0.25-4.0），持久化并推送历史快照
func (s *server) setClipSpeed(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		Speed float64 `json:"speed"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.Speed < 0.25 || body.Speed > 4.0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "speed must be between 0.25 and 4.0"})
		return
	}
	// P1-1 v3.6: 用 WithLock 串行化「读 clips → 修改 Speed → 写回」整段临界区，防 TOCTOU 丢失更新
	var result []store.Clip
	if err := s.withEditLock(c, pid, func() error {
		clips, err := s.d.Store.ListClips(pid)
		if err != nil {
			return err
		}
		idx := -1
		for i, cl := range clips {
			if cl.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return errClipNotFound
		}
		clips[idx].Speed = body.Speed
		if err := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); err != nil {
			return err
		}
		var lerr error
		result, lerr = s.d.Store.ListClips(pid)
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	s.logAction(c, pid, "speed", cid, mustJSON(map[string]any{"speed": body.Speed}))
	c.JSON(200, gin.H{"clips": result})
}

// setClipVolume 设置片段音量(0-3.0)和静音状态，持久化并推送历史快照
func (s *server) setClipVolume(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		Volume float64 `json:"volume"`
		Muted  bool    `json:"muted"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.Volume < 0 || body.Volume > 3.0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "volume must be between 0 and 3.0"})
		return
	}
	// P1-1 v3.6: 用 WithLock 串行化「读 clips → 修改 Volume/Muted → 写回」整段临界区
	var result []store.Clip
	if err := s.withEditLock(c, pid, func() error {
		clips, err := s.d.Store.ListClips(pid)
		if err != nil {
			return err
		}
		idx := -1
		for i, cl := range clips {
			if cl.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return errClipNotFound
		}
		clips[idx].Volume = body.Volume
		clips[idx].Muted = body.Muted
		if err := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); err != nil {
			return err
		}
		var lerr error
		result, lerr = s.d.Store.ListClips(pid)
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	s.logAction(c, pid, "volume", cid, mustJSON(map[string]any{"volume": body.Volume, "muted": body.Muted}))
	c.JSON(200, gin.H{"clips": result})
}

// batchDeleteClips 批量删除片段，推送历史快照用于撤销
func (s *server) batchDeleteClips(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if len(body.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no ids provided"})
		return
	}
	// P1-2 v3.5: 用 WithLock 串行化「读 clips → 过滤 → 写回」整段临界区，防 TOCTOU 丢失更新（与 editWithHistory 对齐）。
	var clips, result []store.Clip
	deleted := 0
	if err := s.withEditLock(c, pid, func() error {
		cs, err := s.d.Store.ListClips(pid)
		if err != nil {
			return err
		}
		clips = cs
		delSet := make(map[int64]bool)
		for _, id := range body.IDs {
			delSet[id] = true
		}
		// 先收集 surviving clips，再检测残组
		var surviving []store.Clip
		for _, cl := range clips {
			if delSet[cl.ID] {
				deleted++
				continue
			}
			surviving = append(surviving, cl)
		}
		if deleted == 0 {
			return errNoMatchingClips
		}
		// 检测残组：如果某 group_id 的成员被部分删除，剩余成员不再连续 → 清零 group_id
		affectedGroups := make(map[int64]int) // group_id → 剩余成员数
		for _, cl := range surviving {
			if cl.GroupID != 0 {
				affectedGroups[cl.GroupID]++
			}
		}
		// 收集被删除片段的 group_id
		deletedGroupIDs := make(map[int64]bool)
		for _, cl := range clips {
			if delSet[cl.ID] && cl.GroupID != 0 {
				deletedGroupIDs[cl.GroupID] = true
			}
		}
		// 如果被删除片段属于某组，且该组剩余成员 <= 1，清零剩余成员的 group_id
		groupsToDissolve := make(map[int64]bool)
		for gid := range deletedGroupIDs {
			if affectedGroups[gid] <= 1 {
				groupsToDissolve[gid] = true
			}
		}
		inputs := clipsToInputs(surviving)
		for i := range inputs {
			if groupsToDissolve[inputs[i].GroupID] {
				inputs[i].GroupID = 0
			}
		}
		// 推送历史快照 + 替换片段在事务内原子完成 (H-2)
		if err := s.d.Store.PushHistoryAndReplaceTx(pid, inputs); err != nil {
			return err
		}
		var lerr error
		result, lerr = s.d.Store.ListClips(pid)
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errNoMatchingClips) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	// batch_delete 是结构操作，写入 clips 前后快照 (Task 4.1 Step 1)
	// clips 是删除前状态，result 是删除后状态
	s.logActionSnapshot(c, pid, "batch_delete", 0, mustJSON(map[string]any{"count": deleted, "ids": body.IDs}), clipsSnapshotJSON(clips), clipsSnapshotJSON(result))
	c.JSON(200, gin.H{"clips": result, "deleted": deleted})
}

func (s *server) probeFileHandler(c *gin.Context) {
	path := c.Query("path")
	if !s.pathAllowed(path) {
		c.JSON(400, gin.H{"error": "path not allowed"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	meta, err := media.ProbeMetadata(ctx, s.d.FFprobe, path)
	if err != nil {
		// v4.5 P1-SEC-1: 不回传 FFprobe 内部错误（可能含绝对路径）
		log.Printf("probeFileHandler: metadata unavailable (%T)", err)
		c.JSON(400, gin.H{"error": "probe failed"})
		return
	}
	c.JSON(200, gin.H{"codec": meta.Codec, "width": meta.Width, "height": meta.Height, "rotation": meta.Rotation, "fps": meta.Fps, "duration_sec": meta.PlayableDuration(), "bitrate": meta.Bitrate, "frame_count": meta.FrameCount, "file_size": meta.FileSize, "has_audio": meta.HasAudio})
}

// ---------------------------------------------------------------------------
// Freeze / Reverse / Markers handlers (L-14 / L-15 / L-16)

// freezeHandler 在指定帧位置插入定格片段 (L-14)。
// 将原片段在 frame 处拆分为左右两半，中间插入一个单帧定格片段(in=frame, out=frame+1)。
func (s *server) freezeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	cid := pathIDFromParam(c, "cid")
	var body struct {
		Frame       int      `json:"frame"`
		DurationSec *float64 `json:"duration_sec"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.DurationSec != nil {
		clips, before, err := s.editFreezeDuration(c, pid, cid, body.Frame, *body.DurationSec)
		if err != nil {
			if !writeHistoryFenceError(c, err) {
				c.JSON(http.StatusBadRequest, gin.H{"error": sanitizeClientError(err.Error())})
			}
			return
		}
		if before != nil {
			s.logActionSnapshot(c, pid, "freeze", cid, mustJSON(body), clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
		}
		c.JSON(http.StatusOK, gin.H{"clips": clips})
		return
	}
	// 捕获原片段的 In/Out/FrameFPS/Speed 用于关键帧时间换算 (H-3, M-1)
	var origInFrame, origOutFrame, origFPS int
	var origSpeed float64
	clips, before, err := s.editWithHistorySnapshot(c, pid, func(tcs []timeline.TClip) ([]timeline.TClip, error) {
		idx := -1
		for i, tc := range tcs {
			if tc.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, errors.New("clip not found")
		}
		clip := tcs[idx]
		// frame 必须在片段内部（严格大于 In，严格小于 Out），否则无法拆分
		if body.Frame <= clip.In || body.Frame >= clip.Out {
			return nil, errors.New("frame must be within the clip range")
		}
		// 捕获原片段信息用于闭包外关键帧转移 (H-3, M-1)
		origInFrame = clip.In
		origOutFrame = clip.Out
		origFPS = clip.FrameFPS
		origSpeed = clip.Speed
		// 左半部分：[In, frame]
		left := clip
		left.Out = body.Frame
		// 定格片段：单帧 [frame, frame+1)，继承全部属性，ID=0 表示新片段
		freeze := clip
		freeze.ID = 0
		freeze.In = body.Frame
		freeze.Out = body.Frame + 1
		// 右半部分：[frame+1, Out)，避免与定格片段帧重叠 (M-2 修复)
		// 若 frame+1 >= Out 则右半部分为空，跳过
		var newClips []timeline.TClip
		if body.Frame+1 < clip.Out {
			right := clip
			right.ID = 0
			right.In = body.Frame + 1
			right.Out = clip.Out
			newClips = []timeline.TClip{left, freeze, right}
		} else {
			newClips = []timeline.TClip{left, freeze}
		}
		out := slices.Clone(tcs)
		out = append(out[:idx], append(newClips, out[idx+1:]...)...)
		return out, nil
	}, func(tx *sql.Tx, after []store.Clip) error {
		if origFPS <= 0 {
			return nil
		}
		speed := origSpeed
		if speed <= 0 {
			speed = 1
		}
		freezeEnd := float64(body.Frame+1-origInFrame) / (float64(origFPS) * speed)
		var rightID int64
		if body.Frame+1 < origOutFrame {
			for i, clip := range after {
				if clip.ID == cid && i+2 < len(after) {
					rightID = after[i+2].ID
					break
				}
			}
		}
		_, err := store.TransferKeyframesInTx(tx, cid, rightID,
			func(kf store.Keyframe) bool { return kf.TimeSec >= freezeEnd },
			func(kf store.Keyframe) float64 { return kf.TimeSec - freezeEnd })
		return err
	})

	if err != nil {
		if !writeHistoryFenceError(c, err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": sanitizeClientError(err.Error())})
		}
		return
	}

	s.logActionSnapshot(c, pid, "freeze", cid, mustJSON(map[string]any{"frame": body.Frame}), clipsSnapshotJSON(before), clipsSnapshotJSON(clips))
	c.JSON(200, gin.H{"clips": clips})
}

// reverseHandler 设置片段倒放 (L-15)。
var errReverseHeldFrame = errors.New("定格片段无需倒放")

func (s *server) reverseHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	var body struct {
		Reverse bool `json:"reverse"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// P1-1 v3.6: 用 WithLock 串行化「读 clips → beforeSnapshot → 修改 Reverse → 写回」整段临界区
	var result []store.Clip
	var beforeSnapshot string
	if err := s.withEditLock(c, pid, func() error {
		clips, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			return lerr
		}
		idx := -1
		for i, cl := range clips {
			if cl.ID == cid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return errClipNotFound
		}
		beforeSnapshot = clipsSnapshotJSON(clips)
		if clips[idx].FreezeDurationSec > 0 {
			return errReverseHeldFrame
		}
		clips[idx].Reverse = body.Reverse
		if perr := s.d.Store.PushHistoryAndReplaceTx(pid, clipsToInputs(clips)); perr != nil {
			return perr
		}
		var rlerr error
		result, rlerr = s.d.Store.ListClips(pid)
		return rlerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		if errors.Is(err, errClipNotFound) || errors.Is(err, errReverseHeldFrame) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": logInternalError("api", err)})
		}
		return
	}
	s.logActionSnapshot(c, pid, "reverse", cid, mustJSON(map[string]any{"reverse": body.Reverse}), beforeSnapshot, clipsSnapshotJSON(result))
	c.JSON(200, gin.H{"clips": result})
}

// listActionsHandler 返回项目用户操作历史 (L-07)。
func (s *server) listActionsHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权读取他人操作历史）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	// limit 上限 500，防止拉取整个 user_actions 表（含 before_state/after_state 大 JSON）造成内存放大
	const maxActionsLimit = 500
	limit := 100
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
			if limit > maxActionsLimit {
				limit = maxActionsLimit
			}
		}
	}
	list, err := s.d.Store.ListActions(pid, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"actions": list})
}

// actionSummaryHandler 返回项目用户操作摘要统计 (L-07)。
func (s *server) actionSummaryHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权读取他人操作摘要）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	sum, err := s.d.Store.ActionSummary(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.JSON(http.StatusOK, sum)
}

// actionTimelineHandler 返回项目操作历史按时间升序排列（最早在前），最多 200 条 (Task 4.1 Step 2)。
// 用于操作时间线 UI 展示。只读端点不续期会话锁。
func (s *server) actionTimelineHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权操作他人项目）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	list, err := s.d.Store.ListActionTimeline(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"actions": list})
}

// actionReportHandler 返回项目操作历史的聚合报告 (Task 4.1 Step 3)：
//   - adoption: AI 建议采纳统计 (total/accepted/rejected/pending)
//   - action_distribution: 按 action_type 分组的操作计数
//   - edit_duration_sec: 首个 user_action.created_at 到末个的总编辑时长（秒）
//   - total_actions: 操作总数
//
// 只读端点不续期会话锁。
func (s *server) actionReportHandler(c *gin.Context) {
	pid := pathID(c)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	total, accepted, rejected, pending, err := s.d.Store.GetAdoptionRate(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	// 复用 ActionSummary 拉取 by_type 分布与总数，避免重复实现聚合 SQL
	sum, err := s.d.Store.ActionSummary(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	// 计算编辑时长：首个到末个 user_action 的 created_at 差（秒）
	// 用 MIN/MAX 聚合查询替代 ListActionTimeline 全量拉取，避免加载 before_state/after_state 大 JSON (L-3 性能优化)
	var editDurSec float64
	firstStr, lastStr, err := s.d.Store.ActionTimeRange(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if firstStr != "" && lastStr != "" && firstStr != lastStr {
		// MIN/MAX 聚合返回 SQLite 原生格式，需用 parseActionTime 兼容解析 (L-3)
		first, err1 := parseActionTime(firstStr)
		last, err2 := parseActionTime(lastStr)
		if err1 == nil && err2 == nil {
			editDurSec = last.Sub(first).Seconds()
			if editDurSec < 0 {
				editDurSec = 0
			}
		}
	}
	// 采纳率：accepted/total，total=0 时为 0（与 getAdoptionRateHandler 计算一致）(H2)
	rate := 0.0
	if total > 0 {
		rate = float64(accepted) / float64(total)
	}
	c.JSON(http.StatusOK, gin.H{
		"adoption": gin.H{
			"total":    total,
			"accepted": accepted,
			"rejected": rejected,
			"pending":  pending,
			"rate":     rate,
		},
		"action_distribution": sum.ByType,
		"edit_duration_sec":   editDurSec,
		"total_actions":       sum.Total,
	})
}

// ---- AI 学习剪辑策略 handlers (L-05) ----

// clipDurationSec 根据 clip 的帧号和 frame_fps 计算时长（秒），fps 无效回退到 30 (L-05)。
func clipDurationSec(c store.Clip) float64 {
	if c.FreezeDurationSec > 0 {
		return c.FreezeDurationSec
	}
	fps := c.FrameFPS
	if fps <= 0 {
		fps = 30
	}
	return float64(c.OutFrame-c.InFrame) / float64(fps)
}

// getAISuggestionHandler 分析用户剪辑习惯并为指定片段生成个性化建议 (L-05)。
// 查询参数：clip_id（必需，指定要分析哪个片段）
// 返回：建议类型、分割点（仅 suggest_split）、提示消息、suggestion_id（仅非 suggest_keep）
func (s *server) getAISuggestionHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权操作他人项目）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	// v3.8 SEC-4: refreshSessionLock 移到归属校验之后，与 importSource/export 等 handler 一致
	s.refreshSessionLock(c, pid)
	clipIDStr := c.Query("clip_id")
	if clipIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clip_id required"})
		return
	}
	clipID, err := strconv.ParseInt(clipIDStr, 10, 64)
	if err != nil || clipID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip_id"})
		return
	}
	// 校验片段归属项目 (H-3 防越权)
	ok, err := s.d.Store.ClipBelongsToProject(clipID, pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	// 分析项目历史模式（返回 clips 一并供查找当前片段，避免重复 ListClips）(M-1)
	stats, clips, err := ai.AnalyzeActionPatterns(pid, s.d.Store)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	var clip *store.Clip
	for i := range clips {
		if clips[i].ID == clipID {
			clip = &clips[i]
			break
		}
	}
	if clip == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	durSec := clipDurationSec(*clip)
	scale := clip.Scale
	if scale == 0 {
		scale = 1.0
	}
	sug := ai.GeneratePersonalizedSuggestion(stats, durSec, clip.Rotation, scale)
	// 非 suggest_keep 创建建议记录（pending 状态），用于追踪采纳率
	// 字段名用 type（与前端 AISuggestionResult.type 约定一致）
	resp := gin.H{
		"type":    sug.Type,
		"at_sec":  sug.AtSec,
		"message": sug.Message,
	}
	if sug.Type != "suggest_keep" {
		// 复用同 clip_id + type 的 pending 记录，避免每次 GET 都新建导致采纳率分母稀释 (M-4)
		existing, gerr := s.d.Store.GetPendingAISuggestion(pid, clipID, sug.Type)
		if gerr != nil {
			log.Printf("get pending ai suggestion failed: %v", gerr)
		}
		if existing != nil {
			resp["suggestion_id"] = existing.ID
		} else {
			sugID, cerr := s.d.Store.CreateAISuggestion(pid, clipID, sug.Type, sug.AtSec)
			if cerr != nil {
				log.Printf("create ai suggestion failed: %v", cerr)
			} else {
				resp["suggestion_id"] = sugID
			}
		}
	}
	c.JSON(http.StatusOK, resp)
}

// getAdoptionRateHandler 返回项目 AI 建议采纳率统计 (L-05)。
// 路径用 /adoption 字面量，避免与 /:sid 路由冲突。
// 用 SQL 聚合（GetAdoptionRate）避免全表拉取后 Go 循环统计 (H-1)。
func (s *server) getAdoptionRateHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后，防止轮询时锁过期
	total, accepted, rejected, pending, err := s.d.Store.GetAdoptionRate(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	rate := 0.0
	if total > 0 {
		rate = float64(accepted) / float64(total)
	}
	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"accepted": accepted,
		"rejected": rejected,
		"pending":  pending,
		"rate":     rate,
	})
}

// acceptAISuggestionHandler 标记建议为已采纳 (L-05)。
// 采纳后该 session 后续操作标记 suggested_by_ai=true，用于统计 AI 建议实际采纳率。
// 仅允许 pending → accepted/rejected 转换，已终态建议不可重复操作 (L-1 状态机)。
func (s *server) acceptAISuggestionHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后
	sid := pathIDFromParam(c, "sid")
	sug, err := s.d.Store.GetAISuggestion(sid)
	if err != nil || sug == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suggestion not found"})
		return
	}
	if sug.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "suggestion not found"})
		return
	}
	// 状态机校验：仅 pending 可被采纳，已 accepted/rejected 返回 409 (L-1)
	if sug.Status != "pending" {
		c.JSON(http.StatusConflict, gin.H{"error": "suggestion already " + sug.Status})
		return
	}
	if err := s.d.Store.UpdateAISuggestionStatus(sid, "accepted"); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	// 标记该 session 后续操作为 AI 建议来源。
	// value 为 time.Now()，定期清理超过 7 天的条目，避免 NAS 24/7 长期运行内存累积 (V33 P2-6)。
	if cookie, err := c.Cookie(cookieName); err == nil && cookie != "" {
		h := sha256.Sum256([]byte(cookie))
		sessionID := hex.EncodeToString(h[:])[:16]
		s.aiSessions.Store(sessionID, time.Now())
	}
	// 记录操作日志 (P2)
	s.logAction(c, pid, "accept_suggestion", sug.ClipID, mustJSON(map[string]any{"suggestion_id": sid, "type": sug.SuggestionType}))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// rejectAISuggestionHandler 标记建议为已拒绝 (L-05)。
// 仅允许 pending → accepted/rejected 转换，已终态建议不可重复操作 (L-1 状态机)。
func (s *server) rejectAISuggestionHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户 (M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后
	sid := pathIDFromParam(c, "sid")
	sug, err := s.d.Store.GetAISuggestion(sid)
	if err != nil || sug == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suggestion not found"})
		return
	}
	if sug.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "suggestion not found"})
		return
	}
	// 状态机校验：仅 pending 可被拒绝，已 accepted/rejected 返回 409 (L-1)
	if sug.Status != "pending" {
		c.JSON(http.StatusConflict, gin.H{"error": "suggestion already " + sug.Status})
		return
	}
	if err := s.d.Store.UpdateAISuggestionStatus(sid, "rejected"); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	// 记录操作日志 (P2)
	s.logAction(c, pid, "reject_suggestion", sug.ClipID, mustJSON(map[string]any{"suggestion_id": sid, "type": sug.SuggestionType}))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// listMarkersHandler 返回项目的所有标记点 (L-16)。
func (s *server) listMarkersHandler(c *gin.Context) {
	list, meta, err := s.d.Store.ReadMarkers(c.Request.Context(), pathID(c))
	if err != nil {
		writeHistoryError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, struct {
		store.HistoryMeta
		Markers []store.Marker `json:"markers"`
	}{meta, list})
}

// addMarkerHandler 添加标记点 (L-16)。
// 切片40: 调用 PushHistory 支持 undo 恢复被覆盖前的状态。
func (s *server) addMarkerHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	var body struct {
		PositionSec float64 `json:"position_sec"`
		Label       string  `json:"label"`
		Color       string  `json:"color"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if body.PositionSec < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position_sec must be >= 0"})
		return
	}
	// 参数上限校验：position_sec 不超过 MaxMarkerPositionSec，label/color 长度限制
	if body.PositionSec > store.MaxMarkerPositionSec || len(body.Label) > 200 || len(body.Color) > 32 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid marker params"})
		return
	}
	// P0-2 v3.7 R3: 用 WithLock 串行化「快照 → AddMarker」整段临界区，防止两个并发 addMarker
	// 各自独立 PushHistory 拍到相同 before 快照，后写覆盖前写 undo 点，导致 undo 栈错乱。
	var m store.Marker
	if werr := s.withEditLock(c, pid, func() error {
		return s.d.Store.EditSnapshot(c.Request.Context(), pid, func(tx *sql.Tx) (bool, error) {
			mk, err := store.AddMarkerInTx(tx, pid, body.PositionSec, body.Label, body.Color)
			if err != nil {
				return false, err
			}
			m = *mk
			return true, nil
		})
	}); werr != nil {
		if writeHistoryFenceError(c, werr) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	c.JSON(http.StatusCreated, m)
}

// deleteMarkerHandler 删除标记点 (L-16)。
func (s *server) deleteMarkerHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P1-后端1)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	mid := pathIDFromParam(c, "mid")
	// P0-2 v3.7 R3: 同 addMarker，WithLock 串行化快照+删除，PushHistory 错误不吞
	if werr := s.withEditLock(c, pid, func() error {
		return s.d.Store.EditSnapshot(c.Request.Context(), pid, func(tx *sql.Tx) (bool, error) {
			return store.DeleteMarkerInTx(tx, mid, pid)
		})
	}); werr != nil {
		if writeHistoryFenceError(c, werr) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---------------------------------------------------------------------------
// Keyframe handlers (L-20)

// Keyframe ranges use canvas fractions, a scale factor, or degrees.
var keyframeValueRange = map[string][2]float64{
	"tx": {-2, 2}, "ty": {-2, 2}, "scale": {0.1, 10}, "rotation": {-3600, 3600},
	"brightness": {-1, 1}, "contrast": {0, 3}, "saturation": {0, 3},
}

// validateKeyframeValue 校验关键帧 value 是否在属性对应范围内 (D10 v3.4)。
// 同时拒绝 NaN/Infinity（JSON 解码可能产生），防止污染 sendcmd 文件导致 ffmpeg 失败。
func validateKeyframeValue(property string, value float64) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	rng, ok := keyframeValueRange[property]
	if !ok {
		return false
	}
	return value >= rng[0] && value <= rng[1]
}

// keyframeEasingWhitelist 允许的缓动函数白名单 (M-3)。
var keyframeEasingWhitelist = map[string]bool{
	"linear": true, "ease_in": true, "ease_out": true, "ease_in_out": true,
}

// listKeyframesHandler 返回指定片段的所有关键帧 (L-20)。
func (s *server) listKeyframesHandler(c *gin.Context) {
	kfs, meta, err := s.d.Store.ReadKeyframes(c.Request.Context(), pathID(c), pathIDFromParam(c, "cid"))
	if errors.Is(err, store.ErrClipNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	if err != nil {
		writeHistoryError(c, err)
		return
	}
	// Protect preview from unsupported historical or externally written values.
	filtered := kfs[:0]
	for _, kf := range kfs {
		if validateKeyframeValue(kf.Property, kf.Value) {
			filtered = append(filtered, kf)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, struct {
		store.HistoryMeta
		Keyframes []store.Keyframe `json:"keyframes"`
	}{meta, filtered})
}

// addKeyframeHandler 为片段添加关键帧 (L-20)。
func (s *server) addKeyframeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	cid := pathIDFromParam(c, "cid")
	// 校验片段归属项目 (H-3 防越权)
	ok, err := s.d.Store.ClipBelongsToProject(cid, pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
		return
	}
	var body struct {
		Property string  `json:"property"`
		TimeSec  float64 `json:"time_sec"`
		Value    float64 `json:"value"`
		Easing   string  `json:"easing"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	if _, ok := keyframeValueRange[body.Property]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid property"})
		return
	}
	// D7 v3.4: time_sec 双向校验 [0, MaxKeyframeTimeSec]，与 addMarkerHandler 一致
	if body.TimeSec < 0 || body.TimeSec > store.MaxKeyframeTimeSec {
		c.JSON(http.StatusBadRequest, gin.H{"error": "time_sec out of range"})
		return
	}
	// D10 v3.4: value 范围校验（按属性分组）+ 拒绝 NaN/Infinity
	if !validateKeyframeValue(body.Property, body.Value) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "value out of range for property"})
		return
	}
	easing := body.Easing
	if easing == "" {
		easing = "linear"
	}
	if !keyframeEasingWhitelist[easing] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid easing"})
		return
	}
	// P0-3 v3.7 R3: 关键帧写操作纳入 WithLock 串行化+PushHistory 记录快照，使关键帧增删改可撤销。
	// 此前关键帧修改完全无快照、无锁，undo 时关键帧不会回滚导致片段与关键帧状态错位。
	var kf store.Keyframe
	if werr := s.withEditLock(c, pid, func() error {
		owned, err := s.d.Store.ClipBelongsToProject(cid, pid)
		if err != nil {
			return err
		}
		if !owned {
			return store.ErrClipNotFound
		}
		return s.d.Store.EditSnapshot(c.Request.Context(), pid, func(tx *sql.Tx) (bool, error) {
			k, err := store.AddKeyframeInTx(tx, cid, body.Property, body.TimeSec, body.Value, easing)
			if err != nil {
				return false, err
			}
			kf = *k
			return true, nil
		})
	}); werr != nil {
		if errors.Is(werr, store.ErrClipNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
			return
		}
		if writeHistoryFenceError(c, werr) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	c.JSON(http.StatusCreated, kf)
}

// updateKeyframeHandler 更新关键帧的 value 和/或 easing (L-20)。
func (s *server) updateKeyframeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	kid := pathIDFromParam(c, "kid")
	// 校验关键帧归属项目 (H-3 防越权)
	ok, err := s.d.Store.KeyframeBelongsToProject(kid, pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "keyframe not found"})
		return
	}
	var body struct {
		Value   *float64 `json:"value"`
		Easing  *string  `json:"easing"`
		TimeSec *float64 `json:"time_sec"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
		return
	}
	// value 为 nil 时从 DB 读取当前值，避免单独更新 easing 时误置 0 (B11)
	// 始终先 GetKeyframe 以获取 property（D10 v3.4 value 范围校验需要按属性分组）
	// v3.8 P2-6: GetKeyframe 移入 WithLock 内，消除 TOCTOU（并发 deleteKeyframe 会导致 UpdateKeyframe 静默更新 0 行）
	easing := ""
	if body.Easing != nil {
		easing = *body.Easing
		if !keyframeEasingWhitelist[easing] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid easing"})
			return
		}
	}
	if body.TimeSec != nil && (*body.TimeSec < 0 || *body.TimeSec > store.MaxKeyframeTimeSec) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "time_sec out of range"})
		return
	}
	// P0-3 v3.7 R3: 关键帧更新纳入 WithLock 串行化+PushHistory，使关键帧修改可撤销
	var validationErr *httpError
	if werr := s.withEditLock(c, pid, func() error {
		existing, err := s.d.Store.GetKeyframe(kid)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				validationErr = &httpError{code: http.StatusNotFound, msg: "keyframe not found"}
			} else {
				return err
			}
			return nil
		}
		var value float64
		if body.Value != nil {
			value = *body.Value
			// D10 v3.4: value 范围校验（按 existing.Property 分组）+ 拒绝 NaN/Infinity
			if !validateKeyframeValue(existing.Property, value) {
				validationErr = &httpError{code: http.StatusBadRequest, msg: "value out of range for property"}
				return nil
			}
		} else {
			value = existing.Value
		}
		return s.d.Store.EditSnapshot(c.Request.Context(), pid, func(tx *sql.Tx) (bool, error) {
			changed, err := store.UpdateKeyframeInTx(tx, kid, value, easing)
			if err != nil || body.TimeSec == nil {
				return changed, err
			}
			moved, err := store.RetimeKeyframeInTx(tx, kid, *body.TimeSec)
			return changed || moved, err
		})
	}); werr != nil {
		if writeHistoryFenceError(c, werr) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	if validationErr != nil {
		c.JSON(validationErr.code, gin.H{"error": validationErr.msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// deleteKeyframeHandler 删除关键帧 (L-20)。
func (s *server) deleteKeyframeHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户，防越权操作他人项目 (P0)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(404, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid)
	kid := pathIDFromParam(c, "kid")
	// 校验关键帧归属项目 (H-3 防越权)
	ok, err := s.d.Store.KeyframeBelongsToProject(kid, pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "keyframe not found"})
		return
	}
	// P0-3 v3.7 R3: 关键帧删除纳入 WithLock+PushHistory
	if werr := s.withEditLock(c, pid, func() error {
		owned, err := s.d.Store.KeyframeBelongsToProject(kid, pid)
		if err != nil {
			return err
		}
		if !owned {
			return sql.ErrNoRows
		}
		return s.d.Store.EditSnapshot(c.Request.Context(), pid, func(tx *sql.Tx) (bool, error) {
			return store.DeleteKeyframeInTx(tx, kid)
		})
	}); werr != nil {
		if errors.Is(werr, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "keyframe not found"})
			return
		}
		if writeHistoryFenceError(c, werr) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", werr)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---------------------------------------------------------------------------
// AI 计划端点 (L-06)

// generateAIPlanHandler 收集素材元数据，预创建 ai_plans 记录（status='generating'），
// 立即返回 202 + {id, status}，后台 goroutine 调用 LLM 完成生成 (v5.20 P2-Perf-1)。
// LLM 客户端未配置时同步返回 503（保持原行为，不预创建记录避免脏数据）。
func (s *server) generateAIPlanHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权消耗 LLM 配额）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后
	if s.d.LLMClient == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "AI service not configured"})
		return
	}
	// 收集 ready 状态素材的元数据
	srcs, err := s.d.Store.ListSources(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	var planInput llm.PlanInput
	for _, src := range srcs {
		if src.Status != "ready" {
			continue
		}
		planInput.Sources = append(planInput.Sources, llm.SourceMeta{
			DurationSec: src.DurationSec,
			FPS:         src.Fps,
			Width:       src.Width,
			Height:      src.Height,
			Codec:       src.Codec,
			Bitrate:     strconv.Itoa(src.Bitrate),
			HasAudio:    src.WaveformPath != "",
		})
	}
	// F2 修复：将当前时间线片段（含稳定 id 与时长）一并交给 LLM，使其以 clip_id 引用目标片段，
	// 避免 plan 生成后用户编辑导致数组下标漂移（clip_index 失真）。
	if cls, lerr := s.d.Store.ListClips(pid); lerr == nil {
		for _, cl := range cls {
			if cl.FrameFPS <= 0 {
				if index := slices.IndexFunc(srcs, func(src store.Source) bool { return src.ID == cl.SourceID }); index >= 0 {
					cl.FrameFPS = effectiveFPS(srcs[index].Fps, s.d.FPS)
				}
			}
			planInput.Clips = append(planInput.Clips, aiPlanClipMeta(cl, s.d.FPS))
		}
	}
	// 原子预创建 ai_plans 记录，避免独立 COUNT + INSERT 的并发竞态。
	// 后台 goroutine 完成后通过 UpdateAIPlanResult 更新为 'pending' / 'failed'。
	planID, created, err := s.d.Store.CreateGeneratingAIPlanIfAbsent(pid, "{}")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if !created {
		c.JSON(http.StatusConflict, gin.H{"error": "AI plan is already generating, please wait"})
		return
	}
	// 启动后台 goroutine 异步调用 LLM；context 派生自 shutdownCtx，进程关闭时取消。
	// v5.21 CORR-8: 通过 goAIPlanGeneration 跟踪到 aiPlanWg，shutdown 时 WaitBackgroundTimeout 等待完成。
	s.goAIPlanGeneration(pid, planID, planInput)
	c.JSON(http.StatusAccepted, gin.H{"id": planID, "status": "generating"})
}

// goAIPlanGeneration v5.21 CORR-8: 启动 runAIPlanGeneration goroutine 并计入 aiPlanWg。
// WaitBackgroundTimeout 内部并行 wait bgWG + aiPlanWg，确保进程关闭前 goroutine 完成
// 或被 shutdownCtx 取消后才关闭 store，避免 st.Close() 之后写已关 DB 触发 panic。
func (s *server) goAIPlanGeneration(projectID int64, planID int64, planInput llm.PlanInput) {
	s.aiPlanWg.Add(1)
	go func() {
		defer s.aiPlanWg.Done()
		s.runAIPlanGeneration(projectID, planID, planInput)
	}()
}

// truncateForLog 截断字符串至 maxLen 字符，超出则追加 "...(truncated)" 后缀（14 字符）。
// 用于错误日志/DB last_error 字段，防 4MB LLM 响应体撑爆日志文件或 DB。
// v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6: 统一 4 处错误路径的截断逻辑，避免重复 if-truncate 模式。
// 截断后总长度 = maxLen + 14（后缀），调用方按 maxLen=500 → 总长 514 预期。
func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...(truncated)"
}

// runAIPlanGeneration 后台 goroutine：调用 LLM 生成计划并更新 ai_plans 记录 (v5.20 P2-Perf-1)。
// 成功 → status='pending' + plan_json=LLM 输出 + last_error=”;
// 失败 → status='failed' + plan_json=” + last_error=错误描述。
// 90s 超时：覆盖 LLM client 内部 30s HTTP 超时 + 1 次重试 + 2s 退避 = 62s 最坏情况 (P1-性能1)。
// v5.20 对抗审核 CORR-1/SEC-1/PERF-6/TC-1/DRIFT-1 修复：补 defer recover() panic 兜底，
// 与既有 4 处 goroutine（processImport/export/SSE/updateWeightsForAction）模式一致；
// panic 时将 status 升级为 'failed' + last_error='internal panic: ...'，避免记录永久卡在 'generating'。
// v5.25 P2-SEC-3/P2-LOG-1/PERF-P2-6: 统一用 truncateForLog 截断 merr/uerr/panicMsg，
// marshal 失败路径 merr 新增截断（原遗漏），4 处 uerr 日志新增截断（原遗漏），
// panic 路径 r 仅 Sprintf 一次复用（原两次 Sprintf 产生 4MB 二次复制）。
func (s *server) runAIPlanGeneration(projectID int64, planID int64, planInput llm.PlanInput) {
	defer func() {
		if r := recover(); r != nil {
			// v5.25 PERF-P2-6: r 仅 Sprintf 一次复用，避免原两次 Sprintf（panicLogMsg + panicMsg）产生 4MB 二次复制。
			// v5.24 P2-SEC-1: panic 日志截断至 500 字符，与 panicMsg 截断逻辑一致。
			rStr := fmt.Sprintf("%v", r)
			log.Printf("runAIPlanGeneration panic planID=%d: %s", planID, truncateForLog(rStr, 500))
			// v5.21 SEC-21-2: shutdownCtx 取消（进程关闭）时跳过写入，
			// 避免 st.Close() 之后写已关 DB 触发 "sql: database is closed" 二次 panic。
			if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
				log.Printf("runAIPlanGeneration panic during shutdown (planID=%d), skip UpdateAIPlanResult", planID)
				return
			}
			// v5.21 SEC-21-1: panic 时强制将 status 升级为 'failed'，避免记录永久卡在 'generating'。
			// 与正常错误路径一致，last_error 截断至 500 字符防 4MB 响应体撑爆 DB。
			panicMsg := sanitizeClientError(truncateForLog("internal panic: "+rStr, 500))
			// v5.23 P2-NEW-2: 与其他 3 处路径（LLM 错误/marshal 失败/成功）一致，
			// 记录 UpdateAIPlanResult 错误而非忽略，便于诊断 DB 写入失败。
			// v5.25 P2-LOG-1: uerr 日志截断至 500 字符，防 DB 错误消息撑爆日志文件。
			if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", panicMsg); uerr != nil {
				log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed after panic (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
			}
		}
	}()
	ctx, cancel := s.jobContext(90 * time.Second)
	defer cancel()

	output, err := s.d.LLMClient.GeneratePlan(ctx, planInput)
	if err != nil {
		// v5.21 CORR-8: shutdownCtx 取消（进程关闭）时跳过写入，
		// 避免 st.Close() 之后写已关 DB 触发 "sql: database is closed" panic。
		// 残留 'generating' 记录会在下次启动期被 RecoverStaleGeneratingPlans 升级为 'failed'。
		// 注意：仅检查 shutdownCtx.Err()，jobContext 自身 90s 超时仍应写入 'failed' 供前端展示。
		if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
			log.Printf("runAIPlanGeneration: shutdownCtx canceled (planID=%d), skip UpdateAIPlanResult", planID)
			return
		}
		// 失败：将 status 升级为 'failed'，写入 last_error 供前端展示「重试」提示
		// v5.20 SEC-2 修复：LLM 错误消息可能含 4MB 响应体，截断至 500 字符与 export 惯例对齐
		errMsg := sanitizeClientError(truncateForLog(llm.SafePlanError(err), 500))
		if errMsg == "" {
			errMsg = "unknown error"
		}
		// v5.25 P2-LOG-1: uerr 日志截断至 500 字符，防 DB 错误消息撑爆日志文件。
		if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", errMsg); uerr != nil {
			log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
		}
		return
	}
	// v5.21 CORR-8: LLM 成功返回，但 shutdownCtx 可能在 GeneratePlan 期间被取消（进程关闭），
	// 此时仍跳过写入，避免写已关 DB。
	if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
		log.Printf("runAIPlanGeneration: shutdownCtx canceled after LLM success (planID=%d), skip UpdateAIPlanResult", planID)
		return
	}
	// provider 只负责生成；所有输出必须在统一 API 状态边界通过业务校验后才能进入 pending。
	if err := llm.ValidatePlanOutput(planInput, output); err != nil {
		// 校验发生在 provider 返回之后，关闭信号可能在校验期间到达；与其他结果写入路径保持一致。
		if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
			log.Printf("runAIPlanGeneration: shutdownCtx canceled after validation failure (planID=%d), skip UpdateAIPlanResult", planID)
			return
		}
		if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", "AI 计划输出无效"); uerr != nil {
			log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed after validation (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
		}
		return
	}
	// 成功：序列化 plan_json 并更新为 'pending'（前端看到 pending 即可 apply/reject）
	planBytes, merr := json.Marshal(output)
	if merr != nil {
		// v5.24 P2-CORR-2: 与 panic/LLM 错误/成功 3 处路径一致，marshal 失败也检查 shutdownCtx。
		// 防御性深度：实际 TOCTOU 窗口被上方 success-path 检查消除，
		// 但与其他 3 处路径保持一致，未来若 success-path 检查被移除或重构仍有保护。
		if s.shutdownCtx != nil && s.shutdownCtx.Err() != nil {
			log.Printf("runAIPlanGeneration: shutdownCtx canceled at marshal failure (planID=%d), skip UpdateAIPlanResult", planID)
			return
		}
		// v5.25 P2-SEC-3: marshal 失败路径 merr 截断至 500 字符，与 panic/LLM 错误路径截断一致。
		// 原 "marshal plan output: "+merr.Error() 未截断，若 merr 含 4MB 响应体会撑爆 DB last_error。
		marshalErrMsg := sanitizeClientError(truncateForLog("marshal plan output: "+merr.Error(), 500))
		// v5.25 P2-LOG-1: uerr 日志截断至 500 字符，防 DB 错误消息撑爆日志文件。
		if uerr := s.d.Store.UpdateAIPlanResult(planID, "", "failed", marshalErrMsg); uerr != nil {
			log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
		}
		return
	}
	// v5.25 P2-LOG-1: uerr 日志截断至 500 字符，防 DB 错误消息撑爆日志文件。
	if uerr := s.d.Store.UpdateAIPlanResult(planID, string(planBytes), "pending", ""); uerr != nil {
		log.Printf("runAIPlanGeneration: UpdateAIPlanResult failed (planID=%d): %s", planID, truncateForLog(uerr.Error(), 500))
	}
}

// getAIPlanStatusHandler GET /api/projects/:id/ai-plans/:pid：返回 plan 完整信息 (v5.20 P2-Perf-1)。
// 用于前端轮询异步生成进度：'generating' 表示进行中，'pending' 表示完成可 apply/reject，
// 'failed' 表示生成失败（last_error 含原因），'applied' / 'rejected' 表示已处置。
// v5.20 对抗审核 PERF-1 修复：响应头设置 Cache-Control: no-store 防止浏览器/代理缓存轮询响应，
// 避免前端拿到旧 status='generating' 直到 304 失效导致 UX 卡顿或误判超时。
func (s *server) getAIPlanStatusHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
	pid := pathID(c)
	// 校验项目归属当前用户（防越权读取 plan）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	// v5.21 SEC-6: 与 listClips 轮询场景惯例对齐，长时间轮询期间刷新 session lock，
	// 避免用户在另一端被踢下线导致轮询 401。
	s.refreshSessionLock(c, pid)
	planID := pathIDFromParam(c, "pid")
	plan, err := s.d.Store.GetAIPlan(planID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if plan == nil || plan.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	clientPlan := *plan
	clientPlan.LastError = sanitizeClientError(clientPlan.LastError)
	c.JSON(http.StatusOK, &clientPlan)
}

// cleanupAIPlansHandler v5.21 SEC-4 + PERF-3: 手动触发 ai_plans 表清理。
// 删除 applied/rejected/failed 且 created_at < now-keepDays 的记录，分批 LIMIT 100 避免锁表。
// 鉴权：requireAuth 中间件已保证登录；body.keep_days 可选，默认 7，范围 [0, 365]。
// 响应：200 + {deleted: N}。
func (s *server) cleanupAIPlansHandler(c *gin.Context) {
	var body struct {
		KeepDays *int `json:"keep_days"`
	}
	// 允许空 body：使用 ShouldBindJSON 不自动写 400 响应
	_ = c.ShouldBindJSON(&body)
	keepDays := 7
	if body.KeepDays != nil {
		// 范围校验：负数视为默认 7；上界 365 天避免误删全表
		if *body.KeepDays < 0 {
			keepDays = 7
		} else if *body.KeepDays > 365 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "keep_days too large (max 365)"})
			return
		} else {
			keepDays = *body.KeepDays
		}
	}
	n, err := s.d.Store.CleanupOldAIPlans(keepDays)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("cleanup-ai-plans", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": n})
}

// getAIPlanLightweightStatusHandler v5.21 PERF-4: 轻量状态轮询端点。
// 仅返回 { status, last_error? }，不含 plan_json，适合前端 2s 轮询。
// v5.21 PERF-3 修订：原注释「< 100 字节」不准确——last_error 截断至 500 字符后，
// 最坏响应体可达 ~520 字节（仍远小于完整 plan_json 通常的 4-20KB）。
// 完成时（status=pending/failed）前端再调原 GET /ai-plans/:pid 获取完整 plan_json 一次。
// 保留原端点不变以兼容 v5.20 客户端；新端点同样设 Cache-Control: no-store。
func (s *server) getAIPlanLightweightStatusHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
	pid := pathID(c)
	// 校验项目归属当前用户（防越权读取 plan status）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	// v5.21 SEC-6: 与 getAIPlanStatusHandler 一致，长时间轮询期间刷新 session lock
	s.refreshSessionLock(c, pid)
	planID := pathIDFromParam(c, "pid")
	plan, err := s.d.Store.GetAIPlan(planID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if plan == nil || plan.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	// 仅返回 status + last_error，不含 plan_json
	resp := gin.H{"status": plan.Status}
	if plan.LastError != "" {
		resp["last_error"] = sanitizeClientError(plan.LastError)
	}
	c.JSON(http.StatusOK, resp)
}

// resolvePlanClip 按稳定 clip_id 解析目标片段（优先），clip_index 仅作旧版兼容回退 (F2 修复)。
// 返回命中的片段副本、其在当前 tcs 中的下标，以及是否命中。
// 每次应用前都应在「当前」tcs 上重新调用，避免 split/delete 改变数组长度后引用漂移。
func resolvePlanClip(tcs []timeline.TClip, clipID int64, clipIndex int) (timeline.TClip, int, bool) {
	if clipID < 0 {
		return timeline.TClip{}, 0, false
	}
	if clipID != 0 {
		for k := range tcs {
			if tcs[k].ID == clipID {
				return tcs[k], k, true
			}
		}
		return timeline.TClip{}, 0, false
	}
	if clipIndex < 0 || clipIndex >= len(tcs) {
		return timeline.TClip{}, 0, false
	}
	return tcs[clipIndex], clipIndex, true
}

// applyAIPlanHandler 解析 plan_json + schema 校验 + 逐项执行 split/delete/transform/speed (L-06)。
// 冲突项跳过并记录到 skipped 数组；全部冲突或部分冲突时返回 207 多状态。
func (s *server) applyAIPlanHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权重写 clips，apply 会调用 PushHistoryAndReplaceTx）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后
	planID := pathIDFromParam(c, "pid")
	plan, err := s.d.Store.GetAIPlan(planID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if plan == nil || plan.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	// v5.20 对抗审核 CORR-7/CORR-12 修复：拒绝 'generating' 状态计划 apply，
	// 避免 plan_json='{}' 时 apply 解析失败 + 误导性 skipped reason。
	if plan.Status != "pending" {
		if plan.Status != "applied" {
			c.JSON(http.StatusConflict, gin.H{"error": "plan is not pending", "status": plan.Status})
			return
		}
		// applied 计划保持幂等返回 200。
		cs, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", lerr)})
			return
		}
		c.JSON(http.StatusOK, gin.H{"clips": cs, "skipped": []map[string]any{{"reason": "plan not ready, status=" + plan.Status}}})
		return
	}
	// 解析 plan_json
	var planData struct {
		Version string `json:"version"`
		Items   []struct {
			Action    string             `json:"action"`
			ClipID    int64              `json:"clip_id"` // 稳定片段 ID，优先于 clip_index (F2 修复)
			ClipIndex int                `json:"clip_index"`
			AtSec     float64            `json:"at_sec"`
			Fields    map[string]float64 `json:"fields"`
			Speed     float64            `json:"speed"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(plan.PlanJSON), &planData); err != nil {
		// v4.7: 不回传 json.Unmarshal 细节（可能含超长片段），仅通用文案
		log.Printf("applyAIPlan: invalid plan_json plan=%d: %v", planID, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan_json"})
		return
	}
	if planData.Version != "1" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported plan version"})
		return
	}
	// plan_json items 数量上限保护，防止超大计划滥用事务 (L-06 审核修复)。
	if len(planData.Items) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "too many plan items (max 200)"})
		return
	}
	// P1-2 v3.6: 用 WithLock 串行化「读 clips → 逐项应用计划 → 写回」整段临界区，防 TOCTOU 丢失更新。
	// 锁内二次校验 plan.Status，防止两个并发请求都在锁外看到 'pending' 导致重复应用。
	var result []store.Clip
	var skipped []map[string]any
	var alreadyApplied bool
	var conflictStatus string
	if err := s.withEditLock(c, pid, func() error {
		p, gerr := s.d.Store.GetAIPlan(planID)
		if gerr != nil {
			return gerr
		}
		if p == nil {
			return errors.New("plan not found")
		}
		if p.Status != "pending" {
			if p.Status == "applied" {
				// 并发 apply：另一个请求已经成功应用了此 plan，返回当前 clips 即可（幂等）。
				alreadyApplied = true
				var lerr error
				result, lerr = s.d.Store.ListClips(pid)
				return lerr
			}
			conflictStatus = p.Status
			return nil
		}
		cs, lerr := s.d.Store.ListClips(pid)
		if lerr != nil {
			return lerr
		}
		tcs := toTClips(cs)
		initialClips := slices.Clone(tcs)
		var splits timelineSplits
		for i, item := range planData.Items {
			clip, idx, ok := resolvePlanClip(tcs, item.ClipID, item.ClipIndex)
			if !ok {
				if item.ClipID != 0 {
					skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "clip not found (may have been deleted)"})
				} else {
					skipped = append(skipped, map[string]any{"item_index": i, "clip_index": item.ClipIndex, "reason": "clip_index out of range"})
				}
				continue
			}
			switch item.Action {
			case "split":
				fps, err := s.clipFrameFPS(clip)
				if err != nil {
					return err
				}
				offset, splitOK := (llm.ClipMeta{
					FrameLength: clip.Len(), FrameFPS: fps, Speed: clip.Speed,
					FreezeDurationSec: clip.FreezeDurationSec,
				}).SplitOffset(item.AtSec)
				if !splitOK {
					skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "at_sec out of range"})
					continue
				}
				newTcs, splitErr := splits.apply(tcs, idx, offset, fps)
				if splitErr != nil {
					skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "split failed"})
					continue
				}
				tcs = newTcs
			case "delete":
				tcs = slices.Delete(tcs, idx, idx+1)
			case "transform":
				for name, val := range item.Fields {
					if aerr := applyTransformField(&tcs[idx], name, val); aerr != nil {
						log.Printf("applyAIPlan transform field %s: %v", name, aerr)
						skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "transform failed"})
					}
				}
			case "speed":
				if item.Speed < 0.25 || item.Speed > 4.0 {
					skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "speed out of range"})
					continue
				}
				tcs[idx].Speed = item.Speed
			default:
				skipped = append(skipped, map[string]any{"item_index": i, "clip_id": item.ClipID, "reason": "unknown action"})
			}
		}
		if slices.Equal(initialClips, tcs) {
			if uerr := s.d.Store.UpdateAIPlanStatus(planID, "applied"); uerr != nil {
				return uerr
			}
			var rlerr error
			result, rlerr = s.d.Store.ListClips(pid)
			return rlerr
		}
		result, lerr = splits.save(c.Request.Context(), s.d.Store, pid, tcs, func(tx *sql.Tx, _ []store.Clip) error {
			return store.ApplyPendingAIPlanInTx(tx, pid, planID)
		})
		return lerr
	}); err != nil {
		if writeHistoryFenceError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if conflictStatus != "" {
		c.JSON(http.StatusConflict, gin.H{"error": "plan is not pending", "status": conflictStatus})
		return
	}
	if alreadyApplied {
		c.JSON(http.StatusOK, gin.H{"clips": result, "skipped": []map[string]any{{"reason": "plan already applied"}}})
		return
	}
	s.logAction(c, pid, "apply_ai_plan", planID, "")
	if len(skipped) > 0 {
		c.JSON(http.StatusMultiStatus, gin.H{"clips": result, "skipped": skipped})
		return
	}
	c.JSON(http.StatusOK, gin.H{"clips": result})
}

// applyTransformField 把单个字段应用到 TClip，返回 error 表示字段名不在白名单或值超出范围 (L-06 + P1-后端)。
// 白名单与 transformHandler 一致（仅数值字段；fit_mode/flip_h/flip_v 等非数值字段不在计划支持范围）。
// 范围校验与 transformHandler 一致：brightness -1~1、contrast 0~3、saturation 0~3、temperature -1~1、tint -1~1。
// 超范围的值返回 error，调用方将该项加入 skipped 列表（不污染已应用的其他字段）。
func applyTransformField(tc *timeline.TClip, name string, val float64) error {
	if err := timeline.ValidateTransformField(name, val); err != nil {
		return err
	}
	switch name {
	case "tx":
		tc.TX = val
	case "ty":
		tc.TY = val
	case "scale":
		tc.Scale = val
	case "rotation":
		tc.Rotation = val
	case "brightness":
		tc.Brightness = val
	case "contrast":
		tc.Contrast = val
	case "saturation":
		tc.Saturation = val
	case "temperature":
		tc.Temperature = val
	case "tint":
		tc.Tint = val
	case "fade_in_sec":
		tc.FadeInSec = val
	case "fade_out_sec":
		tc.FadeOutSec = val
	}
	return nil
}

// rejectAIPlanHandler 更新计划状态为 rejected (L-06)。
func (s *server) rejectAIPlanHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权修改 AI 计划状态）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	s.refreshSessionLock(c, pid) // v3.8 SEC-4: 移到归属校验之后
	planID := pathIDFromParam(c, "pid")
	plan, err := s.d.Store.GetAIPlan(planID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if plan == nil || plan.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	var current *store.AIPlan
	var updated bool
	if err := s.d.Store.WithLock(func() error {
		var rejectErr error
		current, updated, rejectErr = s.d.Store.RejectAIPlanIfPending(planID)
		return rejectErr
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	if current == nil || current.ProjectID != pid {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	if updated || current.Status == "rejected" {
		clientPlan := *current
		clientPlan.LastError = sanitizeClientError(clientPlan.LastError)
		c.JSON(http.StatusOK, &clientPlan)
		return
	}
	c.JSON(http.StatusConflict, gin.H{"error": "plan is not pending", "status": current.Status})
}

// listAIPlansHandler 返回项目的所有 AI 计划，按 id 倒序 (L-06)。
func (s *server) listAIPlansHandler(c *gin.Context) {
	pid := pathID(c)
	// 校验项目归属当前用户（防越权读取 AI 计划）(M-安全)
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	plans, err := s.d.Store.ListAIPlans(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("api", err)})
		return
	}
	for i := range plans {
		plans[i].LastError = sanitizeClientError(plans[i].LastError)
	}
	c.JSON(http.StatusOK, gin.H{"plans": plans})
}
