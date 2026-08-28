package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

// TestCloudClientGenerate 用本地 mock HTTP 服务器模拟 DeepSeek 接口，
// 验证 CloudClient.GeneratePlan 把请求体发到正确路径并解析响应为 PlanOutput。
func TestCloudClientGenerate(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		// 返回 deepseek-chat 风格响应
		resp := map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"version":"1","items":[{"action":"split","clip_index":0,"at_sec":2.5}]}`,
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := NewCloudClient("test-key", srv.URL, "deepseek-chat")
	out, err := c.GeneratePlan(context.Background(), PlanInput{
		Sources: []SourceMeta{{DurationSec: 10, FPS: 30, Width: 1920, Height: 1080}},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if out.Version != "1" {
		t.Fatalf("version want 1 got %q", out.Version)
	}
	if len(out.Items) != 1 {
		t.Fatalf("items want 1 got %d", len(out.Items))
	}
	if out.Items[0].Action != "split" || out.Items[0].ClipIndex != 0 || out.Items[0].AtSec != 2.5 {
		t.Fatalf("bad item: %+v", out.Items[0])
	}
	if gotAuth != "Bearer test-key" {
		t.Fatalf("Authorization header want 'Bearer test-key' got %q", gotAuth)
	}
	if !strings.Contains(gotBody, "deepseek-chat") {
		t.Fatalf("request body should contain model name, got %s", gotBody)
	}
	if gotBody == "" {
		t.Fatal("request body should not be empty")
	}
}

// TestOllamaClientDescribeImage mock ollama /api/generate 接口，
// 验证 DescribeImage 正确发送 base64 图片并解析 response 字段。
func TestOllamaClientDescribeImage(t *testing.T) {
	var gotModel string
	var gotPrompt string
	var gotImages []string
	var gotStream any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if v, ok := body["model"].(string); ok {
			gotModel = v
		}
		if v, ok := body["prompt"].(string); ok {
			gotPrompt = v
		}
		if v, ok := body["images"].([]any); ok {
			for _, img := range v {
				if s, ok := img.(string); ok {
					gotImages = append(gotImages, s)
				}
			}
		}
		gotStream = body["stream"]
		w.Header().Set("Content-Type", "application/json")
		// Ollama 返回单条 JSON 对象（非流式）含 response 字段
		json.NewEncoder(w).Encode(map[string]any{"response": "a landscape shot of mountains"})
	}))
	defer srv.Close()

	c := NewOllamaClient(srv.URL, "qwen3-vl:4b")
	desc, err := c.DescribeImage(context.Background(), []byte("fake-image-bytes"))
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if desc != "a landscape shot of mountains" {
		t.Fatalf("description want 'a landscape shot of mountains' got %q", desc)
	}
	if gotModel != "qwen3-vl:4b" {
		t.Fatalf("model want qwen3-vl:4b got %q", gotModel)
	}
	if gotPrompt == "" {
		t.Fatal("prompt should not be empty")
	}
	if gotStream != false {
		t.Fatalf("stream must be false for a single JSON response, got %#v", gotStream)
	}
	if len(gotImages) != 1 {
		t.Fatalf("want 1 image in request, got %d", len(gotImages))
	}
	if gotImages[0] == "" {
		t.Fatal("image should be base64-encoded non-empty string")
	}
}

// TestOllamaClientDescribeImageReportsServerError 验证 Ollama 返回 error 字段时不会被当作空描述吞掉。
func TestOllamaClientDescribeImageReportsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"error":"model not found"}`)
	}))
	defer srv.Close()

	c := NewOllamaClient(srv.URL, "vision")
	c.retryBackoff = time.Millisecond
	if _, err := c.DescribeImage(context.Background(), []byte("image")); err == nil {
		t.Fatal("expected Ollama error field to be returned")
	}
}

// TestCloudClientRetry 第一次返回 500，第二次返回 200，验证 CloudClient 重试 1 次。
func TestCloudClientRetry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"version":"1","items":[]}`}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := NewCloudClient("k", srv.URL, "deepseek-chat")
	// 缩短重试等待时间避免测试耗时
	c.retryBackoff = 10 * time.Millisecond
	out, err := c.GeneratePlan(context.Background(), PlanInput{})
	if err != nil {
		t.Fatalf("generate after retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("want 2 calls (initial + 1 retry), got %d", calls)
	}
	if out.Version != "1" {
		t.Fatalf("version want 1 got %q", out.Version)
	}
}

// TestCloudClientAllRetriesFail 两次都失败应返回最后一次错误。
func TestCloudClientAllRetriesFail(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewCloudClient("k", srv.URL, "deepseek-chat")
	c.retryBackoff = 10 * time.Millisecond
	_, err := c.GeneratePlan(context.Background(), PlanInput{})
	if err == nil {
		t.Fatal("expected error when all retries fail")
	}
	if calls != 2 {
		t.Fatalf("want 2 calls (initial + 1 retry), got %d", calls)
	}
}

// TestNewCloudClientDefaults 空 endpoint/model 时使用默认值。
func TestNewCloudClientDefaults(t *testing.T) {
	c := NewCloudClient("key", "", "")
	if c.endpoint != "https://api.deepseek.com/v1/chat/completions" {
		t.Fatalf("default endpoint want deepseek URL got %q", c.endpoint)
	}
	if c.model != "deepseek-chat" {
		t.Fatalf("default model want deepseek-chat got %q", c.model)
	}
}

// TestNewOllamaClientDefaults 空 endpoint/model 时使用默认值。
func TestNewOllamaClientDefaults(t *testing.T) {
	c := NewOllamaClient("", "")
	if c.endpoint != "http://localhost:11434/api/generate" {
		t.Fatalf("default endpoint want localhost ollama got %q", c.endpoint)
	}
	if c.planModel != "deepseek-r1:1.5b-opt" {
		t.Fatalf("default plan model want deepseek-r1:1.5b-opt got %q", c.planModel)
	}
	if c.visionModel != "qwen3-vl:4b-opt" {
		t.Fatalf("default vision model want qwen3-vl:4b-opt got %q", c.visionModel)
	}
}

// TestOllamaClientGeneratePlanUsesPlanModel 验证本地计划请求使用计划模型、非流式 JSON 和稳定 clip_id。
func TestOllamaClientGeneratePlanUsesPlanModel(t *testing.T) {
	var request map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/generate" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[{\"action\":\"split\",\"clip_id\":42,\"at_sec\":2}]}"}`)
	}))
	defer srv.Close()

	c := NewOllamaClientWithModels(srv.URL+"/api/generate", "plan-model", "vision-model")
	out, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
	if err != nil || out.Version != "1" || len(out.Items) != 1 || out.Items[0].ClipID != 42 {
		t.Fatalf("unexpected output: %+v, %v", out, err)
	}
	if request["model"] != "plan-model" || request["stream"] != false {
		t.Fatalf("unexpected request: %+v", request)
	}
	format, ok := request["format"].(map[string]any)
	if !ok || format["type"] != "object" {
		t.Fatalf("plan request must use an object JSON schema: %+v", request)
	}
	formatProperties, ok := format["properties"].(map[string]any)
	if !ok || formatProperties["items"] == nil {
		t.Fatalf("plan schema must define items: %+v", request)
	}
	if request["think"] != false {
		t.Fatalf("plan request must disable thinking field output: %+v", request)
	}
	options, ok := request["options"].(map[string]any)
	if !ok || options["temperature"] != float64(0) || options["seed"] != float64(42) {
		t.Fatalf("plan request must set deterministic temperature: %+v", request)
	}
	prompt, ok := request["prompt"].(string)
	if !ok || !strings.Contains(prompt, `"clip_id"`) || !strings.Contains(prompt, "action") || !strings.Contains(prompt, "split、delete、transform、speed") || !strings.Contains(prompt, "clips 为 null 或空数组时") {
		t.Fatal("prompt must contain exact action, empty-plan and stable clip_id constraints")
	}
}

// TestOllamaClientGeneratePlanFallsBackToJSONWhenSchemaPlanEmpty 验证小模型在 JSON Schema 模式返回空计划时，
// 使用普通 JSON 模式重试一次，并仍经过同一套本地校验。
func TestOllamaClientGeneratePlanFallsBackToJSONWhenSchemaPlanEmpty(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if calls == 1 {
			if _, ok := request["format"].(map[string]any); !ok {
				t.Fatalf("first request must use JSON Schema: %+v", request)
			}
			_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[]}"}`)
			return
		}
		if format, ok := request["format"].(string); !ok || format != "json" {
			t.Fatalf("fallback request must use format=json: %+v", request)
		}
		if prompt, ok := request["prompt"].(string); !ok || !strings.Contains(prompt, "中点") || !strings.Contains(prompt, `"clip_id":42`) {
			t.Fatalf("fallback prompt must contain a legal midpoint example: %+v", request)
		}
		_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[{\"action\":\"split\",\"clip_id\":42,\"at_sec\":2}]}"}`)
	}))
	defer srv.Close()

	c := NewOllamaClientWithModels(srv.URL, "plan-model", "vision-model")
	c.retryBackoff = time.Millisecond
	out, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
	if err != nil {
		t.Fatalf("generate with fallback: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want schema request plus JSON fallback", calls)
	}
	if len(out.Items) != 1 || out.Items[0].ClipID != 42 || out.Items[0].AtSec != 2 {
		t.Fatalf("unexpected fallback output: %+v", out)
	}
}

// TestOllamaClientGeneratePlanFailsClosedWhenJSONFallbackInvalid 验证 Schema 空计划后的普通 JSON 回退仍然 fail-closed。
func TestOllamaClientGeneratePlanFailsClosedWhenJSONFallbackInvalid(t *testing.T) {
	items := make([]string, 101)
	for i := range items {
		items[i] = `{"action":"delete","clip_id":42}`
	}

	cases := map[string]string{
		"wrong version":   `{"version":"2","items":[]}`,
		"unknown action":  `{"version":"1","items":[{"action":"other","clip_id":42}]}`,
		"unknown clip id": `{"version":"1","items":[{"action":"delete","clip_id":99}]}`,
		"split range":     `{"version":"1","items":[{"action":"split","clip_id":42,"at_sec":5}]}`,
		"speed range":     `{"version":"1","items":[{"action":"speed","clip_id":42,"speed":10}]}`,
		"too many items":  `{"version":"1","items":[` + strings.Join(items, ",") + `]}`,
	}

	for name, plan := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				if calls%2 == 1 {
					_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[]}"}`)
					return
				}
				body, _ := json.Marshal(map[string]string{"response": plan})
				_, _ = w.Write(body)
			}))
			defer srv.Close()

			c := NewOllamaClientWithModels(srv.URL, "plan", "vision")
			c.retryBackoff = time.Millisecond
			out, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
			if err == nil {
				t.Fatalf("expected fallback validation error, got output %+v", out)
			}
			if calls != 4 {
				t.Fatalf("calls = %d, want two schema requests plus two JSON fallbacks", calls)
			}
		})
	}
}

// TestOllamaPlanFallbackPromptStaysCompact 验证普通 JSON 回退提示保持短小，避免小模型输出畸形 JSON。
func TestOllamaPlanFallbackPromptStaysCompact(t *testing.T) {
	prompt := ollamaPlanFallbackPrompt(PlanInput{
		Sources: []SourceMeta{{DurationSec: 12, FPS: 25, Width: 320, Height: 180}},
		Clips:   []ClipMeta{{ID: 42, DurationSec: 5}, {ID: 43, DurationSec: 6}},
	})
	if len(prompt) >= 700 {
		t.Fatalf("fallback prompt must stay compact, got %d bytes", len(prompt))
	}
	if !strings.Contains(prompt, "中点") || !strings.Contains(prompt, `"clip_id":42`) {
		t.Fatalf("fallback prompt must retain the legal midpoint example: %s", prompt)
	}
}

// TestOllamaClientGeneratePlanRejectsInvalidOutput 验证计划输出在进入应用状态机前 fail-closed。
func TestOllamaClientGeneratePlanRejectsInvalidOutput(t *testing.T) {
	cases := []string{
		`{"version":"1","items":[{"action":"delete","clip_id":99}]}`,
		`{"version":"1","items":[{"action":"speed","clip_id":42,"speed":10}]}`,
		`{"version":"1","items":[{"action":"split","clip_id":42,"at_sec":0}]}`,
		`{"version":"1","items":[{"action":"split","clip_id":42,"at_sec":6}]}`,
		`{"version":"1","items":[{"action":"other","clip_id":42}]}`,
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
			c.retryBackoff = time.Millisecond
			_, err := c.GeneratePlan(context.Background(), PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 5}}})
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

// TestOllamaClientGeneratePlanRetriesOnce 验证 Ollama 计划请求失败时只重试一次。
func TestOllamaClientGeneratePlanRetriesOnce(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[]}"}`)
	}))
	defer srv.Close()

	c := NewOllamaClientWithModels(srv.URL, "plan", "vision")
	c.retryBackoff = 10 * time.Millisecond
	if _, err := c.GeneratePlan(context.Background(), PlanInput{}); err != nil {
		t.Fatalf("generate after retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

// TestNewOllamaClientWithModelsDefaults 验证双模型默认值。
func TestNewOllamaClientWithModelsDefaults(t *testing.T) {
	c := NewOllamaClientWithModels("", "", "")
	if c.endpoint != "http://localhost:11434/api/generate" || c.planModel != "deepseek-r1:1.5b-opt" || c.visionModel != "qwen3-vl:4b-opt" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

// TestNewOllamaClientKeepsLegacyVisionModel 验证旧构造器的 model 参数仍映射到视觉模型。
func TestNewOllamaClientKeepsLegacyVisionModel(t *testing.T) {
	c := NewOllamaClient("http://ollama.test/api/generate", "legacy-vision")
	if c.visionModel != "legacy-vision" || c.planModel != "deepseek-r1:1.5b-opt" {
		t.Fatalf("unexpected legacy mapping: %+v", c)
	}
}

// TestPlanProviderErrorsDoNotExposeResponseBody 验证 provider 原始错误正文不进入内部错误链。
func TestPlanProviderErrorsDoNotExposeResponseBody(t *testing.T) {
	const marker = "RAW_MARKER_9F3A"

	for _, status := range []int{http.StatusBadGateway, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"message":"`+marker+`"}`)
			}))
			defer srv.Close()
			client := NewCloudClient("key", srv.URL, "model")
			client.retryBackoff = time.Millisecond
			_, err := client.GeneratePlan(context.Background(), PlanInput{})
			if err == nil {
				t.Fatal("Cloud non-2xx 应返回错误")
			}
			if strings.Contains(err.Error(), marker) {
				t.Fatalf("Cloud 错误不得包含原始 body marker: %q", err)
			}
			if !strings.Contains(err.Error(), fmt.Sprint(status)) {
				t.Fatalf("Cloud 错误应保留 status code %d: %q", status, err)
			}
			wantSafe := fmt.Sprintf("Cloud 服务暂不可用（状态 %d，可重试）", status)
			if status == http.StatusTooManyRequests {
				wantSafe = "Cloud 请求限流（状态 429，可重试）"
			}
			if got := SafePlanError(err); got != wantSafe {
				t.Fatalf("Cloud safe error want %q got %q", wantSafe, got)
			}
		})
	}

	t.Run("Ollama non-2xx", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, marker)
		}))
		defer srv.Close()
		client := NewOllamaClientWithModels(srv.URL, "plan", "vision")
		client.retryBackoff = time.Millisecond
		_, err := client.GeneratePlan(context.Background(), PlanInput{})
		if err == nil || strings.Contains(err.Error(), marker) || !strings.Contains(err.Error(), "502") {
			t.Fatalf("Ollama non-2xx 应只保留 status code: %v", err)
		}
		if got := SafePlanError(err); got != "Ollama 服务暂不可用（状态 502，可重试）" {
			t.Fatalf("Ollama safe error 分类错误: %q", got)
		}
	})

	t.Run("Ollama JSON error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"error":"`+marker+`"}`)
		}))
		defer srv.Close()
		client := NewOllamaClientWithModels(srv.URL, "plan", "vision")
		client.retryBackoff = time.Millisecond
		_, err := client.GeneratePlan(context.Background(), PlanInput{})
		if err == nil {
			t.Fatal("Ollama JSON error 应返回错误")
		}
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("Ollama JSON error 不得包含原始字段: %q", err)
		}
		if got := SafePlanError(err); got != "Ollama 响应无效（不可重试）" {
			t.Fatalf("Ollama JSON safe error 分类错误: %q", got)
		}
	})

	for _, tc := range []struct {
		name     string
		provider string
		newError func(*http.Client) error
	}{
		{
			name:     "Cloud transport",
			provider: "Cloud",
			newError: func(httpClient *http.Client) error {
				client := NewCloudClient("key", "https://provider.invalid", "model")
				client.httpClient = httpClient
				client.retryBackoff = time.Millisecond
				_, err := client.GeneratePlan(context.Background(), PlanInput{})
				return err
			},
		},
		{
			name:     "Ollama transport",
			provider: "Ollama",
			newError: func(httpClient *http.Client) error {
				client := NewOllamaClientWithModels("https://provider.invalid", "plan", "vision")
				client.httpClient = httpClient
				client.retryBackoff = time.Millisecond
				_, err := client.GeneratePlan(context.Background(), PlanInput{})
				return err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			httpClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New(marker)
			})}
			err := tc.newError(httpClient)
			if err == nil || strings.Contains(err.Error(), marker) {
				t.Fatalf("transport error must be fixed and marker-free: %v", err)
			}
			want := tc.provider + " 网络失败（可重试）"
			if got := SafePlanError(err); got != want {
				t.Fatalf("safe transport error want %q got %q", want, got)
			}
		})
	}
}

// TestValidatePlanOutput 验证统一 validator 的非法类别和 legacy clip_index 兼容边界。
func TestValidatePlanOutput(t *testing.T) {
	in := PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 10}}}
	tooMany := make([]PlanItem, 101)
	for i := range tooMany {
		tooMany[i] = PlanItem{Action: "delete", ClipID: 42}
	}
	cases := []PlanOutput{
		{Version: "2"},
		{Version: "1", Items: []PlanItem{{Action: "unknown", ClipID: 42}}},
		{Version: "1", Items: []PlanItem{{Action: "delete", ClipID: 99}}},
		{Version: "1", Items: []PlanItem{{Action: "split", ClipID: 42, AtSec: 10}}},
		{Version: "1", Items: []PlanItem{{Action: "speed", ClipID: 42, Speed: 5}}},
		{Version: "1", Items: tooMany},
	}
	for i, output := range cases {
		if err := ValidatePlanOutput(in, output); err == nil {
			t.Fatalf("非法用例 %d 应被拒绝: %+v", i, output)
		}
	}
	for _, output := range []PlanOutput{
		{Version: "1", Items: []PlanItem{}},
		{Version: "1", Items: []PlanItem{{Action: "delete", ClipID: 42}}},
		{Version: "1", Items: []PlanItem{{Action: "split", ClipIndex: 0, AtSec: 5}}},
	} {
		if err := ValidatePlanOutput(in, output); err != nil {
			t.Fatalf("合法计划应通过: output=%+v err=%v", output, err)
		}
	}
}
