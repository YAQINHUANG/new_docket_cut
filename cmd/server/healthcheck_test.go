package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHealthCheckUsesConfiguredListener(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	configure := func(addr string) {
		t.Helper()
		cfg := fmt.Sprintf("server:\n  addr: %q\n  data_dir: ./data\nauth:\n  username: test\n  password_hash: %q\n", addr, hash)
		if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Errorf("probe requested %q", r.URL.Path)
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	address := strings.TrimPrefix(server.URL, "http://")
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"127.0.0.1", "0.0.0.0", ""} {
		configure(net.JoinHostPort(host, port))
		if !checkConfiguredHealth(path) {
			t.Errorf("healthy app on its configured custom port was rejected for host %q", host)
		}
	}
	server.Close()
	configure(address)
	if checkConfiguredHealth(path) {
		t.Fatal("an exited app must not pass the readiness check")
	}
}

func TestHealthCheckRejectsOtherRunningInstance(t *testing.T) {
	t.Setenv("DOCKET_HEALTH_INSTANCE", "this-start")
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		header string
		want   bool
	}{
		{"", false},
		{"another-start", false},
		{"this-start", true},
	} {
		t.Run(fixture.header, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if fixture.header != "" {
					w.Header().Set("X-Docket-Instance", fixture.header)
				}
				fmt.Fprint(w, `{"ok":true}`)
			}))
			defer server.Close()
			addr := strings.TrimPrefix(server.URL, "http://")
			path := filepath.Join(t.TempDir(), "config.yaml")
			cfg := fmt.Sprintf("server:\n  addr: %q\n  data_dir: ./data\nauth:\n  username: test\n  password_hash: %q\n", addr, hash)
			if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := checkConfiguredHealth(path); got != fixture.want {
				t.Errorf("ready=%t from instance %q, want %t", got, fixture.header, fixture.want)
			}
		})
	}
}
