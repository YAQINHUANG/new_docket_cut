package main

import (
	"log"
	"net/http"
	"os"

	"videoeditor/internal/api"
	"videoeditor/internal/auth"
	"videoeditor/internal/config"
	"videoeditor/internal/jobs"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
	"videoeditor/internal/wshub"
)

func main() {
	cfgPath := os.Getenv("CONFIG")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	st, err := store.Open(cfg.Server.DataDir + "/app.db")
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	if cfg.FFmpeg.VCodec != "" {
		media.VideoCodec = cfg.FFmpeg.VCodec
	}
	a := auth.New(cfg.Auth.Username, cfg.Auth.PasswordHash)
	importQueue := jobs.New(2, func(job jobs.Job) {
		log.Printf("processing job %d kind=%s", job.ID, job.Kind)
	})
	wsHub := wshub.New()
	h := api.New(api.Deps{
		Store: st, Auth: a,
		FFmpegBin: cfg.FFmpeg.Bin, FFprobe: cfg.FFmpeg.FFprobe,
		DataDir: cfg.Server.DataDir, MediaRoots: cfg.Server.MediaRoots,
		FPS:  cfg.Project.DefaultFPS,
		Jobs: importQueue, WS: wsHub,
		SessionLocker: session.New(),
	})
	mux := http.NewServeMux()
	mux.Handle("/api/", h)
	mux.Handle("/files/", h)
	mux.Handle("/ws/", h)
	mux.Handle("/health", h)
	mux.Handle("/", api.StaticCacheControl(http.FileServer(http.Dir("web/dist"))))
	log.Printf("listening on %s", cfg.Server.Addr)
	log.Fatal(http.ListenAndServe(cfg.Server.Addr, mux))
}
