package api

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"videoeditor/internal/media"
)

// frameStrip serves one request-owned thumbnail sheet from the current proxy.
// The ordinary one-frame-per-second sheets remain available at lower zoom.
func (s *server) frameStrip(c *gin.Context) {
	pid, sid := pathID(c), pathIDFromParam(c, "sid")
	if _, ok := s.projectBelongsToUser(pid); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
		return
	}
	page, err := strconv.ParseInt(c.Param("page"), 10, 32)
	if err != nil || page < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid frame strip index"})
		return
	}
	src, err := s.d.Store.GetSource(sid)
	if err != nil || src == nil || src.ProjectID != pid || src.Status != "ready" || src.ProxyPath == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxy not ready"})
		return
	}
	fps := src.Fps
	if !(fps > 0 && fps <= 120) {
		fps = float64(s.d.FPS)
	}
	first := page * media.FramesPerStrip
	if fps <= 0 || !(float64(first) < math.Ceil(src.DurationSec*fps)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "frame strip outside proxy"})
		return
	}

	ctx, cancel := s.jobContext(8 * time.Second)
	defer cancel()
	stop := context.AfterFunc(c.Request.Context(), cancel)
	defer stop()
	// Keep at most one sheet encoding at a time. Obsolete requests can leave
	// the queue as soon as the client goes away.
	select {
	case s.frameStripSlots <- struct{}{}:
		defer func() { <-s.frameStripSlots }()
	case <-ctx.Done():
		return
	}
	lease := s.d.Store.AcquireSourcePathRead([]string{src.ProxyPath})
	defer lease.Release()
	latest, err := s.d.Store.GetSource(sid)
	if err != nil || latest == nil || latest.ProjectID != pid || latest.Status != "ready" ||
		latest.ProxyPath != src.ProxyPath || !s.pathInAllowedDirs(src.ProxyPath) {
		c.JSON(http.StatusConflict, gin.H{"error": "proxy changed"})
		return
	}
	start := math.Max(0, float64(first)/fps-0.000001)
	jpeg, err := media.RenderFrameStrip(ctx, s.d.FFmpegBin, src.ProxyPath, start)
	if err != nil || len(jpeg) == 0 {
		if c.Request.Context().Err() == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "frame strip unavailable"})
		}
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "image/jpeg", jpeg)
}
