package api

import (
	"fmt"
	"math"
	"net/http"
	"reflect"
	"testing"

	"videoeditor/internal/llm"
)

// 通过真实生成 handler 注入 provider 返回值；NaN/Inf 无法由普通 JSON 表达。
func TestGenerateAIPlanTransformFields(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]float64
		valid  bool
	}{
		{"非法亮度混合合法速度", map[string]float64{"brightness": 2}, false},
		{"未知字段", map[string]float64{"unknown_field": 1}, false},
		{"下边界", map[string]float64{"brightness": -1, "contrast": 0, "saturation": 0, "temperature": -1, "tint": -1, "fade_in_sec": 0, "fade_out_sec": 0}, true},
		{"上边界", map[string]float64{"brightness": 1, "contrast": 3, "saturation": 3, "temperature": 1, "tint": 1, "fade_in_sec": 60, "fade_out_sec": 60}, true},
		{"保持几何范围", map[string]float64{"tx": -999, "ty": 999, "scale": -2, "rotation": 999}, true},
		{"对比度越界", map[string]float64{"contrast": -0.01}, false},
		{"饱和度越界", map[string]float64{"saturation": 3.01}, false},
		{"色温越界", map[string]float64{"temperature": -1.01}, false},
		{"色调越界", map[string]float64{"tint": 1.01}, false},
		{"淡入越界", map[string]float64{"fade_in_sec": -0.01}, false},
		{"淡出越界", map[string]float64{"fade_out_sec": 60.01}, false},
		{"NaN", map[string]float64{"tx": math.NaN()}, false},
		{"正无穷", map[string]float64{"brightness": math.Inf(1)}, false},
		{"负无穷", map[string]float64{"rotation": math.Inf(-1)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1), output: llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
				{Action: "speed", ClipIndex: 0, Speed: 2},
				{Action: "transform", ClipIndex: 0, Fields: tc.fields},
			}}}
			env := newAIPlanSpeedTestEnv(t, provider, 1)
			t.Cleanup(func() { _ = env.store.Close() })
			before, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			planID := env.postGenerate(t)
			plan, seenPending := env.waitForPlan(t, planID)
			if tc.valid {
				if plan == nil || plan.Status != "pending" || plan.PlanJSON == "" {
					t.Fatalf("合法计划未进入 pending: %+v", plan)
				}
			} else {
				if plan == nil || plan.Status != "failed" || seenPending || plan.PlanJSON != "" {
					t.Fatalf("非法字段必须整体失败且不保存计划: pending=%v plan=%+v", seenPending, plan)
				}
				resp, err := env.client.Post(fmt.Sprintf("%s/api/projects/%d/ai-plans/%d/apply", env.server.URL, env.projectID, planID), "application/json", nil)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusMultiStatus {
					t.Fatalf("非法计划可被应用: %d", resp.StatusCode)
				}
			}
			after, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("生成或拒绝应用修改了片段: before=%+v after=%+v", before, after)
			}
		})
	}
}
