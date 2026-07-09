// Package llm 提供 LLM（大语言模型）客户端抽象，支持 DeepSeek 云端与 Ollama 本地 (L-06)。
// CloudClient 用于生成剪辑计划(GeneratePlan)；OllamaClient 用于描述缩略图(DescribeImage)。
package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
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
	Sources []SourceMeta `json:"sources"`
	Clips   []ClipMeta   `json:"clips"` // 时间线片段（含稳定 id），供模型用 clip_id 引用 (F2 修复)
	Strips  []string     `json:"strips"` // 缩略图描述（由 Ollama 生成）
	Waves   []WaveSummary `json:"waves"`
}

// ClipMeta 是单个时间线片段的摘要，作为 GeneratePlan 输入，使模型能引用稳定 clip_id (F2 修复)。
type ClipMeta struct {
	ID          int64   `json:"id"`
	DurationSec float64 `json:"duration_sec"` // 片段时长（秒）
}

// PlanItem 是剪辑计划的单个操作项 (L-06)。
type PlanItem struct {
	Action    string             `json:"action"` // split/delete/transform/speed
	ClipID    int64              `json:"clip_id"` // 稳定片段 ID，优先于 clip_index (F2 修复)
	ClipIndex int                `json:"clip_index,omitempty"` // 仅旧版兼容，索引在编辑后会漂移
	AtSec     float64            `json:"at_sec,omitempty"`
	Fields    map[string]float64 `json:"fields,omitempty"`
	Speed     float64            `json:"speed,omitempty"`
}

// PlanOutput 是 GeneratePlan 的输出，包含版本号与操作项列表 (L-06)。
type PlanOutput struct {
	Version string     `json:"version"`
	Items   []PlanItem `json:"items"`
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

// OllamaClient 调用本地 Ollama 接口描述缩略图 (L-06)。
// GenerateImage 始终返回错误，Ollama 不用于生成计划。
type OllamaClient struct {
	endpoint     string
	model        string
	httpClient   *http.Client
	retryBackoff time.Duration
}

const (
	defaultCloudEndpoint  = "https://api.deepseek.com/v1/chat/completions"
	defaultCloudModel     = "deepseek-chat"
	defaultOllamaEndpoint = "http://localhost:11434/api/generate"
	defaultOllamaModel    = "qwen3-vl:4b"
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

// NewOllamaClient 构造本地 Ollama 客户端，空 endpoint/model 使用默认值 (L-06)。
func NewOllamaClient(endpoint, model string) *OllamaClient {
	if endpoint == "" {
		endpoint = defaultOllamaEndpoint
	}
	if model == "" {
		model = defaultOllamaModel
	}
	return &OllamaClient{
		endpoint:     endpoint,
		model:        model,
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
		return PlanOutput{}, fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(b))
	if err != nil {
		return PlanOutput{}, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return PlanOutput{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()
	// 限制响应体读取上限 4MB，防止异常或恶意 LLM 响应耗尽内存 (L-06 审核修复)。
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return PlanOutput{}, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PlanOutput{}, fmt.Errorf("deepseek status %d: %s", resp.StatusCode, string(body))
	}
	var cr cloudResponse
	if err := json.Unmarshal(body, &cr); err != nil {
		return PlanOutput{}, fmt.Errorf("unmarshal response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return PlanOutput{}, fmt.Errorf("deepseek returned no choices")
	}
	var out PlanOutput
	if err := json.Unmarshal([]byte(cr.Choices[0].Message.Content), &out); err != nil {
		return PlanOutput{}, fmt.Errorf("unmarshal plan content: %w", err)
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
		"model":  c.model,
		"prompt": "描述这张视频缩略图",
		"images": []string{base64.StdEncoding.EncodeToString(imageBytes)},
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
	return or.Response, nil
}

// GeneratePlan 在 OllamaClient 下不实现（多模态模型不擅长结构化 JSON 输出），
// 返回错误，调用方应使用 CloudClient。
func (c *OllamaClient) GeneratePlan(ctx context.Context, in PlanInput) (PlanOutput, error) {
	return PlanOutput{}, fmt.Errorf("ollama does not support GeneratePlan; use cloud client")
}
