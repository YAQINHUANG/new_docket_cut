package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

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
	if len(gotImages) != 1 {
		t.Fatalf("want 1 image in request, got %d", len(gotImages))
	}
	if gotImages[0] == "" {
		t.Fatal("image should be base64-encoded non-empty string")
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
	if c.model != "qwen3-vl:4b" {
		t.Fatalf("default model want qwen3-vl:4b got %q", c.model)
	}
}
