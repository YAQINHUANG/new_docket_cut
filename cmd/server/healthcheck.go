package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"videoeditor/internal/config"
)

const (
	runtimeConfigPath    = "/run/docket-cut/config.yaml"
	healthInstancePath   = "/run/docket-cut/health-instance"
	healthInstanceEnv    = "DOCKET_HEALTH_INSTANCE"
	healthInstanceHeader = "X-Docket-Instance"
)

func checkConfiguredHealth(configPath string) bool {
	expected := os.Getenv(healthInstanceEnv)
	if configPath == runtimeConfigPath {
		raw, err := os.ReadFile(healthInstancePath)
		expected = strings.TrimSpace(string(raw))
		if err != nil || expected == "" {
			return false
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return false
	}
	host, port, err := net.SplitHostPort(cfg.Server.Addr)
	if err != nil {
		return false
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	endpoint := url.URL{Scheme: "http", Host: net.JoinHostPort(host, port), Path: "/health"}
	client := http.Client{
		Transport:     &http.Transport{},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       2 * time.Second,
	}
	response, err := client.Get(endpoint.String())
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var status struct{ OK bool }
	return response.StatusCode == http.StatusOK &&
		(expected == "" || response.Header.Get(healthInstanceHeader) == expected) &&
		json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&status) == nil && status.OK
}
