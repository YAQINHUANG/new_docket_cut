import sys

with open(sys.argv[1], 'r', encoding='utf-8') as f:
    content = f.read()

# Routes to add after project listing
routes = '''
\tauthed.PUT("/projects/:id/rename", s.renameProjectHandler)
\tauthed.POST("/projects/:id/duplicate", s.duplicateProjectHandler)
\tauthed.DELETE("/projects/:id", s.deleteProjectHandler)
\tauthed.PUT("/exports/:eid/rename", s.renameExportHandler)
'''

content = content.replace(
    '\tauthed.GET("/projects/:id/exports", s.listExportsHandler)\n',
    routes + '\tauthed.GET("/projects/:id/exports", s.listExportsHandler)\n'
)

# Handlers: add after getProjectHandler
handler_code = '''

func (s *server) renameProjectHandler(c *gin.Context) {
\tpid := pathID(c)
\tvar body struct{ Name string `json:"name"` }
\tc.BindJSON(&body)
\tif body.Name == "" {
\t\tc.JSON(400, gin.H{"error": "name required"})
\t\treturn
\t}
\tif err := s.d.Store.RenameProject(pid, body.Name); err != nil {
\t\tc.JSON(500, gin.H{"error": err.Error()})
\t\treturn
\t}
\tc.JSON(200, gin.H{"ok": true})
}

func (s *server) duplicateProjectHandler(c *gin.Context) {
\tpid := pathID(c)
\tproj, err := s.d.Store.GetProject(pid)
\tif err != nil {
\t\tc.JSON(404, gin.H{"error": "project not found"})
\t\treturn
\t}
\tdup, err := s.d.Store.CreateProject(proj.Name + "(副本)")
\tif err != nil {
\t\tc.JSON(500, gin.H{"error": err.Error()})
\t\treturn
\t}
\tc.JSON(200, dup)
}

func (s *server) deleteProjectHandler(c *gin.Context) {
\tpid := pathID(c)
\tif err := s.d.Store.DeleteProject(pid); err != nil {
\t\tc.JSON(500, gin.H{"error": err.Error()})
\t\treturn
\t}
\tc.JSON(200, gin.H{"ok": true})
}

func (s *server) renameExportHandler(c *gin.Context) {
\teid := pathIDFromParam(c, "eid")
\tvar body struct{ Name string `json:"name"` }
\tc.BindJSON(&body)
\tif body.Name == "" {
\t\tc.JSON(400, gin.H{"error": "name required"})
\t\treturn
\t}
\trec, err := s.d.Store.GetExport(eid)
\tif err != nil {
\t\tc.JSON(404, gin.H{"error": "export not found"})
\t\treturn
\t}
\t// Rename means updating the File path to the new name
\text := ""
\tif i := strings.LastIndex(rec.File, "."); i >= 0 {
\t\text = rec.File[i:]
\t}
\tnewFile := "/files/export/" + body.Name + ext
\ts.d.Store.UpdateExport(eid, newFile, rec.Status)
\tc.JSON(200, gin.H{"file": newFile})
}
'''

content = content.replace(
    'func (s *server) listProjects(c *gin.Context) {',
    handler_code + '\nfunc (s *server) listProjects(c *gin.Context) {'
)

with open(sys.argv[1], 'w', encoding='utf-8') as f:
    f.write(content)

print('done')
