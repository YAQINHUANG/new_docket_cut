package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestLegacyExportWithColonCanPlayAndRename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("legacy Unix filename")
	}
	data := canonicalTransferTempDir(t)
	_, srv, st := rc1MediaServer(t, Deps{DataDir: data})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("旧版成片")
	if err != nil {
		t.Fatal(err)
	}
	filename := "演出 12:30.mp4"
	file := filepath.Join(data, "export", filename)
	s1Write(t, file, "legacy video")
	row, err := st.CreateExport(project.ID, "/files/export/"+filename, "{}", "done")
	if err != nil {
		t.Fatal(err)
	}
	url := srv.URL + exportPlaybackURL(row.ID)
	if code, body := historyRequest(t, client, http.MethodGet, url, ""); code != http.StatusOK || string(body) != "legacy video" {
		t.Errorf("legacy playback: %d %s", code, body)
	}
	rename := fmt.Sprintf("%s/api/exports/%d/rename", srv.URL, row.ID)
	if code, body := historyRequest(t, client, http.MethodPut, rename, `{"name":"午间演出"}`); code != http.StatusOK {
		t.Errorf("rename legacy export: %d %s", code, body)
	}
	if result, err := st.GetExport(row.ID); err != nil || result == nil || result.File != row.File || result.DisplayName != "午间演出.mp4" {
		t.Errorf("rename did not preserve the original storage name: %+v (%v)", result, err)
	}
	deleteURL := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
	code, body := historyRequest(t, client, http.MethodDelete, deleteURL, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
	var deletion struct{ Results []store.ExportDeletion }
	if code != http.StatusOK || json.Unmarshal(body, &deletion) != nil || len(deletion.Results) != 1 ||
		deletion.Results[0].Outcome != "protected" || deletion.Results[0].Reason != "ownership_unverified" {
		t.Errorf("legacy file without recorded ownership must be kept: %d %s", code, body)
	}
	assertStagingContents(t, file, "legacy video")
}

func TestExportRenameKeepsStablePlaybackAndSeparateFiles(t *testing.T) {
	root := canonicalTransferTempDir(t)
	_, httpServer, st := rc1MediaServer(t, Deps{DataDir: root})
	client := historyTestClient(t, httpServer)
	project, err := st.CreateProject("成片名称")
	if err != nil {
		t.Fatal(err)
	}
	makeExport := func(physicalURL, contents string) *store.Export {
		t.Helper()
		row, err := st.CreateExport(project.ID, physicalURL, "{}", "done")
		if err != nil {
			t.Fatal(err)
		}
		s1Write(t, filepath.Join(root, "export", filepath.Base(physicalURL)), contents)
		return row
	}
	first := makeExport("/files/export/1.mp4", "first video")
	second := makeExport("/files/export/2.mp4", "second video")
	legacy := makeExport("/files/export/旧影片.mp4", "legacy video")
	readFull := func(path, want string) {
		t.Helper()
		if code, body := historyRequest(t, client, http.MethodGet, httpServer.URL+path, ""); code != http.StatusOK || string(body) != want {
			t.Errorf("playback %s: %d %s, want %q", path, code, body, want)
		}
	}

	for _, row := range []*store.Export{first, second} {
		renameURL := fmt.Sprintf("%s/api/exports/%d/rename", httpServer.URL, row.ID)
		// 同一个显示名称可用于不同的成片，各自的文件与播放地址应保持独立。
		code, body := historyRequest(t, client, http.MethodPut, renameURL, `{"name":"海边日落"}`)
		var receipt struct {
			File        string `json:"file"`
			DisplayName string `json:"display_name"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &receipt) != nil || receipt.File != row.File || receipt.DisplayName != "海边日落.mp4" {
			t.Errorf("rename %d: %d %s, want original playback URL and new display name", row.ID, code, body)
		}
		if code, body := historyRequest(t, client, http.MethodPut, renameURL, `{"name":"../other"}`); code != http.StatusBadRequest {
			t.Errorf("invalid name: %d %s", code, body)
		}
	}
	readFull(first.File, "first video")
	readFull(second.File, "second video")
	if _, err := os.Stat(filepath.Join(root, "export", "海边日落.mp4")); !os.IsNotExist(err) {
		t.Errorf("显示名称不应产生新的磁盘路径: %v", err)
	}
	legacyPlayback := fmt.Sprintf("/files/export/%d.mp4", legacy.ID)
	readFull(legacyPlayback, "legacy video")
	code, body := historyRequest(t, client, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/export", httpServer.URL, project.ID), "")
	var latest expState
	if code != http.StatusOK || json.Unmarshal(body, &latest) != nil || latest.File != legacyPlayback {
		t.Errorf("latest export playback after restart: %d %s", code, body)
	}
	request, err := http.NewRequest(http.MethodGet, httpServer.URL+legacyPlayback, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Range", "bytes=0-5")
	resp, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, err := io.ReadAll(resp.Body); err != nil || resp.StatusCode != http.StatusPartialContent || string(body) != "legacy" {
		t.Errorf("legacy range playback got %d %q (%v)", resp.StatusCode, body, err)
	}
	if code, _ := historyRequest(t, &http.Client{}, http.MethodGet, httpServer.URL+legacyPlayback, ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous playback got %d, want 401", code)
	}

	code, body = historyRequest(t, client, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/exports", httpServer.URL, project.ID), "")
	var inventory struct {
		Exports []struct {
			File        string `json:"file"`
			DisplayName string `json:"display_name"`
		} `json:"exports"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &inventory) != nil || len(inventory.Exports) != 3 {
		t.Fatalf("read export history: %d %s", code, body)
	}
	for i, physical := range []string{second.File, first.File} {
		row := inventory.Exports[i+1]
		if row.File != physical || row.DisplayName != "海边日落.mp4" {
			t.Errorf("history display name and physical receipt mismatch: %+v", row)
		}
	}
}

func TestNewExportProtectsLegacyNumericFilename(t *testing.T) {
	for _, legacyRecord := range []bool{false, true} {
		name := "unregistered-file"
		if legacyRecord {
			name = "legacy-rename"
		}
		t.Run(name, func(t *testing.T) {
			root := canonicalTransferTempDir(t)
			s, httpServer, st := rc1MediaServer(t, Deps{
				DataDir: root, MediaRoots: []string{root},
				ProbeFn: func(context.Context, string, string) (media.Meta, error) {
					return media.Meta{Width: 160, Height: 90, Fps: 30, DurationSec: 1}, nil
				},
				RunExportFn: func(_ context.Context, _, _ int64, args []string, _ float64, _ chan struct{}) error {
					return os.WriteFile(args[len(args)-3], []byte("another video"), 0o600)
				},
			})
			client := historyTestClient(t, httpServer)
			project, err := st.CreateProject("旧版数字成片名称")
			if err != nil {
				t.Fatal(err)
			}
			if legacyRecord {
				if _, err := st.CreateExport(project.ID, "/files/export/2.mp4", "{}", "done"); err != nil {
					t.Fatal(err)
				}
			}
			id := 1
			if legacyRecord {
				id = 2
			}
			file := filepath.Join(root, "export", fmt.Sprintf("%d.mp4", id))
			s1Write(t, file, "existing video")
			input := filepath.Join(root, "input.mp4")
			s1Write(t, input, "synthetic source")
			src, err := st.CreateSource(project.ID, input)
			if err != nil {
				t.Fatal(err)
			}
			audio := false
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 160, Height: 90, Fps: 30, DurationSec: 1, HasAudio: &audio}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			code, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/api/projects/%d/export", httpServer.URL, project.ID), `{}`)
			if !s.WaitBackgroundTimeout(5 * time.Second) {
				t.Fatal("export did not finish")
			}
			if code != http.StatusConflict {
				t.Errorf("output conflict should refuse export: %d %s", code, body)
			}
			assertStagingContents(t, file, "existing video")
			if record, err := st.GetExport(int64(id)); err != nil || record == nil || record.Status != "failed" || record.File != "" {
				t.Errorf("conflicting output should not be published: %+v (%v)", record, err)
			}
		})
	}
}
