package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/store"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	a := auth.New("admin", string(hash))
	srv := httptest.NewServer(New(Deps{Store: st, Auth: a, FPS: 30}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLoginThenCreateProject(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, _ := client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"x"}`))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", resp.StatusCode)
	}

	resp, _ = client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login want 200 got %d", resp.StatusCode)
	}
	u, _ := url.Parse(srv.URL)
	if len(jar.Cookies(u)) == 0 {
		t.Fatal("expected session cookie in jar")
	}

	resp, _ = client.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{"name":"My P"}`))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create want 201 got %d", resp.StatusCode)
	}

	resp, _ = client.Get(srv.URL + "/api/projects")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list want 200 got %d", resp.StatusCode)
	}
}

func TestEditingEndpointsRegistered(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	postB := func(url, body string) *http.Response {
		r, _ := client.Post(srv.URL+url, "application/json", strings.NewReader(body))
		return r
	}
	postB("/api/login", `{"username":"admin","password":"pw"}`)
	r := postB("/api/projects", `{"name":"P"}`)
	var p struct{ ID int64 }
	json.NewDecoder(r.Body).Decode(&p)
	// Split on non-existent clip — should return 400, not 404
	r = postB(fmt.Sprintf("/api/projects/%d/clips/split", p.ID), `{"clip_id":999,"offset":10}`)
	if r.StatusCode != 400 {
		t.Fatalf("split missing clip should return 400, got %d", r.StatusCode)
	}
}

func TestBrowseRejectsOutsideMediaRoots(t *testing.T) {
	srv := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	resp, _ := client.Get(srv.URL + "/api/browse?path=../../etc")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reject outside media_roots want 400 got %d", resp.StatusCode)
	}
}
