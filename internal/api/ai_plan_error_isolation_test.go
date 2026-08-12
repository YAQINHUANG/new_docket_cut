package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/llm"
	"videoeditor/internal/store"
)

// TestAIPlanProviderErrorMarkerDoesNotReachDBOrStatusAPI 验证 provider 原始错误不会进入持久化和状态 API。
func TestAIPlanProviderErrorMarkerDoesNotReachDBOrStatusAPI(t *testing.T) {
	const marker = "RAW_MARKER_9F3A"
	cases := []struct {
		name          string
		newClient     func(string) llm.Client
		response      func(http.ResponseWriter)
		wantLastError string
	}{
		{
			name:      "Cloud non-2xx",
			newClient: func(endpoint string) llm.Client { return llm.NewCloudClient("key", endpoint, "model") },
			response: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"message":"`+marker+`"}`)
			},
			wantLastError: "Cloud 服务暂不可用（状态 502，可重试）",
		},
		{
			name:      "Ollama JSON error",
			newClient: func(endpoint string) llm.Client { return llm.NewOllamaClientWithModels(endpoint, "plan", "vision") },
			response: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"error":"`+marker+`"}`)
			},
			wantLastError: "Ollama 响应无效（不可重试）",
		},
		{
			name:      "Cloud malformed success response",
			newClient: func(endpoint string) llm.Client { return llm.NewCloudClient("key", endpoint, "model") },
			response: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"choices":[`+marker)
			},
			wantLastError: "Cloud 响应无效（不可重试）",
		},
		{
			name:      "Ollama malformed success response",
			newClient: func(endpoint string) llm.Client { return llm.NewOllamaClientWithModels(endpoint, "plan", "vision") },
			response: func(w http.ResponseWriter) {
				_, _ = io.WriteString(w, `{"response":`+marker)
			},
			wantLastError: "Ollama 响应无效（不可重试）",
		},
		{
			name: "unknown client error",
			newClient: func(string) llm.Client {
				return &mockLLMClient{planError: errors.New(marker)}
			},
			response:      func(http.ResponseWriter) {},
			wantLastError: "AI 计划生成失败",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				tc.response(w)
			}))
			defer provider.Close()
			srv, st := testServerWithLLM(t, tc.newClient(provider.URL))
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar}
			apiURL := func(path string) string { return srv.URL + "/api" + path }

			loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
			if err != nil {
				t.Fatalf("登录: %v", err)
			}
			loginResp.Body.Close()
			projectResp, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"错误隔离"}`))
			if err != nil {
				t.Fatalf("创建项目: %v", err)
			}
			var project struct{ ID int64 }
			if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
				projectResp.Body.Close()
				t.Fatalf("解析项目: %v", err)
			}
			projectResp.Body.Close()
			source, err := st.CreateSource(project.ID, "/tmp/fixture.mp4")
			if err != nil {
				t.Fatalf("创建 Source: %v", err)
			}
			if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Status: "ready", Fps: 30, DurationSec: 10}); err != nil {
				t.Fatalf("更新 Source: %v", err)
			}

			generateResp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/ai-plans/generate", project.ID)), "application/json", strings.NewReader(`{}`))
			if err != nil {
				t.Fatalf("生成计划: %v", err)
			}
			var accepted struct {
				ID int64 `json:"id"`
			}
			if err := json.NewDecoder(generateResp.Body).Decode(&accepted); err != nil {
				generateResp.Body.Close()
				t.Fatalf("解析生成响应: %v", err)
			}
			generateResp.Body.Close()
			if generateResp.StatusCode != http.StatusAccepted || accepted.ID == 0 {
				t.Fatalf("generate want 202 + id, got status=%d body=%+v", generateResp.StatusCode, accepted)
			}

			deadline := time.Now().Add(8 * time.Second)
			var plan *store.AIPlan
			for time.Now().Before(deadline) {
				plan, err = st.GetAIPlan(accepted.ID)
				if err != nil {
					t.Fatalf("读取计划: %v", err)
				}
				if plan != nil && plan.Status != "generating" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if plan == nil || plan.Status != "failed" || plan.PlanJSON != "" {
				t.Fatalf("计划应 failed 且 plan_json 为空: %+v", plan)
			}
			if strings.Contains(plan.LastError, marker) || !strings.Contains(plan.LastError, tc.wantLastError) {
				t.Fatalf("DB last_error 隔离失败: %q", plan.LastError)
			}

			for _, path := range []string{
				fmt.Sprintf("/projects/%d/ai-plans/%d", project.ID, accepted.ID),
				fmt.Sprintf("/projects/%d/ai-plans/%d/status", project.ID, accepted.ID),
			} {
				resp, err := client.Get(apiURL(path))
				if err != nil {
					t.Fatalf("GET %s: %v", path, err)
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK || strings.Contains(string(body), marker) || !strings.Contains(string(body), tc.wantLastError) {
					t.Fatalf("状态 API 隔离失败 path=%s status=%d body=%s", path, resp.StatusCode, body)
				}
			}
		})
	}
}
