// Package llm 提供 LLM（大语言模型）客户端抽象，支持 DeepSeek 云端与 Ollama 本地 (L-06)。
// CloudClient 用于生成剪辑计划；OllamaClient 同时负责本地计划生成和缩略图描述。
package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"videoeditor/internal/timeline"
)

// Client 抽象 LLM 客户端能力：生成剪辑计划与描述图片 (L-06)。
type Client interface {
	GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error)
	DescribeImage(ctx context.Context, imageBytes []byte) (string, error)
}

// SourceMeta 是单个素材的元数据，作为 GeneratePlan 的输入 (L-06)。
type SourceMeta struct {
	DurationSec float64 `json:"duration_sec"`
	FPS         float64 `json:"fps"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Codec       string  `json:"codec"`
	Bitrate     string  `json:"bitrate"`
	HasAudio    bool    `json:"has_audio"`
}

// WaveSummary 是音频波形摘要，作为 GeneratePlan 的输入 (L-06)。
type WaveSummary struct {
	PeakAmplitude float64      `json:"peak_amplitude"`
	SilentRanges  [][2]float64 `json:"silent_ranges"` // [startSec, endSec]
}

// PlanInput 是 GeneratePlan 的输入，包含素材元数据、片段列表、缩略图描述与波形特征 (L-06)。
type PlanInput struct {
	Sources []SourceMeta  `json:"sources"`
	Clips   []ClipMeta    `json:"clips"`  // 时间线片段（含稳定 id），供模型用 clip_id 引用 (F2 修复)
	Strips  []string      `json:"strips"` // 缩略图描述（由 Ollama 生成）
	Waves   []WaveSummary `json:"waves"`
}

// ClipMeta 是单个时间线片段的摘要，作为 GeneratePlan 输入，使模型能引用稳定 clip_id (F2 修复)。
type ClipMeta struct {
	ID                int64   `json:"id"`
	DurationSec       float64 `json:"duration_sec"` // 时间线播放时长（秒，已按 speed 换算）
	FrameLength       int     `json:"frame_length,omitempty"`
	FrameFPS          int     `json:"frame_fps,omitempty"`
	Speed             float64 `json:"speed,omitempty"`
	FreezeDurationSec float64 `json:"-"`
}

// PlaybackDurationSec 返回片段当前的时间线播放时长。
// FrameLength、FrameFPS 齐全时使用与 apply 相同的帧数和速度换算；旧调用方只提供 DurationSec 时保留兼容行为。
func (c ClipMeta) PlaybackDurationSec() float64 {
	if c.FreezeDurationSec > 0 {
		return c.FreezeDurationSec
	}
	if c.FrameLength > 0 && c.FrameFPS > 0 {
		return float64(c.FrameLength) / (float64(c.FrameFPS) * c.effectiveSpeed())
	}
	return c.DurationSec
}

// SplitOffset 将时间线秒数转换为源片段帧偏移，并拒绝无法落到有效帧内的边界。
// 该换算必须与 applyAIPlanHandler 保持一致，避免生成校验通过后 apply 只能跳过。
func (c ClipMeta) SplitOffset(atSec float64) (int, bool) {
	if c.FrameLength <= 0 || c.FrameFPS <= 0 || !finiteFloat(atSec) {
		return 0, false
	}
	if c.FreezeDurationSec > 0 {
		offset := int(math.Round(atSec * float64(c.FrameFPS)))
		_, _, valid := timeline.FreezeSplitDurations(c.FreezeDurationSec, c.FrameFPS, offset)
		return offset, valid
	}
	offset := int(atSec * float64(c.FrameFPS) * c.effectiveSpeed())
	return offset, offset > 0 && offset < c.FrameLength
}

func (c ClipMeta) effectiveSpeed() float64 {
	if !finiteFloat(c.Speed) || c.Speed <= 0 {
		return 1
	}
	return c.Speed
}

// PlanItem 是剪辑计划的单个操作项 (L-06)。
type PlanItem struct {
	Action    string             `json:"action"`     // split/delete/transform/speed
	ClipID    int64              `json:"clip_id"`    // 稳定片段 ID，优先于 clip_index (F2 修复)
	ClipIndex int                `json:"clip_index"` // 仅旧版兼容，索引在编辑后会漂移
	AtSec     float64            `json:"at_sec,omitempty"`
	Fields    map[string]float64 `json:"fields,omitempty"`
	Speed     float64            `json:"speed,omitempty"`
}

// PlanOutput 是 GeneratePlan 的输出，包含版本号与操作项列表 (L-06)。
type PlanOutput struct {
	Version string     `json:"version"`
	Items   []PlanItem `json:"items"`
}

// generatedPlanFields 按 encoding/json 的原有规则合并重复 fields 对象，同时保留最终 null。
type generatedPlanFields struct {
	values map[string]json.RawMessage
	isNull bool
}

func (f *generatedPlanFields) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		f.values = nil
		f.isNull = true
		return nil
	}
	f.isNull = false
	if f.values == nil {
		f.values = make(map[string]json.RawMessage)
	}
	return json.Unmarshal(raw, &f.values)
}

type generatedPlanItemWire struct {
	Action    string              `json:"action"`
	ClipID    json.RawMessage     `json:"clip_id"`
	ClipIndex json.RawMessage     `json:"clip_index"`
	AtSec     json.RawMessage     `json:"at_sec"`
	Fields    generatedPlanFields `json:"fields"`
	Speed     json.RawMessage     `json:"speed"`
}

func decodeGeneratedNumber(raw json.RawMessage, target any) (bool, error) {
	if len(raw) == 0 {
		return false, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return true, errors.New("数值字段不能为 null")
	}
	return true, json.Unmarshal(raw, target)
}

// decodeGeneratedPlan 从已检查的 wire 直接构造计划；仅用于新生成，不改变历史计划解析。
func decodeGeneratedPlan(raw []byte) (PlanOutput, error) {
	var wire struct {
		Version string                  `json:"version"`
		Items   []generatedPlanItemWire `json:"items"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return PlanOutput{}, err
	}
	out := PlanOutput{Version: wire.Version}
	if wire.Items != nil {
		out.Items = make([]PlanItem, len(wire.Items))
	}
	for i, item := range wire.Items {
		decoded := PlanItem{Action: item.Action}
		if _, err := decodeGeneratedNumber(item.ClipID, &decoded.ClipID); err != nil {
			return PlanOutput{}, fmt.Errorf("第 %d 项 clip_id 无效: %w", i, err)
		}
		indexPresent, err := decodeGeneratedNumber(item.ClipIndex, &decoded.ClipIndex)
		if err != nil {
			return PlanOutput{}, fmt.Errorf("第 %d 项 clip_index 无效: %w", i, err)
		}
		if decoded.ClipID <= 0 && !indexPresent {
			return PlanOutput{}, fmt.Errorf("第 %d 项缺少目标片段", i)
		}
		if _, err := decodeGeneratedNumber(item.AtSec, &decoded.AtSec); err != nil {
			return PlanOutput{}, fmt.Errorf("第 %d 项 at_sec 无效: %w", i, err)
		}
		if _, err := decodeGeneratedNumber(item.Speed, &decoded.Speed); err != nil {
			return PlanOutput{}, fmt.Errorf("第 %d 项 speed 无效: %w", i, err)
		}
		if item.Fields.isNull {
			return PlanOutput{}, fmt.Errorf("第 %d 项 fields 不能为 null", i)
		}
		if item.Fields.values != nil {
			decoded.Fields = make(map[string]float64, len(item.Fields.values))
			for name, value := range item.Fields.values {
				var number float64
				if _, err := decodeGeneratedNumber(value, &number); err != nil {
					return PlanOutput{}, fmt.Errorf("第 %d 项字段 %s 无效: %w", i, name, err)
				}
				decoded.Fields[name] = number
			}
		}
		out.Items[i] = decoded
	}
	return out, nil
}

type planProviderError struct {
	provider   string
	category   string
	statusCode int
	retryable  bool
	cause      error
}

func (e *planProviderError) Error() string {
	retryText := "不可重试"
	if e.retryable {
		retryText = "可重试"
	}
	if e.statusCode > 0 {
		return fmt.Sprintf("%s %s（状态 %d，%s）", e.provider, e.category, e.statusCode, retryText)
	}
	return fmt.Sprintf("%s %s（%s）", e.provider, e.category, retryText)
}

func (e *planProviderError) Unwrap() error {
	return e.cause
}

func newPlanProviderError(provider, category string, retryable bool, cause error) error {
	return &planProviderError{provider: provider, category: category, retryable: retryable, cause: cause}
}

func newPlanProviderStatusError(provider string, statusCode int) error {
	category := "请求失败"
	retryable := false
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		category = "认证失败"
	case statusCode == http.StatusTooManyRequests:
		category = "请求限流"
		retryable = true
	case statusCode >= 500:
		category = "服务暂不可用"
		retryable = true
	case statusCode >= 400:
		category = "请求被拒绝"
	}
	return &planProviderError{provider: provider, category: category, statusCode: statusCode, retryable: retryable}
}

func newInvalidPlanProviderResponseError(provider string) error {
	return newPlanProviderError(provider, "响应无效", false, nil)
}

// SafePlanError 只把固定 allowlist 错误持久化；未知错误 fail-safe 为通用文案。
func SafePlanError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "AI 计划生成超时"
	}
	if errors.Is(err, context.Canceled) {
		return "AI 计划生成已取消"
	}
	var providerErr *planProviderError
	if errors.As(err, &providerErr) {
		return providerErr.Error()
	}
	return "AI 计划生成失败"
}

// CloudClient 调用 DeepSeek API 生成剪辑计划 (L-06)。
// DescribeImage 在云端不可用时直接返回空字符串，由调用方降级处理。
type CloudClient struct {
	apiKey       string
	endpoint     string
	model        string
	httpClient   *http.Client
	retryBackoff time.Duration
}

// OllamaClient 调用本地 Ollama 接口生成剪辑计划并描述缩略图 (L-06)。
type OllamaClient struct {
	endpoint     string
	planModel    string
	visionModel  string
	httpClient   *http.Client
	retryBackoff time.Duration
}

const (
	defaultCloudEndpoint     = "https://api.deepseek.com/v1/chat/completions"
	defaultCloudModel        = "deepseek-chat"
	defaultOllamaEndpoint    = "http://localhost:11434/api/generate"
	defaultOllamaPlanModel   = "deepseek-r1:1.5b-opt"
	defaultOllamaVisionModel = "qwen3-vl:4b-opt"
	// LLM HTTP 客户端超时与重试退避（CloudClient/OllamaClient 共用）
	defaultLLMHTTPTimeout  = 30 * time.Second
	defaultLLMRetryBackoff = 2 * time.Second
)

// NewCloudClient 构造 DeepSeek 云端客户端，空 endpoint/model 使用默认值 (L-06)。
func NewCloudClient(apiKey, endpoint, model string) *CloudClient {
	if endpoint == "" {
		endpoint = defaultCloudEndpoint
	}
	if model == "" {
		model = defaultCloudModel
	}
	return &CloudClient{
		apiKey:       apiKey,
		endpoint:     endpoint,
		model:        model,
		httpClient:   &http.Client{Timeout: defaultLLMHTTPTimeout},
		retryBackoff: defaultLLMRetryBackoff,
	}
}

// NewOllamaClient 构造本地 Ollama 客户端，保留旧接口；model 作为视觉模型使用。
func NewOllamaClient(endpoint, model string) *OllamaClient {
	return NewOllamaClientWithModels(endpoint, "", model)
}

// NewOllamaClientWithModels 构造使用独立计划模型与视觉模型的本地客户端。
func NewOllamaClientWithModels(endpoint, planModel, visionModel string) *OllamaClient {
	if endpoint == "" {
		endpoint = defaultOllamaEndpoint
	}
	if planModel == "" {
		planModel = defaultOllamaPlanModel
	}
	if visionModel == "" {
		visionModel = defaultOllamaVisionModel
	}
	return &OllamaClient{
		endpoint:     endpoint,
		planModel:    planModel,
		visionModel:  visionModel,
		httpClient:   &http.Client{Timeout: defaultLLMHTTPTimeout},
		retryBackoff: defaultLLMRetryBackoff,
	}
}

// cloudSystemPrompt 是 DeepSeek 系统提示词，约束输出 JSON 剪辑计划。
// F2 修复：明确要求用稳定 clip_id 引用片段，避免数组下标在用户编辑后漂移。
const cloudSystemPrompt = "你是视频剪辑助手，根据素材元数据、片段列表（含稳定 id）与缩略图描述生成 JSON 剪辑计划。" +
	"每个操作项必须用 clip_id 引用目标片段（不要用数组下标 clip_index，因为时间线可能已被用户编辑导致下标漂移）。"

// cloudUserPrompt 构造用户消息：输入数据 + 输出格式约束。
func cloudUserPrompt(in PlanInput) string {
	b, err := json.Marshal(in)
	if err != nil {
		b = []byte("{}")
	}
	return string(b) + ` 输出格式：{"version":"1","items":[{"action":"split|delete|transform|speed","clip_id":<稳定id>,"at_sec":<相对片段起点的秒>, "fields":{...}, "speed":<0.25-4>}]}`
}

// cloudResponse 是 DeepSeek chat/completions 响应的最小解析结构。
type cloudResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// GeneratePlan 调用 DeepSeek 生成剪辑计划，失败重试 1 次（指数退避 2s）(L-06)。
func (c *CloudClient) GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := c.generatePlanOnce(ctx, in)
		if err == nil {
			return out, nil
		}
		lastErr = err
		if attempt == 0 {
			// 指数退避：第 1 次失败后等待 retryBackoff 再重试一次
			select {
			case <-ctx.Done():
				return PlanOutput{}, ctx.Err()
			case <-time.After(c.retryBackoff):
			}
		}
	}
	return PlanOutput{}, fmt.Errorf("generate plan after retry: %w", lastErr)
}

// generatePlanOnce 执行单次调用 DeepSeek 接口。
func (c *CloudClient) generatePlanOnce(ctx context.Context, in PlanInput) (PlanOutput, error) {
	reqBody := map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": cloudSystemPrompt},
			{"role": "user", "content": cloudUserPrompt(in)},
		},
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "请求构造失败", false, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(b))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "请求配置无效", false, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "网络失败", true, err)
	}
	defer resp.Body.Close()
	// 限制响应体读取上限 4MB，防止异常或恶意 LLM 响应耗尽内存 (L-06 审核修复)。
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "响应读取失败", true, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PlanOutput{}, newPlanProviderStatusError("Cloud", resp.StatusCode)
	}
	var cr cloudResponse
	if err := json.Unmarshal(body, &cr); err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "响应无效", false, err)
	}
	if len(cr.Choices) == 0 {
		return PlanOutput{}, newInvalidPlanProviderResponseError("Cloud")
	}
	out, err := decodeGeneratedPlan([]byte(cr.Choices[0].Message.Content))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Cloud", "响应无效", false, err)
	}
	return out, nil
}

// DescribeImage 在 CloudClient 下不可用（云端不做视觉描述），返回空字符串。
// 调用方应在 provider=cloud 时跳过缩略图描述或回退到 OllamaClient。
func (c *CloudClient) DescribeImage(ctx context.Context, imageBytes []byte) (string, error) {
	return "", nil
}

// ollamaResponse 是 Ollama /api/generate 响应的最小解析结构（非流式）。
type ollamaResponse struct {
	Response string `json:"response"`
	Error    string `json:"error"`
}

// DescribeImage 调用 Ollama 多模态模型描述缩略图，失败重试 1 次 (L-06)。
func (c *OllamaClient) DescribeImage(ctx context.Context, imageBytes []byte) (string, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		desc, err := c.describeImageOnce(ctx, imageBytes)
		if err == nil {
			return desc, nil
		}
		lastErr = err
		if attempt == 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(c.retryBackoff):
			}
		}
	}
	return "", fmt.Errorf("describe image after retry: %w", lastErr)
}

// describeImageOnce 执行单次调用 Ollama 接口。
func (c *OllamaClient) describeImageOnce(ctx context.Context, imageBytes []byte) (string, error) {
	reqBody := map[string]any{
		"model":  c.visionModel,
		"prompt": "描述这张视频缩略图",
		"images": []string{base64.StdEncoding.EncodeToString(imageBytes)},
		// 视觉描述只消费一个 JSON 响应，禁止 Ollama 默认的 NDJSON 流。
		"stream": false,
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()
	// 限制响应体读取上限 4MB，防止异常或恶意 LLM 响应耗尽内存 (L-06 审核修复)。
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ollama status %d: %s", resp.StatusCode, string(body))
	}
	var or ollamaResponse
	if err := json.Unmarshal(body, &or); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}
	if or.Error != "" {
		return "", fmt.Errorf("ollama error: %s", or.Error)
	}
	return or.Response, nil
}

// ollamaPlanPromptSuffix 约束本地模型只返回可解析的剪辑计划 JSON。
// 这里不用 action="split|delete|..." 伪枚举示例，避免小模型把整段字符串当作实际 action。
const ollamaPlanPromptSuffix = `
你是视频剪辑计划生成器。只输出一个 JSON 对象，不要 Markdown、解释或额外文字。
如果 clips 为 null 或空数组时，items 必须为空数组，输出 {"version":"1","items":[]}。
每个 item 的 action 必须只填写以下四个值之一：split、delete、transform、speed；不要填写竖线字符，也不要填写其他字符串。
clip_id 必须是输入 clips 中出现的整数 id，不能使用数组下标替代稳定 id。
split 的 at_sec 必须严格大于 0 且严格小于目标片段 duration_sec；speed 必须是 0.25 到 4 之间的数字。
fields 只能包含数字值；任何无法确定为合法操作的情况都输出空 items。
合法结构示例：{"version":"1","items":[{"action":"split","clip_id":1,"at_sec":1.5}]}。`

// ollamaPlanSchema 用结构化输出约束 JSON 的字段类型和 action 枚举。
// 动态的 clip_id、时长范围仍由 ValidatePlanOutput 根据当前时间线校验。
var ollamaPlanSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"version": map[string]any{
			"type": "string",
			"enum": []any{"1"},
		},
		"items": map[string]any{
			"type":     "array",
			"maxItems": 100,
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type": "string",
						"enum": []any{"split", "delete", "transform", "speed"},
					},
					"clip_id":    map[string]any{"type": "integer"},
					"clip_index": map[string]any{"type": "integer"},
					"at_sec":     map[string]any{"type": "number"},
					"fields": map[string]any{
						"type":                 "object",
						"additionalProperties": map[string]any{"type": "number"},
					},
					"speed": map[string]any{"type": "number"},
				},
				"required":             []any{"action", "clip_id"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []any{"version", "items"},
	"additionalProperties": false,
}

// ollamaPlanPrompt 将输入元数据与稳定 ID 约束组合为本地模型 prompt。
func ollamaPlanPrompt(in PlanInput) string {
	b, err := json.Marshal(in)
	if err != nil {
		return "{}" + ollamaPlanPromptSuffix
	}
	return string(b) + ollamaPlanPromptSuffix
}

// GeneratePlan 调用 Ollama 生成结构化剪辑计划，失败重试 1 次。
func (c *OllamaClient) GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := c.generatePlanOnce(ctx, in)
		if err == nil {
			return out, nil
		}
		lastErr = err
		if attempt == 0 {
			select {
			case <-ctx.Done():
				return PlanOutput{}, ctx.Err()
			case <-time.After(c.retryBackoff):
			}
		}
	}
	return PlanOutput{}, fmt.Errorf("ollama generate plan after retry: %w", lastErr)
}

// generatePlanOnce 执行一次 Ollama 非流式计划请求。
// 小模型在 JSON Schema 模式下可能保守返回空计划；有时间线片段时再用普通 JSON 模式补一次，
// 结果仍经过同一套本地校验。空时间线保持原有空计划语义，不额外请求。
func (c *OllamaClient) generatePlanOnce(ctx context.Context, in PlanInput) (PlanOutput, error) {
	out, err := c.generatePlanWithFormat(ctx, in, ollamaPlanSchema)
	if err != nil || len(in.Clips) == 0 || len(out.Items) > 0 {
		return out, err
	}
	fallback, fallbackErr := c.generatePlanWithPrompt(ctx, in, "json", ollamaPlanFallbackPrompt(in))
	if fallbackErr != nil {
		return PlanOutput{}, fallbackErr
	}
	return fallback, nil
}

// generatePlanWithFormat 使用指定的 Ollama 输出格式生成并校验计划。
func (c *OllamaClient) generatePlanWithFormat(ctx context.Context, in PlanInput, format any) (PlanOutput, error) {
	return c.generatePlanWithPrompt(ctx, in, format, ollamaPlanPrompt(in))
}

// generatePlanWithPrompt 使用指定 prompt 和 Ollama 输出格式生成并校验计划。
func (c *OllamaClient) generatePlanWithPrompt(ctx context.Context, in PlanInput, format any, prompt string) (PlanOutput, error) {
	reqBody := map[string]any{
		"model":  c.planModel,
		"prompt": prompt,
		"stream": false,
		"format": format,
		// Ollama 思考模型可能把 JSON 放入 thinking 字段；计划协议只消费 response。
		"think": false,
		// 降低随机性，避免相同输入在重试时产生不可预测的计划。
		"options": map[string]any{"temperature": 0, "seed": 42},
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "请求构造失败", false, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(b))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "请求配置无效", false, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "网络失败", true, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "响应读取失败", true, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PlanOutput{}, newPlanProviderStatusError("Ollama", resp.StatusCode)
	}
	var or ollamaResponse
	if err := json.Unmarshal(body, &or); err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "响应无效", false, err)
	}
	if or.Error != "" {
		return PlanOutput{}, newInvalidPlanProviderResponseError("Ollama")
	}
	if or.Response == "" {
		return PlanOutput{}, newInvalidPlanProviderResponseError("Ollama")
	}
	out, err := decodeGeneratedPlan([]byte(or.Response))
	if err != nil {
		return PlanOutput{}, newPlanProviderError("Ollama", "响应无效", false, err)
	}
	if err := ValidatePlanOutput(in, out); err != nil {
		return PlanOutput{}, err
	}
	return out, nil
}

// ollamaPlanFallbackPrompt 为普通 JSON 回退补充一个当前时间线的合法中点示例，
// 降低小模型把片段总时长误填为 split 边界的概率。
func ollamaPlanFallbackPrompt(in PlanInput) string {
	b, err := json.Marshal(in)
	if err != nil {
		b = []byte("{}")
	}
	for _, clip := range in.Clips {
		if clip.ID <= 0 || !finiteFloat(clip.DurationSec) || clip.DurationSec <= 0 {
			continue
		}
		midpoint := clip.DurationSec / 2
		if midpoint <= 0 || midpoint >= clip.DurationSec {
			continue
		}
		return string(b) + fmt.Sprintf(
			"\n当前 clips 非空。只输出一个 JSON 对象，不要解释。优先对第一个片段在合法中点 split；at_sec 必须严格大于 0 且小于 duration_sec。按此结构输出：{\"version\":\"1\",\"items\":[{\"action\":\"split\",\"clip_id\":%d,\"at_sec\":%g}]}。",
			clip.ID, midpoint,
		)
	}
	return string(b) + "\n只输出一个 JSON 对象，不要解释；没有合法操作时输出 {\"version\":\"1\",\"items\":[]}。"
}

// ValidatePlanOutput 在计划进入异步 pending 状态前执行 fail-closed 业务校验。
func ValidatePlanOutput(in PlanInput, out PlanOutput) error {
	if out.Version != "1" {
		return fmt.Errorf("invalid plan version")
	}
	if len(out.Items) > 100 {
		return fmt.Errorf("too many plan items (max 100)")
	}
	clips := append([]ClipMeta(nil), in.Clips...)
	allowGeneratedClipIndex := false
	for i, item := range out.Items {
		clipIndex, ok := resolvePlanClipIndex(clips, item.ClipID, item.ClipIndex, allowGeneratedClipIndex)
		if !ok {
			return fmt.Errorf("item %d clip_id is not in input", i)
		}
		switch item.Action {
		case "split", "delete", "transform", "speed":
		default:
			return fmt.Errorf("item %d action is unsupported", i)
		}
		if !finiteFloat(item.AtSec) || item.AtSec < 0 {
			return fmt.Errorf("item %d at_sec is invalid", i)
		}
		switch item.Action {
		case "split":
			clip := clips[clipIndex]
			if item.AtSec <= 0 || item.AtSec >= clip.PlaybackDurationSec() {
				return fmt.Errorf("item %d split at_sec is out of range", i)
			}
			if clip.FrameLength > 0 && clip.FrameFPS > 0 {
				if _, splitOK := clip.SplitOffset(item.AtSec); !splitOK {
					return fmt.Errorf("item %d split at_sec is out of range", i)
				}
			}
			right := clip
			if clip.FreezeDurationSec > 0 {
				offset, valid := clip.SplitOffset(item.AtSec)
				if !valid {
					return fmt.Errorf("item %d split at_sec is out of range", i)
				}
				clip.FreezeDurationSec, right.FreezeDurationSec, _ = timeline.FreezeSplitDurations(clip.FreezeDurationSec, clip.FrameFPS, offset)
				clip.DurationSec, right.DurationSec = clip.FreezeDurationSec, right.FreezeDurationSec
			} else if clip.FrameLength > 0 && clip.FrameFPS > 0 {
				offset, _ := clip.SplitOffset(item.AtSec)
				clip.FrameLength = offset
				right.FrameLength -= offset
				clip.DurationSec = clip.PlaybackDurationSec()
				right.DurationSec = right.PlaybackDurationSec()
			} else {
				clip.DurationSec = item.AtSec
				right.DurationSec -= item.AtSec
			}
			right.ID = 0
			clips[clipIndex] = clip
			clips = append(clips, ClipMeta{})
			copy(clips[clipIndex+2:], clips[clipIndex+1:])
			clips[clipIndex+1] = right
			allowGeneratedClipIndex = true
		case "delete":
			clips = append(clips[:clipIndex], clips[clipIndex+1:]...)
		case "transform":
			if len(item.Fields) == 0 {
				return fmt.Errorf("第 %d 项 transform 字段为空", i)
			}
		case "speed":
			if !finiteFloat(item.Speed) || item.Speed < 0.25 || item.Speed > 4 {
				return fmt.Errorf("item %d speed is out of range", i)
			}
			if clips[clipIndex].FrameLength <= 0 || clips[clipIndex].FrameFPS <= 0 {
				clips[clipIndex].DurationSec *= clips[clipIndex].effectiveSpeed() / item.Speed
			}
			clips[clipIndex].Speed = item.Speed
		}
		for name, value := range item.Fields {
			if err := timeline.ValidateTransformField(name, value); err != nil {
				return fmt.Errorf("item %d field %q is invalid", i, name)
			}
		}
	}
	return nil
}

func resolvePlanClipIndex(clips []ClipMeta, clipID int64, clipIndex int, allowGenerated bool) (int, bool) {
	if clipID > 0 {
		for i := range clips {
			if clips[i].ID == clipID {
				return i, true
			}
		}
		return 0, false
	}
	if clipID != 0 || clipIndex < 0 || clipIndex >= len(clips) {
		return 0, false
	}
	if clips[clipIndex].ID <= 0 && !allowGenerated {
		return 0, false
	}
	return clipIndex, true
}

// finiteFloat 拒绝 NaN/Inf，避免非法数值进入计划 JSON 或时间线应用。
func finiteFloat(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
