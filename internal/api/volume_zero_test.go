package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"videoeditor/internal/store"
)

func TestVolumeZeroSurvivesEditingAndCopy(t *testing.T) {
	env := newAIPlanSpeedTestEnv(t, nil, 1)
	t.Cleanup(func() { _ = env.store.Close() })
	request := func(method, path, body string) []byte {
		t.Helper()
		req, err := http.NewRequest(method, path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, data)
		}
		return data
	}
	check := func(pid int64, want float64, count int) {
		t.Helper()
		data := request("GET", fmt.Sprintf("%s/api/projects/%d/clips", env.server.URL, pid), "")
		var response struct {
			Clips []store.Clip `json:"clips"`
		}
		if err := json.Unmarshal(data, &response); err != nil {
			t.Fatalf("GET片段: %s: %v", data, err)
		}
		clips := response.Clips
		if len(clips) != count {
			t.Fatalf("片段数量: got=%d want=%d", len(clips), count)
		}
		for _, c := range clips {
			if c.Volume != want || c.Muted {
				t.Fatalf("音量被改变: %+v want=%v", c, want)
			}
		}
	}
	base := fmt.Sprintf("%s/api/projects/%d", env.server.URL, env.projectID)
	check(env.projectID, 1, 1)
	state := readHistoryHTTP(t, env.client, base+"/clips")
	status, data := writeAtEpoch(t, env.client, http.MethodPatch, fmt.Sprintf("%s/clips/%d/volume", base, env.clipID), `{"volume":0,"muted":false}`, state.Epoch)
	if status < 200 || status >= 300 {
		t.Fatalf("保存零音量: %d %s", status, data)
	}
	var updated struct {
		Clips []store.Clip `json:"clips"`
	}
	if err := json.Unmarshal(data, &updated); err != nil {
		t.Fatal(err)
	}
	if len(updated.Clips) != 1 || updated.Clips[0].Volume != 0 {
		t.Fatalf("PATCH返回丢失显式零音量: %s", data)
	}
	check(env.projectID, 0, 1)
	submitFreshHistory(t, env.client, base, "undo", "volume-zero-save-undo").Body.Close()
	check(env.projectID, 1, 1)
	submitFreshHistory(t, env.client, base, "redo", "volume-zero-save-redo").Body.Close()
	check(env.projectID, 0, 1)
	state = readHistoryHTTP(t, env.client, base+"/clips")
	status, data = writeAtEpoch(t, env.client, http.MethodPost, base+"/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":150}`, env.clipID), state.Epoch)
	if status < 200 || status >= 300 {
		t.Fatalf("重做后分割: %d %s", status, data)
	}
	check(env.projectID, 0, 2)
	submitFreshHistory(t, env.client, base, "undo", "volume-zero-split-undo").Body.Close()
	check(env.projectID, 0, 1)
	submitFreshHistory(t, env.client, base, "redo", "volume-zero-split-redo").Body.Close()
	check(env.projectID, 0, 2)
	copyData := request("POST", base+"/duplicate", "{}")
	var copied struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(copyData, &copied); err != nil {
		t.Fatal(err)
	}
	if copied.ID == 0 {
		t.Fatalf("复制响应: %s", copyData)
	}
	check(copied.ID, 0, 2)
}
