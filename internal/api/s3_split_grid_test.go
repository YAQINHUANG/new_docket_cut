package api

import (
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"reflect"
	"testing"

	"videoeditor/internal/llm"
)

func TestS3AIPlanAndManualSplitKeepKeyframePartitions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		legacy bool
		ai     bool
	}{
		{"manual", false, false}, {"manual-legacy", true, false},
		{"plan", false, true}, {"plan-legacy", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "splits.db")
			srv, st := historyTestServerOnPath(t, db)
			client := historyTestClient(t, srv)
			base, pid, sid := seededHistoryProject(t, srv, st, client, 1)
			clip := readHistoryHTTP(t, client, base+"/clips").Clips[0]
			fps := 25
			if tc.legacy {
				fps = 0
			}
			historySQL(t, st, fmt.Sprintf("UPDATE sources SET fps=25 WHERE id=%d", sid))
			historySQL(t, st, fmt.Sprintf("UPDATE clips SET in_frame=20,out_frame=21,frame_fps=%d,speed=2,freeze_duration_sec=1 WHERE id=%d", fps, clip.ID))
			keyPath := fmt.Sprintf("/clips/%d/keyframes", clip.ID)
			s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0.50,"value":15,"easing":"ease_in"}`, 201)
			s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0.60,"value":26,"easing":"linear"}`, 201)
			s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0.80,"value":37,"easing":"ease_out"}`, 201)
			before := readHistoryHTTP(t, client, base+"/clips")
			keys, err := st.ListKeyframes(clip.ID)
			if err != nil {
				t.Fatal(err)
			}
			method, route, body := http.MethodPost, "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":15}`, clip.ID)
			var planID int64
			if tc.ai {
				planID, err = st.CreateAIPlan(pid, fmt.Sprintf(`{"version":"1","items":[{"action":"split","clip_id":%d,"at_sec":0.60},{"action":"split","clip_id":%d,"at_sec":1}]}`, clip.ID, clip.ID))
				if err != nil {
					t.Fatal(err)
				}
				route, body = fmt.Sprintf("/ai-plans/%d/apply", planID), ""
			}
			historySQL(t, st, `CREATE TRIGGER synthetic_split_tail_failure BEFORE UPDATE OF clip_id ON keyframes BEGIN SELECT RAISE(ABORT, 'synthetic keyframe write failure'); END`)
			s3Edit(t, client, base, method, route, body, http.StatusInternalServerError)
			if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got, before) {
				t.Fatalf("failed split changed history or clips: %+v", got)
			}
			if kept, err := st.ListKeyframes(clip.ID); err != nil || !reflect.DeepEqual(kept, keys) {
				t.Fatalf("failed split changed keys: %+v (%v)", kept, err)
			}
			if tc.ai {
				plan, err := st.GetAIPlan(planID)
				if err != nil || plan.Status != "pending" {
					t.Fatalf("failed split changed plan: %+v (%v)", plan, err)
				}
			}
			historySQL(t, st, "DROP TRIGGER synthetic_split_tail_failure")
			want := http.StatusOK
			if tc.ai {
				want = http.StatusMultiStatus
			}
			s3Edit(t, client, base, method, route, body, want)
			firstSplit := readHistoryHTTP(t, client, base+"/clips")
			if len(firstSplit.Clips) != 2 || firstSplit.Clips[0].FreezeDurationSec != .6 || firstSplit.Clips[1].FreezeDurationSec != .4 || firstSplit.Version != before.Version+1 {
				t.Fatalf("split clips or history: %+v", firstSplit)
			}
			left, right := firstSplit.Clips[0].ID, firstSplit.Clips[1].ID
			assertKeys := func(id int64, positions []float64, indices ...int) {
				t.Helper()
				rows, err := st.ListKeyframes(id)
				if err != nil || len(rows) != len(indices) {
					t.Fatalf("clip %d keyframes: %+v (%v)", id, rows, err)
				}
				for i, index := range indices {
					got, want := rows[i], keys[index]
					if got.ID != want.ID || got.ClipID != id || got.Value != want.Value || got.Easing != want.Easing || math.Abs(got.TimeSec-positions[i]) > 1e-9 {
						t.Fatalf("clip %d key %d: %+v, original %+v, want local time %g", id, i, got, want, positions[i])
					}
				}
			}
			assertKeys(left, []float64{.5}, 0)
			assertKeys(right, []float64{0, .2}, 1, 2)
			if tc.ai {
				s3Edit(t, client, base, method, route, body, http.StatusOK)
				if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got, firstSplit) {
					t.Fatalf("plan replay changed timeline: %+v", got)
				}
			}
			s3Edit(t, client, base, http.MethodPost, "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":5}`, right), http.StatusOK)
			resplit := readHistoryHTTP(t, client, base+"/clips")
			last := resplit.Clips[2].ID
			assertKeys(right, []float64{0}, 1)
			assertKeys(last, []float64{0}, 2)
			submitFreshHistory(t, client, base, "undo", "s3-r3-split-undo").Body.Close()
			assertKeys(right, []float64{0, .2}, 1, 2)
			submitFreshHistory(t, client, base, "redo", "s3-r3-split-redo").Body.Close()
			assertKeys(last, []float64{0}, 2)
			srv.Close()
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			srv, st = historyTestServerOnPath(t, db)
			client = historyTestClient(t, srv)
			base = fmt.Sprintf("%s/api/projects/%d", srv.URL, pid)
			if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got.Clips, resplit.Clips) {
				t.Fatalf("reopened timeline: %+v", got.Clips)
			}
			assertKeys(left, []float64{.5}, 0)
			assertKeys(right, []float64{0}, 1)
			assertKeys(last, []float64{0}, 2)
		})
	}
}

func TestS3MockAIPlanSplitKeepsKeysOnSurvivingDescendants(t *testing.T) {
	mock := &capturingPlanLLMClient{inputs: make(chan llm.PlanInput, 1)}
	env := newAIPlanSpeedTestEnv(t, mock, 2)
	st, clipID := env.store, env.clipID
	pid := env.projectID
	base := fmt.Sprintf("%s/api/projects/%d", env.server.URL, pid)
	sourceID := readHistoryHTTP(t, env.client, base+"/clips").Clips[0].SourceID
	historySQL(t, st, fmt.Sprintf("UPDATE sources SET fps=25 WHERE id=%d", sourceID))
	historySQL(t, st, fmt.Sprintf("UPDATE clips SET in_frame=20,out_frame=21,frame_fps=0,freeze_duration_sec=1 WHERE id=%d", clipID))
	keyPath := fmt.Sprintf("/clips/%d/keyframes", clipID)
	for i, at := range []float64{.5, .6, .8, .95} {
		s3Edit(t, env.client, base, http.MethodPost, keyPath,
			fmt.Sprintf(`{"property":"rotation","time_sec":%.2f,"value":%d,"easing":"ease_in_out"}`, at, i+1), 201)
	}
	original, err := st.ListKeyframes(clipID)
	if err != nil || len(original) != 4 {
		t.Fatalf("prepare keys: %+v %v", original, err)
	}
	mock.output = llm.PlanOutput{Version: "1", Items: []llm.PlanItem{
		{Action: "split", ClipID: clipID, AtSec: .6},
		{Action: "split", ClipIndex: 1, AtSec: .2},
		{Action: "delete", ClipID: clipID},
	}}
	planID := env.postGenerate(t)
	plan, seenPending := env.waitForPlan(t, planID)
	if !seenPending || plan == nil || plan.Status != "pending" {
		t.Fatalf("mock plan did not pass validation: %+v", plan)
	}
	input := <-mock.inputs
	if len(input.Clips) != 1 || input.Clips[0].FrameFPS != 25 || input.Clips[0].PlaybackDurationSec() != 1 {
		t.Fatalf("mock input disagrees with stored hold: %+v", input.Clips)
	}
	clips := env.applyPlan(t, planID)
	if len(clips) != 2 || clips[0].ID == clipID || clips[1].ID == clipID {
		t.Fatalf("split/delete did not keep two generated fragments: %+v", clips)
	}
	check := func() {
		t.Helper()
		for i, want := range [][]float64{{0}, {0, .15}} {
			keys, err := st.ListKeyframes(clips[i].ID)
			if err != nil || len(keys) != len(want) {
				t.Fatalf("keys of surviving descendant %d: %+v %v", i, keys, err)
			}
			for j, at := range want {
				baseKey := original[1+i+j]
				if keys[j].ID != baseKey.ID || keys[j].CreatedAt != baseKey.CreatedAt ||
					keys[j].Easing != baseKey.Easing || keys[j].Value != baseKey.Value || math.Abs(keys[j].TimeSec-at) > 1e-9 {
					t.Fatalf("key %d of fragment %d: %+v want original %+v at %g", j, i, keys[j], baseKey, at)
				}
			}
		}
	}
	check()
	submitFreshHistory(t, env.client, base, "undo", "s3-r3-chain-undo").Body.Close()
	if keys, err := st.ListKeyframes(clipID); err != nil || !reflect.DeepEqual(keys, original) {
		t.Fatalf("undo lost source keys: %+v %v", keys, err)
	}
	submitFreshHistory(t, env.client, base, "redo", "s3-r3-chain-redo").Body.Close()
	check()
	env.applyPlan(t, planID) // idempotent even after redo
	actions, err := st.ListActionsByTypes(pid, []string{"apply_ai_plan"}, 20)
	if err != nil || len(actions) != 1 || actions[0].ClipID != planID {
		t.Fatalf("apply audit: %+v %v", actions, err)
	}
}
