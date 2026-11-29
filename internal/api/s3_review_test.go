package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"videoeditor/internal/store"
)

func TestS3RenameRejectsOldEpochAcrossUndoAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rename.db")
	srv, st := historyTestServerOnPath(t, path)
	client := historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, client, 1)
	p, err := st.GetProject(pid)
	if err != nil {
		t.Fatal(err)
	}
	original := p.Name
	first := readHistoryHTTP(t, client, base+"/clips")
	s3Edit(t, client, base, http.MethodPut, "/rename", `{"name":"fresh name"}`, 200)
	submitFreshHistory(t, client, base, "undo", "s3-rename-undo-01").Body.Close()
	before := readHistoryHTTP(t, client, base+"/clips")
	if before.Epoch <= first.Epoch || !before.CanRedo {
		t.Fatalf("expected an undo barrier: %+v", before)
	}
	for _, epoch := range []int64{first.Epoch, -1} {
		var status int
		var body []byte
		const stale = `{"name":"old intent"}`
		if epoch < 0 {
			status, body = historyRequest(t, client, http.MethodPut, base+"/rename", stale)
		} else {
			status, body = writeAtEpoch(t, client, http.MethodPut, base+"/rename", stale, epoch)
		}
		if status != http.StatusConflict || !strings.Contains(string(body), "history_epoch_conflict") {
			t.Fatalf("stale rename: %d %s", status, body)
		}
	}
	status, data := writeAtEpoch(t, client, http.MethodPut, base+"/aspect", `{"ratio":"9:16"}`, first.Epoch)
	if status != http.StatusConflict || !strings.Contains(string(data), "history_epoch_conflict") {
		t.Fatalf("stale aspect control: %d %s", status, data)
	}

	check := func(store *store.Store, want string) {
		t.Helper()
		project, err := store.GetProject(pid)
		if err != nil || project.Name != want || project.AspectRatio != p.AspectRatio {
			t.Fatalf("project: %+v %v", project, err)
		}
	}
	check(st, original)
	if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got, before) {
		t.Fatalf("stale request changed history: before=%+v after=%+v", before, got)
	}
	srv.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	srv, st = historyTestServerOnPath(t, path)
	client = historyTestClient(t, srv)
	base = fmt.Sprintf("%s/api/projects/%d", srv.URL, pid)
	check(st, original)
	if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got, before) {
		t.Fatalf("reopened history: %+v", got)
	}
	status, data = historyRequest(t, client, http.MethodGet, srv.URL+"/api/projects", "")
	var list struct {
		Projects []struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			Epoch int64  `json:"history_epoch,string"`
		} `json:"projects"`
	}
	if status != 200 || json.Unmarshal(data, &list) != nil || len(list.Projects) != 1 ||
		list.Projects[0].ID != pid || list.Projects[0].Name != original || list.Projects[0].Epoch != before.Epoch {
		t.Fatalf("project list did not return a coherent rename snapshot: %d %s", status, data)
	}
	submitFreshHistory(t, client, base, "redo", "s3-rename-redo-01").Body.Close()
	check(st, "fresh name")
	s3Edit(t, client, base, http.MethodPut, "/rename", `{"name":"current intent"}`, 200)
	check(st, "current intent")
}

func TestS3LegacyTwoTimesHoldSplitsOnExplicitTimeline(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, sid := seededHistoryProject(t, srv, st, client, 1)
	clip := readHistoryHTTP(t, client, base+"/clips").Clips[0]
	historySQL(t, st, fmt.Sprintf("UPDATE sources SET fps=25 WHERE id=%d", sid))
	// The original persisted hold lacks a frame FPS and records a stored 2× setting.
	historySQL(t, st, fmt.Sprintf("UPDATE clips SET in_frame=12,out_frame=13,frame_fps=0,speed=2,freeze_duration_sec=1 WHERE id=%d", clip.ID))
	keyPath := fmt.Sprintf("/clips/%d/keyframes", clip.ID)
	s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0.5,"value":0}`, 201)
	s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0.8,"value":0}`, 201)
	before := readHistoryHTTP(t, client, base+"/clips")
	for _, offset := range []int{0, 25} {
		s3Edit(t, client, base, http.MethodPost, "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":%d}`, clip.ID, offset), http.StatusBadRequest)
		if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got, before) {
			t.Fatalf("boundary offset %d changed state: %+v", offset, got)
		}
	}
	s3Edit(t, client, base, http.MethodPost, "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":15}`, clip.ID), http.StatusOK)
	divided := readHistoryHTTP(t, client, base+"/clips").Clips
	if len(divided) != 2 || divided[0].FreezeDurationSec != .6 || divided[1].FreezeDurationSec != .4 {
		t.Fatalf("split durations: %+v", divided)
	}
	for _, fragment := range divided {
		if fragment.FrameFPS != 25 || fragment.InFrame != 12 || fragment.OutFrame != 13 || fragment.Speed != 2 || fragment.SourceID != sid {
			t.Fatalf("held fragment differs: %+v", fragment)
		}
	}
	for i, want := range []float64{.5, .2} {
		keys, err := st.ListKeyframes(divided[i].ID)
		if err != nil || len(keys) != 1 || math.Abs(keys[0].TimeSec-want) > 1e-9 {
			t.Fatalf("fragment %d keys: %+v %v", i, keys, err)
		}
	}
	submitFreshHistory(t, client, base, "undo", "s3-hold-split-undo").Body.Close()
	if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got.Clips, before.Clips) {
		t.Fatalf("held frame undo: %+v", got.Clips)
	}
	submitFreshHistory(t, client, base, "redo", "s3-hold-split-redo").Body.Close()
	if got := readHistoryHTTP(t, client, base+"/clips"); !reflect.DeepEqual(got.Clips, divided) {
		t.Fatalf("held frame redo: %+v", got.Clips)
	}
}
