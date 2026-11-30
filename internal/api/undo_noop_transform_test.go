package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"videoeditor/internal/store"
)

func TestTransformNoOpDoesNotShieldStructuralUndo(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	var projectID int64
	post := func(path, body string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, apiURL(path), strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if projectID > 0 {
			meta, err := st.HistoryMeta(projectID)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set(historyEpochHeader, fmt.Sprint(meta.Epoch))
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return r
	}
	doJSON := func(method, path string, body any) *http.Response {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal %s: %v", path, err)
		}
		req, err := http.NewRequest(method, apiURL(path), strings.NewReader(string(payload)))
		if err != nil {
			t.Fatalf("request %s: %v", path, err)
		}
		req.Header.Set("Content-Type", "application/json")
		meta, err := st.HistoryMeta(projectID)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(historyEpochHeader, fmt.Sprint(meta.Epoch))
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return r
	}
	decodeClips := func(r *http.Response) []store.Clip {
		t.Helper()
		defer r.Body.Close()
		var response struct {
			Clips []store.Clip `json:"clips"`
		}
		if err := json.NewDecoder(r.Body).Decode(&response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		return response.Clips
	}
	transformActionCount := func() int {
		t.Helper()
		actions, err := st.ListActionsByTypes(projectID, []string{"transform"}, 100)
		if err != nil {
			t.Fatalf("list transform actions: %v", err)
		}
		return len(actions)
	}
	transformBody := func(clip store.Clip) map[string]any {
		return map[string]any{
			"tx": clip.TX, "ty": clip.TY, "scale": clip.Scale, "rotation": clip.Rotation,
			"fit_mode": clip.FitMode, "flip_h": clip.FlipH, "flip_v": clip.FlipV,
			"brightness": clip.Brightness, "contrast": clip.Contrast, "saturation": clip.Saturation,
			"temperature": clip.Temperature, "tint": clip.Tint,
			"fade_in_sec": clip.FadeInSec, "fade_out_sec": clip.FadeOutSec,
		}
	}

	if r := post("/login", `{"username":"admin","password":"pw"}`); r.StatusCode != http.StatusOK {
		t.Fatalf("login want 200 got %d", r.StatusCode)
	}
	var project struct {
		ID int64 `json:"id"`
	}
	if r := post("/projects", `{"name":"undo-noop"}`); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project want 201 got %d", r.StatusCode)
	} else if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	projectID = project.ID
	source, err := st.CreateSource(project.ID, "/fake/undo-noop.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := st.UpdateSourceProxy(source.ID, "", 10, "ready"); err != nil {
		t.Fatalf("ready source: %v", err)
	}

	if r := post(fmt.Sprintf("/projects/%d/clips", project.ID), fmt.Sprintf(`{"source_id":%d}`, source.ID)); r.StatusCode != http.StatusCreated {
		t.Fatalf("append clip want 201 got %d", r.StatusCode)
	}
	clips, err := st.ListClips(project.ID)
	if err != nil || len(clips) != 1 {
		t.Fatalf("initial clips want 1, got %d err=%v", len(clips), err)
	}

	transformActionsBefore := transformActionCount()
	requireTransformChanged := func(r *http.Response, want bool) {
		t.Helper()
		var receipt struct {
			Changed *bool `json:"changed"`
		}
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&receipt); err != nil {
			t.Fatalf("decode transform receipt: %v", err)
		}
		if receipt.Changed == nil || *receipt.Changed != want {
			t.Fatalf("transform receipt changed want %t got %+v", want, receipt)
		}
	}
	transformResponse := doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), map[string]any{"scale": 1.5})
	if transformResponse.StatusCode != http.StatusOK {
		t.Fatalf("real transform want 200 got %d", transformResponse.StatusCode)
	}
	requireTransformChanged(transformResponse, true)
	if got := transformActionCount(); got != transformActionsBefore+1 {
		t.Fatalf("real transform must add one action: before=%d after=%d", transformActionsBefore, got)
	}
	if got := len(decodeClips(submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", project.ID)), "undo", "noop-undo-before-split"))); got != 1 {
		t.Fatalf("undo after real transform must restore 1 clip, got %d", got)
	}
	clips, _ = st.ListClips(project.ID)
	transformActionsBefore = transformActionCount()
	transformResponse = doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), map[string]any{"scale": 0.0, "fit_mode": ""})
	if transformResponse.StatusCode != http.StatusOK {
		t.Fatalf("normalized no-op transform want 200 got %d", transformResponse.StatusCode)
	}
	requireTransformChanged(transformResponse, false)
	if got := transformActionCount(); got != transformActionsBefore {
		t.Fatalf("scale=0 and empty fit_mode must be a no-op after normalization: before=%d after=%d", transformActionsBefore, got)
	}
	transformResponse = doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), map[string]any{})
	if transformResponse.StatusCode != http.StatusOK {
		t.Fatalf("empty transform want 200 got %d", transformResponse.StatusCode)
	}
	decodeClips(transformResponse)
	if got := transformActionCount(); got != transformActionsBefore {
		t.Fatalf("empty transform must not add action: before=%d after=%d", transformActionsBefore, got)
	}
	clips = decodeClips(submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", project.ID)), "redo", "noop-redo-before-split"))
	if len(clips) != 1 || clips[0].Scale != 1.5 {
		t.Fatalf("redo must survive no-op transforms and restore scale=1.5, got %+v", clips)
	}
	for _, change := range []struct {
		field string
		value any
	}{
		{"tx", 0.25}, {"ty", -0.25}, {"scale", 1.75}, {"rotation", 45.0},
		{"fit_mode", "cover"}, {"flip_h", true}, {"flip_v", true},
		{"brightness", 0.5}, {"contrast", 1.5}, {"saturation", 1.5},
		{"temperature", 0.5}, {"tint", -0.5}, {"fade_in_sec", 2.0}, {"fade_out_sec", 3.0},
	} {
		before := transformActionCount()
		transformResponse = doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), map[string]any{change.field: change.value})
		if transformResponse.StatusCode != http.StatusOK {
			t.Fatalf("real %s transform want 200 got %d", change.field, transformResponse.StatusCode)
		}
		decodeClips(transformResponse)
		if got := transformActionCount(); got != before+1 {
			t.Fatalf("real %s transform must add one action: before=%d after=%d", change.field, before, got)
		}
		clips, _ = st.ListClips(project.ID)
	}
	clips, _ = st.ListClips(project.ID)
	transformActionsBefore = transformActionCount()
	transformResponse = doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), transformBody(clips[0]))
	if transformResponse.StatusCode != http.StatusOK {
		t.Fatalf("no-op transform want 200 got %d", transformResponse.StatusCode)
	}
	decodeClips(transformResponse)
	if got := transformActionCount(); got != transformActionsBefore {
		t.Fatalf("no-op transform must not add action: before=%d after=%d", transformActionsBefore, got)
	}

	clips, _ = st.ListClips(project.ID)
	if r := post(fmt.Sprintf("/projects/%d/clips/split", project.ID), fmt.Sprintf(`{"clip_id":%d,"offset":150}`, clips[0].ID)); r.StatusCode != http.StatusOK {
		t.Fatalf("split want 200 got %d", r.StatusCode)
	}
	clips, _ = st.ListClips(project.ID)
	if len(clips) != 2 {
		t.Fatalf("split want 2 clips got %d", len(clips))
	}
	leftID, rightID := clips[0].ID, clips[1].ID
	transformActionsBeforePostSplitNoOp := transformActionCount()
	transformResponse = doJSON(http.MethodPatch, fmt.Sprintf("/projects/%d/clips/%d/transform", project.ID, clips[0].ID), transformBody(clips[0]))
	if transformResponse.StatusCode != http.StatusOK {
		t.Fatalf("post-split no-op transform want 200 got %d", transformResponse.StatusCode)
	}
	decodeClips(transformResponse)
	if got := transformActionCount(); got != transformActionsBeforePostSplitNoOp {
		t.Fatalf("post-split no-op transform must not add action: before=%d after=%d", transformActionsBeforePostSplitNoOp, got)
	}

	clips = decodeClips(submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", project.ID)), "undo", "noop-undo-after-split"))
	if len(clips) != 1 || clips[0].ID != leftID {
		t.Fatalf("undo after split must restore left clip %d, got %+v", leftID, clips)
	}
	clips = decodeClips(submitFreshHistory(t, client, apiURL(fmt.Sprintf("/projects/%d", project.ID)), "redo", "noop-redo-after-split"))
	if len(clips) != 2 || clips[0].ID != leftID || clips[1].ID != rightID {
		t.Fatalf("redo after split must restore clip IDs %d and %d, got %+v", leftID, rightID, clips)
	}
}
