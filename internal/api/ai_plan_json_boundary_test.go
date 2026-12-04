package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"videoeditor/internal/llm"
)

// 真实模型响应经过异步生成 handler 后，非法 JSON 不能留下可应用的计划。
func TestGenerateAIPlanRawJSONFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan string
	}{
		{"Cloud缺失删除目标", `{"version":"1","items":[{"action":"delete"}]}`},
		{"Cloud大写Fields数值为null", `{"version":"1","items":[{"action":"transform","clip_id":0,"clip_index":0,"Fields":{"contrast":null}}]}`},
		{"Ollama结构化fields为null", `{"version":"1","items":[{"action":"transform","clip_index":0,"fields":null}]}`},
		{"Ollama回退contrast为null", `{"version":"1","items":[{"action":"transform","clip_index":0,"fields":{"contrast":null}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fallbackCalls atomic.Int64
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				plan := tc.plan
				if strings.HasPrefix(tc.name, "Ollama回退") {
					var req struct {
						Format json.RawMessage `json:"format"`
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Errorf("解析请求: %v", err)
					}
					if string(req.Format) == `"json"` {
						fallbackCalls.Add(1)
					} else {
						plan = `{"version":"1","items":[]}`
					}
				}
				if strings.HasPrefix(tc.name, "Cloud") {
					_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": plan}}}})
				} else {
					_ = json.NewEncoder(w).Encode(map[string]string{"response": plan})
				}
			}))
			defer provider.Close()
			var client llm.Client
			if strings.HasPrefix(tc.name, "Cloud") {
				client = llm.NewCloudClient("test-key", provider.URL, "test-model")
			} else {
				client = llm.NewOllamaClientWithModels(provider.URL, "plan", "vision")
			}
			env := newAIPlanSpeedTestEnv(t, client, 1)
			t.Cleanup(func() { _ = env.store.Close() })
			before, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			undoBefore, redoBefore := env.store.CanUndoRedo(env.projectID)
			planID := env.postGenerate(t)
			plan, seenPending := env.waitForPlan(t, planID)
			if strings.HasPrefix(tc.name, "Ollama回退") && fallbackCalls.Load() == 0 {
				t.Fatal("未触发 format=json 的真实回退请求")
			}
			if plan == nil || plan.Status != "failed" || seenPending || plan.PlanJSON != "" {
				t.Fatalf("非法模型 JSON 必须整体失败: pending=%v plan=%+v", seenPending, plan)
			}
			url := fmt.Sprintf("%s/api/projects/%d/ai-plans/%d", env.server.URL, env.projectID, planID)
			resp, err := env.client.Get(url)
			if err != nil {
				t.Fatal(err)
			}
			var visible struct {
				Status   string `json:"status"`
				PlanJSON string `json:"plan_json"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&visible); err != nil {
				resp.Body.Close()
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || visible.Status != "failed" || visible.PlanJSON != "" {
				t.Fatalf("状态接口暴露了可应用计划: code=%d visible=%+v", resp.StatusCode, visible)
			}
			applyURL := url + "/apply"
			apply, err := env.client.Post(applyURL, "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			apply.Body.Close()
			if apply.StatusCode != http.StatusConflict {
				t.Fatalf("failed 计划可应用: %d", apply.StatusCode)
			}
			after, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			undoAfter, redoAfter := env.store.CanUndoRedo(env.projectID)
			if !reflect.DeepEqual(before, after) || undoBefore != undoAfter || redoBefore != redoAfter {
				t.Fatalf("生成失败修改了片段或历史: before=%+v after=%+v undo=%v/%v redo=%v/%v", before, after, undoBefore, undoAfter, redoBefore, redoAfter)
			}
		})
	}
}

// 合法零值目标在持久化后仍须明确是 index 0，应用时只能命中目标片段。
func TestGenerateAIPlanExplicitIndexZeroSurvivesPlanJSON(t *testing.T) {
	planJSON := `{"version":"1","items":[{"action":"transform","clip_id":0,"clip_index":0,"fields":{"contrast":0}}]}`
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": planJSON}}}})
	}))
	defer provider.Close()
	env := newAIPlanSpeedTestEnv(t, llm.NewCloudClient("test-key", provider.URL, "test-model"), 1)
	t.Cleanup(func() { _ = env.store.Close() })
	planID := env.postGenerate(t)
	plan, _ := env.waitForPlan(t, planID)
	if plan == nil || plan.Status != "pending" || !strings.Contains(plan.PlanJSON, `"clip_index":0`) {
		t.Fatalf("合法 index 0 持久化丢失: %+v", plan)
	}
	resp, err := env.client.Post(fmt.Sprintf("%s/api/projects/%d/ai-plans/%d/apply", env.server.URL, env.projectID, planID), "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("合法 index 0 未能应用: %d", resp.StatusCode)
	}
	clips, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) != 1 || clips[0].Contrast != 0 {
		t.Fatalf("合法数值 0 未能应用: %+v", clips)
	}
}

// 匿名 split 产生的新片段必须在持久化与应用后仍可按位置引用。
func TestGenerateAIPlanAnonymousSplitChainApplies(t *testing.T) {
	planJSON := `{"version":"1","items":[{"action":"split","clip_id":0,"clip_index":0,"at_sec":5},{"action":"speed","clip_id":0,"clip_index":1,"speed":2}]}`
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": planJSON}}}})
	}))
	defer provider.Close()
	env := newAIPlanSpeedTestEnv(t, llm.NewCloudClient("test-key", provider.URL, "test-model"), 1)
	t.Cleanup(func() { _ = env.store.Close() })
	before, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	planID := env.postGenerate(t)
	plan, _ := env.waitForPlan(t, planID)
	if plan == nil || plan.Status != "pending" || !strings.Contains(plan.PlanJSON, `"clip_index":0`) {
		t.Fatalf("匿名 split 计划未正确持久化: %+v", plan)
	}
	resp, err := env.client.Post(fmt.Sprintf("%s/api/projects/%d/ai-plans/%d/apply", env.server.URL, env.projectID, planID), "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("匿名 split 链未能应用: %d", resp.StatusCode)
	}
	clips, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) != 2 || clips[0].Speed != 1 || clips[1].Speed != 2 {
		t.Fatalf("匿名 split 链改错片段: %+v", clips)
	}
	plan, err = env.store.GetAIPlan(planID)
	if err != nil || plan.Status != "applied" {
		t.Fatalf("计划状态不正确: plan=%+v err=%v", plan, err)
	}
	undo, _ := env.store.CanUndoRedo(env.projectID)
	if !undo {
		t.Fatal("匿名 split 链没有生成撤销历史")
	}
	if err := env.store.Undo(env.projectID); err != nil {
		t.Fatal(err)
	}
	restored, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, restored) {
		t.Fatalf("撤销未恢复原片段: before=%+v restored=%+v", before, restored)
	}
}
