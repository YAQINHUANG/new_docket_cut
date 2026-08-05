# 审核问题修复实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复项目审核发现的高危和中危问题，涵盖安全鉴权、并发安全、资源泄漏、前端 React 反模式和文档一致性。

**Architecture:** 按优先级分 4 个阶段：P0 安全与数据完整性 → P1 资源泄漏与稳定性 → P2 健壮性与用户体验 → P3 文档更新。每个任务自包含、可独立测试。

**Tech Stack:** Go 1.26 (Gin, modernc.org/sqlite) / React 19 (Vite, TypeScript) / SQLite / FFmpeg

---

## File Structure

| 文件 | 职责 | 操作 |
|------|------|------|
| `internal/api/api.go` | 路由+handlers | 修改：鉴权、WS、锁释放、BindJSON、导出 recover |
| `internal/store/store.go` | DB CRUD | 修改：WAL、事务化历史栈、级联删除 |
| `internal/session/lock.go` | 会话锁 | 修改：增加 TTL 自动过期 |
| `cmd/server/main.go` | 入口 | 修改：优雅关闭 |
| `web/src/OfflineBanner.tsx` | 断网提示 | 修改：setState 移入 useEffect |
| `web/src/PreviewPlayer.tsx` | 预览播放 | 修改：ResizeObserver |
| `web/src/EditorPage.tsx` | 主编排 | 修改：卸载 flush、activeGroupId 重置 |
| `web/src/ParamPanel.tsx` | 参数面板 | 修改：受控输入可编辑 |
| `web/src/api.ts` | API 调用 | 修改：j() 空响应容错、WS 错误处理 |
| `web/src/ExportPage.tsx` | 导出页 | 修改：轮询超时限制 |
| `config.example.yaml` | 配置示例 | 修改：补充 vcodec |
| `docs/superpowers/plans/README.md` | 路线图 | 修改：更新切片状态 |
| `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md` | 需求文档 | 修改：状态和 F-10 |
| `CLAUDE.md` / `AGENTS.md` | 项目状态 | 修改：更新死代码项 |

---

## Phase P0: 安全与数据完整性

### Task 1: /files/ 路由鉴权 + 路径穿越修复

Files:

- Modify: `internal/api/api.go:113` (路由注册)
- Modify: `internal/api/api.go:685-688` (serveFile)
- Test: `internal/api/api_test.go`

- [ ] **Step 1: 写失败测试 — 未鉴权访问 /files/ 返回 401**

在 `internal/api/api_test.go` 末尾添加：

```go
func TestServeFileRequiresAuth(t *testing.T) {
 s := newTestServer(t)
 req := httptest.NewRequest("GET", "/files/export/1.mp4", nil)
 w := httptest.NewRecorder()
 s.serveFile(w, req)
 if w.Code != http.StatusUnauthorized {
  t.Errorf("expected 401, got %d", w.Code)
 }
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/api/ -run TestServeFileRequiresAuth -v`
Expected: FAIL (当前 serveFile 不检查鉴权)

- [ ] **Step 3: 修改路由 — 将 /files/ 移入 authed 组**

在 `internal/api/api.go` 的 `New` 函数中，将第 113 行：

```go
 r.GET("/files/*path", s.serveFile)
```

移到 `authed` 组内（在第 110 行 `authed.GET("/projects/:id/sources/:sid/strip/*n", s.stripHandler)` 之后添加）：

```go
 authed.GET("/files/*path", s.serveFile)
```

同时删除原来的 `r.GET("/files/*path", s.serveFile)` 行。

- [ ] **Step 4: 修改 serveFile — 增加路径穿越防护**

将 `internal/api/api.go:685-688` 的 `serveFile` 替换为：

```go
func (s *server) serveFile(c *gin.Context) {
 rel := filepath.Clean(c.Param("path"))
 // 防路径穿越：确保清理后的路径不以 .. 开头或包含 .. 段
 if strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
  c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
  return
 }
 abs := filepath.Join(s.d.DataDir, rel)
 // 二次校验：解析后的绝对路径必须在 DataDir 下
 dataAbs, _ := filepath.Abs(s.d.DataDir)
 fileAbs, _ := filepath.Abs(abs)
 if !strings.HasPrefix(fileAbs, dataAbs) {
  c.JSON(http.StatusForbidden, gin.H{"error": "path not allowed"})
  return
 }
 c.File(abs)
}
```

- [ ] **Step 5: 运行测试验证通过**

Run: `go test ./internal/api/ -run TestServeFileRequiresAuth -v`
Expected: PASS

- [ ] **Step 6: 运行全部 API 测试确保无回归**

Run: `go test ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 7: 提交**

```bash
git add internal/api/api.go internal/api/api_test.go
git commit -m "fix: /files/ 路由增加鉴权并修复路径穿越漏洞"
```

---

### Task 2: SQLite WAL 模式 + busy_timeout

Files:

- Modify: `internal/store/store.go:105-113` (Open 函数)
- Test: `internal/store/store_test.go`

- [ ] **Step 1: 写失败测试 — 验证 WAL 模式已启用**

在 `internal/store/store_test.go` 末尾添加：

```go
func TestWALModeEnabled(t *testing.T) {
 st := newTestStore(t)
 var mode string
 err := st.db.QueryRow("PRAGMA journal_mode").Scan(&mode)
 if err != nil {
  t.Fatal(err)
 }
 if mode != "wal" {
  t.Errorf("expected journal_mode=wal, got %s", mode)
 }
 var timeout int
 st.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout)
 if timeout < 3000 {
  t.Errorf("expected busy_timeout >= 3000, got %d", timeout)
 }
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/store/ -run TestWALModeEnabled -v`
Expected: FAIL (默认 journal_mode 为 delete)

- [ ] **Step 3: 修改 Open 函数 — 添加 WAL 和 busy_timeout**

在 `internal/store/store.go` 的 `Open` 函数中，在 `st := &Store{db: db}` 之前（第 113 行之前）插入：

```go
 // 启用 WAL 模式提升并发读写性能，设置 busy_timeout 避免锁冲突
 if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
  return nil, fmt.Errorf("set WAL: %w", err)
 }
 if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
  return nil, fmt.Errorf("set busy_timeout: %w", err)
 }
 db.SetMaxOpenConns(1) // SQLite 写串行，单连接避免锁冲突
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/store/ -run TestWALModeEnabled -v`
Expected: PASS

- [ ] **Step 5: 运行全部 store 测试确保无回归**

Run: `go test ./internal/store/ -short -v`
Expected: 全部 PASS

- [ ] **Step 6: 提交**

```bash
git add internal/store/store.go internal/store/store_test.go
git commit -m "fix: SQLite 启用 WAL 模式和 busy_timeout 防止并发锁冲突"
```

---

### Task 3: 会话锁 TTL 自动过期 + 释放端点

Files:

- Modify: `internal/session/lock.go` (增加 TTL)
- Modify: `internal/api/api.go:90` (增加 close 端点)
- Test: `internal/session/lock_test.go`

- [ ] **Step 1: 写失败测试 — 锁 TTL 过期后可被他人获取**

在 `internal/session/lock_test.go` 末尾添加：

```go
func TestLockTTLExpiry(t *testing.T) {
 l := NewWithTTL(100 * time.Millisecond)
 // 用户 A 获取锁
 ok, _ := l.Acquire(1, "tokenA")
 if !ok {
  t.Fatal("expected acquire to succeed")
 }
 // 等待 TTL 过期
 time.Sleep(150 * time.Millisecond)
 // 用户 B 应能获取锁
 ok, holder := l.Acquire(1, "tokenB")
 if !ok {
  t.Errorf("expected acquire after TTL expiry to succeed, but held by %s", holder)
 }
}

func TestLockRelease(t *testing.T) {
 l := New()
 l.Acquire(1, "tokenA")
 l.Release(1, "tokenA")
 ok, _ := l.Acquire(1, "tokenB")
 if !ok {
  t.Error("expected acquire after release to succeed")
 }
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/session/ -run TestLockTTLExpiry -v`
Expected: FAIL (NewWithTTL 不存在)

- [ ] **Step 3: 修改 lock.go — 增加 TTL 支持**

将 `internal/session/lock.go` 全文替换为：

```go
package session

import (
 "sync"
 "time"
)

// Lock 维护项目级别的活动会话锁，支持 TTL 自动过期。
type Lock struct {
 mu   sync.Mutex
 held map[int64]lockEntry
 ttl  time.Duration // 0 表示永不过期
}

type lockEntry struct {
 token     string
 acquiredAt time.Time
}

func New() *Lock { return &Lock{held: map[int64]lockEntry{}} }

// NewWithTTL 创建带 TTL 的锁，超过 TTL 未续期自动释放。
func NewWithTTL(ttl time.Duration) *Lock {
 return &Lock{held: map[int64]lockEntry{}, ttl: ttl}
}

// Acquire 尝试获取 projectID 的锁。未被占用或自己持有 → (true, "")；他人持有 → (false, holderToken)。
func (l *Lock) Acquire(projectID int64, token string) (bool, string) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if e, ok := l.held[projectID]; ok && e.token != token {
  // 检查是否已过期
  if l.ttl > 0 && time.Since(e.acquiredAt) > l.ttl {
   // 过期，释放旧锁
   delete(l.held, projectID)
  } else {
   return false, e.token
  }
 }
 l.held[projectID] = lockEntry{token: token, acquiredAt: time.Now()}
 return true, ""
}

// Release 释放该 token 持有的锁。
func (l *Lock) Release(projectID int64, token string) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if e, ok := l.held[projectID]; ok && e.token == token {
  delete(l.held, projectID)
 }
}

// Refresh 续期该 token 持有的锁（重置 acquiredAt）。
func (l *Lock) Refresh(projectID int64, token string) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if e, ok := l.held[projectID]; ok && e.token == token {
  e.acquiredAt = time.Now()
  l.held[projectID] = e
 }
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/session/ -v`
Expected: 全部 PASS

- [ ] **Step 5: 在 API 中增加 close 端点释放锁**

在 `internal/api/api.go` 的 `New` 函数中，在 `authed.POST("/projects/:id/open", s.openHandler)` 之后添加：

```go
 authed.POST("/projects/:id/close", s.closeHandler)
```

在 `openHandler` 之后添加 `closeHandler`：

```go
func (s *server) closeHandler(c *gin.Context) {
 pid := pathID(c)
 tok, _ := c.Cookie(cookieName)
 if s.d.SessionLocker != nil {
  s.d.SessionLocker.Release(pid, tok)
 }
 c.JSON(200, gin.H{"ok": true})
}
```

- [ ] **Step 6: 在 main.go 中使用带 TTL 的锁**

在 `cmd/server/main.go` 第 48 行，将：

```go
  SessionLocker: session.New(),
```

改为：

```go
  SessionLocker: session.NewWithTTL(30 * time.Minute),
```

并在 import 块中添加 `"time"`。

- [ ] **Step 7: 运行全部测试确保无回归**

Run: `go test ./internal/session/ ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 8: 提交**

```bash
git add internal/session/lock.go internal/session/lock_test.go internal/api/api.go cmd/server/main.go
git commit -m "fix: 会话锁增加 TTL 自动过期和 close 端点，防止项目永久锁死"
```

---

### Task 4: 编辑操作事务化（editWithHistory 原子性）

Files:

- Modify: `internal/store/store.go:514-526` (PushHistory 事务化)
- Modify: `internal/api/api.go:847-864` (editWithHistory 用事务)
- Test: `internal/store/store_test.go`

- [ ] **Step 1: 写失败测试 — PushHistory 在事务中执行**

在 `internal/store/store_test.go` 末尾添加：

```go
func TestPushHistoryTransactional(t *testing.T) {
 st := newTestStore(t)
 pid, _ := st.CreateProject("test")
 st.AppendClip(pid, 1, 0, 100)
 // PushHistory 应成功
 if err := st.PushHistory(pid); err != nil {
  t.Fatalf("PushHistory failed: %v", err)
 }
 // 验证 undo 栈有一条记录
 var count int
 st.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='undo'", pid.ID).Scan(&count)
 if count != 1 {
  t.Errorf("expected 1 undo snap, got %d", count)
 }
}
```

- [ ] **Step 2: 运行测试验证基线**

Run: `go test ./internal/store/ -run TestPushHistoryTransactional -v`
Expected: PASS（当前实现功能正确但非事务化）

- [ ] **Step 3: 修改 PushHistory — 用事务包裹并检查错误**

将 `internal/store/store.go:514-526` 的 `PushHistory` 替换为：

```go
func (s *Store) PushHistory(projectID int64) error {
 snap, err := s.snapshotClips(projectID)
 if err != nil {
  return fmt.Errorf("snapshot: %w", err)
 }
 b, err := json.Marshal(snap)
 if err != nil {
  return fmt.Errorf("marshal snap: %w", err)
 }
 tx, err := s.db.Begin()
 if err != nil {
  return fmt.Errorf("begin tx: %w", err)
 }
 defer tx.Rollback()
 var maxSeq int
 if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM snaps WHERE project_id=? AND stack='undo'", projectID).Scan(&maxSeq); err != nil {
  return fmt.Errorf("query maxSeq: %w", err)
 }
 if _, err := tx.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',?,?)", projectID, maxSeq+1, string(b)); err != nil {
  return fmt.Errorf("insert snap: %w", err)
 }
 if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=? AND stack='redo'", projectID); err != nil {
  return fmt.Errorf("delete redo: %w", err)
 }
 if _, err := tx.Exec("DELETE FROM snaps WHERE project_id=? AND stack='undo' AND seq <= ?", projectID, maxSeq-50+1); err != nil {
  return fmt.Errorf("delete old undo: %w", err)
 }
 return tx.Commit()
}
```

- [ ] **Step 4: 修改 Undo — 检查 Unmarshal 错误**

将 `internal/store/store.go:528-546` 的 `Undo` 中第 543-545 行：

```go
 var inputs []ClipInput
 json.Unmarshal([]byte(jsonStr), &inputs)
 return s.restoreClips(projectID, inputs)
```

替换为：

```go
 var inputs []ClipInput
 if err := json.Unmarshal([]byte(jsonStr), &inputs); err != nil {
  return fmt.Errorf("unmarshal undo snap: %w", err)
 }
 return s.restoreClips(projectID, inputs)
```

- [ ] **Step 5: 修改 Redo — 同样检查 Unmarshal 错误**

将 `internal/store/store.go:548-563` 的 `Redo` 中第 561-563 行：

```go
 var inputs []ClipInput
 json.Unmarshal([]byte(jsonStr), &inputs)
 return s.restoreClips(projectID, inputs)
```

替换为：

```go
 var inputs []ClipInput
 if err := json.Unmarshal([]byte(jsonStr), &inputs); err != nil {
  return fmt.Errorf("unmarshal redo snap: %w", err)
 }
 return s.restoreClips(projectID, inputs)
```

- [ ] **Step 6: 运行全部 store 测试**

Run: `go test ./internal/store/ -short -v`
Expected: 全部 PASS

- [ ] **Step 7: 提交**

```bash
git add internal/store/store.go internal/store/store_test.go
git commit -m "fix: PushHistory/Undo/Redo 事务化并检查所有错误，防止历史栈损坏"
```

---

## Phase P1: 资源泄漏与稳定性

### Task 5: WebSocket 连接泄漏修复

Files:

- Modify: `internal/api/api.go:776-798` (wsProgressHandler)
- Test: `internal/api/api_test.go`

- [ ] **Step 1: 修改 wsProgressHandler — 添加 conn.Close + read 循环 + context cancel**

将 `internal/api/api.go:776-798` 的 `wsProgressHandler` 替换为：

```go
func (s *server) wsProgressHandler(c *gin.Context) {
 pidStr := c.Query("project_id")
 pid, _ := strconv.ParseInt(pidStr, 10, 64)
 if pid == 0 {
  c.String(http.StatusBadRequest, "missing project_id")
  return
 }
 tok, err := c.Cookie(cookieName)
 if err != nil || !s.d.Auth.ValidSession(tok) {
  c.String(http.StatusUnauthorized, "unauthorized")
  return
 }
 conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{InsecureSkipVerify: true})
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
 go func() {
  defer cancel()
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
```

- [ ] **Step 2: 运行全部 API 测试**

Run: `go test ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 3: 提交**

```bash
git add internal/api/api.go
git commit -m "fix: WebSocket 添加 conn.Close 和 read 循环，修复 goroutine 泄漏"
```

---

### Task 6: 导出 goroutine 添加 panic 恢复

Files:

- Modify: `internal/api/api.go:537-557` (导出 goroutine)

- [ ] **Step 1: 修改导出 goroutine — 添加 defer recover**

在 `internal/api/api.go` 的导出 goroutine 中（第 537 行 `go func() {` 之后）添加 panic 恢复：

将：

```go
 go func() {
  ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
  defer cancel()
```

改为：

```go
 go func() {
  defer func() {
   if r := recover(); r != nil {
    log.Printf("export %d panic: %v", rec.ID, r)
    s.d.Store.UpdateExport(rec.ID, "", "failed")
    s.setExport(pid, &expState{Status: "failed"})
    s.pubProgress(pid, rec.ID, "export", "failed")
   }
  }()
  ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
  defer cancel()
```

- [ ] **Step 2: 运行全部测试**

Run: `go test ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 3: 提交**

```bash
git add internal/api/api.go
git commit -m "fix: 导出 goroutine 添加 panic 恢复，防止永久卡在 running 状态"
```

---

### Task 7: OfflineBanner 渲染期 setState 修复

Files:

- Modify: `web/src/OfflineBanner.tsx`

- [ ] **Step 1: 修改 OfflineBanner — 将 onReadonly 移入 useEffect**

将 `web/src/OfflineBanner.tsx` 全文替换为：

```tsx
import { useEffect } from "react";

// 断网只读条：online=false 时渲染顶部条并通知父组件进入只读模式。
export function OfflineBanner({ online, onReadonly }: { online: boolean; onReadonly: (r: boolean) => void }) {
  useEffect(() => {
    onReadonly(!online);
  }, [online, onReadonly]);
  if (online) return null;
  return (
    <div style={{ background: "#c4452b", color: "#fff", textAlign: "center", padding: "6px", fontSize: 13, fontWeight: "bold" }}>
      网络已断开 · 只读模式
    </div>
  );
}
```

- [ ] **Step 2: 运行前端类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: 运行前端测试**

Run: `cd web && npx vitest run src/OfflineBanner.test.tsx`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
git add web/src/OfflineBanner.tsx
git commit -m "fix: OfflineBanner 将 onReadonly 调用移入 useEffect，避免渲染期 setState"
```

---

### Task 8: PreviewPlayer 容器尺寸为 0 修复

Files:

- Modify: `web/src/PreviewPlayer.tsx:45-47`

- [ ] **Step 1: 修改 PreviewPlayer — 添加 ResizeObserver + 尺寸 state**

在 `web/src/PreviewPlayer.tsx` 中，将第 45-47 行：

```tsx
  const containerEl = containerRef.current;
  const containerW = containerEl?.offsetWidth ?? 0;
  const containerH = containerEl?.offsetHeight ?? 0;
```

替换为：

```tsx
  const [containerW, setContainerW] = useState(0);
  const [containerH, setContainerH] = useState(0);
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const update = () => {
      setContainerW(el.offsetWidth);
      setContainerH(el.offsetHeight);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
```

- [ ] **Step 2: 运行前端类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: 运行前端测试**

Run: `cd web && npx vitest run`
Expected: 已有测试通过

- [ ] **Step 4: 提交**

```bash
git add web/src/PreviewPlayer.tsx
git commit -m "fix: PreviewPlayer 添加 ResizeObserver，修复首次渲染容器尺寸为 0"
```

---

### Task 9: EditorPage 卸载时 flush 待保存 transform

Files:

- Modify: `web/src/EditorPage.tsx:110-117` (防抖 effect)

- [ ] **Step 1: 修改 EditorPage — 添加卸载 flush cleanup**

在 `web/src/EditorPage.tsx` 中，在防抖 effect（第 111-117 行）之后添加一个卸载 flush effect：

在第 117 行 `}, [transform, fitMode, currentClip?.id, projectId, flushTransform]);` 之后添加：

```tsx
  // 组件卸载时 flush 未保存的 transform，防止丢失
  useEffect(() => {
    return () => {
      const p = pendingRef.current;
      if (p) {
        // fire-and-forget：组件已卸载，无法 await
        apiSetTransform(projectId, p.clipId, { ...p.transform, fit_mode: p.fitMode }).catch(() => {});
      }
    };
  }, [projectId, flushTransform]); // eslint-disable-line react-hooks/exhaustive-deps
```

- [ ] **Step 2: 运行前端类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: 运行前端测试**

Run: `cd web && npx vitest run`
Expected: 已有测试通过

- [ ] **Step 4: 提交**

```bash
git add web/src/EditorPage.tsx
git commit -m "fix: EditorPage 卸载时 flush 待保存 transform，防止导航丢失调整"
```

---

## Phase P2: 健壮性与用户体验

### Task 10: BindJSON 错误检查

Files:

- Modify: `internal/api/api.go` (19 处 BindJSON)

- [ ] **Step 1: 批量修改所有未检查的 BindJSON 调用**

在 `internal/api/api.go` 中，将所有 `c.BindJSON(&body)` 后未检查错误的 handler 添加错误检查。模式为将：

```go
 c.BindJSON(&body)
```

替换为：

```go
 if err := c.BindJSON(&body); err != nil {
  c.JSON(http.StatusBadRequest, gin.H{"error": "bad body"})
  return
 }
```

需要修改的行（handler 函数内的 BindJSON 调用）：

- `createProject` (第 164 行)
- `renameProjectHandler` (第 181 行)
- `renameExportHandler` (第 222 行)
- `importSource` (第 263 行)
- `importBatchHandler` (第 294 行)
- `appendClip` (第 415 行)
- `export` (第 453 行)
- `splitHandler` (第 875 行)
- `trimHandler` (第 906 行)
- `moveDirHandler` (第 987 行)
- `pasteHandler` (第 1033 行)
- `groupNewHandler` (第 1076 行)
- `groupDuplicateHandler` (第 1094 行)
- `groupJoinHandler` (第 1151 行)
- `transformHandler` (第 1210 行)
- `aspectHandler` (第 1272 行)
- `copyAttrsHandler` (第 1283 行)
- `replaceHandler` (第 1338 行)

注意：`login` (第 141 行) 已有错误检查，不需要修改。

- [ ] **Step 2: 运行全部 API 测试**

Run: `go test ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 3: 提交**

```bash
git add internal/api/api.go
git commit -m "fix: 所有 BindJSON 调用增加错误检查，防止 JSON 格式错误时用零值继续执行"
```

---

### Task 11: ParamPanel 受控输入可编辑

Files:

- Modify: `web/src/ParamPanel.tsx:55-62`

- [ ] **Step 1: 修改 handleNumChange — 允许空值和中间态**

将 `web/src/ParamPanel.tsx:55-62` 的 `handleNumChange` 替换为：

```tsx
  const handleNumChange =
    (field: keyof Transform) => (e: React.ChangeEvent<HTMLInputElement>) => {
      const raw = e.target.value;
      // 允许空字符串、负号、小数点等中间态：仅在解析成功时更新
      if (raw === "" || raw === "-" || raw === "." || raw === "-.") {
        return; // 允许用户继续输入，不触发 onChange
      }
      const val = parseFloat(raw);
      if (!isNaN(val)) {
        onChange({ ...transform, [field]: val });
        onFitModeChange("custom");
      }
    };
```

- [ ] **Step 2: 运行前端类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 3: 提交**

```bash
git add web/src/ParamPanel.tsx
git commit -m "fix: ParamPanel 受控输入允许空值和中间态，修复无法编辑数字的问题"
```

---

### Task 12: api.ts j() 空响应容错 + WS 错误处理

Files:

- Modify: `web/src/api.ts:6-9` (j 函数)
- Modify: `web/src/api.ts:88-91` (connectProgress)

- [ ] **Step 1: 修改 j() — 空响应体容错**

将 `web/src/api.ts:6-9` 的 `j` 函数替换为：

```tsx
async function j<T>(res: Response): Promise<T> {
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  const text = await res.text();
  if (!text) return {} as T; // 空响应体返回空对象
  try {
    return JSON.parse(text) as T;
  } catch {
    return {} as T; // JSON 解析失败返回空对象
  }
}
```

- [ ] **Step 2: 修改 connectProgress — 添加错误处理和重连**

将 `web/src/api.ts:88-91` 的 `connectProgress` 替换为：

```tsx
export function connectProgress(pid: number, onMsg: (m: any) => void): () => void {
  let ws: WebSocket | null = null;
  let closed = false;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;

  const connect = () => {
    if (closed) return;
    ws = new WebSocket(`${location.origin.replace("http", "ws")}/ws/progress?project_id=${pid}`);
    ws.onmessage = (e) => {
      try {
        onMsg(JSON.parse(e.data));
      } catch {
        // 忽略解析错误
      }
    };
    ws.onclose = () => {
      if (!closed) {
        // 3 秒后重连
        reconnectTimer = setTimeout(connect, 3000);
      }
    };
    ws.onerror = () => {
      ws?.close();
    };
  };
  connect();

  return () => {
    closed = true;
    if (reconnectTimer) clearTimeout(reconnectTimer);
    ws?.close();
  };
}
```

- [ ] **Step 3: 运行前端类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 4: 提交**

```bash
git add web/src/api.ts
git commit -m "fix: api.ts j() 空响应容错 + WebSocket 自动重连和错误处理"
```

---

### Task 13: ExportPage 轮询超时限制

Files:

- Modify: `web/src/ExportPage.tsx:55-67`

- [ ] **Step 1: 修改导出轮询 — 添加最大次数限制**

在 `web/src/ExportPage.tsx` 中，在 `pollRef` 声明（第 24 行）之后添加：

```tsx
  const pollCountRef = useRef(0);
```

将第 54-67 行的轮询逻辑：

```tsx
    if (pollRef.current) clearInterval(pollRef.current);
    pollRef.current = setInterval(async () => {
      try {
        const st = await exportStatus(projectId);
        if (st.status === "done") {
          setStatus("done"); setFile(st.file || "");
          setRefreshKey((k) => k + 1);
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "failed") {
          setStatus("failed");
          if (pollRef.current) clearInterval(pollRef.current);
        }
      } catch { /* 继续轮询 */ }
    }, 1500);
```

替换为：

```tsx
    if (pollRef.current) clearInterval(pollRef.current);
    pollCountRef.current = 0;
    pollRef.current = setInterval(async () => {
      pollCountRef.current++;
      // 最大轮询 400 次（约 10 分钟），超时后标记失败
      if (pollCountRef.current > 400) {
        setStatus("failed");
        if (pollRef.current) clearInterval(pollRef.current);
        return;
      }
      try {
        const st = await exportStatus(projectId);
        if (st.status === "done") {
          setStatus("done"); setFile(st.file || "");
          setRefreshKey((k) => k + 1);
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "failed") {
          setStatus("failed");
          if (pollRef.current) clearInterval(pollRef.current);
        }
      } catch { /* 继续轮询 */ }
    }, 1500);
```

- [ ] **Step 2: 运行前端类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 3: 提交**

```bash
git add web/src/ExportPage.tsx
git commit -m "fix: ExportPage 导出轮询添加最大次数限制，防止永久轮询"
```

---

### Task 14: DeleteProject 级联删除

Files:

- Modify: `internal/store/store.go:186-189` (DeleteProject)

- [ ] **Step 1: 修改 DeleteProject — 级联删除关联数据**

将 `internal/store/store.go:186-189` 的 `DeleteProject` 替换为：

```go
func (s *Store) DeleteProject(id int64) error {
 tx, err := s.db.Begin()
 if err != nil {
  return err
 }
 defer tx.Rollback()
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
 if _, err := tx.Exec("DELETE FROM projects WHERE id=?", id); err != nil {
  return err
 }
 return tx.Commit()
}
```

- [ ] **Step 2: 运行全部 store 测试**

Run: `go test ./internal/store/ -short -v`
Expected: 全部 PASS

- [ ] **Step 3: 提交**

```bash
git add internal/store/store.go
git commit -m "fix: DeleteProject 级联删除 clips/sources/exports/snaps，防止孤儿数据"
```

---

## Phase P3: 文档更新

### Task 15: 更新路线图 README.md

Files:

- Modify: `docs/superpowers/plans/README.md`

- [ ] **Step 1: 更新切片状态和补充增强计划**

将 `docs/superpowers/plans/README.md` 的切片状态表（第 14-21 行）替换为：

```markdown
| # | 计划 | 覆盖需求 | 状态 |
|---|------|----------|------|
| 1 | [走路骨架](2026-06-02-walking-skeleton.md) | 骨架+认证+项目+单代理+加时间线+最小导出 + F-15/P-09 | ✅ 已实现并端到端验证 |
| 2 | [源导入+代理/抽帧流水线](2026-06-02-slice2-media-pipeline.md) | O-19/20/21、F-02/F-11/F-12、§8、D-01/D-06、P-05 | ✅ 已实现并验证 |
| 3 | [时间线+编辑核心](2026-06-02-slice3-timeline-editing.md) | §3.2、O-01~O-09、O-18/22/23/24、F-08/F-10、D-07 | ✅ 已实现并验证 |
| 4 | [预览+画面变换](2026-06-02-slice4-preview-transform.md) | D-02/03/04/09、O-11~O-17、O-25 | ✅ 已实现并验证 |
| 5 | [导出](2026-06-02-slice5-export.md) | F-09/F-11/F-14、P-01/02/08、F-04、§8.2/8.5 | ✅ 已实现并验证 |
| 6 | [健壮性收尾](2026-06-02-slice6-hardening.md) | F-07/F-13、F-06会话、P-06/P-07、§9 | ✅ 已实现（验证文档待补） |
| 7 | [持久视频分组](2026-06-03-clip-grouping.md) | 新建/加入/移出/删除/复制/整组移动/解散 | ✅ 已实现（验证文档待补） |
| 8 | [第二轮功能增强](2026-06-04-feature-round2.md) | 粘贴属性/替换素材/导出帧率孤值修复等 | ✅ 已实现 |
| 9 | [项目管理+导出列表](2026-06-04-project-export-mgmt.md) | 项目重命名/复制/删除 + 导出记录管理 | ✅ 已实现 |
| 10 | [时间线秒轴改造](2026-06-04-timeline-time-based.md) | 帧轴→秒轴，解决混合 fps 宽度失真 | ✅ 已实现 |
```

同时更新修订历史，在 V1 之后添加：

```markdown
- V2 (2026-06-24): 更新切片 2-6 状态为已实现；补录切片 7-10（分组/第二轮功能/项目管理/秒轴改造）。
```

- [ ] **Step 2: 提交**

```bash
git add docs/superpowers/plans/README.md
git commit -m "docs: 更新路线图，切片 2-6 标记为已实现，补录增强计划 7-10"
```

---

### Task 16: 更新需求文档状态和 F-10

Files:

- Modify: `docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md`

- [ ] **Step 1: 更新需求文档状态**

将第 6 行：

```text
**状态:** 待评审
```

改为：

```text
**状态:** 已实现（首版核心 P0 全部完成）
```

- [ ] **Step 2: 更新 F-10 描述**

将第 190 行 F-10：

```text
| F-10 | 时间线一致性 | 裁剪、排序、粘贴、撤销 / 重做以**项目帧**为权威单位，秒字段仅用于显示；`sort_order` 为唯一排序依据，`timeline_start_frame` 由后端派生计算 |
```

改为：

```text
| F-10 | 时间线一致性 | 裁剪、排序、粘贴、撤销 / 重做以**秒**为权威单位（V2 变更：帧→秒，解决混合 fps 宽度失真）；`sort_order` 为唯一排序依据，片段时长由 `out_frame - in_frame` 按源真实 fps 换算为秒 |
```

- [ ] **Step 3: 提交**

```bash
git add docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md
git commit -m "docs: 需求文档状态更新为已实现，F-10 改为秒权威"
```

---

### Task 17: 更新 config.example.yaml 和 CLAUDE.md

Files:

- Modify: `config.example.yaml`
- Modify: `CLAUDE.md`
- Modify: `AGENTS.md`

- [ ] **Step 1: 在 config.example.yaml 中补充 vcodec 字段**

将 `config.example.yaml` 的 ffmpeg 部分改为：

```yaml
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
  vcodec: "libx264"    # 软编码(默认)；有 QSV 硬解时可改为 h264_qsv
```

- [ ] **Step 2: 更新 CLAUDE.md 死代码清理项**

将 `CLAUDE.md` 第 65 行：

```text
- **[清理] 死代码**：`web/src/api.ts` 的 `moveClip` 已无调用方；`/move` 端点 + `moveHandler` + `Reorder` 已无前端调用（仅测试用）。可移除或保留为通用能力。
```

改为：

```text
- **[清理] 死代码**：`moveClip`/`/move` 端点/`moveHandler` 已移除；`internal/timeline/ops.go` 的 `Reorder` 函数仍无调用方，可移除。
```

- [ ] **Step 3: 在 CLAUDE.md 修订历史中添加 V3**

在 V2 修订记录之后添加：

```text
- V3 (2026-06-24): 审核修复：/files/ 鉴权+路径穿越、SQLite WAL、会话锁 TTL+close 端点、WS 连接泄漏、导出 panic 恢复、BindJSON 错误检查、PushHistory 事务化、DeleteProject 级联删除、OfflineBanner useEffect、PreviewPlayer ResizeObserver、EditorPage 卸载 flush、ParamPanel 输入可编辑、api.ts 空响应容错+WS 重连、ExportPage 轮询超时。更新路线图和需求文档状态。
```

- [ ] **Step 4: 在 AGENTS.md 中做相同修改**

将 AGENTS.md 中与 CLAUDE.md 相同的内容做同步修改（死代码项和修订历史）。

- [ ] **Step 5: 提交**

```bash
git add config.example.yaml CLAUDE.md AGENTS.md
git commit -m "docs: 补充 config.example.yaml vcodec 字段，更新 CLAUDE.md/AGENTS.md 死代码项和修订历史"
```

---

### Task 18: 优雅关闭

Files:

- Modify: `cmd/server/main.go:57`

- [ ] **Step 1: 修改 main.go — 添加优雅关闭**

将 `cmd/server/main.go` 的第 50-57 行：

```go
 mux := http.NewServeMux()
 mux.Handle("/api/", h)
 mux.Handle("/files/", h)
 mux.Handle("/ws/", h)
 mux.Handle("/health", h)
 mux.Handle("/", api.StaticCacheControl(http.FileServer(http.Dir("web/dist"))))
 log.Printf("listening on %s", cfg.Server.Addr)
 log.Fatal(http.ListenAndServe(cfg.Server.Addr, mux))
```

替换为：

```go
 mux := http.NewServeMux()
 mux.Handle("/api/", h)
 mux.Handle("/files/", h)
 mux.Handle("/ws/", h)
 mux.Handle("/health", h)
 mux.Handle("/", api.StaticCacheControl(http.FileServer(http.Dir("web/dist"))))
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
 }
 st.Close()
 importQueue.Close()
 log.Println("server stopped")
```

并在 import 块中添加：

```go
 "context"
 "os/signal"
 "syscall"
 "time"
```

- [ ] **Step 2: 运行全部测试**

Run: `go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 3: 提交**

```bash
git add cmd/server/main.go
git commit -m "fix: 添加优雅关闭，SIGTERM 时等待请求完成并关闭 Store 和 Queue"
```

---

## Final Verification

### Task 19: 全量测试验证

- [ ] **Step 1: 运行 Go 全量测试**

Run: `go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 2: 运行前端类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: 运行前端测试**

Run: `cd web && npx vitest run`
Expected: 已有测试通过

- [ ] **Step 4: 运行前端构建**

Run: `cd web && npm run build`
Expected: 构建成功

- [ ] **Step 5: 最终提交（如有未提交的变更）**

```bash
git add -A
git commit -m "chore: 审核修复完成，全量测试通过"
```

---

## 闭环状态（V1 2026-07-01）

✅ 本文档所有审核发现项已修复。修复记录见 AGENTS.md 修订历史 V3（第一阶段）及后续打磨版本。

| 编号 | 严重度 | 问题 | 修复版本 | 状态 |
|------|--------|------|----------|------|
| Task 1 | P0 高危 | /files/ 路由未鉴权 + 路径穿越 | V3 | ✅已修复 |
| Task 2 | P0 高危 | SQLite 未启用 WAL + busy_timeout | V3 | ✅已修复 |
| Task 3 | P0 高危 | 会话锁无 TTL 永久锁死 | V3（V19 H-1 扩展 Refresh 续期至 18 个 handler） | ✅已修复 |
| Task 4 | P0 高危 | PushHistory 非事务化可损坏历史栈 | V3（V19 H-2 改用 PushHistoryAndReplaceTx） | ✅已修复 |
| Task 5 | P1 中危 | WebSocket 连接泄漏（goroutine 未退出） | V3（V15 B8 改用 OriginPatterns；V23 指数退避重连） | ✅已修复 |
| Task 6 | P1 中危 | 导出 goroutine panic 后永久卡在 running | V3 | ✅已修复 |
| Task 7 | P1 中危 | OfflineBanner 渲染期 setState | V3（V16 F8 移除 onReadonly 死逻辑；V26 添加 role=alert） | ✅已修复 |
| Task 8 | P1 中危 | PreviewPlayer 容器尺寸为 0（首次渲染） | V3（V22 加入特性检测 + 高 DPI 适配；V25 M-3 同步 ActionSummaryPanel） | ✅已修复 |
| Task 9 | P1 中危 | EditorPage 卸载丢失待保存 transform | V3（V25 H-1 修复 StrictMode 双调用） | ✅已修复 |
| Task 10 | P2 低危 | 19 处 BindJSON 未检查错误 | V3 | ✅已修复 |
| Task 11 | P2 低危 | ParamPanel 受控输入无法编辑中间态 | V3（V9 contrast/saturation 零值合法；V26 fontSize:16 防 iOS 聚焦放大） | ✅已修复 |
| Task 12 | P2 低危 | api.ts j() 空响应崩溃 + WS 无重连 | V3（V16 F11 j 泛型化+消除 any；V23 指数退避+MAX_RETRY=10） | ✅已修复 |
| Task 13 | P2 低危 | ExportPage 轮询无超时永久轮询 | V3 | ✅已修复 |
| Task 14 | P2 低危 | DeleteProject 不级联删除关联数据 | V3（V20 ai_plans 表也加入级联；V21 ai_suggestions/ai_strategy_weights 同样级联） | ✅已修复 |
| Task 15 | P3 文档 | 路线图 README.md 切片状态过时 | V3（V28 同步更新至切片36） | ✅已修复 |
| Task 16 | P3 文档 | 需求文档状态与 F-10 描述需更新 | V3（V7 术语修正：项目帧→源帧率） | ✅已修复 |
| Task 17 | P3 文档 | config.example.yaml 缺 vcodec + CLAUDE.md 死代码项 | V3 | ✅已修复 |
| Task 18 | P3 稳定性 | 缺少优雅关闭 | V3（V15 B7 修正关闭顺序：importQueue 先于 st.Close） | ✅已修复 |

验证：Go 11 包（V3）→ Go 13 包（V25）测试通过；前端 154（V3）→ 364（V26）测试通过；tsc + build 全绿。
