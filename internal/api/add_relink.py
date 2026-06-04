import sys
with open('internal/api/api.go', 'r', encoding='utf-8') as f:
    content = f.read()

route = '\tauthed.POST("/projects/:id/sources/:sid/relink", s.relinkHandler)\n'
content = content.replace(
    '\tauthed.GET("/projects/:id/missing", s.missingHandler)\n',
    '\tauthed.GET("/projects/:id/missing", s.missingHandler)\n' + route
)

# Also add relink import for QuickHash
content = content.replace(
    '\t"videoeditor/internal/relink"\n',
    '\t"videoeditor/internal/media"\n\t"videoeditor/internal/relink"\n'
)

handler_text = r'''
// relinkHandler 尝试把缺失源重链到新路径：规格匹配则更新+HASH+重生成代理，否则 409。
func (s *server) relinkHandler(c *gin.Context) {
	pid := pathID(c)
	sid := pathIDFromParam(c, "sid")
	var body struct{ Path string `json:"path"` }
	c.BindJSON(&body)
	if !s.pathAllowed(body.Path) {
		c.JSON(400, gin.H{"error": "path not allowed"})
		return
	}
	src, err := s.d.Store.GetSource(sid)
	if err != nil {
		c.JSON(404, gin.H{"error": "source not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	meta, err := media.Probe(ctx, s.d.FFprobe, body.Path)
	if err != nil {
		c.JSON(400, gin.H{"error": "probe failed: " + err.Error()})
		return
	}
	hash, _ := media.QuickHash(body.Path)
	old := relink.Spec{Width: src.Width, Height: src.Height, Fps: src.Fps, DurationSec: src.DurationSec, Hash: src.QuickHash}
	newSpec := relink.Spec{Width: meta.Width, Height: meta.Height, Fps: meta.Fps, DurationSec: meta.DurationSec, Hash: hash}
	if !relink.Match(old, newSpec, 0.05) {
		c.JSON(409, gin.H{"error": "new source does not match original (resolution/fps/duration mismatch)"})
		return
	}
	sm := store.SourceMeta{
		QuickHash: hash, Codec: meta.Codec, Width: meta.Width, Height: meta.Height,
		Fps: meta.Fps, Rotation: meta.Rotation, IsHDR: meta.IsHDR, DurationSec: meta.DurationSec,
		Status: "ready",
	}
	if err := s.d.Store.RelinkSource(sid, body.Path, sm); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "relinked"})
}
'''

content = content.replace('// storageHandler 返回磁盘剩余比例与孤儿源列表。', handler_text + '\n// storageHandler 返回磁盘剩余比例与孤儿源列表。')

with open('internal/api/api.go', 'w', encoding='utf-8') as f:
    f.write(content)
print('relink handler added')
