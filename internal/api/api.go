package api

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

type Deps struct {
	Store      *store.Store
	Auth       *auth.Auth
	FFmpegBin  string
	FFprobe    string
	DataDir    string
	MediaRoots []string
	FPS        int
}

type expState struct {
	Status string `json:"status"`
	File   string `json:"file,omitempty"`
}

type server struct {
	d       Deps
	mu      sync.Mutex
	exports map[int64]*expState
}

const cookieName = "vsession"

func New(d Deps) http.Handler {
	if d.FPS <= 0 {
		d.FPS = 30
	}
	s := &server{d: d, exports: map[int64]*expState{}}
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.POST("/api/login", s.login)
	r.POST("/api/logout", s.logout)
	authed := r.Group("/api", s.requireAuth)
	authed.POST("/projects", s.createProject)
	authed.GET("/projects", s.listProjects)
	authed.POST("/projects/:id/sources/import", s.importSource)
	authed.GET("/projects/:id/sources", s.listSources)
	authed.POST("/projects/:id/clips", s.appendClip)
	authed.GET("/projects/:id/clips", s.listClips)
	authed.POST("/projects/:id/export", s.export)
	authed.GET("/projects/:id/export", s.exportStatus)
	r.GET("/files/*path", s.serveFile)
	return r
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
	if !s.d.Auth.Check(body.Username, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	tok := s.d.Auth.NewSession()
	c.SetCookie(cookieName, tok, 7*24*3600, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"username": body.Username})
}

func (s *server) logout(c *gin.Context) {
	if tok, err := c.Cookie(cookieName); err == nil {
		s.d.Auth.DropSession(tok)
	}
	c.SetCookie(cookieName, "", -1, "/", "", false, true)
	c.Status(http.StatusOK)
}

func (s *server) createProject(c *gin.Context) {
	var body struct{ Name string }
	c.BindJSON(&body)
	if body.Name == "" {
		body.Name = "Untitled"
	}
	p, err := s.d.Store.CreateProject(body.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (s *server) listProjects(c *gin.Context) {
	list, err := s.d.Store.ListProjects()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"projects": list})
}

func (s *server) importSource(c *gin.Context) {
	pid := pathID(c)
	var body struct{ Path string }
	c.BindJSON(&body)
	if !s.pathAllowed(body.Path) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path not under media_roots"})
		return
	}
	src, err := s.d.Store.CreateSource(pid, body.Path)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	go s.generateProxy(src)
	c.JSON(http.StatusAccepted, src)
}

func (s *server) generateProxy(src *store.Source) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	proxy := filepath.Join(s.d.DataDir, "proxy", strconv.FormatInt(src.ID, 10)+".mp4")
	ensureDir(filepath.Dir(proxy))
	if err := media.Run(ctx, s.d.FFmpegBin, media.ProxyArgs(src.Path, proxy)); err != nil {
		s.d.Store.UpdateSourceProxy(src.ID, "", 0, "failed")
		return
	}
	dur, _ := media.ProbeDurationSec(ctx, s.d.FFprobe, proxy)
	s.d.Store.UpdateSourceProxy(src.ID, proxy, dur, "ready")
}

func (s *server) listSources(c *gin.Context) {
	list, err := s.d.Store.ListSources(pathID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sources": list})
}

func (s *server) appendClip(c *gin.Context) {
	pid := pathID(c)
	var body struct {
		SourceID int64 `json:"source_id"`
	}
	c.BindJSON(&body)
	src, err := s.d.Store.GetSource(body.SourceID)
	if err != nil || src.Status != "ready" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source not ready"})
		return
	}
	outFrame := timeline.SecondsToFrames(src.DurationSec, s.d.FPS)
	clip, err := s.d.Store.AppendClip(pid, body.SourceID, 0, outFrame)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, clip)
}

func (s *server) listClips(c *gin.Context) {
	list, err := s.d.Store.ListClips(pathID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"clips": list})
}

func (s *server) export(c *gin.Context) {
	pid := pathID(c)
	clips, _ := s.d.Store.ListClips(pid)
	if len(clips) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no clips"})
		return
	}
	var ec []media.ExportClip
	for _, cl := range clips {
		src, err := s.d.Store.GetSource(cl.SourceID)
		if err != nil || src.ProxyPath == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "source proxy missing"})
			return
		}
		ec = append(ec, media.ExportClip{
			ProxyPath: src.ProxyPath,
			InSec:     timeline.FramesToSeconds(cl.InFrame, s.d.FPS),
			OutSec:    timeline.FramesToSeconds(cl.OutFrame, s.d.FPS),
		})
	}
	out := filepath.Join(s.d.DataDir, "export", strconv.FormatInt(pid, 10)+".mp4")
	ensureDir(filepath.Dir(out))
	s.setExport(pid, &expState{Status: "running"})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
		defer cancel()
		if err := media.Run(ctx, s.d.FFmpegBin, media.ExportArgs(ec, out)); err != nil {
			s.setExport(pid, &expState{Status: "failed"})
			return
		}
		s.setExport(pid, &expState{Status: "done", File: "/files/export/" + strconv.FormatInt(pid, 10) + ".mp4"})
	}()
	c.JSON(http.StatusAccepted, gin.H{"status": "running"})
}

func (s *server) exportStatus(c *gin.Context) {
	s.mu.Lock()
	st := s.exports[pathID(c)]
	s.mu.Unlock()
	if st == nil {
		c.JSON(http.StatusOK, gin.H{"status": "idle"})
		return
	}
	c.JSON(http.StatusOK, st)
}

func (s *server) setExport(pid int64, st *expState) {
	s.mu.Lock()
	s.exports[pid] = st
	s.mu.Unlock()
}

func (s *server) serveFile(c *gin.Context) {
	rel := filepath.Clean(c.Param("path"))
	c.File(filepath.Join(s.d.DataDir, rel))
}

func pathID(c *gin.Context) int64 {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	return id
}

func (s *server) pathAllowed(p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	for _, root := range s.d.MediaRoots {
		rabs, _ := filepath.Abs(root)
		if rel, err := filepath.Rel(rabs, abs); err == nil && !startsWithDotDot(rel) {
			return true
		}
	}
	return false
}
