package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"videoeditor/internal/store"
)

// 历史 pending 计划继续逐项跳过；是否写 clips 和 undo 取决于最终净变更。
func TestLegacyAIPlanPartialApplyKeepsNetChanges(t *testing.T) {
	cases := []struct {
		name           string
		plan           func(firstID, secondID int64) string
		second         bool
		wantCount      int
		wantSpeed      float64
		wantBrightness float64
		wantSkipped    int
		wantHistory    bool
	}{
		{"两坏字段再变速", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"brightness":2,"contrast":4}},{"action":"speed","clip_id":%d,"speed":2}]}`, a, a)
		}, false, 1, 2, 0, 2, true},
		{"变速再两坏字段", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"speed","clip_id":%d,"speed":2},{"action":"transform","clip_id":%d,"fields":{"unknown_a":1,"unknown_b":1}}]}`, a, a)
		}, false, 1, 2, 0, 2, true},
		{"同项合法与非法字段", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"brightness":0.5,"unknown_field":1}}]}`, a)
		}, false, 1, 1, 0.5, 1, true},
		{"两坏字段后删除末片段", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"unknown_a":1,"unknown_b":1}},{"action":"delete","clip_id":%d}]}`, a, a)
		}, false, 0, 0, 0, 2, true},
		{"两坏字段后删除另一片段", func(a, b int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"unknown_a":1,"unknown_b":1}},{"action":"delete","clip_id":%d}]}`, a, b)
		}, true, 1, 1, 0, 2, true},
		{"全部非法", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"unknown_a":1,"unknown_b":1}}]}`, a)
		}, false, 1, 1, 0, 2, false},
		{"变更撤回原值", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"speed","clip_id":%d,"speed":2},{"action":"speed","clip_id":%d,"speed":1},{"action":"transform","clip_id":%d,"fields":{"unknown_field":1}}]}`, a, a, a)
		}, false, 1, 1, 0, 1, false},
		{"合法同值变速", func(a, _ int64) string {
			return fmt.Sprintf(`{"version":"1","items":[{"action":"speed","clip_id":%d,"speed":1}]}`, a)
		}, false, 1, 1, 0, 0, false},
		{"历史缺省index零", func(_, _ int64) string { return `{"version":"1","items":[{"action":"speed","speed":2}]}` }, false, 1, 2, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAIPlanSpeedTestEnv(t, nil, 1)
			t.Cleanup(func() { _ = env.store.Close() })
			before, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			var secondID int64
			if tc.second {
				second, err := env.store.AppendClipWithFPS(env.projectID, before[0].SourceID, 0, 300, 30)
				if err != nil {
					t.Fatal(err)
				}
				secondID = second.ID
				before, err = env.store.ListClips(env.projectID)
				if err != nil {
					t.Fatal(err)
				}
			}
			if !tc.wantHistory {
				if err := env.store.PushHistory(env.projectID); err != nil {
					t.Fatal(err)
				}
				if err := env.store.Undo(env.projectID); err != nil {
					t.Fatal(err)
				}
				before, err = env.store.ListClips(env.projectID)
				if err != nil {
					t.Fatal(err)
				}
			}
			undoBefore, redoBefore := env.store.CanUndoRedo(env.projectID)
			planID, err := env.store.CreateAIPlan(env.projectID, tc.plan(before[0].ID, secondID))
			if err != nil {
				t.Fatal(err)
			}
			base := fmt.Sprintf("%s/api/projects/%d", env.server.URL, env.projectID)
			path := fmt.Sprintf("%s/ai-plans/%d/apply", base, planID)
			state := readHistoryHTTP(t, env.client, base+"/clips")
			status, data := writeAtEpoch(t, env.client, http.MethodPost, path, `{}`, state.Epoch)
			var body struct {
				Clips   []store.Clip     `json:"clips"`
				Skipped []map[string]any `json:"skipped"`
			}
			if err := json.Unmarshal(data, &body); err != nil {
				t.Fatalf("解析应用响应: %d %s: %v", status, data, err)
			}
			wantStatus := http.StatusOK
			if tc.wantSkipped > 0 {
				wantStatus = http.StatusMultiStatus
			}
			if status != wantStatus || len(body.Skipped) != tc.wantSkipped {
				t.Fatalf("响应不匹配: status=%d skipped=%+v, want status=%d skipped=%d", status, body.Skipped, wantStatus, tc.wantSkipped)
			}
			after, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			if len(after) != tc.wantCount || len(body.Clips) != len(after) {
				t.Fatalf("响应和数据库片段不一致: db=%+v body=%+v", after, body.Clips)
			}
			for i := range after {
				if body.Clips[i].ID != after[i].ID || body.Clips[i].Speed != after[i].Speed || body.Clips[i].Brightness != after[i].Brightness {
					t.Fatalf("响应和数据库片段不一致: db=%+v body=%+v", after, body.Clips)
				}
			}
			if tc.wantCount > 0 && (after[0].Speed != tc.wantSpeed || after[0].Brightness != tc.wantBrightness) {
				t.Fatalf("合法修改丢失: clip=%+v want speed=%v brightness=%v", after[0], tc.wantSpeed, tc.wantBrightness)
			}
			plan, err := env.store.GetAIPlan(planID)
			if err != nil || plan == nil || plan.Status != "applied" {
				t.Fatalf("计划状态不正确: plan=%+v err=%v", plan, err)
			}
			undoAfter, redoAfter := env.store.CanUndoRedo(env.projectID)
			if tc.wantHistory {
				if !undoAfter || redoAfter {
					t.Fatalf("净变更必须生成可撤销历史: undo=%v redo=%v", undoAfter, redoAfter)
				}
			} else {
				if !reflect.DeepEqual(before, after) || undoBefore != undoAfter || redoBefore != redoAfter || !redoAfter {
					t.Fatalf("无净变更污染片段或撤销/重做历史: before=%+v after=%+v undo=%v/%v redo=%v/%v", before, after, undoBefore, undoAfter, redoBefore, redoAfter)
				}
			}
			// 已应用计划重复提交应幂等，不能再新增历史或修改片段。
			state = readHistoryHTTP(t, env.client, base+"/clips")
			status, data = writeAtEpoch(t, env.client, http.MethodPost, path, `{}`, state.Epoch)
			if status != http.StatusOK {
				t.Fatalf("重复应用未幂等: %d %s", status, data)
			}
			repeated, err := env.store.ListClips(env.projectID)
			if err != nil {
				t.Fatal(err)
			}
			undoRepeated, redoRepeated := env.store.CanUndoRedo(env.projectID)
			if !reflect.DeepEqual(after, repeated) || undoRepeated != undoAfter || redoRepeated != redoAfter {
				t.Fatalf("重复应用修改了片段或历史")
			}
			if tc.wantHistory {
				if err := env.store.Undo(env.projectID); err != nil {
					t.Fatalf("撤销失败: %v", err)
				}
				restored, err := env.store.ListClips(env.projectID)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(before, restored) {
					t.Fatalf("撤销未恢复原片段: before=%+v restored=%+v", before, restored)
				}
			}
		})
	}
}

// clips、撤销历史和计划状态必须在数据库错误时一起回滚。
func TestLegacyAIPlanPartialApplyTransactionFailureRollsBack(t *testing.T) {
	env := newAIPlanSpeedTestEnv(t, nil, 1)
	t.Cleanup(func() { _ = env.store.Close() })
	before, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	planJSON := fmt.Sprintf(`{"version":"1","items":[{"action":"speed","clip_id":%d,"speed":2},{"action":"transform","clip_id":%d,"fields":{"unknown_field":1}}]}`, before[0].ID, before[0].ID)
	planID, err := env.store.CreateAIPlan(env.projectID, planJSON)
	if err != nil {
		t.Fatal(err)
	}
	undoBefore, redoBefore := env.store.CanUndoRedo(env.projectID)
	if _, err := env.store.Exec(`CREATE TRIGGER fail_ai_plan_status BEFORE UPDATE OF status ON ai_plans WHEN NEW.status='applied' BEGIN SELECT RAISE(ABORT, 'test rollback'); END`); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d", env.server.URL, env.projectID)
	path := fmt.Sprintf("%s/ai-plans/%d/apply", base, planID)
	state := readHistoryHTTP(t, env.client, base+"/clips")
	status, data := writeAtEpoch(t, env.client, http.MethodPost, path, `{}`, state.Epoch)
	if status != http.StatusInternalServerError {
		t.Fatalf("事务失败应返回500: %d %s", status, data)
	}
	after, err := env.store.ListClips(env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := env.store.GetAIPlan(planID)
	if err != nil {
		t.Fatal(err)
	}
	undoAfter, redoAfter := env.store.CanUndoRedo(env.projectID)
	if !reflect.DeepEqual(before, after) || plan.Status != "pending" || undoBefore != undoAfter || redoBefore != redoAfter {
		t.Fatalf("事务失败留下半状态: before=%+v after=%+v plan=%+v undo=%v/%v redo=%v/%v", before, after, plan, undoBefore, undoAfter, redoBefore, redoAfter)
	}
}
