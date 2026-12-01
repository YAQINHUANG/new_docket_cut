package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"videoeditor/internal/config"
)

func checkConfiguredHealth(configPath string) bool {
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
		json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&status) == nil && status.OK
}
