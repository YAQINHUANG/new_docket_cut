package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServiceWorkerRevalidationUsesContent(t *testing.T) {
	dist := t.TempDir()
	workerPath := filepath.Join(dist, "sw.js")
	mux := http.NewServeMux()
	registerWebAssets(mux, dist)

	install := func(script string, modified time.Time) {
		t.Helper()
		if err := os.WriteFile(workerPath, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(workerPath, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	request := func(method, etag, modifiedSince string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/sw.js", nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if modifiedSince != "" {
			req.Header.Set("If-Modified-Since", modifiedSince)
		}
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		return recorder
	}

	const oldScript = "self.addEventListener('install', () => console.log('old'));"
	const newScript = "self.addEventListener('install', () => console.log('new'));"
	oldTime := time.Date(2026, 11, 29, 15, 26, 11, 0, time.UTC)
	oldModified := oldTime.Format(http.TimeFormat)
	oldETag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(oldScript)))
	newETag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(newScript)))
	install(oldScript, oldTime)
	if got := request(http.MethodGet, "", ""); got.Code != http.StatusOK || got.Header().Get("ETag") != oldETag {
		t.Errorf("baseline: status %d, ETag %q", got.Code, got.Header().Get("ETag"))
	}
	install(newScript, oldTime.Add(-5*time.Minute))

	for _, tc := range []struct {
		name, method, etag, modifiedSince string
		status                            int
		body                              string
	}{
		{"old timestamp only", http.MethodGet, "", oldModified, http.StatusOK, newScript},
		{"old ETag and timestamp", http.MethodGet, oldETag, oldModified, http.StatusOK, newScript},
		{"current ETag and old timestamp", http.MethodGet, newETag, oldModified, http.StatusNotModified, ""},
		{"head", http.MethodHead, "", oldModified, http.StatusOK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := request(tc.method, tc.etag, tc.modifiedSince)
			if got.Code != tc.status || got.Body.String() != tc.body {
				t.Errorf("response: status %d, body %q; want %d, %q", got.Code, got.Body, tc.status, tc.body)
			}
			if got.Header().Get("ETag") != newETag || got.Header().Get("Cache-Control") != "no-cache" || got.Header().Get("Last-Modified") != "" {
				t.Errorf("unexpected cache headers: %v", got.Header())
			}
		})
	}
}
