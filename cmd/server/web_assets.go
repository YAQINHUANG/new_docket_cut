package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"videoeditor/internal/api"
)

func registerWebAssets(mux *http.ServeMux, distDir string) {
	workerPath := filepath.Join(distDir, "sw.js")
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		script, err := os.ReadFile(workerPath)
		if err != nil {
			switch {
			case os.IsNotExist(err):
				http.NotFound(w, r)
			case os.IsPermission(err):
				http.Error(w, "403 Forbidden", http.StatusForbidden)
			default:
				http.Error(w, "error reading service worker", http.StatusInternalServerError)
			}
			return
		}

		// 构建或回滚可能让文件时间倒退。以将要发送的字节生成 ETag，
		// 并用零时刻关闭此脚本的 Last-Modified/If-Modified-Since 校验。
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(script)))
		http.ServeContent(w, r, "sw.js", time.Time{}, bytes.NewReader(script))
	})

	files := api.StaticCacheControl(http.FileServer(http.Dir(distDir)))
	mux.Handle("/", api.CSPNonceInjector(filepath.Join(distDir, "index.html"), files))
}
