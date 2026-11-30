package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProjectConflictRedactsSession(t *testing.T) {
	srv, st := historyTestServer(t)
	project, err := st.CreateProject("两台设备")
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d/open", srv.URL, project.ID)
	first := historyTestClient(t, srv)
	second := historyTestClient(t, srv)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cookies := first.Jar.Cookies(u)
	if len(cookies) != 1 || cookies[0].Value == "" {
		t.Fatal("expected a signed-in first device")
	}
	status, _ := historyRequest(t, first, http.MethodPost, base, "")
	if status != http.StatusOK {
		t.Fatalf("first device open: %d", status)
	}
	status, data := historyRequest(t, second, http.MethodPost, base, "")
	if status != http.StatusConflict || strings.Contains(string(data), cookies[0].Value) {
		t.Fatalf("expected 409 without the other device's credential, got status %d, credential exposed: %v",
			status, strings.Contains(string(data), cookies[0].Value))
	}
	var conflict struct {
		Holder    string    `json:"holder"`
		StartedAt time.Time `json:"started_at"`
	}
	if err := json.Unmarshal(data, &conflict); err != nil || conflict.Holder != "另一台设备" || conflict.StartedAt.IsZero() {
		t.Fatalf("missing user-facing occupancy information (%v)", err)
	}
}
