package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 模型原始 JSON 必须保留字段是否出现的信息，不能把缺失或 null 当作零值。
func TestPlanJSONProviderBoundary(t *testing.T) {
	input := PlanInput{Clips: []ClipMeta{{ID: 42, DurationSec: 10}, {ID: 43, DurationSec: 10}}}
	cases := []struct {
		name  string
		plan  string
		valid bool
	}{
		{"缺失目标删除", `{"version":"1","items":[{"action":"delete"}]}`, false},
		{"目标为null", `{"version":"1","items":[{"action":"delete","clip_id":null,"clip_index":0}]}`, false},
		{"index为null", `{"version":"1","items":[{"action":"delete","clip_id":42,"clip_index":null}]}`, false},
		{"at_sec为null", `{"version":"1","items":[{"action":"delete","clip_id":42,"at_sec":null}]}`, false},
		{"speed为null", `{"version":"1","items":[{"action":"delete","clip_id":42,"speed":null}]}`, false},
		{"显式index零", `{"version":"1","items":[{"action":"delete","clip_id":0,"clip_index":0}]}`, true},
		{"大写目标键", `{"version":"1","items":[{"action":"delete","CLIP_ID":42,"CLIP_INDEX":0}]}`, true},
		{"混合大小写目标键", `{"version":"1","items":[{"action":"delete","cLiP_iD":42,"ClIp_InDeX":0}]}`, true},
		{"大写clip_id的null后有合法值", `{"version":"1","items":[{"action":"delete","CLIP_ID":null,"clip_id":42}]}`, true},
		{"大写clip_index的null后有合法值", `{"version":"1","items":[{"action":"delete","clip_id":42,"CLIP_INDEX":null,"clip_index":0}]}`, true},
		{"大写at_sec的null后有合法值", `{"version":"1","items":[{"action":"delete","clip_id":42,"AT_SEC":null,"at_sec":5}]}`, true},
		{"大写speed的null后有合法值", `{"version":"1","items":[{"action":"speed","clip_id":42,"SPEED":null,"speed":2}]}`, true},
		{"合法clip_id后最终null", `{"version":"1","items":[{"action":"delete","clip_id":42,"CLIP_ID":null}]}`, false},
		{"合法clip_index后最终null", `{"version":"1","items":[{"action":"delete","clip_id":42,"clip_index":0,"CLIP_INDEX":null}]}`, false},
		{"合法at_sec后最终null", `{"version":"1","items":[{"action":"delete","clip_id":42,"at_sec":5,"AT_SEC":null}]}`, false},
		{"合法speed后最终null", `{"version":"1","items":[{"action":"speed","clip_id":42,"speed":2,"SPEED":null}]}`, false},
		{"最终目标零但无index", `{"version":"1","items":[{"action":"delete","clip_id":42,"CLIP_ID":0}]}`, false},
		{"最终目标合法", `{"version":"1","items":[{"action":"delete","CLIP_ID":0,"clip_id":42}]}`, true},
		{"缺失目标变速", `{"version":"1","items":[{"action":"speed","speed":2}]}`, false},
		{"transform缺失fields", `{"version":"1","items":[{"action":"transform","clip_id":42}]}`, false},
		{"transform的fields为null", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":null}]}`, false},
		{"transform空fields", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{}}]}`, false},
		{"transform数值为null", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{"contrast":null}}]}`, false},
		{"大写Fields数值为null", `{"version":"1","items":[{"action":"transform","clip_id":42,"Fields":{"contrast":null}}]}`, false},
		{"重复fields先null后合法", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{"contrast":null},"fields":{"brightness":0.2}}]}`, false},
		{"混合大小写fields先null后合法", `{"version":"1","items":[{"action":"transform","clip_id":42,"Fields":{"contrast":null},"fields":{"brightness":0.2}}]}`, false},
		{"fields对象后最终null", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{"contrast":0},"Fields":null}]}`, false},
		{"fields空值后合法对象", `{"version":"1","items":[{"action":"transform","clip_id":42,"Fields":null,"fields":{"brightness":0.2}}]}`, true},
		{"重复合法fields需合并", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{"contrast":0},"fields":{"brightness":0.2}}]}`, true},
		{"合法数值零", `{"version":"1","items":[{"action":"transform","clip_id":42,"fields":{"contrast":0}}]}`, true},
		{"匿名split后续引用", `{"version":"1","items":[{"action":"split","clip_id":42,"at_sec":5},{"action":"speed","clip_id":0,"clip_index":1,"speed":2}]}`, true},
	}
	for _, provider := range []string{"cloud", "ollama-schema", "ollama-fallback"} {
		for _, tc := range cases {
			t.Run(provider+"/"+tc.name, func(t *testing.T) {
				var calls atomic.Int64
				var fallbackCalls atomic.Int64
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					plan := tc.plan
					if provider == "ollama-fallback" {
						var req struct {
							Format json.RawMessage `json:"format"`
						}
						if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
							t.Errorf("解析请求: %v", err)
						}
						if strings.EqualFold(string(req.Format), `"json"`) {
							fallbackCalls.Add(1)
						} else {
							plan = `{"version":"1","items":[]}`
						}
					}
					if provider == "cloud" {
						_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": plan}}}})
					} else {
						_ = json.NewEncoder(w).Encode(map[string]string{"response": plan})
					}
				}))
				defer srv.Close()
				var out PlanOutput
				var err error
				if provider == "cloud" {
					client := NewCloudClient("test-key", srv.URL, "test-model")
					client.retryBackoff = time.Millisecond
					out, err = client.GeneratePlan(context.Background(), input)
					if err == nil {
						err = ValidatePlanOutput(input, out)
					}
				} else {
					client := NewOllamaClientWithModels(srv.URL, "plan", "vision")
					client.retryBackoff = time.Millisecond
					out, err = client.GeneratePlan(context.Background(), input)
				}
				if tc.valid && err != nil {
					t.Fatalf("合法模型计划被拒绝: %v", err)
				}
				if !tc.valid && err == nil {
					t.Fatalf("非法模型计划被接受: %+v", out)
				}
				if tc.name == "重复合法fields需合并" {
					if len(out.Items) != 1 || len(out.Items[0].Fields) != 2 || out.Items[0].Fields["contrast"] != 0 || out.Items[0].Fields["brightness"] != 0.2 {
						t.Fatalf("重复合法fields没有按encoding/json既有语义合并: %+v", out)
					}
				}
				if calls.Load() == 0 {
					t.Fatal("未调用真实 provider HTTP 端点")
				}
				if provider == "ollama-fallback" && fallbackCalls.Load() == 0 {
					t.Fatal("未触发 format=json 的真实回退请求")
				}
			})
		}
	}
}
