package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

// reversePreview streams a request-owned temporary rendition of a project's proxy.
func (s *server) reversePreview(c *gin.Context) {
	pid, cid := pathID(c), pathIDFromParam(c, "cid")
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	if !s.reversePreviewMu.TryLock() {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "正在生成倒放预览，请稍后重试"})
		return
	}
	defer s.reversePreviewMu.Unlock()
	ctx, cancel := s.jobContext(3 * time.Minute)
	defer cancel()
	stop := context.AfterFunc(c.Request.Context(), cancel)
	defer stop()

	model, err := s.d.Store.ReadExportTimeline(ctx, pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview timeline", err)})
		return
	}
	var clip *store.Clip
	for i := range model.Clips {
		if model.Clips[i].ID == cid {
			clip = &model.Clips[i]
			break
		}
	}
	if clip == nil || !clip.Reverse || clip.FreezeDurationSec > 0 || clip.InFrame >= clip.OutFrame {
		c.JSON(http.StatusNotFound, gin.H{"error": "倒放片段不存在"})
		return
	}
	src, err := s.d.Store.GetSource(clip.SourceID)
	if err != nil || src == nil || src.ProjectID != pid || src.Status != "ready" || src.ProxyPath == "" {
		c.JSON(http.StatusConflict, gin.H{"error": "倒放预览需要已就绪的代理"})
		return
	}
	lease := s.d.Store.AcquireSourcePathRead([]string{src.ProxyPath, src.Proxy480})
	defer lease.Release()
	latest, err := s.d.Store.GetSource(src.ID)
	if err != nil || latest == nil || latest.ProjectID != pid || latest.Status != "ready" || latest.ProxyPath != src.ProxyPath || latest.Proxy480 != src.Proxy480 {
		c.JSON(http.StatusConflict, gin.H{"error": "代理已变化，请重试"})
		return
	}
	if !s.pathInAllowedDirs(src.ProxyPath) {
		c.JSON(http.StatusConflict, gin.H{"error": "倒放预览需要可用的代理"})
		return
	}
	fps := clipEffectiveFPS(*clip, src.Fps, s.d.FPS)
	if fps <= 0 || fps > 1000 {
		c.JSON(http.StatusConflict, gin.H{"error": "倒放预览需要有效帧率"})
		return
	}
	// The 480p preview does not need to decode and downscale the 720p
	// variant when an equivalent ready proxy is already available.
	proxy := src.ProxyPath
	if src.Proxy480 != "" && s.pathInAllowedDirs(src.Proxy480) {
		proxy = src.Proxy480
	}
	meta, err := media.Probe(ctx, s.d.FFprobe, proxy)
	if err != nil && proxy != src.ProxyPath && ctx.Err() == nil {
		proxy = src.ProxyPath
		meta, err = media.Probe(ctx, s.d.FFprobe, proxy)
	}
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": logInternalError("reverse preview probe", err)})
		return
	}
	// Reserve compressed video plus the bounded PCM intermediates and final audio.
	releaseQuota, err := s.reserveStagingQuota(int64(float64(clip.OutFrame-clip.InFrame)/float64(fps)*700_000) + 1_048_576)
	if err != nil {
		c.JSON(http.StatusInsufficientStorage, gin.H{"error": "存储空间不足，无法生成倒放预览"})
		return
	}
	defer releaseQuota()
	releaseLock, err := acquireStagingProcessLock(ctx, s.d.DataDir)
	if err != nil {
		if errors.Is(err, errStagingBusy) {
			c.JSON(http.StatusConflict, gin.H{"error": stagingBusyMessage, "code": stagingBusyCode})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview staging", err)})
		return
	}
	stageRoot := filepath.Join(s.d.DataDir, "export-staging")
	if s.d.DataDir == "" || !s.pathInDataDir(stageRoot) {
		releaseLock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "倒放暂存目录不可用"})
		return
	}
	if err = ensureDir(stageRoot); err != nil {
		releaseLock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview staging", err)})
		return
	}
	dir, err := os.MkdirTemp(stageRoot, fmt.Sprintf("%d-", cid))
	if err != nil {
		releaseLock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview staging", err)})
		return
	}
	stage, err := openOwnedStagingDir(dir, "export")
	if err == nil {
		stage.recordOwner()
	}
	releaseLock()
	defer stage.cleanup(s.d.DataDir, s.d.Store, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview staging", err)})
		return
	}
	if err := media.RenderReversePreview(ctx, s.d.FFmpegBin, proxy, dir, clip.InFrame, clip.OutFrame, fps, meta.HasAudio); err != nil {
		if c.Request.Context().Err() == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("reverse preview encode", err)})
		}
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Type", "video/mp4")
	file, err := stage.root.Open(media.ReversePreviewFileName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": logInternalError("read reverse preview", err)})
		return
	}
	defer file.Close()
	http.ServeContent(c.Writer, c.Request, "reverse-preview.mp4", time.Time{}, file)
}
