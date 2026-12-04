package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"videoeditor/internal/api"
	"videoeditor/internal/auth"
	"videoeditor/internal/config"
	"videoeditor/internal/jobs"
	"videoeditor/internal/llm"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/wshub"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "verify-backup-db" {
		if len(os.Args) != 3 {
			log.Fatal("缺少要校验的项目数据库")
		}
		if err := verifyBackupDatabase(os.Args[2], os.Stderr); err != nil {
			log.Fatal(backupDatabaseDiagnostic(err))
		}
		return
	}
	cfgPath := os.Getenv("CONFIG")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		// The entrypoint snapshots the effective config for this start. The
		// Docker health process has the original container environment.
		if _, err := os.Stat(runtimeConfigPath); err == nil {
			cfgPath = runtimeConfigPath
		}
		if !checkConfiguredHealth(cfgPath) {
			os.Exit(1)
		}
		return
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	dataDirectory := api.CheckDataDirectory(cfg.Server.DataDir)
	log.Printf("data directory check writable=%t publication=%t xattrs=%t", dataDirectory.Writable, dataDirectory.Publication, dataDirectory.Xattrs)
	st, err := store.OpenWithProjectFPS(cfg.Server.DataDir+"/app.db", cfg.Project.DefaultFPS)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	// Read project references before removing any expired staging directories.
	if stagingResult, stagingErr := api.CleanupStaleStaging(cfg.Server.DataDir, st, api.DefaultStagingCleanupAge); stagingErr != nil {
		log.Printf("warning: cleanup stale staging failed: %v", stagingErr)
	} else if stagingResult.Removed+stagingResult.Protected+stagingResult.Pending+stagingResult.Failed > 0 {
		log.Printf("cleanup stale staging: removed=%d protected=%d pending=%d failed=%d", stagingResult.Removed, stagingResult.Protected, stagingResult.Pending, stagingResult.Failed)
	}
	if pending, err := api.RecoverStorageTransfers(st, cfg.Server.DataDir, cfg.Server.ExternalStorageDirs); err != nil {
		log.Fatalf("recover storage transfers: %v", err)
	} else if pending > 0 {
		log.Printf("storage transfers require recovery: pending=%d", pending)
	}
	// Store 打开后恢复 Source 删除留下的 cleanup manifest；单条物理清理失败保留为可重试状态，
	// 不因用户媒体、外部磁盘或临时权限问题阻断服务启动。
	if cleanupN, cleanupErr := api.RecoverSourceCleanup(st, cfg.Server.DataDir, cfg.Server.ExternalStorageDirs); cleanupErr != nil {
		log.Printf("warning: recover source cleanup failed: %v", cleanupErr)
	} else if cleanupN > 0 {
		log.Printf("recovered source cleanup manifests: count=%d", cleanupN)
	}
	// Store 打开后再清理导入发布残留；只有数据库未引用的过期受管产物才允许删除。
	importResult, importErr := api.CleanupStaleImportArtifacts(cfg.Server.DataDir, st, api.DefaultStagingCleanupAge)
	if importErr != nil {
		log.Printf("warning: cleanup stale import artifacts failed: %v", importErr)
	} else if importResult.Removed+importResult.Protected+importResult.Pending+importResult.Failed > 0 {
		log.Printf("cleanup stale import artifacts: removed=%d protected=%d pending=%d failed=%d", importResult.Removed, importResult.Protected, importResult.Pending, importResult.Failed)
	}
	// 历史片段 fps 迁移：把 frame_fps=0 的旧片段从 30fps 基准换算为源真实 fps
	if err := st.MigrateFrameFPS(cfg.Project.DefaultFPS); err != nil {
		log.Fatalf("migrate frame_fps: %v", err)
	}
	if n, err := api.RecoverCompletedExports(st, cfg.Server.DataDir); err != nil {
		log.Printf("warning: recover completed exports: registered=%d error=%T", n, err)
	} else if n > 0 {
		log.Printf("recovered completed exports: count=%d", n)
	}
	if exportsN, sourcesN, err := st.RecoverStaleStatus(); err != nil {
		log.Printf("warning: recover stale status failed: %v", err)
	} else {
		log.Printf("recovered stale status: exports=%d sources=%d", exportsN, sourcesN)
	}
	// v5.20 P2-Perf-1: 启动期恢复崩溃残留的 ai_plans 'generating' 记录，
	// 升级为 'failed' + last_error='程序异常中断，请重试'，前端可展示「重试」按钮。
	if plansN, err := st.RecoverStaleGeneratingPlans(); err != nil {
		log.Printf("warning: recover stale ai_plans failed: %v", err)
	} else if plansN > 0 {
		log.Printf("recovered stale ai_plans: generating=%d", plansN)
	}
	// v5.21 SEC-4 + PERF-3: 启动期清理 7 天前的 applied/rejected/failed 终态记录，
	// 控制 ai_plans 表大小，避免长期运行后查询变慢。pending/generating 不受影响。
	if cleanupN, err := st.CleanupOldAIPlans(7); err != nil {
		log.Printf("warning: cleanup old ai_plans failed: %v", err)
	} else if cleanupN > 0 {
		log.Printf("cleanup old ai_plans: deleted=%d (keepDays=7)", cleanupN)
	}
	encoders := media.SelectEncoders(context.Background(), cfg.FFmpeg.Bin, cfg.FFmpeg.VCodec)
	log.Printf("编码器：成片 %s，4K 成片 %s，预览 %s", encoders.Export, encoders.Export4K, encoders.Proxy)
	a := auth.New(cfg.Auth.Username, cfg.Auth.PasswordHash)
	// 定期清理过期 session 与 aiSessions，避免 map 内存泄漏 (P1-测试2 + V33 P2-6)
	// apiSrv 在下方 NewWithServer 后赋值；ticker 首次触发在 1 小时后，apiSrv 早已就绪。
	var apiSrv *api.Server
	var h http.Handler
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			a.CleanupExpiredSessions()
			if apiSrv != nil {
				apiSrv.CleanupExpiredAISessions()
			}
		}
	}()
	importQueue := jobs.New(2, func(job jobs.Job) {
		log.Printf("processing job %d kind=%s", job.ID, job.Kind)
	})
	wsHub := wshub.New()
	// 根据 LLM 配置构造客户端；provider 为空或其他值时保持 nil，
	// generateAIPlanHandler 会返回 503 "AI service not configured" (L-06)。
	var llmClient llm.Client
	switch cfg.LLM.Provider {
	case "cloud", "hybrid":
		llmClient = llm.NewCloudClient(cfg.LLM.APIKey, cfg.LLM.Endpoint, cfg.LLM.Model)
	case "ollama":
		visionModel := cfg.LLM.VisionModel
		if visionModel == "" {
			visionModel = cfg.LLM.Model
		}
		llmClient = llm.NewOllamaClientWithModels(cfg.LLM.Endpoint, cfg.LLM.PlanModel, visionModel)
	}
	apiSrv, h = api.NewWithServer(api.Deps{
		Store: st, Auth: a,
		FFmpegBin: cfg.FFmpeg.Bin, FFprobe: cfg.FFmpeg.FFprobe, Encoders: encoders,
		DataDir: cfg.Server.DataDir, DataDirectory: dataDirectory, MediaRoots: cfg.Server.MediaRoots,
		FPS:  cfg.Project.DefaultFPS,
		Jobs: importQueue, WS: wsHub,
		SessionLocker:      session.NewWithTTL(30 * time.Minute),
		LLMClient:          llmClient,
		CORSAllowedOrigins: cfg.Server.CORSAllowedOrigins, // v1.5 切片50：CORS 允许的 origin 列表
		CookieSameSite:     cfg.Auth.CookieSameSite,       // v1.5 切片50：Cookie SameSite 策略
		// v5.10: 存储配额与 LRU 清理配置（GB → Bytes 转换）
		// v5.10.1: 移除自动触发（回归 P-06），配置仅用于手动 POST /api/storage/cleanup
		StorageQuotaBytes:     int64(cfg.Server.StorageQuotaGB) * 1024 * 1024 * 1024,
		MinFreeBytes:          int64(cfg.Server.MinFreeGB) * 1024 * 1024 * 1024,
		CleanupThresholdBytes: int64(cfg.Server.CleanupThresholdGB) * 1024 * 1024 * 1024,
		// v5.11: 磁盘空间告警阈值（GB → Bytes），0=禁用告警 banner（向后兼容）
		DiskAlertThresholdBytes: int64(cfg.Server.DiskAlertThresholdGB) * 1024 * 1024 * 1024,
		// v5.12.1: 外部存储目录白名单（转移后的 proxy/strip/waveform 文件所在目录）
		// 配置后 serveFile/stripHandler/waveformHandler 通过 pathInAllowedDirs 同时校验 DataDir 与此列表
		ExternalStorageDirs: cfg.Server.ExternalStorageDirs,
	})
	if n := apiSrv.ResumeRecoveredUploads(importResult.RecoveredUploads); n > 0 {
		log.Printf("resumed completed uploads: count=%d", n)
	}
	// v5.10.1: RunStartupCleanup 已移除（回归 P-06 "系统不自动删除任何文件"）
	mux := http.NewServeMux()
	mux.Handle("/api/", h)
	mux.Handle("/files/", h)
	mux.Handle("/ws/", h)
	instance := os.Getenv(healthInstanceEnv)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if instance != "" {
			w.Header().Set(healthInstanceHeader, instance)
		}
		h.ServeHTTP(w, r)
	})
	registerWebAssets(mux, "web/dist")
	srv := &http.Server{Addr: cfg.Server.Addr, Handler: mux}
	log.Printf("listening on %s", cfg.Server.Addr)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
		// Shutdown 超时表示仍有 HTTP handler 在途；此时不能继续关闭 Store/Queue，
		// 否则 handler 可能在 WaitImports/Add 之后继续写已关闭资源。取消后台 context
		// 后让进程直接退出，保留资源由进程终止回收，下一次启动扫描 staging。
		if apiSrv != nil {
			apiSrv.BeginShutdown()
		}
		return
	}
	// 先取消后台导入/导出 context，再等待导入退出，最后关队列和数据库。
	// ContentHash 基线现在由导入 worker 等待；若先调用 Queue.Close，Close 会同步等待
	// worker，WaitImportsTimeout 的 30s 兜底将无法生效 (V27 P1-V539-IMPORT/PERF-1)。
	if apiSrv != nil {
		apiSrv.BeginShutdown()
	}
	importsDone := true
	backgroundDone := true
	if apiSrv != nil {
		// v5.4: 超时兜底，防止个别 ffmpeg 无视取消导致关停永久阻塞
		importsDone = apiSrv.WaitImportsTimeout(30 * time.Second)
		backgroundDone = apiSrv.WaitBackgroundTimeout(30 * time.Second)
	}
	queueDone := importQueue.CloseTimeout(30 * time.Second)
	if !importsDone || !backgroundDone || !queueDone {
		log.Printf("shutdown: background import worker did not finish before timeout; skip store close")
		return
	}
	st.Close()
	log.Println("server stopped")
}
