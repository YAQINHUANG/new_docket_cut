package api

import (
	"encoding/json"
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

// TestGenerateAIPlanRejectsInvalidOutputBeforePending 验证所有 provider 共用 API 状态边界校验。
func TestGenerateAIPlanRejectsInvalidOutputBeforePending(t *testing.T) {
	itemsOverLimit := make([]llm.PlanItem, 101)
	for i := range itemsOverLimit {
		itemsOverLimit[i] = llm.PlanItem{Action: "delete"}
	}
	cases := []struct {
		name   string
		output func(clipID int64) llm.PlanOutput
	}{
		{name: "wrong version", output: func(int64) llm.PlanOutput { return llm.PlanOutput{Version: "2"} }},
		{name: "unknown action", output: func(id int64) llm.PlanOutput {
			return llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "unknown", ClipID: id}}}
		}},
		{name: "unknown clip_id", output: func(int64) llm.PlanOutput {
			return llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "delete", ClipID: 999999}}}
		}},
		{name: "split out of range", output: func(id int64) llm.PlanOutput {
			return llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "split", ClipID: id, AtSec: 10}}}
		}},
		{name: "speed out of range", output: func(id int64) llm.PlanOutput {
			return llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "speed", ClipID: id, Speed: 5}}}
		}},
		{name: "too many items", output: func(id int64) llm.PlanOutput {
			items := append([]llm.PlanItem(nil), itemsOverLimit...)
			for i := range items {
				items[i].ClipID = id
			}
			return llm.PlanOutput{Version: "1", Items: items}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockLLMClient{}
			srv, st := testServerWithLLM(t, mock)
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar}
			apiURL := func(path string) string { return srv.URL + "/api" + path }
			loginResp, _ := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
			loginResp.Body.Close()
			projectResp, _ := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"计划校验"}`))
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
			clip, err := st.AppendClipWithFPS(project.ID, source.ID, 0, 300, 30)
			if err != nil {
				t.Fatalf("创建 clip: %v", err)
			}
			mock.planOutput = tc.output(clip.ID)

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

			deadline := time.Now().Add(2 * time.Second)
			seenPending := false
			var plan *store.AIPlan
			for time.Now().Before(deadline) {
				plan, err = st.GetAIPlan(accepted.ID)
				if err != nil {
					t.Fatalf("读取计划: %v", err)
				}
				if plan != nil && plan.Status == "pending" {
					seenPending = true
				}
				if plan != nil && plan.Status != "generating" {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			if seenPending || plan == nil || plan.Status != "failed" || plan.PlanJSON != "" || plan.LastError != "AI 计划输出无效" {
				t.Fatalf("非法计划不得进入 pending，got seenPending=%v plan=%+v", seenPending, plan)
			}
		})
	}
}

// TestGenerateAIPlanRejectsInvalidOllamaFallbackBeforePending 验证真实 Ollama HTTP 客户端的非法 fallback 不会进入 pending。
func TestGenerateAIPlanRejectsInvalidOllamaFallbackBeforePending(t *testing.T) {
	ollamaPlan := `{"version":"2","items":[]}`
	calls := 0
	ollamaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls%2 == 1 {
			_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[]}"}`)
			return
		}
		body, _ := json.Marshal(map[string]string{"response": ollamaPlan})
		_, _ = w.Write(body)
	}))
	defer ollamaServer.Close()

	ollamaClient := llm.NewOllamaClientWithModels(ollamaServer.URL, "plan", "vision")
	srv, st := testServerWithLLM(t, ollamaClient)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("登录: %v", err)
	}
	loginResp.Body.Close()
	projectResp, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"Ollama fallback 校验"}`))
	if err != nil {
		t.Fatalf("创建项目: %v", err)
	}
	var project struct{ ID int64 }
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("解析项目: %v", err)
	}
	projectResp.Body.Close()
	source, err := st.CreateSource(project.ID, "/tmp/ollama-fallback.mp4")
	if err != nil {
		t.Fatalf("创建 Source: %v", err)
	}
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{Status: "ready", Fps: 30, DurationSec: 10}); err != nil {
		t.Fatalf("更新 Source: %v", err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, source.ID, 0, 300, 30); err != nil {
		t.Fatalf("创建 clip: %v", err)
	}

	generateResp, err := client.Post(apiURL(fmt.Sprintf("/projects/%d/ai-plans/generate", project.ID)), "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("生成计划: %v", err)
	}
	var accepted struct{ ID int64 }
	if err := json.NewDecoder(generateResp.Body).Decode(&accepted); err != nil {
		generateResp.Body.Close()
		t.Fatalf("解析生成响应: %v", err)
	}
	generateResp.Body.Close()
	if generateResp.StatusCode != http.StatusAccepted || accepted.ID == 0 {
		t.Fatalf("generate want 202 + id, got status=%d id=%d", generateResp.StatusCode, accepted.ID)
	}

	deadline := time.Now().Add(8 * time.Second)
	seenPending := false
	var plan *store.AIPlan
	for time.Now().Before(deadline) {
		plan, err = st.GetAIPlan(accepted.ID)
		if err != nil {
			t.Fatalf("读取计划: %v", err)
		}
		if plan != nil && plan.Status == "pending" {
			seenPending = true
		}
		if plan != nil && plan.Status != "generating" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if seenPending || plan == nil || plan.Status != "failed" || plan.PlanJSON != "" || plan.LastError != "AI 计划生成失败" {
		t.Fatalf("非法 Ollama fallback 不得进入 pending，got calls=%d seenPending=%v plan=%+v", calls, seenPending, plan)
	}
}
