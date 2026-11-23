# 2026-11-23 固定基线对抗性审核：可复现证据附录

**修订历史：**

- V1（2026-11-23，北京时间）：保存固定业务基线上的 17 个受控反例、复现命令、证据边界及原始文件 SHA256；不构成产品验收通过。

## 1. 用途、固定基线和结果边界

本文件保存本轮新增反例的完整可复制证据，供后续 Agent 在**隔离临时工作树**中复现。它是审核材料，不是产品测试代码的提交，也不是正式产品验收签字。

- GitHub 唯一代码事实源：`YAQINHUANG/new_docket_cut`。
- 被审核分支：`codex/software-delivery-20261021`。
- 固定业务基线 commit：`3896541c1d38655aec02a6c8941edf776b37562b`。
- 对应 tree：`1af8bfefc0288c467a0a2c3afc8583f40e5953e2`。
- 基线快照的 682 个文件已由主审核逐 Git blob SHA 校验。本文件中的反例都基于该业务源码；不以较新的文档提交代替业务基线。
- 结果：**17 个新增反例断言 RED：后端 8、前端 7、媒体任务 2；按整改范围归为 12 组。** 其中一组是既有 R1 的“孤儿清理与撤销历史”新增跨链路证据，其余 11 组为本轮新增整改组。编号与[主审核报告](2026-11-23-full-chain-audit-chatgpt.md) A01–A12 一致。组内可以有不同失败窗口，不能据分组数推导代码根因只有 12 个。
- **这不表示 H01–H35 已执行。** 孤儿清理这一条不能替代 Issue #7 已冻结的 R1 验收矩阵，也不能将 R1 标为通过。
- RED 来自正确产品行为断言被当前源码违反。不是依赖安装失败、编译失败或构造过程失败。不得删除、放宽或反转断言来制造通过。
- 现有基线测试、静态检查、构建和五项真实 FFmpeg 合成媒体集成结果集中见[主审核报告的实际验证表](2026-11-23-full-chain-audit-chatgpt.md)；本文件不复制长日志。既有测试 PASS 与新增反例 RED 可以同时成立。

**运行边界必须保留：**后端用真实本机 HTTP handler、SQLite 和 `testing.TempDir()` 文件；前端用 jsdom、React 组件及 API/桥接 mock；两条媒体反例使用人工故障子进程，不是真实 FFmpeg 编解码实验。它们均不能替代 NAS、fnOS、QSV、HarmonyOS/实体手机或真实浏览器验收。本轮没有用用户媒体构造反例，也没有触碰外部服务器。

附录源码中的 `admin` / `pw` 是临时测试登录凭据；`/media`、`/src`、`/proxy`、`/mnt/hdd/cache` 和 `capacitor.test` 等是 fixture 或 mock 值，不是需要访问的用户路径。原始测试没有硬编码本轮工作区绝对路径，故无需移植版替换；源码和 patch 保持原始字节。下文的 `<isolated repo>` 仅是说明中的路径占位符，应换成专用临时工作树根目录。

## 2. 17 个用例与 12 个整改组

### 2.1 分组口径

| 主报告编号 | 整改范围 | 对应反例 | 数量 |
|---|---|---|---:|
| A01 | 活跃与共享代理的清理引用保护 | B01、B07 | 2 |
| A02 | 转移目标子路径边界与同名保护 | B02、B03 | 2 |
| A03 | 转移取消、部分完成与 DB 失败的一致性 | B04、B05、F07 | 3 |
| A04 | 既有 R1：孤儿清理后的历史一致性 | B08 | 1 |
| A05 | 旧导出进度不得覆盖新任务 | M02 | 1 |
| A06 | 失败的可选 480p 代理不得发布 | M01 | 1 |
| A07 | 复制项目保留画幅 | B06 | 1 |
| A08 | 跨组拖动的最终顺序 | F01 | 1 |
| A09 | 导出页面重入后恢复监控与取消 | F02 | 1 |
| A10 | 单帧步进与实际 seek 一致 | F03 | 1 |
| A11 | 自然双指手势阈值与方向 | F04、F05 | 2 |
| A12 | 原生无流响应的读取前大小边界 | F06 | 1 |
| **合计** | **11 个新增整改组 + 既有 R1 一组新增证据** | **后端 8 + 前端 7 + 媒体 2** | **17** |

### 2.2 后端 8 例：真实 handler / SQLite / 临时文件

这些用例没有模拟存储 API 返回成功；真实 HTTP 请求经过鉴权及产品 handler。它们创建小型合成文件，验证文件和数据库状态，不验证媒体解码。

| 编号 | 测试函数 | 准确触发条件与本轮结果 |
|---|---|---|
| B01 | `TestAuditActiveVersionedProxySurvivesCleanup` | ready Source 有 clip 引用；用生产命名函数创建版本化代理；达到清理阈值后请求 cleanup。返回 200 且活跃代理被删除：`ACTIVE_PROXY_DELETED`。 |
| B02 | `TestAuditTransferRejectsDestinationChildSymlink` | 顶层目标在白名单内，`target/proxy` 是指向白名单外临时目录的符号链接。真实转移写到了白名单外：`OUTSIDE_ALLOWLIST_WRITE`。需要支持符号链接的环境。 |
| B03 | `TestAuditTransferDoesNotOverwriteExistingTarget` | 源和目标存在同名普通文件，内容分别不同。真实转移将目标原内容覆盖：`EXISTING_TARGET_OVERWRITTEN`。此记录来自 Linux/POSIX 文件语义。 |
| B04 | `TestAuditCancelledStripTransferPreservesAllReadableFrames` | 同一 StripDir 两张图；用既有 `TransferFileHook` 控制第一张转移时序，再真实调用 cancel。第一张完成后停止，DB 却切换整个目录，第二张不可从当前指针读取：`STRIP_POINTER_INVALIDATED`。 |
| B05 | `TestAuditTransferDBFailurePreservesReadableSource` | 真实 SQLite trigger 拒绝更新 `proxy_path`。物理文件已移动而 DB 仍指旧路径：`DB_FAILURE_LEFT_DANGLING_PROXY`。故障由测试注入，事务和文件操作为产品真实实现。 |
| B06 | `TestAuditProjectCopyPreservesAspectRatio` | 真实复制 9:16 项目后读取副本，得到 16:9：`PROJECT_COPY_CHANGES_ASPECT`。 |
| B07 | `TestAuditSharedCopiedProxySurvivesCleanupAfterOriginalDeleted` | 复制项目共享代理路径；删除原项目时共享保护正确保留文件；随后通用 cleanup 删除仍被副本 Source/clip 引用的文件：`SHARED_COPY_PROXY_DELETED`。 |
| B08 | `TestAuditOrphanCleanupDoesNotInvalidateUndoHistory` | 删除最后一个 clip 产生 undo；再显式清理该孤儿 Source；随后 undo 返回 500，原上传文件已清理：`ORPHAN_DELETE_BREAKS_UNDO`。这是用户主动清理后的历史策略缺口，不描述为未授权自动删除；并入既有 R1，不能代替 H01–H35。 |

### 2.3 前端 7 例：jsdom 组件与契约 mock

| 编号 | 所在文件及新增用例 | 准确触发条件与本轮结果 |
|---|---|---|
| F01 | `EditorPage.test.tsx`：`dragging before a group ...` | 实际 EditorPage onReorder；API mock 按真实 Go 合约每次跨一个完整相邻块。`[A,B组,C组,D,E]` 拖 A 到组后，期望 `[B,C,A,D,E]`，实际 `[B,C,D,A,E]`。未宣称实际 Go endpoint 在这个前端用例中运行。 |
| F02 | `ExportPage.test.tsx`：`returning to export tab ...` | 启动 91 号任务并确认取消按钮存在；卸载/重挂载时 API mock 仍返回 running，历史行出现，但取消按钮缺失。验证的是同一个仍运行任务的状态恢复，不是恢复中断编码计算。 |
| F03 | `audit-preview.test.tsx`：`paused next-frame ...` | 暂停在 1.0 秒，目标前进 1/30 秒；用真正排队后手动 flush 的 rAF mock 避免同步 stub 干扰。期望 media element currentTime=1.0333333，实际仍为 1.0。只证明 seek 属性行为，不证明解码像素。 |
| F04 | `audit-preview.test.tsx`：`natural two-finger ... 1px drift` | 双指自然间距 80px，第二指仅漂移 1px，仍触发向前一步。 |
| F05 | `audit-preview.test.tsx`：`two fingers translating left ...` | 双指从自然间距同时向左移动，期望退一帧，实际进一帧。指针事件由 jsdom 注入，实体触屏待验。 |
| F06 | `native.test.ts`：`old WebView without stream or content length ...` | Capacitor/Response mock 无可读流、无 Content-Length；使用小型无害 Blob。实际调用一次整体 `blob()`，证明未知长度未在分配前拒绝；没有制造真实大内存或 OOM。 |
| F07 | `StoragePanel.test.tsx`：`cancelling first category ...` | 同时选择 proxy+strip，proxy 的 Promise 挂起；cancel mock 成功后返回第一项结果。期望只请求 proxy，实际继续请求 strip。后端每次分类请求新建取消通道的合约已独立核对。 |

### 2.4 媒体任务 2 例：人工故障子进程

| 编号 | 测试函数 | 准确触发条件与本轮结果 |
|---|---|---|
| M01 | `TestAuditFailed480ProxyMustNotBePublished` | 使用临时 shell 程序充当子进程，必需代理路径返回成功，可选 480p 写入 `partial-corrupt-mp4` 后 exit 1，ProbeFn 返回固定元数据。真实导入发布逻辑仍把该可选残片写入 ready Source.Proxy480。没有用这个测试声称真实视频质量合格。 |
| M02 | `TestAuditOldProgressMustNotReplaceNewExport` | 临时子进程打印 FFmpeg 格式进度；锁住状态，等待旧任务到达 getExportProgress 交错窗口后换入新 export ID 并关闭旧取消信号。最终旧 ID 覆盖新 ID。执行的是产品进度处理逻辑与真实子进程，不是真实编码器。 |

## 3. 在隔离工作树复现

### 3.1 环境与准备

本轮使用 Node 24.22.3、锁文件中的 Vitest 4.1.8、项目要求的 Go 1.26.3。后端和媒体反例建议使用 Linux/POSIX 环境：符号链接语义以及媒体反例的 `/bin/sh` 子进程是运行前提。先满足项目锁定依赖，不升级依赖来改变基线。Go 复现命令必须保留 `-tags test`：`DBExecForTest` 等既有辅助方法仅在此 tag 下提供。

先把本 Markdown 保存到工作树之外，以便固定到旧业务 commit 后仍能读取。使用干净隔离树，确认没有挂载真实用户媒体；以下是可复制的准备命令，路径占位符需替换：

```sh
git worktree add --detach "<isolated repo>" 3896541c1d38655aec02a6c8941edf776b37562b
cd "<isolated repo>"
git rev-parse HEAD
git rev-parse HEAD^{tree}
```

必须得到第 1 节的 commit/tree；不相符时停止复现，先纠正基线。仅在该隔离树中增加下列测试文件与应用 patch。**不要把临时 `_test.go`、前端测试补丁或反例运行产物提交到产品分支；这些临时测试的 GitHub 保存形式仅为本证据 Markdown。** 之后正式整改需要把认可的回归用例按项目流程单独纳入。

### 3.2 从本文件无损提取

下列脚本接收本 Markdown 的路径和隔离树路径，按 marker 提取两个 Go 完整文件和前端完整新增 patch。它检查原始字节 SHA256，并拒绝覆盖已存在的同名临时测试文件。`audit-preview.test.tsx` 已包含在 patch 中，附录 D 仅供独立阅读/逐字核对，不需要再复制一次。

```sh
python - "<this evidence markdown>" "<isolated repo>" <<'PY'
from pathlib import Path
import hashlib, re, sys
report = Path(sys.argv[1]).read_text(encoding="utf-8")
repo = Path(sys.argv[2])
items = [
    ("backend", "internal/api/audit_20261123_boundary_test.go", "af872d4abfa9f8d49ae60111e4458f8d0d2a0806c8f16dbb9d70488d9c62cf3e"),
    ("media", "internal/api/audit_media_boundaries_test.go", "271b53a4c7bf58f4af8a7940149e288e6a1fbbdafb9b9526b309f2d33ff1ec4e"),
    ("frontend-patch", "audit-20261123.frontend.patch", "32ce36b2cb2a7dcb254262293edf72b6c2d47c54c03d81250aba3422fde48768"),
]
for marker, relative, expected in items:
    pattern = r"<!-- evidence: " + re.escape(marker) + r" -->\n```[^\n]+\n(.*?)```"
    match = re.search(pattern, report, re.S)
    if not match:
        raise SystemExit("missing evidence block: " + marker)
    data = match.group(1).encode("utf-8")
    if hashlib.sha256(data).hexdigest() != expected:
        raise SystemExit("evidence SHA256 mismatch: " + marker)
    target = repo / relative
    if target.exists():
        raise SystemExit("refusing to overwrite existing file: " + relative)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(data)
    print("extracted", relative, expected)
PY
```

在隔离树根目录应用前端 patch。patch 使用 `a/src/...` / `b/src/...` 路径，因此需加 `--directory=web`。先检查，再应用；不要忽略上下文冲突。

```sh
cd "<isolated repo>"
git apply --check --directory=web audit-20261123.frontend.patch
git apply --directory=web audit-20261123.frontend.patch
```

应用前后按第 4 节文件 SHA256 核对，所有原测试保留，只有本轮反例新增。patch 上下文已按固定基线逐行验证，重建的五个文件与原始前端反例副本逐字节一致。

### 3.3 复现命令及预期结果

后端以下命令是复现命令，不冒充本轮原始调用文本。本轮后端分 6+2 两次记录，前端分 6+1 两次记录，媒体 2 条一起记录；原日志 SHA 在第 5 节。本文写入时没有重新执行这些测试。

后端 8 条复现：

```sh
cd "<isolated repo>"
go test -p 2 -tags test ./internal/api -count=1 -timeout 45s -v -run '^TestAudit(ActiveVersionedProxySurvivesCleanup|TransferRejectsDestinationChildSymlink|TransferDoesNotOverwriteExistingTarget|CancelledStripTransferPreservesAllReadableFrames|TransferDBFailurePreservesReadableSource|ProjectCopyPreservesAspectRatio|SharedCopiedProxySurvivesCleanupAfterOriginalDeleted|OrphanCleanupDoesNotInvalidateUndoHistory)$'
```

媒体任务 2 条（保留本轮原始命令参数）：

```sh
cd "<isolated repo>"
go test -p 2 -tags test ./internal/api -run '^TestAudit(Failed480|OldProgress)' -count=1 -timeout 45s -v
```

前端 7 条按本轮原始两个测试命令运行；依赖安装命令仅用于准备，不计入测试结果：

```sh
cd "<isolated repo>/web"
npm ci --ignore-scripts --no-audit --no-fund
node node_modules/vitest/vitest.mjs run --pool=threads --maxWorkers=1 -t AUDIT-20261123 src/audit-preview.test.tsx src/ExportPage.test.tsx src/EditorPage.test.tsx src/native.test.ts
node node_modules/vitest/vitest.mjs run --pool=threads --maxWorkers=1 -t AUDIT-20261123 src/StoragePanel.test.tsx
```

固定基线预期分别得到 8、2、6、1 个产品断言失败；命令非零退出是本证据的 RED 结果。其他旧前端用例会被 `-t` 跳过。整改后以同样断言回归，应逐项变为 PASS；若运行在不同平台或不能到达故障交错点，必须记录环境/构造失败，不能混计为产品 RED 或 PASS。

## 4. 原始测试与前端应用前后 SHA256

所有 hash 是 LF、UTF-8 原始字节的 SHA256。原始 Go 文件分别保留 173 行与 54 行；前端 patch 保留 181 行，不复制四个既有大测试文件的未变部分。独立 preview 文件为 60 行。

| 原始证据文件 | SHA256 |
|---|---|
| `backend-repro/internal/api/audit_20261123_boundary_test.go` | `af872d4abfa9f8d49ae60111e4458f8d0d2a0806c8f16dbb9d70488d9c62cf3e` |
| `media-repro/internal/api/audit_media_boundaries_test.go` | `271b53a4c7bf58f4af8a7940149e288e6a1fbbdafb9b9526b309f2d33ff1ec4e` |
| `frontend-counterexamples.patch` | `32ce36b2cb2a7dcb254262293edf72b6c2d47c54c03d81250aba3422fde48768` |
| `frontend_repro/src/audit-preview.test.tsx` | `0455c687c6431ac0955ec0758b89eb04897905b63399195714bcc246d331109a` |

| 前端目标文件 | 固定基线原始 SHA256 | 应用 patch 后 SHA256 |
|---|---|---|
| `web/src/audit-preview.test.tsx` | `基线不存在（新增文件）` | `0455c687c6431ac0955ec0758b89eb04897905b63399195714bcc246d331109a` |
| `web/src/EditorPage.test.tsx` | `8929217863b44adee7c1e6577fe2c731d123de27442a0e97c9d464f4322ce744` | `a45bb6a259c149de93823d695e116c15688690b340abcdcee1bb2001a921c937` |
| `web/src/ExportPage.test.tsx` | `4a1f789aa8bfb5817e9e5b45a03dc1fbd8c4b1c4dbe909bd2b27c280dde5effe` | `f95428ed20117e4c0e182ad60d2ea953a8333f9e13c900b841193ec407585c8c` |
| `web/src/native.test.ts` | `5d11804dfc0e3bd66ed1215cb70a64073ede8c825f16e3f6460fed2cf1f99b96` | `6d69293a6a6bf724056faa3463391ec231feb3b349c0d33eabaf23a6a484ce63` |
| `web/src/StoragePanel.test.tsx` | `6e02d5346b44a9a3797910b9ee9ab97776ec81284849d2d7aac755a9b2b4f0e6` | `2a885a64df10b273776464989bacc33f0e0bd3883e44ab0d24b759850552e474` |

## 5. 原始日志 SHA256 与关键断言摘录

下列原日志保留在本轮本机隔离证据中；GitHub 本文只保留 hash 和断言摘录，不公开运行环境的绝对路径或逐条内部日志。可以按附录完整源代码独立重跑。日志原始执行机时间戳不被重写，报告日期采用北京时间；不将不同时间系列拼成同一轮实机验收。

| 原始日志 | 结果范围 | SHA256 |
|---|---|---|
| `audit-boundaries.log` | 后端 B01–B06：6 RED | `a86d80642bcf3492f024f882bd427b684f4fd48c93f773b36b37e20800aa86dd` |
| `audit-history-sharing.log` | 后端 B07–B08：2 RED | `2ba5dc8648f34feee1bff0133f6e7c8f42555f9a50cb7de3639a39d3fd60da03` |
| `audit-media.log` | 媒体 M01–M02：2 RED | `3e1e101c5e5f5464ae417e8019c5ca19605f64091ee672c87d2eb6ef86d892b2` |
| `frontend-counterexamples.log` | 前端 F01–F06：6 RED | `a8bc877fd3e317fe6781c10004199194032c934a0b724fda009f4654dc930a2b` |
| `frontend-storage-cancel-counterexample.log` | 前端 F07：1 RED | `f5eea172dbc823cfaf60fe4ebbfc1f568ceda673e440383ce13331a2cb939fd1` |

关键结果摘录（移除时间戳、宿主绝对路径和重复日志头；断言值未改）：

```text
B01 ACTIVE_PROXY_DELETED: ready Source with clip reference lost proxy
B02 OUTSIDE_ALLOWLIST_WRITE: target/proxy symlink escaped allowlist; status=200
B03 EXISTING_TARGET_OVERWRITTEN: status=200 content="new-content"
B04 STRIP_POINTER_INVALIDATED: strip_002.jpg no longer readable via Source.StripDir
B05 DB_FAILURE_LEFT_DANGLING_PROXY: status=200; db_update_error=true
B06 PROJECT_COPY_CHANGES_ASPECT: got="16:9" want=9:16
B07 SHARED_COPY_PROXY_DELETED: duplicate project has clip + source pointing to old-ID filename
B08 ORPHAN_DELETE_BREAKS_UNDO: status=500 body={"error":"internal error"} raw_deleted=true
M01 failed optional proxy published as ready: payload="partial-corrupt-mp4"
M02 stale export 1 replaced active export 2; actual=1
F01 expected [2,3,1,4,5]; received [2,3,4,1,5]
F02 expected cancel button not to be null; received null
F03 expected currentTime 1.0333333333333334; received 1
F04 expected onSeekSec not to be called; received one call with 1.0333333333333334
F05 expected 0.9666666666666667; received 1.0333333333333334
F06 expected blob() not to be called; received one call
F07 expected ['proxy']; received ['proxy','strip']
```

其中 B05 的 `db_update_error=true` 是原响应 JSON 的字段值整理，F01–F07 是 diff/断言结果的等值简写；不是将完整 stdout 当作逐字引文。完整测试保留如下。

## 附录 A：后端 8 例完整原始文件

提取目标：`<isolated repo>/internal/api/audit_20261123_boundary_test.go`。不得在非隔离产品树直接运行。

<!-- evidence: backend -->
```go
package api

import (
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/http/cookiejar"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"
 "time"

 "golang.org/x/crypto/bcrypt"
 "videoeditor/internal/auth"
 "videoeditor/internal/session"
 "videoeditor/internal/store"
)

// This independent audit file exists only in an isolated copy of the reviewed
// production tree. Every filesystem input is generated under testing.TempDir.
func auditFixture(t *testing.T, configure func(*Deps)) (*Server,*store.Store,*http.Client,string,string) {
 t.Helper()
 root:=t.TempDir()
 data:=filepath.Join(root,"data")
 if err:=os.MkdirAll(data,0700);err!=nil{t.Fatal(err)}
 st,err:=store.Open(filepath.Join(root,"audit.sqlite"));if err!=nil{t.Fatal(err)}
 hash,err:=bcrypt.GenerateFromPassword([]byte("pw"),bcrypt.MinCost);if err!=nil{t.Fatal(err)}
 deps:=Deps{Store:st,Auth:auth.New("admin",string(hash)),FPS:30,DataDir:data,MediaRoots:[]string{data},SessionLocker:session.New(),CleanupThresholdBytes:1}
 if configure!=nil{configure(&deps)}
 s,h:=NewWithServer(deps)
 srv:=httptest.NewServer(h)
 t.Cleanup(func(){srv.Close();s.BeginShutdown();s.WaitBackground();st.Close()})
 jar,_:=cookiejar.New(nil)
 client:=&http.Client{Jar:jar,Timeout:10*time.Second}
 status,body:=auditRequest(t,client,"POST",srv.URL+"/api/login",`{"username":"admin","password":"pw"}`)
 if status!=200{t.Fatalf("login status=%d body=%s",status,body)}
 return s,st,client,srv.URL,data
}

func auditRequest(t *testing.T,client *http.Client,method,url,body string)(int,[]byte){
 t.Helper()
 req,err:=http.NewRequest(method,url,strings.NewReader(body));if err!=nil{t.Fatal(err)}
 req.Header.Set("Content-Type","application/json")
 res,err:=client.Do(req);if err!=nil{t.Fatal(err)}
 defer res.Body.Close()
 b,err:=io.ReadAll(res.Body);if err!=nil{t.Fatal(err)}
 return res.StatusCode,b
}

func auditWrite(t *testing.T,p,content string){t.Helper();if err:=os.MkdirAll(filepath.Dir(p),0700);err!=nil{t.Fatal(err)};if err:=os.WriteFile(p,[]byte(content),0600);err!=nil{t.Fatal(err)}}

func TestAuditActiveVersionedProxySurvivesCleanup(t *testing.T){
 s,st,client,url,data:=auditFixture(t,nil)
 p,err:=st.CreateProject("active");if err!=nil{t.Fatal(err)}
 raw:=filepath.Join(data,"uploads","raw.mp4");auditWrite(t,raw,"source")
 src,err:=st.CreateSource(p.ID,raw);if err!=nil{t.Fatal(err)}
 proxy:=s.importTaskFinalArtifactPath(&importTask{sourceID:src.ID,artifactRoot:filepath.Join(data,"staging","task-123")},"proxy")
 auditWrite(t,proxy,"active-proxy-content")
 if err:=st.UpdateSourceMeta(src.ID,store.SourceMeta{Status:"ready",DurationSec:1,Fps:30,Proxy720:proxy});err!=nil{t.Fatal(err)}
 if _,err:=st.AppendClipWithFPS(p.ID,src.ID,0,30,30);err!=nil{t.Fatal(err)}
 status,body:=auditRequest(t,client,"POST",url+"/api/storage/cleanup",`{}`)
 if status!=200{t.Fatalf("cleanup status=%d body=%s",status,body)}
 if _,err:=os.Stat(proxy);err!=nil{t.Fatalf("ACTIVE_PROXY_DELETED: ready Source with clip reference lost proxy; response=%s",body)}
}

func TestAuditTransferRejectsDestinationChildSymlink(t *testing.T){
 target:=t.TempDir();outside:=t.TempDir()
 if err:=os.Symlink(outside,filepath.Join(target,"proxy"));err!=nil{t.Fatal(err)}
 _,_,client,url,data:=auditFixture(t,func(d *Deps){d.ExternalStorageDirs=[]string{target}})
 auditWrite(t,filepath.Join(data,"proxy","test.mp4"),"source-content")
 status,body:=auditRequest(t,client,"POST",url+"/api/storage/transfer",fmt.Sprintf(`{"category":"proxy","target_dir":%q}`,target))
 if _,err:=os.Stat(filepath.Join(outside,"test.mp4"));err==nil{t.Fatalf("OUTSIDE_ALLOWLIST_WRITE: target/proxy symlink escaped allowlist; status=%d response=%s",status,body)}
}

func TestAuditTransferDoesNotOverwriteExistingTarget(t *testing.T){
 target:=t.TempDir()
 _,_,client,url,data:=auditFixture(t,func(d *Deps){d.ExternalStorageDirs=[]string{target}})
 auditWrite(t,filepath.Join(data,"proxy","1.mp4"),"new-content")
 targetFile:=filepath.Join(target,"proxy","1.mp4");auditWrite(t,targetFile,"existing-user-content")
 status,body:=auditRequest(t,client,"POST",url+"/api/storage/transfer",fmt.Sprintf(`{"category":"proxy","target_dir":%q}`,target))
 got,err:=os.ReadFile(targetFile);if err!=nil{t.Fatal(err)}
 if string(got)!="existing-user-content"{t.Fatalf("EXISTING_TARGET_OVERWRITTEN: status=%d content=%q response=%s",status,got,body)}
}

func TestAuditCancelledStripTransferPreservesAllReadableFrames(t *testing.T){
 target:=t.TempDir();started:=make(chan struct{});release:=make(chan struct{});var once sync.Once
 _,st,client,url,data:=auditFixture(t,func(d *Deps){d.ExternalStorageDirs=[]string{target};d.TransferFileHook=func(string){once.Do(func(){close(started)});<-release}})
 p,err:=st.CreateProject("strip");if err!=nil{t.Fatal(err)}
 src,err:=st.CreateSource(p.ID,filepath.Join(data,"uploads","raw.mp4"));if err!=nil{t.Fatal(err)}
 old:=filepath.Join(data,"strip",fmt.Sprint(src.ID))
 for _,name:=range []string{"strip_001.jpg","strip_002.jpg"}{auditWrite(t,filepath.Join(old,name),name)}
 if err:=st.UpdateSourceMeta(src.ID,store.SourceMeta{Status:"ready",DurationSec:1,Fps:30,StripDir:old});err!=nil{t.Fatal(err)}
 type response struct{status int;body []byte};done:=make(chan response,1)
 go func(){status,body:=auditRequest(t,client,"POST",url+"/api/storage/transfer",fmt.Sprintf(`{"category":"strip","target_dir":%q}`,target));done<-response{status,body}}()
 select{case <-started:case <-time.After(3*time.Second):close(release);t.Fatal("transfer did not reach first file")}
 status,body:=auditRequest(t,client,"POST",url+"/api/storage/transfer/cancel",`{}`)
 close(release)
 if status!=200{t.Fatalf("cancel=%d %s",status,body)}
 result:=<-done
 updated,err:=st.GetSource(src.ID);if err!=nil{t.Fatal(err)}
 for _,name:=range []string{"strip_001.jpg","strip_002.jpg"}{
   if _,err:=os.Stat(filepath.Join(updated.StripDir,name));err!=nil{t.Errorf("STRIP_POINTER_INVALIDATED: %s no longer readable via Source.StripDir; status=%d response=%s",name,result.status,result.body)}
 }
}

func TestAuditTransferDBFailurePreservesReadableSource(t *testing.T){
 target:=t.TempDir()
 _,st,client,url,data:=auditFixture(t,func(d *Deps){d.ExternalStorageDirs=[]string{target}})
 p,err:=st.CreateProject("db-failure");if err!=nil{t.Fatal(err)}
 src,err:=st.CreateSource(p.ID,filepath.Join(data,"uploads","raw.mp4"));if err!=nil{t.Fatal(err)}
 proxy:=filepath.Join(data,"proxy",fmt.Sprintf("%d.mp4",src.ID));auditWrite(t,proxy,"proxy-data")
 if err:=st.UpdateSourceMeta(src.ID,store.SourceMeta{Status:"ready",DurationSec:1,Fps:30,Proxy720:proxy});err!=nil{t.Fatal(err)}
 if err:=st.DBExecForTest(`CREATE TRIGGER reject_transfer BEFORE UPDATE OF proxy_path ON sources BEGIN SELECT RAISE(ABORT,'audit fault'); END`);err!=nil{t.Fatal(err)}
 status,body:=auditRequest(t,client,"POST",url+"/api/storage/transfer",fmt.Sprintf(`{"category":"proxy","target_dir":%q}`,target))
 current,err:=st.GetSource(src.ID);if err!=nil{t.Fatal(err)}
 if _,err:=os.Stat(current.ProxyPath);err!=nil{t.Fatalf("DB_FAILURE_LEFT_DANGLING_PROXY: status=%d response=%s",status,body)}
}

func TestAuditProjectCopyPreservesAspectRatio(t *testing.T){
 _,st,client,url,_:=auditFixture(t,nil)
 p,err:=st.CreateProject("vertical");if err!=nil{t.Fatal(err)}
 if err:=st.SetAspectRatio(p.ID,"9:16");err!=nil{t.Fatal(err)}
 status,body:=auditRequest(t,client,"POST",fmt.Sprintf("%s/api/projects/%d/duplicate",url,p.ID),`{}`)
 if status!=200{t.Fatalf("duplicate status=%d body=%s",status,body)}
 var duplicate store.Project;if err:=json.Unmarshal(body,&duplicate);err!=nil{t.Fatal(err)}
 current,err:=st.GetProject(duplicate.ID);if err!=nil{t.Fatal(err)}
 if current.AspectRatio!="9:16"{t.Fatalf("PROJECT_COPY_CHANGES_ASPECT: got=%q want=9:16",current.AspectRatio)}
}

func TestAuditSharedCopiedProxySurvivesCleanupAfterOriginalDeleted(t *testing.T){
 _,st,client,url,data:=auditFixture(t,nil)
 p,err:=st.CreateProject("original");if err!=nil{t.Fatal(err)}
 raw:=filepath.Join(data,"uploads","raw.mp4");auditWrite(t,raw,"source")
 src,err:=st.CreateSource(p.ID,raw);if err!=nil{t.Fatal(err)}
 proxy:=filepath.Join(data,"proxy",fmt.Sprintf("%d.mp4",src.ID));auditWrite(t,proxy,"shared-active-proxy")
 if err:=st.UpdateSourceMeta(src.ID,store.SourceMeta{Status:"ready",DurationSec:1,Fps:30,Proxy720:proxy});err!=nil{t.Fatal(err)}
 if _,err:=st.AppendClipWithFPS(p.ID,src.ID,0,30,30);err!=nil{t.Fatal(err)}
 status,body:=auditRequest(t,client,"POST",fmt.Sprintf("%s/api/projects/%d/duplicate",url,p.ID),`{}`)
 if status!=200{t.Fatalf("duplicate=%d %s",status,body)}
 var dup store.Project;if err:=json.Unmarshal(body,&dup);err!=nil{t.Fatal(err)}
 status,body=auditRequest(t,client,"DELETE",fmt.Sprintf("%s/api/projects/%d",url,p.ID),`{}`)
 if status!=200{t.Fatalf("delete project=%d %s",status,body)}
 if _,err:=os.Stat(proxy);err!=nil{t.Fatalf("fixture: project delete failed sharing protection: %v",err)}
 sources,err:=st.ListSources(dup.ID);if err!=nil{t.Fatal(err)}
 if len(sources)!=1||sources[0].ProxyPath!=proxy{t.Fatalf("fixture: duplicate source not referencing proxy: %+v",sources)}
 status,body=auditRequest(t,client,"POST",url+"/api/storage/cleanup",`{}`)
 if status!=200{t.Fatalf("cleanup=%d %s",status,body)}
 if _,err:=os.Stat(proxy);err!=nil{t.Fatalf("SHARED_COPY_PROXY_DELETED: duplicate project has clip + source pointing to old-ID filename; response=%s",body)}
}

func TestAuditOrphanCleanupDoesNotInvalidateUndoHistory(t *testing.T){
 _,st,client,url,data:=auditFixture(t,nil)
 p,err:=st.CreateProject("undo");if err!=nil{t.Fatal(err)}
 raw:=filepath.Join(data,"uploads","raw.mp4");auditWrite(t,raw,"source")
 src,err:=st.CreateSource(p.ID,raw);if err!=nil{t.Fatal(err)}
 if err:=st.UpdateSourceMeta(src.ID,store.SourceMeta{Status:"ready",DurationSec:1,Fps:30});err!=nil{t.Fatal(err)}
 clip,err:=st.AppendClipWithFPS(p.ID,src.ID,0,30,30);if err!=nil{t.Fatal(err)}
 status,body:=auditRequest(t,client,"POST",fmt.Sprintf("%s/api/projects/%d/clips/%d/delete",url,p.ID,clip.ID),`{}`)
 if status!=200{t.Fatalf("delete clip=%d %s",status,body)}
 canUndo,_:=st.CanUndoRedo(p.ID);if !canUndo{t.Fatal("fixture: clip deletion did not record undo")}
 orphans,err:=st.OrphanSources(p.ID);if err!=nil{t.Fatal(err)}
 if len(orphans)!=1||orphans[0].ID!=src.ID{t.Fatalf("fixture: no orphan %+v",orphans)}
 status,body=auditRequest(t,client,"DELETE",fmt.Sprintf("%s/api/projects/%d/orphans/%d",url,p.ID,src.ID),`{}`)
 if status==409{return}
 if status!=200{t.Fatalf("delete orphan=%d %s",status,body)}
 status,body=auditRequest(t,client,"POST",fmt.Sprintf("%s/api/projects/%d/undo",url,p.ID),`{}`)
 _,rawErr:=os.Stat(raw)
 if status!=200{t.Fatalf("ORPHAN_DELETE_BREAKS_UNDO: status=%d body=%s raw_deleted=%t",status,body,os.IsNotExist(rawErr))}
}
```

## 附录 B：媒体任务 2 例完整原始文件

提取目标：`<isolated repo>/internal/api/audit_media_boundaries_test.go`。使用人工故障子进程；本文件不是五项真实 FFmpeg 合成媒体集成结果。

<!-- evidence: media -->
```go
package api

import (
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "strings"
 "testing"
 "time"

 "videoeditor/internal/media"
 "videoeditor/internal/store"
)

// 审计临时反例：不进入产品分支。只使用临时目录、SQLite 与合成失败子进程。
func TestAuditFailed480ProxyMustNotBePublished(t *testing.T) {
 root := t.TempDir()
 st, err := store.Open(":memory:"); if err != nil { t.Fatal(err) }; defer st.Close()
 project, err := st.CreateProject("audit"); if err != nil { t.Fatal(err) }
 source, err := st.CreateSource(project.ID, filepath.Join(root,"input.mp4")); if err != nil { t.Fatal(err) }
 fake := filepath.Join(root,"fake-ffmpeg")
 script := "#!/bin/sh\nfor last; do :; done\ncase \"$*\" in\n  *scale=-2:480*) printf 'partial-corrupt-mp4' > \"$last\"; exit 1;;\n  *tile=*) exit 0;;\n  *) printf 'successful-required-proxy' > \"$last\"; exit 0;;\nesac\n"
 if err := os.WriteFile(fake, []byte(script), 0700); err != nil { t.Fatal(err) }
 s := &server{d:Deps{Store:st,DataDir:root,FPS:30,FFmpegBin:fake,
  ProbeFn:func(context.Context,string,string)(media.Meta,error){return media.Meta{Codec:"h264",Width:320,Height:240,Fps:30,DurationSec:2},nil},
 },shutdownCtx:context.Background()}
 generation, err := st.GetSourceImportGeneration(source.ID); if err != nil { t.Fatal(err) }
 task := s.newImportTask(source.ID,project.ID,generation,nil)
 if !s.processImportWithContentHashTask(task,source,source.Path,"quick","",project.ID,nil) { t.Fatal("fixture import did not reach ready") }
 got, err := st.GetSource(source.ID); if err != nil { t.Fatal(err) }
 if got.Status != "ready" { t.Fatalf("status %s",got.Status) }
 if got.Proxy480 != "" { b,_:=os.ReadFile(got.Proxy480); t.Fatalf("failed optional proxy published as ready: payload=%q",b) }
}

func TestAuditOldProgressMustNotReplaceNewExport(t *testing.T) {
 root:=t.TempDir(); st,err:=store.Open(":memory:");if err!=nil {t.Fatal(err)};defer st.Close()
 project,_:=st.CreateProject("audit");old,_:=st.CreateExport(project.ID,"","{}","running");newer,_:=st.CreateExport(project.ID,"","{}","running")
 fake:=filepath.Join(root,"fake-progress")
 if err:=os.WriteFile(fake,[]byte("#!/bin/sh\nprintf 'out_time_us=1000000\\nspeed=1x\\nprogress=continue\\n'\n"),0700);err!=nil{t.Fatal(err)}
 s:=&server{d:Deps{Store:st,FFmpegBin:fake},exports:map[int64]*expState{project.ID:{Status:"running",ExportID:old.ID}},exportCmds:map[int64]*exec.Cmd{}}
 cancelled:=make(chan struct{});done:=make(chan error,1)
 s.mu.Lock()
 go func(){done<-s.runFFmpegWithProgress(context.Background(),project.ID,old.ID,nil,10,cancelled)}()
 blocked:=false;deadline:=time.Now().Add(3*time.Second)
 for time.Now().Before(deadline){b:=make([]byte,1<<18);n:=runtime.Stack(b,true);if strings.Contains(string(b[:n]),"(*server).getExportProgress"){blocked=true;break};time.Sleep(time.Millisecond)}
 if !blocked{s.mu.Unlock();t.Fatal("did not reach progress interleaving")}
 // 模拟已通过旧取消检查后，新导出接管并关闭旧取消信号。
 s.exports[project.ID]=&expState{Status:"running",ExportID:newer.ID};close(cancelled);s.mu.Unlock()
 select{case err:=<-done:if err!=nil{t.Fatal(err)};case <-time.After(3*time.Second):t.Fatal("process did not finish")}
 s.mu.Lock();got:=s.exports[project.ID].ExportID;s.mu.Unlock()
 if got!=newer.ID{t.Fatalf("stale export %d replaced active export %d; actual=%d",old.ID,newer.ID,got)}
}
```

## 附录 C：前端 7 例完整新增 patch

本 patch 自带精确上下文，固定基线及五个文件前后 SHA 见第 4 节。包含附录 D 的新文件；只应用一次。保留原始测试 mock/fixture，不以裁剪版本替代。

<!-- evidence: frontend-patch -->
```diff
--- /dev/null
+++ b/src/audit-preview.test.tsx
@@ -0,0 +1,60 @@
+import { render, fireEvent, act, cleanup } from "@testing-library/react";
+import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
+import { PreviewPlayer } from "./PreviewPlayer";
+
+const props = {
+  clips: [{ id: 1, source_id: 10, in_frame: 0, out_frame: 180, sort_order: 0 }],
+  sources: [{ id: 10, status: "ready", proxy_path: "/proxy/10.mp4", duration_sec: 6, path: "/src/10.mp4", fps: 30 }],
+  currentSec: 1, fps: 30, aspect: "16:9", onSeekSec: vi.fn(),
+  transform: { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false },
+  playing: false, onPlayingChange: vi.fn(), speed: 1, onSpeedChange: vi.fn(),
+};
+
+describe("AUDIT-20261123 preview product counterexamples", () => {
+  let raf: Map<number, FrameRequestCallback>;
+  let seq: number;
+  function flushFrame() {
+    act(() => { const entries = [...raf.values()]; raf.clear(); for (const cb of entries) cb(100); });
+  }
+  beforeEach(() => {
+    raf = new Map(); seq = 0;
+    vi.spyOn(globalThis, "requestAnimationFrame").mockImplementation(cb => { const id = ++seq; raf.set(id, cb); return id; });
+    vi.spyOn(globalThis, "cancelAnimationFrame").mockImplementation(id => { raf.delete(id); });
+    vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
+    vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
+    vi.spyOn(HTMLMediaElement.prototype, "load").mockImplementation(() => {});
+    Object.defineProperty(navigator, "vibrate", { value: vi.fn(), configurable: true, writable: true });
+  });
+  afterEach(() => { cleanup(); vi.restoreAllMocks(); });
+
+  it("AUDIT-20261123 paused next-frame must seek displayed video one 30fps frame", () => {
+    const { container, rerender } = render(<PreviewPlayer {...props} />);
+    flushFrame();
+    const video = container.querySelector("video")!;
+    expect(video.currentTime).toBeCloseTo(1, 8);
+    rerender(<PreviewPlayer {...props} currentSec={1 + 1 / 30} />);
+    flushFrame();
+    expect(video.currentTime).toBeCloseTo(1 + 1 / 30, 8);
+  });
+
+  it("AUDIT-20261123 natural two-finger resting separation must not cause a frame step after 1px drift", () => {
+    const onSeekSec = vi.fn();
+    const { container } = render(<PreviewPlayer {...props} onSeekSec={onSeekSec} />);
+    const area = container.firstChild as HTMLElement;
+    fireEvent.pointerDown(area, { pointerId: 1, clientX: 100, clientY: 100 });
+    fireEvent.pointerDown(area, { pointerId: 2, clientX: 180, clientY: 100 });
+    fireEvent.pointerMove(area, { pointerId: 2, clientX: 181, clientY: 100 });
+    expect(onSeekSec).not.toHaveBeenCalled();
+  });
+
+  it("AUDIT-20261123 two fingers translating left should step backward regardless of initial separation", () => {
+    const onSeekSec = vi.fn();
+    const { container } = render(<PreviewPlayer {...props} onSeekSec={onSeekSec} />);
+    const area = container.firstChild as HTMLElement;
+    fireEvent.pointerDown(area, { pointerId: 1, clientX: 100, clientY: 100 });
+    fireEvent.pointerDown(area, { pointerId: 2, clientX: 180, clientY: 100 });
+    fireEvent.pointerMove(area, { pointerId: 1, clientX: 50, clientY: 100 });
+    fireEvent.pointerMove(area, { pointerId: 2, clientX: 130, clientY: 100 });
+    expect(onSeekSec).toHaveBeenLastCalledWith(1 - 1 / 30);
+  });
+});
--- a/src/EditorPage.test.tsx
+++ b/src/EditorPage.test.tsx
@@ -3998,3 +3998,43 @@
     act(() => { view.unmount(); });
   });
 });
+
+
+describe("AUDIT-20261123 grouped reorder", () => {
+  beforeEach(() => resetMocks());
+  it("AUDIT-20261123 dragging before a group to gap after that group must not move beyond next clip", async () => {
+    let model = [
+      { ...TEST_CLIP, id: 1, group_id: 0 },
+      { ...TEST_CLIP, id: 2, group_id: 7 },
+      { ...TEST_CLIP, id: 3, group_id: 7 },
+      { ...TEST_CLIP, id: 4, group_id: 0 },
+      { ...TEST_CLIP, id: 5, group_id: 0 },
+    ];
+    mockListClips.mockReset();
+    mockListClips.mockImplementation(async () => ({ clips: [...model], can_undo: false, can_redo: false }));
+    mockClipAtSec.mockReturnValue(model[0]);
+    // Faithful model of server internal/timeline/ops.go MoveClipDir: one adjacent BLOCK per call.
+    mockMoveClipDir.mockImplementation(async (_projectId: number, clipId: number, dir: number) => {
+      const i = model.findIndex(c => c.id === clipId);
+      if (model[i].group_id) throw new Error("clip is grouped; use group move");
+      let target = i;
+      if (dir > 0 && i < model.length - 1) {
+        target = i + 1;
+        const group = model[target].group_id;
+        if (group) while (target + 1 < model.length && model[target + 1].group_id === group) target++;
+      } else if (dir < 0 && i > 0) {
+        target = i - 1;
+        const group = model[target].group_id;
+        if (group) while (target > 0 && model[target - 1].group_id === group) target--;
+      }
+      model = [...model];
+      const [clip] = model.splice(i, 1); model.splice(target, 0, clip);
+      return { clips: [...model] };
+    });
+    render(<EditorPage projectId={1} onBack={() => {}} />);
+    await waitFor(() => expect((timelinePropsHolder.current?.clips as unknown[])?.length).toBe(5));
+    const reorder = timelinePropsHolder.current!.onReorder as (id: number, gap: number) => Promise<void>;
+    await act(async () => { await reorder(1, 3); });
+    expect(model.map(c => c.id)).toEqual([2, 3, 1, 4, 5]);
+  });
+});
--- a/src/ExportPage.test.tsx
+++ b/src/ExportPage.test.tsx
@@ -979,3 +979,22 @@
     expect(resolveExportIdFromMsg({ source_id: 0, phase: "export", status: "running" })).toBeUndefined();
   });
 });
+
+
+describe("AUDIT-20261123 export revisit", () => {
+  it("AUDIT-20261123 returning to export tab must restore cancellation for still-running server task", async () => {
+    vi.clearAllMocks();
+    vi.mocked(api.startExportV2).mockResolvedValue({ status: "running", export_id: 91 });
+    vi.mocked(api.exportCheck).mockResolvedValue({ missing: 0, fallback_proxy: 0, ok: true });
+    vi.mocked(api.exportStatus).mockResolvedValue({ status: "running", export_id: 91, progress: 0.2 });
+    vi.mocked(api.listExports).mockResolvedValue([]);
+    const first = render(<ExportPage projectId={5} canExport={true} />);
+    fireEvent.click(screen.getByRole("button", { name: /开始导出/ }));
+    await waitFor(() => expect(screen.queryByRole("button", { name: /取消当前导出任务/ })).not.toBeNull());
+    first.unmount();
+    vi.mocked(api.listExports).mockResolvedValue([{ id: 91, project_id: 5, status: "running", progress: 0.2, file: "", params: "{}", created_at: "2026-11-23T00:00:00Z" }]);
+    render(<ExportPage projectId={5} canExport={true} />);
+    await waitFor(() => expect(screen.queryByTestId("export-status-91")).not.toBeNull());
+    expect(screen.queryByRole("button", { name: /取消当前导出任务/ })).not.toBeNull();
+  });
+});
--- a/src/native.test.ts
+++ b/src/native.test.ts
@@ -403,3 +403,16 @@
     }
   });
 });
+
+
+it("AUDIT-20261123 old WebView without stream or content length must refuse before whole-body allocation", async () => {
+  mockState.isNative = true;
+  mockState.cameraChoose.mockResolvedValue({ results: [{ webPath: "https://capacitor.test/video.mp4" }] });
+  const blob = vi.fn().mockResolvedValue(new Blob(["small demo body"], { type: "video/mp4" }));
+  vi.spyOn(globalThis, "fetch").mockResolvedValue({ ok: true, headers: new Headers(), body: null, blob } as unknown as Response);
+  const onError = vi.fn();
+  try {
+    await pickVideoFromGallery(onError);
+    expect(blob).not.toHaveBeenCalled();
+  } finally { vi.restoreAllMocks(); }
+});
--- a/src/StoragePanel.test.tsx
+++ b/src/StoragePanel.test.tsx
@@ -1501,3 +1501,25 @@
     }
   });
 });
+
+
+it("AUDIT-20261123 cancelling first category must stop the remaining categories of the same transfer action", async () => {
+  mockGetStorage.mockReset().mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
+  mockGetStorageDetails.mockReset().mockResolvedValue(DEFAULT_DETAILS);
+  mockCancelTransferStorage.mockReset().mockResolvedValue({ ok: true, canceled: true });
+  mockTransferStorage.mockReset();
+  const completed = { transferred_files: 0, transferred_bytes: 0, failed_files: [], updated_sources: 0, db_update_error: false };
+  let resolveFirst!: (value: unknown) => void;
+  mockTransferStorage.mockImplementationOnce(() => new Promise(resolve => { resolveFirst = resolve; })).mockResolvedValue(completed);
+  render(<StoragePanel projectId={1} online={true} onSuccess={vi.fn()} />);
+  await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
+  fireEvent.click(screen.getByTestId("transfer-button"));
+  fireEvent.change(screen.getByTestId("transfer-target-input"), { target: { value: "/mnt/hdd/cache" } });
+  fireEvent.click(screen.getByLabelText("分类 条带缩略图"));
+  fireEvent.click(screen.getByTestId("transfer-confirm"));
+  await waitFor(() => expect(mockTransferStorage).toHaveBeenCalledTimes(1));
+  fireEvent.click(screen.getByTestId("transfer-cancel-running-button"));
+  await waitFor(() => expect(mockCancelTransferStorage).toHaveBeenCalledTimes(1));
+  await act(async () => { resolveFirst(completed); });
+  expect(mockTransferStorage.mock.calls.map(call => call[0])).toEqual(["proxy"]);
+});
```

## 附录 D：独立 preview 3 例完整文件

该文件已经包含于附录 C；这里重复保存完整 TypeScript 便于检查 rAF、指针事件及媒体属性断言。不要在应用 patch 之前重复创建此文件。

<!-- evidence: preview -->
```tsx
import { render, fireEvent, act, cleanup } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { PreviewPlayer } from "./PreviewPlayer";

const props = {
  clips: [{ id: 1, source_id: 10, in_frame: 0, out_frame: 180, sort_order: 0 }],
  sources: [{ id: 10, status: "ready", proxy_path: "/proxy/10.mp4", duration_sec: 6, path: "/src/10.mp4", fps: 30 }],
  currentSec: 1, fps: 30, aspect: "16:9", onSeekSec: vi.fn(),
  transform: { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false },
  playing: false, onPlayingChange: vi.fn(), speed: 1, onSpeedChange: vi.fn(),
};

describe("AUDIT-20261123 preview product counterexamples", () => {
  let raf: Map<number, FrameRequestCallback>;
  let seq: number;
  function flushFrame() {
    act(() => { const entries = [...raf.values()]; raf.clear(); for (const cb of entries) cb(100); });
  }
  beforeEach(() => {
    raf = new Map(); seq = 0;
    vi.spyOn(globalThis, "requestAnimationFrame").mockImplementation(cb => { const id = ++seq; raf.set(id, cb); return id; });
    vi.spyOn(globalThis, "cancelAnimationFrame").mockImplementation(id => { raf.delete(id); });
    vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
    vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
    vi.spyOn(HTMLMediaElement.prototype, "load").mockImplementation(() => {});
    Object.defineProperty(navigator, "vibrate", { value: vi.fn(), configurable: true, writable: true });
  });
  afterEach(() => { cleanup(); vi.restoreAllMocks(); });

  it("AUDIT-20261123 paused next-frame must seek displayed video one 30fps frame", () => {
    const { container, rerender } = render(<PreviewPlayer {...props} />);
    flushFrame();
    const video = container.querySelector("video")!;
    expect(video.currentTime).toBeCloseTo(1, 8);
    rerender(<PreviewPlayer {...props} currentSec={1 + 1 / 30} />);
    flushFrame();
    expect(video.currentTime).toBeCloseTo(1 + 1 / 30, 8);
  });

  it("AUDIT-20261123 natural two-finger resting separation must not cause a frame step after 1px drift", () => {
    const onSeekSec = vi.fn();
    const { container } = render(<PreviewPlayer {...props} onSeekSec={onSeekSec} />);
    const area = container.firstChild as HTMLElement;
    fireEvent.pointerDown(area, { pointerId: 1, clientX: 100, clientY: 100 });
    fireEvent.pointerDown(area, { pointerId: 2, clientX: 180, clientY: 100 });
    fireEvent.pointerMove(area, { pointerId: 2, clientX: 181, clientY: 100 });
    expect(onSeekSec).not.toHaveBeenCalled();
  });

  it("AUDIT-20261123 two fingers translating left should step backward regardless of initial separation", () => {
    const onSeekSec = vi.fn();
    const { container } = render(<PreviewPlayer {...props} onSeekSec={onSeekSec} />);
    const area = container.firstChild as HTMLElement;
    fireEvent.pointerDown(area, { pointerId: 1, clientX: 100, clientY: 100 });
    fireEvent.pointerDown(area, { pointerId: 2, clientX: 180, clientY: 100 });
    fireEvent.pointerMove(area, { pointerId: 1, clientX: 50, clientY: 100 });
    fireEvent.pointerMove(area, { pointerId: 2, clientX: 130, clientY: 100 });
    expect(onSeekSec).toHaveBeenLastCalledWith(1 - 1 / 30);
  });
});
```
