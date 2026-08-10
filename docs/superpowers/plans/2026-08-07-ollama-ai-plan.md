# Ollama 本地 AI 剪辑计划实现计划

**修订历史:**

- V1 (2026-08-07): 根据已确认设计拆分本地 Ollama 计划生成的 TDD、配置接线、文档和真链路验收任务。
- V2 (2026-08-07): 自审真实模型输出后增加 JSON Schema、think=false、temperature=0 和 seed=42 的请求契约与验证步骤。
- V3 (2026-08-07): 自审补充 null clips 提示、视觉接口 error 字段测试，并记录真实 API 与 Redroid 回归证据边界。
- V4 (2026-08-07): 补充执行状态：软件与隔离 Ollama API 已闭环，Redroid 仅完成 PWA 页面/登录页前置回归，AI UI 触发/应用仍保留为设备证据缺口。
- V5 (2026-08-07): 自审发现移动端 AI 控件被固定预览区压缩，按 RED→GREEN 将 AI/属性/移动 Tab 预览高度收敛到 `20vh`；5551 仅完成控件滚动可达性诊断，指定 5554 仍未上线。
- V6 (2026-08-07): 对抗性自审发现视觉描述请求遗漏 `stream=false`，真实 Ollama 默认 NDJSON 会破坏单 JSON 解析；按 RED→GREEN 补测试并修复，计划与视觉请求均显式非流式。
- V7 (2026-08-07): 对抗性自审发现离线时 AI 计划按钮仍可点击；按 RED→GREEN 将 `!online` 纳入按钮禁用状态并补前端回归，避免误触发写操作。
- V8 (2026-08-07): 5554 `192.168.192.159:5554` 已上线；按 RED→GREEN 将紧凑 Tab 的 Timeline 从 60px 收敛到 30px，真实 UI dump 证明 AI 计划按钮完整可见并能进入“生成中...”。当前 Ollama 返回合法空计划，非空计划查看/应用仍保留为独立证据缺口。
- V9 (2026-08-07): 对抗性复核发现 30px Timeline 沿用默认片段 top/height 公式会出现负高度；补回归测试并将紧凑绘制区域改为非负几何，前端全量回归为 `43/901`。
- V10 (2026-08-07): 5554 重新触发计划 9；服务端最终返回 `pending` 和合法空计划，但 Ollama GPU 推理超过 180 秒。将模型耗时/输出边界单独记录，Redroid 非空计划查看/应用仍未关闭。
- V11 (2026-08-07): 复测纠正状态解读：计划 10 在 2 秒内从 `generating` 进入 `pending`，计划直请求约 0.8 秒；视觉直请求约 11.9 秒。Ollama 服务无超时故障，非空计划缺口转为输入信息和模型保守输出问题。
- V12 (2026-08-07): 对抗性复核定位 Schema 空结果后的长提示会诱发小模型畸形 JSON；按 RED→GREEN 将普通 JSON 回退提示压缩为当前片段合法中点示例并继续 fail-closed 校验。最终二进制和 5554 PWA 均完成非空计划查看与应用闭环。

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox ("- [ ]") syntax for tracking.

**Goal:** 让 provider=ollama 使用独立的计划模型生成经过本地校验的 AI 剪辑计划，同时保留旧 Ollama 视觉描述配置和现有 cloud/hybrid 行为。

**Architecture:** internal/llm 中的 OllamaClient 增加 planModel 和 visionModel。计划请求使用 /api/generate 的非流式 JSON Schema 模式，关闭 thinking 并固定随机种子，响应先解析为 PlanOutput 再 fail-closed 校验；旧 NewOllamaClient(endpoint, model) 保留，旧 model 作为视觉模型回退。配置层新增 plan_model/vision_model，服务启动时只为 provider=ollama 注入双模型客户端；异步 API、数据库和前端状态机不改。

**Tech Stack:** Go、net/http、encoding/json、httptest、YAML v3、现有 Gin 异步 AI 计划状态机、Ollama /api/generate。

## Global Constraints

- 所有代码注释和用户可见文案使用简体中文；标识符使用英文；文件 UTF-8。
- 采用 RED → 验证失败 → GREEN → 旧回归；生产代码前必须先有失败测试。
- Ollama 请求必须使用 stream=false；`format` 使用 JSON Schema，`think=false`，`options.temperature=0`、`seed=42`；`clips` 为 null 或空数组时返回空计划；官方接口支持 JSON Schema 与思考开关：[Generate API](https://docs.ollama.com/api/generate)、[Structured Outputs](https://docs.ollama.com/capabilities/structured-outputs)。
- 不自动下载、安装或切换模型；模型不存在时进入现有 failed 状态。
- 不修改数据库、AI 计划路由、飞牛 API、iOS 范围或运行中的生产配置；前端仅允许本计划记录的移动端控件可达性修复。
- 未经用户授权不执行 Git commit、push、reset、clean 或删除；保留既有未跟踪文件。
- 响应最大读取 4 MiB；不把完整 prompt、图片 base64、原始响应或内部 endpoint 返回给前端。

## 执行状态（2026-08-07）

- Task 1–4 已完成：TDD RED→GREEN、双模型接线、文档同步和定向 Markdownlint 均有当前输出证据。
- Task 5 已完成软件、隔离服务和指定 Redroid PWA：Go/前端门禁通过，Ollama 生成/轮询/应用和错误模型失败语义通过；视觉描述固定 `stream=false` 并通过请求契约测试；离线 AI 计划按钮已禁用。
- `5554` 最终 PWA 实测生成后显示“当前计划 1 项”及接受/拒绝控件；点击接受后计划状态为 `applied` 且时间线片段数增加。此前计划 10 的合法空 `items` 只保留为历史反例，不再作为当前阻断。
- Task 6 已完成范围、差异、CodeGraph 和验证结果自审；当前不执行 Git commit。

---

## 文件边界

### 修改

- internal/llm/llm.go：双模型字段、构造器、计划请求、重试、解析和校验。
- internal/llm/llm_test.go：请求、校验、重试和默认值测试。
- internal/config/config.go 与 internal/config/config_test.go：双模型 YAML 字段及兼容测试。
- cmd/server/main.go：provider=ollama 双模型接线。
- config.example.yaml：Ollama 配置示例。
- AGENTS.md、CLAUDE.md、CHANGELOG.md：版本记录和验收证据。

### 不修改

- internal/api/api.go、internal/store/store.go：复用现有异步状态机和数据库；web/src 仅修改 `EditorPage` 的移动端预览高度与对应测试。
- docs/superpowers/specs/2026-08-07-ollama-ai-plan-design.md：除非自审发现契约矛盾。

## Task 1：LLM RED 测试

**Files:** Modify internal/llm/llm_test.go；Read internal/llm/llm.go。

**Interfaces:** 预期新增 NewOllamaClientWithModels(endpoint, planModel, visionModel string)，保持 OllamaClient.GeneratePlan 接口不变。

- [x] **Step 1：请求契约测试**

新增 httptest：检查 POST /api/generate；请求 model 是 plan 模型、stream 是 false、format 是对象 JSON Schema、think 是 false、temperature=0、seed=42，prompt 包含稳定 clip_id；返回 response 字段中的 version=1、split、clip_id=42 计划并断言解析成功。

~~~go
func TestOllamaClientGeneratePlanUsesPlanModel(t *testing.T) {
    var request map[string]any
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost || r.URL.Path != "/api/generate" {
            t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
        }
        if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
            t.Fatal(err)
        }
        w.Header().Set("Content-Type", "application/json")
        _, _ = io.WriteString(w, "{\"response\":\"{\\\"version\\\":\\\"1\\\",\\\"items\\\":[{\\\"action\\\":\\\"split\\\",\\\"clip_id\\\":42,\\\"at_sec\\\":2}]}\"}")
    }))
    defer srv.Close()
    c := NewOllamaClientWithModels(srv.URL, "plan-model", "vision-model")
    out, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
    if err != nil || out.Version != "1" || len(out.Items) != 1 || out.Items[0].ClipID != 42 {
        t.Fatalf("unexpected output: %+v, %v", out, err)
    }
    if request["model"] != "plan-model" || request["stream"] != false || request["think"] != false {
        t.Fatalf("unexpected request: %+v", request)
    }
    if !strings.Contains(request["prompt"].(string), "\"clip_id\"") {
        t.Fatal("prompt must contain stable clip_id")
    }
}
~~~

- [x] **Step 2：安全校验测试**

用表格驱动 mock 响应测试以下四类输入全部失败：未知 clip_id、speed=10、split at_sec=0、split at_sec 大于片段时长。另测 version 非 1、未知 action 和超过 100 个 items。

~~~go
func TestOllamaClientGeneratePlanRejectsInvalidOutput(t *testing.T) {
    cases := []string{
        "{\"version\":\"1\",\"items\":[{\"action\":\"delete\",\"clip_id\":99}]}",
        "{\"version\":\"1\",\"items\":[{\"action\":\"speed\",\"clip_id\":42,\"speed\":10}]}",
        "{\"version\":\"1\",\"items\":[{\"action\":\"split\",\"clip_id\":42,\"at_sec\":0}]}",
        "{\"version\":\"1\",\"items\":[{\"action\":\"split\",\"clip_id\":42,\"at_sec\":6}]}",
        "{\"version\":\"1\",\"items\":[{\"action\":\"other\",\"clip_id\":42}]}",
    }
    for _, plan := range cases {
        t.Run(plan, func(t *testing.T) {
            srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                body, _ := json.Marshal(map[string]string{"response": plan})
                w.Header().Set("Content-Type", "application/json")
                _, _ = w.Write(body)
            }))
            defer srv.Close()
            c := NewOllamaClientWithModels(srv.URL, "plan", "vision")
            _, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
            if err == nil {
                t.Fatal("expected validation error")
            }
        })
    }
}
~~~

- [x] **Step 3：重试和兼容测试**

第一次 HTTP 502、第二次返回空计划，断言调用次数为 2；retryBackoff 设为 10ms。再断言空双模型构造器使用 localhost、deepseek-r1:1.5b-opt、qwen3-vl:4b-opt；旧 NewOllamaClient(endpoint, "legacy-vision") 的 visionModel 保持 legacy-vision，planModel 使用新默认值。

- [x] **Step 4：确认 RED**

~~~powershell
go test ./internal/llm -run "TestOllamaClientGeneratePlan|TestNewOllamaClientWithModels|TestNewOllamaClientKeepsLegacy" -count=1
~~~

预期首个失败是构造器未定义或当前 GeneratePlan 固定返回不支持错误；测试语法/环境错误必须先修正，不能跳过 RED。

## Task 2：LLM GREEN 实现

**Files:** Modify internal/llm/llm.go；Test internal/llm/llm_test.go。

- [x] **Step 1：双模型字段和构造器**

按以下接口实现，保留旧入口；DescribeImage 只改用 visionModel。

~~~go
type OllamaClient struct {
    endpoint     string
    planModel    string
    visionModel  string
    httpClient   *http.Client
    retryBackoff time.Duration
}

const (
    defaultOllamaEndpoint = "http://localhost:11434/api/generate"
    defaultOllamaPlanModel = "deepseek-r1:1.5b-opt"
    defaultOllamaVisionModel = "qwen3-vl:4b-opt"
)

func NewOllamaClient(endpoint, model string) *OllamaClient {
    return NewOllamaClientWithModels(endpoint, "", model)
}

func NewOllamaClientWithModels(endpoint, planModel, visionModel string) *OllamaClient {
    if endpoint == "" { endpoint = defaultOllamaEndpoint }
    if planModel == "" { planModel = defaultOllamaPlanModel }
    if visionModel == "" { visionModel = defaultOllamaVisionModel }
    return &OllamaClient{
        endpoint: endpoint, planModel: planModel, visionModel: visionModel,
        httpClient: &http.Client{Timeout: defaultLLMHTTPTimeout},
        retryBackoff: defaultLLMRetryBackoff,
    }
}
~~~

- [x] **Step 2：计划请求、解析和重试**

新增 ollamaPlanPrompt：json.Marshal PlanInput 后附加中文 JSON 约束，明确 null/空 clips、精确 action 枚举和禁止编造 clip_id。新增 GeneratePlan 和 generatePlanOnce：请求体包含 model=c.planModel、prompt、stream=false、JSON Schema、think=false、temperature=0、seed=42；用现有 httpClient、Content-Type 和 4 MiB LimitReader；非 2xx 只保留 status code；ollama response.error、空 response、无效 PlanOutput、校验失败均返回错误；DescribeImage 同样传播 response.error；GeneratePlan 最多一次重试，ctx 取消立即退出。

~~~go
type ollamaResponse struct {
    Response string
    Error    string
}

func (c *OllamaClient) GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error) {
    var lastErr error
    for attempt := 0; attempt < 2; attempt++ {
        out, err := c.generatePlanOnce(ctx, in)
        if err == nil { return out, nil }
        lastErr = err
        if attempt == 0 {
            select {
            case <-ctx.Done(): return PlanOutput{}, ctx.Err()
            case <-time.After(c.retryBackoff):
            }
        }
    }
    return PlanOutput{}, fmt.Errorf("ollama generate plan after retry: %w", lastErr)
}
~~~

Response 结构字段按项目现有 JSON 标签写为 response/error；不要把完整 HTTP body放进非 2xx 错误。

- [x] **Step 3：fail-closed 校验**

实现 validatePlanOutput 和 finiteFloat。version 必须为 1；items 不超过 100；clip_id 必须存在，只有 clip_id=0 且 clip_index 有效时允许旧回退；action 只允许 split/delete/transform/speed；at_sec 必须有限且非负；split 必须满足 0 < at_sec < duration；speed 必须在 0.25..4；fields 每个数值必须有限。未知片段直接失败，不交给 apply 阶段产生半成功。

~~~go
func validatePlanOutput(in PlanInput, out PlanOutput) error {
    if out.Version != "1" { return fmt.Errorf("invalid plan version") }
    if len(out.Items) > 100 { return fmt.Errorf("too many plan items (max 100)") }
    clips := make(map[int64]float64, len(in.Clips))
    for _, clip := range in.Clips {
        if clip.ID > 0 { clips[clip.ID] = clip.DurationSec }
    }
    for i, item := range out.Items {
        duration, ok := clips[item.ClipID]
        if item.ClipID == 0 && item.ClipIndex >= 0 && item.ClipIndex < len(in.Clips) {
            legacy := in.Clips[item.ClipIndex]
            duration, ok = legacy.DurationSec, legacy.ID > 0
        }
        if !ok { return fmt.Errorf("item %d clip_id is not in input", i) }
        switch item.Action {
        case "split", "delete", "transform", "speed":
        default: return fmt.Errorf("item %d action is unsupported", i)
        }
        if !finiteFloat(item.AtSec) || item.AtSec < 0 {
            return fmt.Errorf("item %d at_sec is invalid", i)
        }
        if item.Action == "split" && (item.AtSec <= 0 || item.AtSec >= duration) {
            return fmt.Errorf("item %d split at_sec is out of range", i)
        }
        if item.Action == "speed" && (!finiteFloat(item.Speed) || item.Speed < 0.25 || item.Speed > 4) {
            return fmt.Errorf("item %d speed is out of range", i)
        }
        for name, value := range item.Fields {
            if !finiteFloat(value) { return fmt.Errorf("item %d field %q is invalid", i, name) }
        }
    }
    return nil
}

func finiteFloat(value float64) bool {
    return !math.IsNaN(value) && !math.IsInf(value, 0)
}
~~~

- [x] **Step 4：GREEN 和旧回归**

~~~powershell
gofmt -w internal/llm/llm.go internal/llm/llm_test.go
go test ./internal/llm -count=1
~~~

预期新增 Ollama 测试及旧 Cloud/DescribeImage 测试全部 PASS；不得通过删除断言或放宽校验消除失败。

## Task 3：配置字段和启动接线

**Files:** Modify internal/config/config.go、cmd/server/main.go；Test internal/config/config_test.go。

- [x] **Step 1：配置 RED 测试**

增加完整 YAML 读取测试，断言 provider、endpoint、plan_model、vision_model；增加 legacy YAML 只含 model 时 Load 成功且两个新字段为空。

~~~go
func TestConfigLLMOllamaDualModels(t *testing.T) {
    path := writeTestConfig(t, "server:\n  addr: \":8080\"\n  data_dir: \"./data\"\nauth:\n  username: \"admin\"\n  password_hash: \"hash\"\nllm:\n  provider: \"ollama\"\n  endpoint: \"http://host.docker.internal:11434/api/generate\"\n  model: \"legacy-vision\"\n  plan_model: \"deepseek-r1:1.5b-opt\"\n  vision_model: \"qwen3-vl:4b-opt\"\n")
    cfg, err := Load(path)
    if err != nil { t.Fatalf("Load failed: %v", err) }
    if cfg.LLM.PlanModel != "deepseek-r1:1.5b-opt" || cfg.LLM.VisionModel != "qwen3-vl:4b-opt" {
        t.Fatalf("unexpected models: %+v", cfg.LLM)
    }
}
~~~

- [x] **Step 2：确认配置 RED**

~~~powershell
go test ./internal/config -run "TestConfigLLMOllamaDualModels" -count=1
~~~

预期因 LLMConfig 缺少新字段而失败。

- [x] **Step 3：实现字段和接线**

在 LLMConfig 增加 plan_model 和 vision_model 字段；中文注释说明空值语义。main.go 的 ollama 分支使用：

~~~go
case "ollama":
    visionModel := cfg.LLM.VisionModel
    if visionModel == "" { visionModel = cfg.LLM.Model }
    llmClient = llm.NewOllamaClientWithModels(cfg.LLM.Endpoint, cfg.LLM.PlanModel, visionModel)
~~~

不修改 cloud/hybrid 分支。

- [x] **Step 4：配置和编译回归**

~~~powershell
gofmt -w internal/config/config.go internal/config/config_test.go cmd/server/main.go
go test ./internal/config -count=1
go test ./cmd/server ./internal/llm -count=1
~~~

预期全部 PASS，旧 YAML 和旧 Ollama model 行为兼容。

## Task 4：配置示例和项目文档

**Files:** config.example.yaml、AGENTS.md、CLAUDE.md、CHANGELOG.md。

- [x] **Step 1：更新 config.example.yaml**

保持 provider=cloud 默认，补充：

~~~yaml
llm:
  # cloud | ollama | hybrid
  # ollama：plan_model 生成计划，vision_model 描述缩略图
  provider: "cloud"
  api_key: ""
  endpoint: "https://api.deepseek.com/v1/chat/completions"
  model: "deepseek-chat"
  plan_model: "deepseek-r1:1.5b-opt"
  vision_model: "qwen3-vl:4b-opt"
~~~

补充 Docker 访问宿主 Ollama 的 endpoint 示例 <http://host.docker.internal:11434/api/generate>；不改默认 provider。

- [x] **Step 2：更新历史和变更记录**

AGENTS.md/CLAUDE.md 顶部各追加当天修订记录：本地双模型代码完成、真实模型和 endpoint 需实测后才写 PASS、cloud/hybrid/fnOS/iOS 范围不变。CHANGELOG.md 当前最高版本段追加文件、测试和实际 Ollama/Redroid 证据；未实测项写 BLOCKED，不提前写 PASS。

- [x] **Step 3：Markdownlint**

~~~powershell
npx markdownlint-cli2 "docs/superpowers/specs/2026-08-07-ollama-ai-plan-design.md" "docs/superpowers/plans/2026-08-07-ollama-ai-plan.md" "AGENTS.md" "CLAUDE.md" "config.example.yaml"
~~~

预期无 lint 错误；历史证据和已有未跟踪文件不得删除。

## Task 5：软件回归和真实链路

**Files:** 不预期再改源代码；证据写入临时输出或新报告，不覆盖历史证据。

- [x] **Step 1：Go 门禁**

~~~powershell
go test -tags test ./... -short
go vet -tags test ./...
staticcheck -tags test ./...
~~~

三个命令必须 exit 0；失败记录首个包、测试名和源码行。

- [x] **Step 2：前端门禁**

~~~powershell
Set-Location E:\Qin\ai\new_docket_cut\web
npx vitest run
npx tsc -b
npm run build
~~~

确认现有 AI 计划轮询和失败文案测试无回归。

- [x] **Step 3：隔离服务和 Ollama API**

复制运行配置到临时文件，仅改 llm 为 provider=ollama、endpoint=<http://host.docker.internal:11434/api/generate>、plan_model=deepseek-r1:1.5b-opt、vision_model=qwen3-vl:4b-opt；在新端口启动，不停止 18080；/health 返回 200，日志不含密钥、图片或完整 prompt。

- [x] **Step 4：真实生成、查看、应用**

login → 创建临时项目 → POST ai-plans/generate 得到 202 → status 到 pending → 读取 version=1 计划 → apply 得到 200 或 207 → 删除临时项目。断言非零 clip_id 都来自当前 clips，应用不 panic，冲突仍为 207 skipped。

- [x] **Step 5：Redroid PWA**

使用 192.168.192.159:5554 既有 PWA 冒烟入口，确认生成中、完成查看和应用；记录 exit code、APK hash、序列号和 API status。证据只标记 Redroid/PWA，不替代 iOS/实体触控验收。

- [x] 5554 已加载最新 PWA；紧凑 Timeline 高度为 30px，UI dump 显示“生成 AI 计划”按钮完整可见。
- [x] 点击按钮后 UI 真实进入“生成中...”，服务端创建计划并返回 `pending`。
- [x] 计划 10 实测 `T+0s=generating`→`T+2s=pending`，`plan_json` 可解析且为 `{"version":"1","items":[]}`；同请求直探针约 0.8 秒。
- [x] 非空计划的完成查看和应用：计划 31 在 `5554` UI 显示 1 项并通过接受，API 状态为 `applied`；冲突提示沿用既有 `207 skipped` 契约，未在本轮触发冲突场景。

- [x] **Step 6：失败边界**

分别使用不存在模型、不可达 endpoint、非法 JSON mock；三者均应 failed，last_error 不含 URL/文件路径/原始响应，且无部分时间线写入。清理临时项目/配置并验证路径不存在。

## Task 6：最终审核和交付门禁

**Files:** Review internal/llm/llm.go、internal/llm/llm_test.go、internal/config/config.go、internal/config/config_test.go、cmd/server/main.go、config.example.yaml、文档。

- [x] **Step 1：范围检查**

~~~powershell
git status --short
git diff --stat
rg -n "qwen3-vl:4b|deepseek-r1:1.5b-opt|NewOllamaClientWithModels|plan_model|vision_model" internal config.example.yaml AGENTS.md CLAUDE.md CHANGELOG.md
~~~

确认没有残留旧生产 model 字段，没有改 api.go 路由/数据库，没有把 API Key、base64 或内部地址写入前端。

- [x] **Step 2：变更检查**

~~~powershell
git diff --check
git status --short
~~~

预期仅有本轮明确文件和用户已有未跟踪文件；不执行 git clean，不覆盖 .npm-cache-local/ 或历史测试证据。

- [x] **Step 3：交付报告**

包含实际行为、修改文件、每个命令 exit code、Ollama/Docker/Redroid 证据、外部 BLOCKED、回滚方式和未提交 Git 声明。

## 自审结果

### 本轮对抗性发现与修复

- Ollama 视觉描述默认流式返回 NDJSON，单对象解析会失败；已补 `stream=false` 请求契约和实现。
- 移动端 AI/属性/移动 Tab 的固定预览区曾遮挡底部控件；已收敛到 `20vh`，Timeline 再收敛到 30px，并将离线 AI 计划入口设为禁用。
- 以上修复均先 RED 后 GREEN；新增回退提示长度契约后，指定 `192.168.192.159:5554` 已取得非空计划查看、接受和 API `applied` 证据。

### 需求覆盖

本地计划生成由 Task 1-2 覆盖；双模型配置和旧回退由 Task 3 覆盖；cloud/hybrid 不变由 Task 3-4 覆盖；JSON、clip_id、速度/时间边界由 Task 1-2 覆盖；异步 202、失败、207 由 Task 5 复用现有 API 验收；文档由 Task 4 覆盖；软件、Ollama、Docker、Redroid 由 Task 5 覆盖；回滚和 Git 权限由 Task 6 覆盖。

### 占位扫描

没有未定义的占位步骤；每个代码切片都有明确文件、接口、测试命令和预期结果。

### 类型一致性

Task 1 使用、Task 2 定义 NewOllamaClientWithModels；planModel/visionModel 与 PlanModel/VisionModel 一一对应；main.go 只调用已定义接口；Task 5 复用现有 ai-plans/generate、status、apply，不新增未定义 API。
