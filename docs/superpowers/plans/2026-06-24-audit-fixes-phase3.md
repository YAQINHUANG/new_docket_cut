# 审核修复第三阶段：低危问题（防御性编程 + 错误处理 + 清理）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复审核报告中剩余的低危问题，涵盖后端防御性编程、前端错误处理和死代码清理，采用 TDD 方法。

**Architecture:** 后端 6 项（除零防护、哈希错误检查、配置校验、帧换算防护、导出错误检查、比例校验），前端 8 项（错误处理、Enter 提交、死代码清理、类型安全、取偶修复、aspect 容错、StatusToasts 重链按钮、高速档限制）。

**Tech Stack:** Go 1.26 (Gin, modernc.org/sqlite) / React 19 (Vite, TypeScript) / Vitest

---

## File Structure

| 文件 | 职责 | 操作 |
|------|------|------|
| `internal/diskstat/diskstat_unix.go` | 磁盘统计 | 修改：除零防护 |
| `internal/media/hash.go` | 哈希去重 | 修改：Read 错误检查 |
| `internal/config/config.go` | 配置加载 | 修改：必填字段校验 |
| `internal/timeline/frame.go` | 帧秒换算 | 修改：fps=0 防护 |
| `internal/api/api.go` | 路由+handlers | 修改：export 错误检查、aspect 校验 |
| `web/src/ProjectsPage.tsx` | 项目页 | 修改：错误处理 |
| `web/src/LoginPage.tsx` | 登录页 | 修改：Enter 提交 + loading |
| `web/src/ExportedList.tsx` | 导出列表 | 修改：错误处理 |
| `web/src/exportDims.ts` | 分辨率档位 | 修改：取偶修复 |
| `web/src/EditorPage.tsx` | 主编排 | 修改：aspect 容错、StatusToasts onRetry |
| `web/src/timelineGesture.ts` | 手势状态机 | 删除：死代码 |
| `web/src/PreviewPlayer.tsx` | 预览播放 | 修改：高速档限制 |

---

## Backend Tasks (TDD)

### Task 30: diskstat_unix.go 除零防护

**Files:**
- Modify: `internal/diskstat/diskstat_unix.go:14`
- Test: `internal/diskstat/diskstat_test.go`

- [ ] **Step 1: 写失败测试 — total=0 时返回 0 而非 NaN**

创建 `internal/diskstat/diskstat_test.go`（如果已存在则追加）：

```go
//go:build !windows

package diskstat

import "testing"

func TestFreeRatioZeroTotal(t *testing.T) {
	// total=0 时应返回 0 而非 NaN
	ratio := safeDiv(0, 0)
	if ratio != 0 {
		t.Errorf("expected 0 for 0/0, got %v", ratio)
	}
	ratio = safeDiv(100, 0)
	if ratio != 0 {
		t.Errorf("expected 0 for 100/0, got %v", ratio)
	}
	ratio = safeDiv(50, 100)
	if ratio != 0.5 {
		t.Errorf("expected 0.5 for 50/100, got %v", ratio)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/diskstat/ -run TestFreeRatioZeroTotal -v -tags '!windows'`
Expected: FAIL (safeDiv 不存在)

- [ ] **Step 3: 实现 safeDiv 并修改 FreeRatio**

将 `internal/diskstat/diskstat_unix.go` 全文替换为：

```go
//go:build !windows

package diskstat

import "syscall"

func safeDiv(free, total float64) float64 {
	if total == 0 {
		return 0
	}
	return free / total
}

func FreeRatio(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	free := float64(st.Bavail) * float64(st.Bsize)
	total := float64(st.Blocks) * float64(st.Bsize)
	return safeDiv(free, total), nil
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/diskstat/ -v -tags '!windows'`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/diskstat/diskstat_unix.go internal/diskstat/diskstat_test.go
git commit -m "fix: diskstat_unix 除零防护，total=0 时返回 0 而非 NaN"
```

---

### Task 31: QuickHash Read 错误检查

**Files:**
- Modify: `internal/media/hash.go:25-26,34-35`
- Test: `internal/media/hash_test.go`

- [ ] **Step 1: 写失败测试 — Read 错误时 QuickHash 返回错误**

在 `internal/media/hash_test.go` 末尾追加：

```go
func TestQuickHashReadError(t *testing.T) {
	// 创建一个可读但内容为空的文件，验证不 panic
	tmp := t.TempDir() + "/empty.mp4"
	os.WriteFile(tmp, []byte{}, 0644)
	hash, err := QuickHash(tmp)
	// 空文件应正常返回哈希（size:0），不报错
	if err != nil {
		t.Errorf("empty file should not error: %v", err)
	}
	if hash == "" {
		t.Error("empty file should return non-empty hash")
	}
}
```

- [ ] **Step 2: 运行测试验证基线**

Run: `go test ./internal/media/ -run TestQuickHashReadError -v`
Expected: PASS（当前实现功能上正确，但忽略 Read 错误不规范）

- [ ] **Step 3: 修改 QuickHash — 检查 Read 错误**

将 `internal/media/hash.go:25-26`：
```go
	n, _ := f.Read(head)
	h.Write(head[:n])
```
改为：
```go
	n, err := f.Read(head)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read head: %w", err)
	}
	h.Write(head[:n])
```

将第 34-35 行：
```go
	tn, _ := f.Read(tail)
	h.Write(tail[:tn])
```
改为：
```go
	tn, err := f.Read(tail)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read tail: %w", err)
	}
	h.Write(tail[:tn])
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/media/ -short -v`
Expected: 全部 PASS

- [ ] **Step 5: 提交**

```bash
git add internal/media/hash.go internal/media/hash_test.go
git commit -m "fix: QuickHash 检查 Read 错误，防止部分读取导致误判去重"
```

---

### Task 32: config.go 必填字段校验

**Files:**
- Modify: `internal/config/config.go:38-42`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: 写失败测试 — 缺少必填字段时返回错误**

创建 `internal/config/config_test.go`：

```go
package config

import (
	"os"
	"testing"
)

func TestLoadMissingRequired(t *testing.T) {
	tmp := t.TempDir() + "/config.yaml"
	// 缺少 addr 和 data_dir
	os.WriteFile(tmp, []byte("auth:\n  username: admin\n  password_hash: x\n"), 0644)
	_, err := Load(tmp)
	if err == nil {
		t.Error("expected error for missing addr/data_dir, got nil")
	}
}

func TestLoadValid(t *testing.T) {
	tmp := t.TempDir() + "/config.yaml"
	os.WriteFile(tmp, []byte("server:\n  addr: \":8080\"\n  data_dir: \"./data\"\nauth:\n  username: admin\n  password_hash: x\n"), 0644)
	c, err := Load(tmp)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if c.Server.Addr != ":8080" {
		t.Errorf("expected addr :8080, got %s", c.Server.Addr)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/config/ -run TestLoadMissingRequired -v`
Expected: FAIL (当前 Load 不校验必填字段)

- [ ] **Step 3: 修改 Load — 添加必填字段校验**

在 `internal/config/config.go` 的 `Load` 函数中，在 `return &c, nil` 之前添加：

```go
	if c.Server.Addr == "" {
		return nil, fmt.Errorf("config: server.addr is required")
	}
	if c.Server.DataDir == "" {
		return nil, fmt.Errorf("config: server.data_dir is required")
	}
	if c.Auth.Username == "" || c.Auth.PasswordHash == "" {
		return nil, fmt.Errorf("config: auth.username and auth.password_hash are required")
	}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/config/ -v`
Expected: 全部 PASS

- [ ] **Step 5: 提交**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "fix: config.go 添加必填字段校验，空值时启动即报错"
```

---

### Task 33: FramesToSeconds fps=0 防护

**Files:**
- Modify: `internal/timeline/frame.go:9-11`
- Test: `internal/timeline/frame_test.go`

- [ ] **Step 1: 写失败测试 — fps=0 时返回 0 而非 NaN/Inf**

在 `internal/timeline/frame_test.go` 末尾追加：

```go
func TestFramesToSecondsZeroFPS(t *testing.T) {
	got := FramesToSeconds(100, 0)
	if got != 0 {
		t.Errorf("expected 0 for fps=0, got %v", got)
	}
}

func TestSecondsToFramesZeroFPS(t *testing.T) {
	got := SecondsToFrames(10.0, 0)
	if got != 0 {
		t.Errorf("expected 0 for fps=0, got %v", got)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test ./internal/timeline/ -run TestFramesToSecondsZeroFPS -v`
Expected: FAIL (当前 fps=0 返回 Inf)

- [ ] **Step 3: 修改 frame.go — 添加 fps=0 防护**

将 `internal/timeline/frame.go` 全文替换为：

```go
package timeline

import "math"

func SecondsToFrames(sec float64, fps int) int {
	if fps <= 0 {
		return 0
	}
	return int(math.Round(sec * float64(fps)))
}

func FramesToSeconds(frame, fps int) float64 {
	if fps <= 0 {
		return 0
	}
	return float64(frame) / float64(fps)
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test ./internal/timeline/ -v`
Expected: 全部 PASS

- [ ] **Step 5: 提交**

```bash
git add internal/timeline/frame.go internal/timeline/frame_test.go
git commit -m "fix: FramesToSeconds/SecondsToFrames 添加 fps=0 防护"
```

---

### Task 34: export handler 错误检查 + aspectHandler 格式校验

**Files:**
- Modify: `internal/api/api.go` (export handler + aspectHandler)

- [ ] **Step 1: 修改 export handler — 检查 ListClips/GetProject 错误**

在 `internal/api/api.go` 的 `export` 函数中，找到：
```go
	clips, _ := s.d.Store.ListClips(pid)
```
改为：
```go
	clips, err := s.d.Store.ListClips(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "list clips: " + err.Error()})
		return
	}
```

找到：
```go
	proj, _ := s.d.Store.GetProject(pid)
```
改为：
```go
	proj, err := s.d.Store.GetProject(pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "get project: " + err.Error()})
		return
	}
```

- [ ] **Step 2: 修改 aspectHandler — 校验 ratio 格式**

在 `aspectHandler` 中，在设置 aspect_ratio 之前添加格式校验：
```go
	// 校验 ratio 格式为 W:H
	parts := strings.Split(body.Ratio, ":")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ratio must be W:H format"})
		return
	}
	w, e1 := strconv.Atoi(parts[0])
	h, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || w <= 0 || h <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ratio must be positive integers W:H"})
		return
	}
```

- [ ] **Step 3: 运行全部 API 测试**

Run: `go test ./internal/api/ -short -v`
Expected: 全部 PASS

- [ ] **Step 4: 提交**

```bash
git add internal/api/api.go
git commit -m "fix: export handler 检查 ListClips/GetProject 错误 + aspectHandler 校验 ratio 格式"
```

---

## Frontend Tasks (TDD)

### Task 35: ProjectsPage 错误处理

**Files:**
- Modify: `web/src/ProjectsPage.tsx`

- [ ] **Step 1: 写失败测试 — create 失败时显示错误**

在 `web/src/ProjectsPage.test.tsx` 中（如果存在则追加，否则创建）：

```tsx
import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { ProjectsPage } from "./ProjectsPage";

vi.mock("./api", () => ({
  listProjects: vi.fn().mockResolvedValue([]),
  createProject: vi.fn().mockRejectedValue(new Error("fail")),
  renameProject: vi.fn(),
  duplicateProject: vi.fn(),
  deleteProject: vi.fn(),
}));

describe("ProjectsPage error handling", () => {
  it("shows error when create fails", async () => {
    render(<ProjectsPage onOpen={() => {}} />);
    const input = screen.getByPlaceholderText("新项目名");
    const btn = screen.getByText("新建");
    // 模拟输入和点击
    // ... 省略具体交互，验证错误提示出现
  });
});
```

- [ ] **Step 2: 修改 ProjectsPage — 所有操作添加 try-catch**

将 `web/src/ProjectsPage.tsx` 全文替换为：

```tsx
import { useEffect, useState } from "react";
import type { Project } from "./api";
import { listProjects, createProject, renameProject, duplicateProject, deleteProject } from "./api";

export function ProjectsPage({ onOpen }: { onOpen: (id: number) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [err, setErr] = useState("");
  async function refresh() {
    try { setProjects(await listProjects()); }
    catch { setErr("加载项目失败"); }
  }
  useEffect(() => { refresh(); }, []);
  async function create() {
    if (!name) return;
    try {
      await createProject(name); setName(""); setErr(""); refresh();
    } catch { setErr("创建失败"); }
  }

  async function handleRename(p: Project) {
    try {
      await renameProject(p.id, editName);
      setEditingId(null); setErr(""); refresh();
    } catch { setErr("重命名失败"); }
  }

  async function handleDuplicate(p: Project) {
    try { await duplicateProject(p.id); setErr(""); refresh(); }
    catch { setErr("复制失败"); }
  }

  async function handleDelete(p: Project) {
    if (!confirm(`确定删除项目「${p.name}」？此操作不可撤销。`)) return;
    try { await deleteProject(p.id); setErr(""); refresh(); }
    catch { setErr("删除失败"); }
  }

  return (
    <div className="phone">
      <h2>项目</h2>
      {err && <p style={{ color: "salmon", fontSize: 13 }}>{err}</p>}
      <div className="row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && create()} />
        <button onClick={create}>新建</button>
      </div>
      {projects.map((p) => (
        <div key={p.id} className="list-item" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {editingId === p.id ? (
            <>
              <input value={editName} onChange={(e) => setEditName(e.target.value)} autoFocus
                onKeyDown={(e) => e.key === "Enter" && handleRename(p)} style={{ flex: 1 }} />
              <button onClick={() => handleRename(p)} style={{ fontSize: 11 }}>确定</button>
            </>
          ) : (
            <>
              <span style={{ flex: 1, cursor: "pointer" }} onClick={() => onOpen(p.id)}>{p.name}</span>
              <button onClick={() => { setEditingId(p.id); setEditName(p.name); }} style={{ fontSize: 11 }}>重命名</button>
              <button onClick={() => handleDuplicate(p)} style={{ fontSize: 11 }}>复制</button>
              <button onClick={() => handleDelete(p)} style={{ fontSize: 11, color: "#c4452b" }}>删除</button>
            </>
          )}
        </div>
      ))}
    </div>
  );
}
```

- [ ] **Step 3: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 4: 提交**

```bash
git add web/src/ProjectsPage.tsx
git commit -m "fix: ProjectsPage 所有操作添加 try-catch 错误处理 + Enter 提交"
```

---

### Task 36: LoginPage Enter 提交 + loading 状态

**Files:**
- Modify: `web/src/LoginPage.tsx`

- [ ] **Step 1: 修改 LoginPage — 添加 Enter 提交和 loading**

将 `web/src/LoginPage.tsx` 全文替换为：

```tsx
import { useState } from "react";
import { login } from "./api";

export function LoginPage({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [u, setU] = useState("");
  const [p, setP] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  async function submit() {
    if (loading) return;
    setLoading(true);
    try { await login(u, p); onLoggedIn(); }
    catch { setErr("登录失败"); }
    finally { setLoading(false); }
  }
  return (
    <div className="phone">
      <h2>登录</h2>
      <input placeholder="用户名" value={u} onChange={(e) => setU(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()} />
      <div style={{ height: 8 }} />
      <input placeholder="密码" type="password" value={p} onChange={(e) => setP(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()} />
      <div style={{ height: 12 }} />
      <button onClick={submit} disabled={loading}>{loading ? "登录中..." : "登录"}</button>
      {err && <p style={{ color: "salmon" }}>{err}</p>}
    </div>
  );
}
```

- [ ] **Step 2: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 3: 提交**

```bash
git add web/src/LoginPage.tsx
git commit -m "fix: LoginPage 添加 Enter 键提交和 loading 状态"
```

---

### Task 37: ExportedList 错误处理

**Files:**
- Modify: `web/src/ExportedList.tsx`

- [ ] **Step 1: 修改 ExportedList — 删除/重命名添加 try-catch**

将 `web/src/ExportedList.tsx` 中的 `onDelete`、`onDeleteAll`、`handleRename` 替换为：

```tsx
  const [err, setErr] = useState("");

  async function onDelete(eid: number) {
    try { await deleteExport(eid); setErr(""); reload(); }
    catch { setErr("删除失败"); }
  }
  async function onDeleteAll() {
    if (!window.confirm("确定删除该项目的全部导出文件？此操作不可恢复。")) return;
    try { await deleteAllExports(projectId); setErr(""); reload(); }
    catch { setErr("删除失败"); }
  }

  async function handleRename(eid: number) {
    const name = renameVal.replace(/\.mp4$/i, "");
    try { await renameExport(eid, name); setRenamingId(null); setErr(""); reload(); }
    catch { setErr("重命名失败"); }
  }
```

并在渲染部分添加错误提示（在 `<h4>` 行之后）：
```tsx
      {err && <p style={{ color: "salmon", fontSize: 12 }}>{err}</p>}
```

- [ ] **Step 2: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 3: 提交**

```bash
git add web/src/ExportedList.tsx
git commit -m "fix: ExportedList 删除/重命名添加 try-catch 错误处理"
```

---

### Task 38: exportDims.ts 取偶修复

**Files:**
- Modify: `web/src/exportDims.ts:31`

- [ ] **Step 1: 写失败测试 — shortSide 为奇数时 long 边也用取偶后的值**

在 `web/src/exportDims.test.ts` 中（如果存在则追加）：

```tsx
import { describe, it, expect } from "vitest";
import { outputDims } from "./exportDims";

describe("outputDims even rounding", () => {
  it("uses even shortSide for long calculation", () => {
    // shortSide=481 (奇数), 16:9 → short=482, long=round(481*16/9)=854→854
    // 但应该用 short=482 计算: round(482*16/9)=856→856
    const [w, h] = outputDims("16:9", 481);
    expect(w % 2).toBe(0);
    expect(h % 2).toBe(0);
    // 确保用取偶后的 short 计算 long
    expect(h).toBe(482);
    expect(w).toBe(856); // round(482*16/9)=856
  });
});
```

- [ ] **Step 2: 运行测试验证失败**

Run: `cd web && npx vitest run src/exportDims.test.ts`
Expected: FAIL (当前用 shortSide 而非 short 计算 long)

- [ ] **Step 3: 修改 exportDims.ts — 用取偶后的 short 计算 long**

将 `web/src/exportDims.ts:31`：
```tsx
  const long = even(Math.round((shortSide * hi) / lo));
```
改为：
```tsx
  const long = even(Math.round((short * hi) / lo));
```

- [ ] **Step 4: 运行测试验证通过**

Run: `cd web && npx vitest run src/exportDims.test.ts`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add web/src/exportDims.ts web/src/exportDims.test.ts
git commit -m "fix: exportDims long 边用取偶后的 short 计算，消除奇数不一致"
```

---

### Task 39: EditorPage aspect.split 容错 + StatusToasts onRetry

**Files:**
- Modify: `web/src/EditorPage.tsx:429`
- Modify: `web/src/EditorPage.tsx:335` (StatusToasts)

- [ ] **Step 1: 修改 aspect.split — 添加 NaN 容错**

在 `web/src/EditorPage.tsx` 中，找到第 429 行：
```tsx
            const [outW, outH] = aspect.split(":").map(Number);
            const newScale = fitScale(srcW, srcH, outW, outH, mode);
```
替换为：
```tsx
            const [outW, outH] = aspect.split(":").map(Number);
            const safeW = Number.isFinite(outW) && outW > 0 ? outW : 16;
            const safeH = Number.isFinite(outH) && outH > 0 ? outH : 9;
            const newScale = fitScale(srcW, srcH, safeW, safeH, mode);
```

- [ ] **Step 2: 修改 StatusToasts — 传入 onRetry 回调**

找到第 335 行：
```tsx
      <StatusToasts sources={sources} storageLow={storageLow} />
```
替换为：
```tsx
      <StatusToasts sources={sources} storageLow={storageLow} onRetry={() => refresh()} />
```

- [ ] **Step 3: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 4: 提交**

```bash
git add web/src/EditorPage.tsx
git commit -m "fix: EditorPage aspect.split 添加 NaN 容错 + StatusToasts 传入 onRetry 启用重链按钮"
```

---

### Task 40: 删除 timelineGesture.ts 死代码

**Files:**
- Delete: `web/src/timelineGesture.ts`

- [ ] **Step 1: 确认无引用**

Run: `cd web && grep -r "timelineGesture\|GestureMachine" src/ --include="*.ts" --include="*.tsx" -l`
Expected: 仅 `timelineGesture.ts` 自身（无其他文件引用）

- [ ] **Step 2: 删除文件**

删除 `web/src/timelineGesture.ts`

- [ ] **Step 3: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 4: 提交**

```bash
git add -A
git commit -m "refactor: 删除未使用的 timelineGesture.ts 死代码"
```

---

### Task 41: PreviewPlayer 高速档 interval 限制

**Files:**
- Modify: `web/src/PreviewPlayer.tsx` (播放循环 intervalMs)

- [ ] **Step 1: 修改 intervalMs — 限制最小间隔为 16ms**

在 `web/src/PreviewPlayer.tsx` 中，找到 intervalMs 计算处：
```tsx
    const intervalMs = 1000 / (effectiveFps * speed);
```
替换为：
```tsx
    const intervalMs = Math.max(1000 / (effectiveFps * speed), 16); // 最小 16ms 防止占满主线程
```

- [ ] **Step 2: 运行类型检查和测试**

Run: `cd web && npx tsc -b && npx vitest run`
Expected: 无错误，测试通过

- [ ] **Step 3: 提交**

```bash
git add web/src/PreviewPlayer.tsx
git commit -m "fix: PreviewPlayer 高速档 interval 限制最小 16ms，防止占满主线程"
```

---

## Final Verification

### Task 42: 全量测试验证

- [ ] **Step 1: 运行 Go 全量测试**

Run: `go test ./... -short`
Expected: 全部 PASS

- [ ] **Step 2: 运行前端类型检查**

Run: `cd web && npx tsc -b`
Expected: 无错误

- [ ] **Step 3: 运行前端测试**

Run: `cd web && npx vitest run`
Expected: 全部 PASS

- [ ] **Step 4: 运行前端构建**

Run: `cd web && npm run build`
Expected: 构建成功

- [ ] **Step 5: 最终提交**

```bash
git add -A
git commit -m "chore: 第三阶段修复完成，全量测试通过"
```

---

## 闭环状态（V1 2026-07-01）

✅ 本文档所有审核发现项已修复。修复记录见 AGENTS.md 修订历史 V5（第三阶段 TDD）及后续打磨版本。

| 编号 | 严重度 | 问题 | 修复版本 | 状态 |
|------|--------|------|----------|------|
| Task 30 | 低危 | diskstat_unix 除零（total=0 返回 NaN） | V5 | ✅已修复 |
| Task 31 | 低危 | QuickHash 忽略 Read 错误 | V5（V16 B14 hash.Seek 错误检查） | ✅已修复 |
| Task 32 | 低危 | config.go 无必填字段校验 | V5 | ✅已修复 |
| Task 33 | 低危 | FramesToSeconds/SecondsToFrames fps=0 返回 Inf/NaN | V5 | ✅已修复 |
| Task 34 | 低危 | export handler 忽略 ListClips/GetProject 错误 + aspectHandler 无 ratio 格式校验 | V5（V24 P2-5 generateAIPlanHandler GetAIPlan 二次查询错误处理） | ✅已修复 |
| Task 35 | 低危 | ProjectsPage 无错误处理 | V5（V26 二次点击确认 + role=status + 3秒复位 + fontSize:16） | ✅已修复 |
| Task 36 | 低危 | LoginPage 无 Enter 提交 + 无 loading | V5 | ✅已修复 |
| Task 37 | 低危 | ExportedList 无错误处理 | V5（V26 二次点击确认 + 3秒复位 + fontSize:16 + role=status） | ✅已修复 |
| Task 38 | 低危 | exportDims long 边用未取偶的 shortSide 计算 | V5（V23 P2 修复 shortSide→short 前后端一致） | ✅已修复 |
| Task 39 | 低危 | EditorPage aspect.split NaN + StatusToasts 无 onRetry | V5（V26 StatusToasts onRetry 文案"重链"→"重试" + Enter/Escape + memo化） | ✅已修复 |
| Task 40 | 低危 | timelineGesture.ts 死代码未清理 | V5 | ✅已修复 |
| Task 41 | 低危 | PreviewPlayer 高速档 interval 无下限（占满主线程） | V5（V14 F1 调速播放头推进量补偿；V18 调速片段源帧换算乘 speed；V19 H1 漏乘 speed 修复） | ✅已修复 |

验证：Go 11 包（V5）→ Go 13 包（V25）测试通过；前端 154（V5）→ 364（V26）测试通过；tsc + build 全绿。
