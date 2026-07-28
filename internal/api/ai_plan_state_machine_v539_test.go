package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"

	"videoeditor/internal/store"
)

func TestRejectAIPlanTerminalStatusReturnsDatabaseState(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	post := func(path string) *http.Response {
		resp, err := client.Post(apiURL(path), "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}
	loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	loginResp.Body.Close()
	var project struct{ ID int64 }
	projectResp, err := client.Post(apiURL("/projects"), "application/json", strings.NewReader(`{"name":"终态拒绝"}`))
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	projectResp.Body.Close()

	for _, status := range []string{"applied", "failed", "generating"} {
		t.Run(status, func(t *testing.T) {
			planID, err := st.CreateAIPlanWithStatus(project.ID, `{"version":"1","items":[]}`, status)
			if err != nil {
				t.Fatalf("create %s plan: %v", status, err)
			}
			resp := post(fmt.Sprintf("/projects/%d/ai-plans/%d/reject", project.ID, planID))
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusConflict {
				t.Fatalf("reject %s plan want 409 got %d", status, resp.StatusCode)
			}
			var body struct {
				Status string `json:"status"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode reject response: %v", err)
			}
			if body.Status != status {
				t.Fatalf("reject %s response status want database state %q got %q", status, status, body.Status)
			}
			plan, err := st.GetAIPlan(planID)
			if err != nil {
				t.Fatalf("get %s plan: %v", status, err)
			}
			if plan.Status != status {
				t.Fatalf("reject must not mutate %s plan, database status=%q", status, plan.Status)
			}
		})
	}
}

func TestApplyRejectConcurrentStateInvariant(t *testing.T) {
	srv, st := testServerWithStore(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(path string) string { return srv.URL + "/api" + path }
	loginResp, err := client.Post(apiURL("/login"), "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	loginResp.Body.Close()

	for round := 1; round <= 20; round++ {
		var project struct{ ID int64 }
		projectResp, err := client.Post(apiURL("/projects"), "application/json",
			strings.NewReader(fmt.Sprintf(`{"name":"状态机-%d"}`, round)))
		if err != nil {
			t.Fatalf("round %d create project: %v", round, err)
		}
		if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
			projectResp.Body.Close()
			t.Fatalf("round %d decode project: %v", round, err)
		}
		projectResp.Body.Close()
		source, err := st.CreateSource(project.ID, fmt.Sprintf("/fake/state-machine-%d.mp4", round))
		if err != nil {
			t.Fatalf("round %d create source: %v", round, err)
		}
		if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{
			Fps: 30, DurationSec: 10, Codec: "h264", Width: 1920, Height: 1080, Status: "ready",
		}); err != nil {
			t.Fatalf("round %d update source: %v", round, err)
		}
		appendResp, err := client.Post(
			apiURL(fmt.Sprintf("/projects/%d/clips", project.ID)),
			"application/json",
			strings.NewReader(fmt.Sprintf(`{"source_id":%d}`, source.ID)),
		)
		if err != nil {
			t.Fatalf("round %d append clip: %v", round, err)
		}
		if appendResp.StatusCode != http.StatusCreated {
			appendResp.Body.Close()
			t.Fatalf("round %d append clip status=%d", round, appendResp.StatusCode)
		}
		appendResp.Body.Close()
		clips, err := st.ListClips(project.ID)
		if err != nil || len(clips) != 1 {
			t.Fatalf("round %d list initial clips: count=%d err=%v", round, len(clips), err)
		}
		planJSON := fmt.Sprintf(
			`{"version":"1","items":[{"action":"transform","clip_id":%d,"fields":{"scale":1.5}}]}`,
			clips[0].ID,
		)
		planID, err := st.CreateAIPlan(project.ID, planJSON)
		if err != nil {
			t.Fatalf("round %d create plan: %v", round, err)
		}

		start := make(chan struct{})
		statuses := make(chan int, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		for _, action := range []string{"apply", "reject"} {
			action := action
			go func() {
				ready.Done()
				<-start
				resp, postErr := client.Post(
					apiURL(fmt.Sprintf("/projects/%d/ai-plans/%d/%s", project.ID, planID, action)),
					"application/json",
					strings.NewReader(`{}`),
				)
				if postErr != nil {
					statuses <- 0
					return
				}
				resp.Body.Close()
				statuses <- resp.StatusCode
			}()
		}
		ready.Wait()
		close(start)
		for range 2 {
			if status := <-statuses; status == 0 {
				t.Fatalf("round %d concurrent request failed", round)
			}
		}

		plan, err := st.GetAIPlan(planID)
		if err != nil {
			t.Fatalf("round %d get plan: %v", round, err)
		}
		finalClips, err := st.ListClips(project.ID)
		if err != nil || len(finalClips) != 1 {
			t.Fatalf("round %d final clips: count=%d err=%v", round, len(finalClips), err)
		}
		switch plan.Status {
		case "applied":
			if finalClips[0].Scale != 1.5 {
				t.Fatalf("round %d applied plan must change clip scale, got %v", round, finalClips[0].Scale)
			}
		case "rejected":
			if finalClips[0].Scale != 1 {
				t.Fatalf("round %d rejected plan must keep clip scale, got %v", round, finalClips[0].Scale)
			}
		default:
			t.Fatalf("round %d unexpected final status %q", round, plan.Status)
		}
	}
}
