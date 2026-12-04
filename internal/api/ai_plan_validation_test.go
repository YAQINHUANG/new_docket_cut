package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/llm"
	"videoeditor/internal/store"
)

type capturingPlanLLMClient struct {
	output llm.PlanOutput
	inputs chan llm.PlanInput
}

func (m *capturingPlanLLMClient) GeneratePlan(_ context.Context, in llm.PlanInput) (llm.PlanOutput, error) {
	m.inputs <- in
	return m.output, nil
}

func (m *capturingPlanLLMClient) DescribeImage(context.Context, []byte) (string, error) {
	return "", nil
}

type aiPlanSpeedTestEnv struct {
	client    *http.Client
	server    *httptest.Server
	store     *store.Store
	projectID int64
	clipID    int64
}

func newAIPlanSpeedTestEnv(t *testing.T, llmClient llm.Client, speed float64) *aiPlanSpeedTestEnv {
	t.Helper()
	srv, st := testServerWithLLM(t, llmClient)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("创建 cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("登录: %v", err)
	}
	loginResp.Body.Close()
	projectResp, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"变速计划校验"}`))
	if err != nil {
		t.Fatalf("创建项目: %v", err)
	}
	var project struct{ ID int64 }
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("解析项目: %v", err)
	}
	projectResp.Body.Close()
	source, err := st.CreateSource(project.ID, "/tmp/speed-aware.mp4")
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
	if speed != 1 {
		if err := st.ReplaceClips(project.ID, []store.ClipInput{{
			ID: clip.ID, SourceID: clip.SourceID, InFrame: clip.InFrame, OutFrame: clip.OutFrame,
			FrameFPS: clip.FrameFPS, Speed: speed,
		}}); err != nil {
			t.Fatalf("设置 clip speed: %v", err)
		}
	}
	return &aiPlanSpeedTestEnv{client: client, server: srv, store: st, projectID: project.ID, clipID: clip.ID}
}

func (e *aiPlanSpeedTestEnv) postGenerate(t *testing.T) int64 {
	t.Helper()
	path := fmt.Sprintf("%s/api/projects/%d/ai-plans/generate", e.server.URL, e.projectID)
	resp, err := e.client.Post(path, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("生成计划: %v", err)
	}
	defer resp.Body.Close()
	var accepted struct{ ID int64 }
	if err := json.NewDecoder(resp.Body).Decode(&accepted); err != nil {
		t.Fatalf("解析生成响应: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted || accepted.ID == 0 {
		t.Fatalf("generate want 202 + id, got status=%d id=%d", resp.StatusCode, accepted.ID)
	}
	return accepted.ID
}

func (e *aiPlanSpeedTestEnv) waitForPlan(t *testing.T, planID int64) (*store.AIPlan, bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	seenPending := false
	var plan *store.AIPlan
	for time.Now().Before(deadline) {
		var err error
		plan, err = e.store.GetAIPlan(planID)
		if err != nil {
			t.Fatalf("读取计划: %v", err)
		}
		if plan != nil && plan.Status == "pending" {
			seenPending = true
		}
		if plan != nil && plan.Status != "generating" {
			return plan, seenPending
		}
		time.Sleep(5 * time.Millisecond)
	}
	return plan, seenPending
}

func (e *aiPlanSpeedTestEnv) applyPlan(t *testing.T, planID int64) []store.Clip {
	t.Helper()
	path := fmt.Sprintf("%s/api/projects/%d/ai-plans/%d/apply", e.server.URL, e.projectID, planID)
	resp, err := e.client.Post(path, "application/json", nil)
	if err != nil {
		t.Fatalf("应用计划: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("apply want 200, got %d", resp.StatusCode)
	}
	clips, err := e.store.ListClips(e.projectID)
	if err != nil {
		t.Fatalf("读取应用后的 clips: %v", err)
	}
	return clips
}

// TestGenerateAIPlanUsesPlaybackDurationForSpeedAwareClips 锁定生成校验与 apply 使用同一播放时间轴。
func TestGenerateAIPlanUsesPlaybackDurationForSpeedAwareClips(t *testing.T) {
	cases := []struct {
		name  string
		speed float64
		atSec float64
		want  float64
	}{
		{name: "fast clip", speed: 2, atSec: 4, want: 5},
		{name: "slow clip", speed: 0.5, atSec: 15, want: 20},
		{name: "fast clip first frame", speed: 2, atSec: 1.0 / 60.0, want: 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1)}
			env := newAIPlanSpeedTestEnv(t, mock, tc.speed)
			mock.output = llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "split", ClipID: env.clipID, AtSec: tc.atSec}}}

			planID := env.postGenerate(t)
			select {
			case input := <-mock.inputs:
				if len(input.Clips) != 1 {
					t.Fatalf("LLM input clips = %d, want 1", len(input.Clips))
				}
				if math.Abs(input.Clips[0].DurationSec-tc.want) > 1e-9 {
					t.Fatalf("LLM input duration = %v, want %v", input.Clips[0].DurationSec, tc.want)
				}
			case <-time.After(1 * time.Second):
				t.Fatal("未收到 LLM 输入")
			}

			plan, seenPending := env.waitForPlan(t, planID)
			if !seenPending || plan == nil || plan.Status != "pending" {
				t.Fatalf("合法变速 split 应进入 pending，got seenPending=%v plan=%+v", seenPending, plan)
			}
			clips := env.applyPlan(t, planID)
			if len(clips) != 2 {
				t.Fatalf("合法变速 split 应生成两个 clips，got %d", len(clips))
			}
			wantOffset := int(tc.atSec * 30 * tc.speed)
			if clips[0].OutFrame != wantOffset || clips[1].InFrame != wantOffset {
				t.Fatalf("apply split offset = (%d,%d), want %d", clips[0].OutFrame, clips[1].InFrame, wantOffset)
			}
		})
	}
}

// TestGenerateAIPlanRejectsSpeedAwareSplitAtPlaybackBoundary 验证变速后的精确边界和超界 split fail-closed。
func TestGenerateAIPlanRejectsSpeedAwareSplitAtPlaybackBoundary(t *testing.T) {
	cases := []struct {
		name  string
		speed float64
		atSec float64
	}{
		{name: "fast clip out of range", speed: 2, atSec: 7},
		{name: "slow clip exact boundary", speed: 0.5, atSec: 20},
		{name: "fast clip before first frame", speed: 2, atSec: 0.001},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1)}
			env := newAIPlanSpeedTestEnv(t, mock, tc.speed)
			mock.output = llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "split", ClipID: env.clipID, AtSec: tc.atSec}}}

			planID := env.postGenerate(t)
			plan, seenPending := env.waitForPlan(t, planID)
			if seenPending || plan == nil || plan.Status != "failed" || plan.PlanJSON != "" || plan.LastError != "AI 计划输出无效" {
				t.Fatalf("越界变速 split 不得进入 pending，got seenPending=%v plan=%+v", seenPending, plan)
			}
		})
	}
}

// TestPlanValidationUsesUnitSpeedFallback 验证 speed<=0 时帧级校验回退到 1 倍速。
func TestPlanValidationUsesUnitSpeedFallback(t *testing.T) {
	for _, speed := range []float64{0, -1} {
		t.Run(fmt.Sprintf("speed_%v", speed), func(t *testing.T) {
			clip := llm.ClipMeta{ID: 42, FrameLength: 300, FrameFPS: 30, Speed: speed}
			input := llm.PlanInput{Clips: []llm.ClipMeta{clip}}
			output := llm.PlanOutput{Version: "1", Items: []llm.PlanItem{{Action: "split", ClipID: clip.ID, AtSec: 4}}}
			if err := llm.ValidatePlanOutput(input, output); err != nil {
				t.Fatalf("speed<=0 应按 1 倍速接受合法 split: %v", err)
			}
			offset, ok := clip.SplitOffset(4)
			if !ok || offset != 120 {
				t.Fatalf("speed<=0 split offset = (%d,%v), want (120,true)", offset, ok)
			}
		})
	}
}

// TestGenerateAIPlanRejectsSpeedChangeThenSplitAgainstUpdatedDuration 验证同一计划内先改速再 split 时使用最新播放时长。
func TestGenerateAIPlanRejectsSpeedChangeThenSplitAgainstUpdatedDuration(t *testing.T) {
	mock := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1)}
	env := newAIPlanSpeedTestEnv(t, mock, 1)
	mock.output = llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
		{Action: "speed", ClipID: env.clipID, Speed: 2},
		{Action: "split", ClipID: env.clipID, AtSec: 7},
	}}

	planID := env.postGenerate(t)
	plan, seenPending := env.waitForPlan(t, planID)
	if seenPending || plan == nil || plan.Status != "failed" || plan.PlanJSON != "" || plan.LastError != "AI 计划输出无效" {
		t.Fatalf("先改速再越界 split 不得进入 pending，got seenPending=%v plan=%+v", seenPending, plan)
	}
}

// TestPlanValidationTracksTimelineIndexAfterDelete 验证旧版 clip_index 随计划顺序同步变化。
func TestPlanValidationTracksTimelineIndexAfterDelete(t *testing.T) {
	input := llm.PlanInput{Clips: []llm.ClipMeta{
		{ID: 1, DurationSec: 1},
		{ID: 2, DurationSec: 10},
	}}
	output := llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
		{Action: "delete", ClipID: 1},
		{Action: "split", ClipIndex: 0, AtSec: 5},
	}}
	if err := llm.ValidatePlanOutput(input, output); err != nil {
		t.Fatalf("delete 后 clip_index 应命中剩余片段: %v", err)
	}
}

// TestPlanValidationTracksGeneratedClipIndexAfterSplit 验证切分产生的匿名右片段仍可被旧版索引引用。
func TestPlanValidationTracksGeneratedClipIndexAfterSplit(t *testing.T) {
	input := llm.PlanInput{Clips: []llm.ClipMeta{{ID: 1, FrameLength: 300, FrameFPS: 30}}}
	output := llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
		{Action: "split", ClipID: 1, AtSec: 5},
		{Action: "split", ClipIndex: 1, AtSec: 2},
		{Action: "split", ClipIndex: 2, AtSec: 1},
	}}
	if err := llm.ValidatePlanOutput(input, output); err != nil {
		t.Fatalf("连续 split 后 clip_index 应可命中匿名片段: %v", err)
	}
}

// TestApplyAIPlanTracksGeneratedClipIndexByPosition 验证连续匿名片段的 apply 与校验都按同一 clip_index 操作。
func TestApplyAIPlanTracksGeneratedClipIndexByPosition(t *testing.T) {
	mock := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1)}
	env := newAIPlanSpeedTestEnv(t, mock, 1)
	output := llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
		{Action: "split", ClipID: env.clipID, AtSec: 5},
		{Action: "split", ClipIndex: 1, AtSec: 2},
		{Action: "split", ClipIndex: 2, AtSec: 1},
		{Action: "delete", ClipIndex: 2},
	}}
	input := llm.PlanInput{Clips: []llm.ClipMeta{{ID: env.clipID, FrameLength: 300, FrameFPS: 30}}}
	if err := llm.ValidatePlanOutput(input, output); err != nil {
		t.Fatalf("连续匿名片段计划应通过校验: %v", err)
	}
	planJSON, err := json.Marshal(output)
	if err != nil {
		t.Fatalf("序列化计划: %v", err)
	}
	planID, err := env.store.CreateAIPlan(env.projectID, string(planJSON))
	if err != nil {
		t.Fatalf("创建计划: %v", err)
	}
	clips := env.applyPlan(t, planID)
	if len(clips) != 3 {
		t.Fatalf("连续匿名片段 apply 后 clips = %d, want 3", len(clips))
	}
	wantRanges := [][2]int{{0, 150}, {150, 210}, {240, 300}}
	for i, clip := range clips {
		if got := [2]int{clip.InFrame, clip.OutFrame}; got != wantRanges[i] {
			t.Fatalf("clip[%d] frame range = %v, want %v", i, got, wantRanges[i])
		}
	}
}

// TestGenerateAIPlanRejectsSpeedAwareOllamaFallbackBeforePending 验证 Ollama Schema→JSON fallback 也使用播放时长边界。
func TestGenerateAIPlanRejectsSpeedAwareOllamaFallbackBeforePending(t *testing.T) {
	calls := 0
	ollamaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls%2 == 1 {
			_, _ = io.WriteString(w, `{"response":"{\"version\":\"1\",\"items\":[]}"}`)
			return
		}
		body, _ := json.Marshal(map[string]string{"response": `{"version":"1","items":[{"action":"split","clip_id":1,"at_sec":7}]}`})
		_, _ = w.Write(body)
	}))
	defer ollamaServer.Close()

	env := newAIPlanSpeedTestEnv(t, llm.NewOllamaClientWithModels(ollamaServer.URL, "plan", "vision"), 2)
	planID := env.postGenerate(t)
	plan, seenPending := env.waitForPlan(t, planID)
	if seenPending || plan == nil || plan.Status != "failed" || plan.PlanJSON != "" || plan.LastError != "AI 计划生成失败" {
		t.Fatalf("Ollama fallback 越界变速 split 不得进入 pending，got calls=%d seenPending=%v plan=%+v", calls, seenPending, plan)
	}
	if calls != 4 {
		t.Fatalf("calls = %d, want two schema requests plus two JSON fallbacks", calls)
	}
}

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
