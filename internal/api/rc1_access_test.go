package api

import (
	"encoding/json"
	"fmt"
	"io"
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

func TestPreviewNetworkSampleRequiresLoginAndBypassesCache(t *testing.T) {
	srv, _ := historyTestServer(t)
	endpoint := srv.URL + "/api/preview-network-sample"
	status, _ := historyRequest(t, srv.Client(), http.MethodGet, endpoint, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous speed sample status %d", status)
	}
	client := historyTestClient(t, srv)
	res, err := client.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || len(body) != 512*1024 ||
		!strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("speed sample status=%d bytes=%d cache=%q (%v)", res.StatusCode, len(body), res.Header.Get("Cache-Control"), err)
	}
}

func TestProjectTakeoverMakesOtherDeviceReadOnly(t *testing.T) {
	srv, st := historyTestServer(t)
	project, err := st.CreateProject("接管前")
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	first := historyTestClient(t, srv)
	second := historyTestClient(t, srv)
	for _, check := range []struct {
		label  string
		client *http.Client
		method string
		path   string
		body   string
		want   int
	}{
		{"第一台设备取得编辑权", first, http.MethodPost, "/open", "", 200},
		{"第二台设备能查看", second, http.MethodGet, "/clips", "", 200},
		{"第二台设备为只读", second, http.MethodPut, "/rename", `{"name":"越权修改"}`, 409},
		{"第二台设备主动接管", second, http.MethodPost, "/open?force=true", "", 200},
		{"第一台设备看到接管结果", first, http.MethodPost, "/open", "", 409},
		{"第一台设备仍能查看", first, http.MethodGet, "/clips", "", 200},
		{"第一台设备为只读", first, http.MethodPut, "/rename", `{"name":"旧设备修改"}`, 409},
		{"关闭第一台设备不影响新设备", first, http.MethodPost, "/close", "", 200},
		{"第二台设备能修改", second, http.MethodPut, "/rename", `{"name":"接管后"}`, 200},
	} {
		status, result := historyRequest(t, check.client, check.method, base+check.path, check.body)
		if status != check.want {
			t.Fatalf("%s: got %d, want %d (%s)", check.label, status, check.want, result)
		}
	}
	current, err := st.GetProject(project.ID)
	if err != nil || current.Name != "接管后" {
		t.Fatalf("unexpected project after takeover: %+v (%v)", current, err)
	}
}
