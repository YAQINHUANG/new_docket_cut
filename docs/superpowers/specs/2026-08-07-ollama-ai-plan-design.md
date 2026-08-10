# Ollama 本地 AI 剪辑计划设计

**修订历史:**

- V1 (2026-08-07): 明确本地 Ollama 计划生成、双模型配置、失败边界与验收契约。
- V2 (2026-08-07): 根据真实模型探针补充 JSON Schema、think=false 和固定随机种子，降低小模型把枚举或字段形状生成错误的概率。
- V3 (2026-08-07): 自审补充 null clips 提示和 Ollama error 字段 fail-closed 处理；真实 API 计划/应用与 Redroid PWA 页面回归已留证，设备登录复跑仍受 offline 状态影响。
- V4 (2026-08-07): 自审修复移动端 AI Tab 预览区遮挡底部操作的问题；该 UI 修复只改变预览高度，不改变 AI 接口、状态机或计划应用语义。
- V5 (2026-08-07): 对抗性自审确认视觉描述也必须使用 `stream=false`；补请求契约并修复默认 NDJSON 解析失败问题。
- V6 (2026-08-07): 对抗性自审将离线 AI 计划入口设为禁用，避免只读状态下误触发写请求；不改变在线状态机。
- V7 (2026-08-07): 对抗性复核定位 JSON Schema 空结果后的长提示会诱发小模型畸形 JSON；普通 JSON 回退改用短的当前片段合法中点示例，并继续执行同一套 fail-closed 校验。最终 5554 PWA 已完成非空计划查看与应用。

## 目标

让当前自用闭环在不依赖云端 API Key 的情况下，使用当前电脑上的 Ollama 生成可应用的 AI 剪辑计划，同时保留现有云端计划生成和视觉描述能力。

## 当前问题

- Ollama 服务 `127.0.0.1:11434` 可用，文本模型和视觉模型均能返回响应。
- Docker 容器可以通过 `host.docker.internal:11434` 以及当前电脑异地组网地址访问 Ollama。
- `internal/llm/llm.go` 已实现 `OllamaClient.GeneratePlan`；当非空时间线在 JSON Schema 模式下得到合法空计划时，使用短普通 JSON 回退提示生成一个可校验的操作。
- 当前配置只有一个 `llm.model`，无法同时稳定承载结构化计划和图片描述；当前 Ollama 模型列表中计划模型与视觉模型职责不同。

## 方案决策

采用双模型、单端点方案：

1. `OllamaClient` 保留现有 `/api/generate` 端点和超时/重试机制。
2. 计划生成使用独立 `plan_model`，默认 `deepseek-r1:1.5b-opt`。
3. 图片描述使用独立 `vision_model`，默认 `qwen3-vl:4b-opt`。
4. 保留现有 `llm.model` 作为旧 Ollama 配置的视觉模型兼容回退；新字段为空时再使用默认值，不破坏旧配置。
5. `provider=cloud` 和当前 `provider=hybrid` 路径不改变；本轮只闭合 `provider=ollama` 的本地计划能力。

## 计划生成契约

Ollama 非流式请求使用：

- `POST <endpoint>`
- `model`: `plan_model`
- `stream`: `false`
- `format`: 与 `PlanOutput` 对齐的 JSON Schema
- `think`: `false`
- `options`: `{"temperature":0,"seed":42}`
- `prompt`: 包含 `PlanInput` JSON、稳定 `clip_id` 要求和严格输出示例。

请求的 `format` 使用与 `PlanOutput` 对齐的 JSON Schema，`think=false` 避免思考内容占用计划响应，`options.temperature=0`、`seed=42` 保持重试结果稳定。`clips` 为 `null` 或空数组时必须返回空 `items`。非空时间线在 Schema 模式下合法返回空 `items` 时，客户端再发送一次短普通 JSON 提示，提供当前片段的合法中点示例；两种响应都必须经过同一套校验。响应必须是包含 `response` 字段且没有 `error` 的 JSON；`error` 或空 `response` 直接失败。`response` 再解析为 `PlanOutput`，并执行本地安全校验：

- `version` 必须为非空字符串；
- `items` 数量不得超过 100；
- `action` 只能是 `split`、`delete`、`transform`、`speed`；
- `clip_id` 必须命中本次输入的稳定片段 ID；旧格式仅在 `clip_id=0` 时保留 `clip_index` 回退；
- `speed` 若存在必须在 `0.25..4` 范围内；
- `at_sec` 不得为负数，且 split 操作不得超过目标片段时长；
- 数值字段必须是有限数值，非法计划整体失败，不写入 `pending` 计划。

Schema 只约束字段类型和 action 枚举；clip_id 是否属于当前时间线、split 的时长范围和 speed 边界仍由服务端二次校验，不能仅信任模型输出。

失败时保持现有异步任务状态机：计划标记为 `failed`，API 只返回通用可重试文案，服务端日志记录详细原因；不把 Ollama endpoint、局域网地址、文件路径或原始响应直接返回前端。

## 配置契约

在 `llm` 下新增：

```yaml
llm:
  provider: "ollama"
  endpoint: "http://host.docker.internal:11434/api/generate"
  model: ""                         # 旧配置兼容字段，作为 vision_model 回退
  plan_model: "deepseek-r1:1.5b-opt"
  vision_model: "qwen3-vl:4b-opt"
```

字段约束：

- `plan_model`、`vision_model` 为空时分别使用上述默认值；
- 不自动探测、拉取或安装模型；模型不存在时快速失败并保留可诊断服务端日志；
- 不把 Ollama 地址写入前端，也不新增飞牛 API 依赖；
- 运行配置不在本轮自动修改，用户可通过配置文件选择 `provider=ollama`。

## 非目标

- 不改数据库表结构、AI 计划 API 路由或前端计划应用/拒绝交互；允许仅调整移动端预览高度以保证既有控件可达。
- 不实现云端与 Ollama 的自动切换，不改变 hybrid 的现有行为。
- 不新增模型下载、模型管理、视频全量理解、RAG 或 iOS 验证。
- 不宣称本地模型生成结果等同人工剪辑质量；验收只确认协议正确、计划可解析、应用链路可运行。

## 可观测性与安全

- 记录 provider、模型名、请求耗时、重试次数和失败类别；不记录 API Key、图片 base64、完整 prompt 或完整响应。
- 限制响应体最大读取量，沿用当前 HTTP 超时和一次重试。
- 计划校验失败采用 fail-closed，不执行任何时间线写操作。
- 保持现有项目归属校验、异步状态轮询、失败重试和 `Cache-Control: no-store` 契约。

## 验收标准

### 单元与回归

- 先新增失败测试，覆盖请求字段、模型选择、JSON 解析、计划校验、未知 clip、非法 speed/at_sec、响应过大和重试。
- Go LLM 包相关测试全部通过。
- `go test -tags test ./... -short`、`go vet -tags test ./...`、`staticcheck -tags test ./...` 通过。
- `web` 的 Vitest、TypeScript 和生产构建通过，确认未改坏现有 UI 状态机。

### 当前机器 Ollama 真链路

- 以 `provider=ollama`、计划模型 `deepseek-r1:1.5b-opt`、视觉模型 `qwen3-vl:4b-opt` 启动隔离服务实例。
- 通过真实 API 生成计划并轮询至 `pending`，计划 JSON 可解析且每个操作引用现存 `clip_id`。
- 通过现有应用接口应用计划，冲突片段仍按既有 `207` 跳过语义处理。
- 失败场景（停止端点、错误模型、非法 JSON）均进入 `failed`，不产生部分时间线修改。

### Redroid PWA

- 在 `192.168.192.159:5554` 上通过 PWA 触发生成、轮询、查看和应用计划。
- 只报告当前 Redroid/PWA 证据，不替代 iOS 或人工触控验收。

## 回滚

代码回滚只需恢复 `internal/llm`、配置解析和对应文档变更；旧配置仍可使用原 `model` 字段。运行时将 `provider` 改回 `cloud`，不需要数据库迁移或数据清理。
