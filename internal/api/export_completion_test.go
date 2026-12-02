package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/diskstat"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestRegisteredExportRejectsAReplacedFile(t *testing.T) {
	if !confirmedCleanupSupported || physicalCleanupCount(t, t.TempDir(), 1) == 0 {
		t.Skip("requires safe ownership-based deletion")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires FFmpeg for distinct export fixtures")
	}
	fixtures := t.TempDir()
	video := func(color string) []byte {
		t.Helper()
		path := filepath.Join(fixtures, color+".mp4")
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=30:d=1", "-c:v", "libx264", "-threads:v", "1", path)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	original, replacement := video("red"), video("blue")
	for _, scenario := range []struct {
		name             string
		move, replace    bool
		olderReservation bool
	}{
		{name: "untouched"},
		{name: "moved and replaced", move: true, replace: true},
		{name: "overwritten in place", replace: true},
		{name: "older RC1 reservation without fingerprint", move: true, replace: true, olderReservation: true},
		{name: "older RC1 reservation still plays", olderReservation: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			s, srv, st := rc1MediaServer(t, Deps{DataDir: data})
			client := historyTestClient(t, srv)
			project, err := st.CreateProject("核对成片归属")
			if err != nil {
				t.Fatal(err)
			}
			record, err := st.CreateExport(project.ID, "", "{}", "running")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
				t.Fatal(err)
			}
			output, err := s.reserveExportOutput(record.ID, project.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer output.release(true)
			if _, err := output.file.Write(original); err != nil {
				t.Fatal(err)
			}
			receipt, err := output.completion(project.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := saveExportCompletion(output.parent, record.ID, receipt); err != nil {
				t.Fatal(err)
			}
			row, updated, err := registerExportCompletion(st, output.parent, record.ID, project.ID)
			if err != nil || !updated || row.Status != "done" {
				t.Fatalf("register export: %+v %t %v", row, updated, err)
			}
			playback := srv.URL + exportPlaybackURL(record.ID)
			if code, body := historyRequest(t, client, http.MethodGet, playback, ""); code != http.StatusOK || !bytes.Equal(body, original) {
				t.Fatalf("play registered red video: %d, got %d bytes", code, len(body))
			}
			if scenario.olderReservation {
				if _, err := st.Exec(`UPDATE exports SET output_fingerprint='' WHERE id=?`, row.ID); err != nil {
					t.Fatal(err)
				}
				if code, body := historyRequest(t, client, http.MethodGet, playback, ""); code != http.StatusOK || !bytes.Equal(body, original) {
					t.Fatalf("legacy export with a reservation remains playable: %d", code)
				}
			}
			file := filepath.Join(data, "export", output.name)
			archive := filepath.Join(data, "archived.mp4")
			wantIssue, playbackMessage := "file_changed", "已移走或更换"
			if scenario.move {
				if err := os.Rename(file, archive); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.replace {
				if err := os.WriteFile(file, replacement, 0o600); err != nil {
					t.Fatal(err)
				}
				if code, body := historyRequest(t, client, http.MethodGet, playback, ""); code != http.StatusForbidden || !strings.Contains(string(body), playbackMessage) {
					t.Errorf("history must refuse and explain the replacement: HTTP %d, got %d bytes", code, len(body))
				}
				list := fmt.Sprintf("%s/api/projects/%d/exports", srv.URL, project.ID)
				if code, body := historyRequest(t, client, http.MethodGet, list, ""); code != http.StatusOK || !strings.Contains(string(body), fmt.Sprintf(`"file_issue":%q`, wantIssue)) {
					t.Errorf("history must report the changed file: %d %s", code, body)
				}
			}
			endpoint := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
			code, body := historyRequest(t, client, http.MethodDelete, endpoint, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
			var reply struct{ Results []store.ExportDeletion }
			if code != http.StatusOK || json.Unmarshal(body, &reply) != nil || len(reply.Results) != 1 {
				t.Fatalf("confirm deletion: %d %s", code, body)
			}
			if !scenario.replace {
				if scenario.olderReservation {
					if result := reply.Results[0]; result.Outcome != "protected" || result.Reason != exportOwnershipUnverified || result.RelativePath != "" {
						t.Fatalf("a playable legacy export without a content digest must be preserved: %s", body)
					}
					if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, original) {
						t.Errorf("legacy file was removed or changed: %v", err)
					}
					return
				}
				if reply.Results[0].Outcome != "deleted" {
					t.Errorf("the registered file should still be deletable: %s", body)
				}
				return
			}
			if result := reply.Results[0]; result.Outcome != "protected" || result.Reason != wantIssue {
				t.Errorf("deletion must protect the replacement: %s", body)
			}
			if history, err := st.GetExport(row.ID); err != nil || history == nil || history.File != row.File {
				t.Errorf("history must keep the original record: %+v (%v)", history, err)
			}
			if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, replacement) {
				t.Errorf("replacement was removed or changed: %v", err)
			}
			if scenario.move {
				if got, err := os.ReadFile(archive); err != nil || !bytes.Equal(got, original) {
					t.Errorf("archived output was removed or changed: %v", err)
				}
			}
		})
	}
}

func TestExportDeletionRejectsAnEditBetweenFingerprintSamples(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires FFmpeg to make a middle-only edit")
	}
	data := canonicalTransferTempDir(t)
	if physicalCleanupCount(t, data, 1) == 0 {
		t.Skip("requires confirmed physical deletion")
	}
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data})
	project, err := st.CreateProject("原成片中间一秒改过声音")
	if err != nil {
		t.Fatal(err)
	}
	outputRow, err := st.CreateExport(project.ID, "", "{}", "running")
	if err != nil {
		t.Fatal(err)
	}
	original, edited := filepath.Join(data, "original.mov"), filepath.Join(data, "edited.mov")
	for _, out := range []string{original, edited} {
		args := []string{"-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=5",
			"-f", "lavfi", "-i", "sine=f=440:sample_rate=48000:d=5",
			"-c:v", "libx264", "-threads:v", "1", "-c:a", "pcm_s16le"}
		if out == edited {
			args = append(args, "-af", "volume=0:enable='between(t,2,3)'")
		}
		s3FFmpeg(t, append(args, out)...)
	}
	originalBytes, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	editedBytes, err := os.ReadFile(edited)
	if err != nil {
		t.Fatal(err)
	}
	head, err := media.QuickHash(original)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := media.QuickHash(edited); err != nil || got != head || bytes.Equal(originalBytes, editedBytes) {
		t.Fatalf("fixture must differ only outside the sampled ranges: %v", err)
	}
	if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := s.reserveExportOutput(outputRow.ID, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer out.release(true)
	if _, err := out.file.Write(originalBytes); err != nil {
		t.Fatal(err)
	}
	receipt, err := out.completion(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.completeExport(out, outputRow.ID, receipt); err != nil {
		t.Fatal(err)
	}
	row, err := st.GetExport(outputRow.ID)
	if err != nil || row.Status != "done" {
		t.Fatalf("register original: %+v (%v)", row, err)
	}
	client := historyTestClient(t, srv)
	if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+row.File, ""); code != http.StatusOK {
		t.Fatalf("untouched output should play, got %d", code)
	}
	resultPath := filepath.Join(data, "export", out.name)
	if err := os.WriteFile(resultPath, editedBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+row.File, ""); code != http.StatusForbidden {
		t.Errorf("editing the middle must invalidate the previous playback verification, got %d", code)
	}
	address := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
	code, body := historyRequest(t, client, http.MethodDelete, address, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
	if code != http.StatusOK || !strings.Contains(string(body), `"reason":"file_changed"`) || strings.Contains(string(body), `"relative_path"`) {
		t.Errorf("must preserve the altered output and retract any manual path: %d %s", code, body)
	}
	if got, err := os.ReadFile(resultPath); err != nil || !bytes.Equal(got, editedBytes) {
		t.Errorf("edited version was removed or overwritten: %v", err)
	}
	if _, err := st.Exec("UPDATE exports SET output_fingerprint=? WHERE id=?", head, row.ID); err != nil {
		t.Fatal(err)
	}
	code, body = historyRequest(t, client, http.MethodDelete, address, fmt.Sprintf(`{"confirm":true,"file":%q}`, row.File))
	if code != http.StatusOK || !strings.Contains(string(body), `"reason":"ownership_unverified"`) || strings.Contains(string(body), `"relative_path"`) {
		t.Errorf("a legacy quick digest cannot authorize deletion either: %d %s", code, body)
	}
}

func TestUnregisteredCompletedExportsProtectUserAudioEdits(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires FFmpeg")
	}
	data := canonicalTransferTempDir(t)
	if physicalCleanupCount(t, data, 1) == 0 {
		t.Skip("requires confirmed physical deletion")
	}
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data})
	p, err := st.CreateProject("修改未登记成片")
	if err != nil {
		t.Fatal(err)
	}
	editedPath := filepath.Join(data, "edited.mp4")
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			row, err := st.CreateExport(p.ID, "", "{}", "running")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(data, "export"), 0o700); err != nil {
				t.Fatal(err)
			}
			out, err := s.reserveExportOutput(row.ID, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer out.release(true)
			path := filepath.Join(data, "export", out.name)
			s3FFmpeg(t, "-y", "-f", "lavfi", "-i", "color=red:s=160x90:r=30:d=3", "-f", "lavfi", "-i", "sine=440:d=3",
				"-c:v", "libx264", "-threads:v", "1", "-c:a", "aac", path)
			receipt, err := out.completion(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if legacy {
				receipt.Fingerprint, _ = exportFingerprintDigests(receipt.Fingerprint)
			}
			if err := saveExportCompletion(out.parent, row.ID, receipt); err != nil {
				t.Fatal(err)
			}
			s3FFmpeg(t, "-y", "-i", path, "-c:v", "copy", "-af", "volume=0:enable='between(t,1,2)'", "-c:a", "aac", editedPath)
			edited, err := os.ReadFile(editedPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, edited, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := st.RecoverStaleStatus(); err != nil {
				t.Fatal(err)
			}
			client := historyTestClient(t, srv)
			listURL := fmt.Sprintf("%s/api/projects/%d/exports", srv.URL, p.ID)
			code, list := historyRequest(t, client, http.MethodGet, listURL, "")
			if code != http.StatusOK || strings.Contains(string(list), `"unregistered_file":true`) {
				t.Errorf("history must not offer cleanup for an edited movie: %d %s", code, list)
			}
			url := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
			code, body := historyRequest(t, client, http.MethodDelete, url, `{"confirm":true,"file":""}`)
			if code != http.StatusOK || !strings.Contains(string(body), `"reason":"file_changed"`) {
				t.Errorf("confirmation must protect the user revision: %d %s", code, body)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, edited) {
				t.Errorf("user revision was removed or changed: %v", err)
			}
			if kept, err := st.GetExport(row.ID); err != nil || kept == nil {
				t.Errorf("unregistered history row was lost: %+v (%v)", kept, err)
			}
		})
	}
}

func TestUnregisteredExportCanBeDeletedAfterRestoreOrDamage(t *testing.T) {
	if !confirmedCleanupSupported || physicalCleanupCount(t, t.TempDir(), 1) == 0 {
		t.Skip("requires safe ownership-based deletion")
	}
	for _, scenario := range []string{"restored", "damaged", "registration_deferred"} {
		t.Run(scenario, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			openStore := func(data string) *store.Store {
				t.Helper()
				st, err := store.Open(filepath.Join(data, "app.db"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = st.Close() })
				return st
			}
			st := openStore(data)
			project, err := st.CreateProject("未登记成片的归属")
			if err != nil {
				t.Fatal(err)
			}
			row, err := st.CreateExport(project.ID, "", "{}", "running")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
				t.Fatal(err)
			}
			s := &server{d: Deps{Store: st, DataDir: data}}
			output, err := s.reserveExportOutput(row.ID, project.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if output != nil {
					output.release(true)
				}
			}()
			if _, err := output.file.Write([]byte("completed output fixture before registration")); err != nil {
				t.Fatal(err)
			}
			name := output.name
			if scenario != "restored" {
				completion, err := output.completion(project.ID)
				if err != nil {
					t.Fatal(err)
				}
				if err := saveExportCompletion(output.parent, row.ID, completion); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "damaged" {
				if err := output.file.Truncate(3); err != nil {
					t.Fatal(err)
				}
			}
			output.release(true)
			output = nil
			if scenario == "restored" {
				if err := st.Close(); err != nil {
					t.Fatal(err)
				}
				restored := canonicalTransferTempDir(t)
				archive := filepath.Join(t.TempDir(), "backup.tar.gz")
				tar := func(args ...string) {
					t.Helper()
					args = append([]string{"--xattrs", "--xattrs-include=user.new_docket_cut.staging"}, args...)
					if out, err := exec.CommandContext(t.Context(), "tar", args...).CombinedOutput(); err != nil {
						t.Fatalf("archive export: %v %s", err, out)
					}
				}
				tar("-czf", archive, "-C", data, ".")
				tar("-xzf", archive, "-C", restored)
				data, st = restored, openStore(restored)
				s = &server{d: Deps{Store: st, DataDir: data}}
			}
			if _, _, err := st.RecoverStaleStatus(); err != nil {
				t.Fatal(err)
			}
			if scenario == "registration_deferred" {
				if _, err := st.Exec(`CREATE TRIGGER defer_export_registration BEFORE UPDATE OF status ON exports
					WHEN NEW.status='done' BEGIN SELECT RAISE(ABORT, 'synthetic database fault'); END`); err != nil {
					t.Fatal(err)
				}
			}
			target := exportDeleteTarget{ID: row.ID, File: ""}
			s.exportFileMu.Lock()
			result := s.deleteConfirmedExport(project.ID, target)
			s.exportFileMu.Unlock()
			file := filepath.Join(data, "export", name)
			if scenario == "registration_deferred" {
				if result.Outcome != "pending" {
					t.Errorf("temporary database failure made a recoverable output deletable: %+v", result)
				}
				if _, err := os.Stat(file); err != nil {
					t.Errorf("recoverable output was lost: %v", err)
				}
				return
			}
			if result.Outcome != "deleted" {
				t.Errorf("confirmed deletion of the owned unregistered output failed: %+v", result)
			}
			if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("unregistered export remained on disk: %v", err)
			}
		})
	}
}

func TestExportCompletionBeforeReceiptPublication(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is needed for the export regression")
	}
	data := canonicalTransferTempDir(t)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("成片凭据中断")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
		t.Fatal(err)
	}
	makeOutput := func() (*store.Export, *reservedExportOutput) {
		t.Helper()
		row, err := st.CreateExport(project.ID, "", "{}", "running")
		if err != nil {
			t.Fatal(err)
		}
		out, err := s.reserveExportOutput(row.ID, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		s3FFmpeg(t, "-y", "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1",
			"-c:v", "libx264", "-threads:v", "1", out.file.Name())
		return row, out
	}
	t.Run("凭据已写完但尚未发布", func(t *testing.T) {
		row, out := makeOutput()
		defer out.release(true)
		receipt, err := out.completion(project.ID)
		if err != nil {
			t.Fatal(err)
		}
		staged, err := json.Marshal(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if err := out.parent.WriteFile(fmt.Sprintf(".completing-%d.json", row.ID), staged, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := out.parent.Lstat(exportCompletionName(row.ID)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("official receipt exists before publication: %v", err)
		}
		if count, err := RecoverCompletedExports(st, data); count != 1 || err != nil {
			t.Fatalf("completed export was not registered after interrupted publication: %d (%v)", count, err)
		}
		if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+exportPlaybackURL(row.ID), ""); code != http.StatusOK {
			t.Errorf("recovered output is not playable: %d", code)
		}
	})
	t.Run("凭据仍为空", func(t *testing.T) {
		row, out := makeOutput()
		defer out.release(true)
		name := fmt.Sprintf(".completing-%d.json", row.ID)
		if err := out.parent.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+exportPlaybackURL(row.ID), ""); code != http.StatusForbidden {
			t.Errorf("unproved output became playable: %d", code)
		}
		exportDir := filepath.Join(data, "export")
		if code, body := historyRequest(t, client, http.MethodGet, srv.URL+"/api/browse?path="+url.QueryEscape(exportDir), ""); code != http.StatusOK || strings.Contains(string(body), out.name) {
			t.Errorf("browse exposed unregistered export: %d %s", code, body)
		}
		if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+"/api/preview-file?path="+url.QueryEscape(filepath.Join(exportDir, out.name)), ""); code != http.StatusForbidden {
			t.Errorf("preview exposed unregistered export: %d", code)
		}
		endpoint := fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID)
		code, body := historyRequest(t, client, http.MethodDelete, endpoint, `{"confirm":true,"file":""}`)
		var response struct{ Results []store.ExportDeletion }
		if code != http.StatusOK || json.Unmarshal(body, &response) != nil || len(response.Results) != 1 || response.Results[0].Outcome != "deleted" {
			t.Fatalf("unregistered owned output could not be explicitly removed: %d %s", code, body)
		}
		if _, err := out.parent.Lstat(out.name); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("owned output survived confirmed removal: %v", err)
		}
	})
	t.Run("同名文件归属未知", func(t *testing.T) {
		row, err := st.CreateExport(project.ID, "", "{}", "running")
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(data, "export", filepath.Base(exportPlaybackURL(row.ID)))
		s1Write(t, file, "independent user file")
		s1Write(t, filepath.Join(data, "export", exportCompletionName(row.ID)), "")
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		code, body := historyRequest(t, client, http.MethodDelete, fmt.Sprintf("%s/api/exports/%d", srv.URL, row.ID), `{"confirm":true,"file":""}`)
		if code != http.StatusOK || !strings.Contains(string(body), `"outcome":"protected"`) {
			t.Errorf("unowned file must be retained: %d %s", code, body)
		}
		assertStagingContents(t, file, "independent user file")
	})
}

func TestExportTerminalWriteCanBeRetried(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is needed for the export regression")
	}
	for _, terminal := range []string{"cancelled", "failed"} {
		t.Run(terminal, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			started := make(chan struct{})
			deps := Deps{DataDir: data, FFmpegBin: "ffmpeg", ProbeFn: func(context.Context, string, string) (media.Meta, error) {
				// Let the fixture reach the encoder, where the invalid video must fail.
				return media.Meta{Width: 160, Height: 90, Fps: 30, DurationSec: 1}, nil
			}}
			if terminal == "cancelled" {
				deps.RunExportFn = func(ctx context.Context, _, _ int64, _ []string, _ float64, _ chan struct{}) error {
					close(started)
					<-ctx.Done()
					return ctx.Err()
				}
			}
			s, srv, st := rc1MediaServer(t, deps)
			client := historyTestClient(t, srv)
			project, err := st.CreateProject("导出终态写入")
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(data, "invalid-video.mp4")
			s1Write(t, input, "unreadable video")
			src, err := st.CreateSource(project.ID, input)
			if err != nil {
				t.Fatal(err)
			}
			hasAudio := false
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Width: 160, Height: 90, Fps: 30, DurationSec: 1, HasAudio: &hasAudio, Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
				t.Fatal(err)
			}
			if _, err := st.Exec(`CREATE TRIGGER block_export_terminal BEFORE UPDATE OF status ON exports
				WHEN NEW.status IN ('failed','cancelled') BEGIN SELECT RAISE(ABORT, 'synthetic database write failure'); END`); err != nil {
				t.Fatal(err)
			}
			statusURL := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID)
			code, body := historyRequest(t, client, http.MethodPost, statusURL, `{"resolution":"480p"}`)
			var accepted expState
			if code != http.StatusAccepted || json.Unmarshal(body, &accepted) != nil || accepted.ExportID == 0 {
				t.Fatalf("start export: %d %s", code, body)
			}
			if terminal == "cancelled" {
				select {
				case <-started:
				case <-time.After(4 * time.Second):
					t.Fatal("exporter never ran")
				}
				code, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/api/exports/%d/cancel", srv.URL, accepted.ExportID), "")
				if code != http.StatusOK {
					t.Fatalf("cancel export: %d %s", code, body)
				}
			}
			if !s.WaitBackgroundTimeout(20 * time.Second) {
				t.Fatal("export worker did not exit")
			}
			if row, err := st.GetExport(accepted.ExportID); err != nil || row == nil || row.Status != "running" {
				t.Fatalf("terminal write should have been rejected: %+v (%v)", row, err)
			}
			if _, err := st.Exec(`DROP TRIGGER block_export_terminal`); err != nil {
				t.Fatal(err)
			}
			if terminal == "failed" {
				historyURL := fmt.Sprintf("%s/api/projects/%d/exports", srv.URL, project.ID)
				code, body := historyRequest(t, client, http.MethodGet, historyURL, "")
				var inventory struct{ Exports []store.Export }
				if code != http.StatusOK || json.Unmarshal(body, &inventory) != nil || len(inventory.Exports) != 1 ||
					inventory.Exports[0].Status != "failed" || inventory.Exports[0].RetryCount != 3 {
					t.Errorf("history did not recover the exhausted encode failure: %d %s", code, body)
				}
			}
			code, body = historyRequest(t, client, http.MethodGet, statusURL, "")
			var after expState
			if code != http.StatusOK || json.Unmarshal(body, &after) != nil || after.Status != terminal || after.ExportID != accepted.ExportID {
				t.Errorf("terminal state remained stuck after database recovered: %d %s", code, body)
			}
			if row, err := st.GetExport(accepted.ExportID); err != nil || row == nil || row.Status != terminal || row.File != "" || row.FinishedAt == "" {
				t.Errorf("terminal result was not persisted: %+v (%v)", row, err)
			}
		})
	}
}

func TestCompletedExportWaitsForDatabaseAndRegistersAgain(t *testing.T) {
	t.Run("while-running", func(t *testing.T) { testExportRegistrationAfterFailure(t, false) })
	t.Run("after-interruption", func(t *testing.T) { testExportRegistrationAfterFailure(t, true) })
}

func testExportRegistrationAfterFailure(t *testing.T, recoverOnStartup bool) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for the export regression: %v", bin, err)
		}
	}
	data := canonicalTransferTempDir(t)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	client := historyTestClient(t, srv)
	p, err := st.CreateProject("成片登记恢复")
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(data, "source.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=2", "-f", "lavfi", "-i", "sine=f=440:d=2",
		"-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", input)
	src, err := st.CreateSource(p.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	hasAudio := true
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Width: 160, Height: 90, Fps: 30, DurationSec: 2, HasAudio: &hasAudio, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Exec(`CREATE TRIGGER block_export_finish BEFORE UPDATE OF status ON exports
		WHEN NEW.status='done' BEGIN SELECT RAISE(ABORT, 'synthetic database write failure'); END`); err != nil {
		t.Fatal(err)
	}
	endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
	code, body := historyRequest(t, client, http.MethodPost, endpoint, `{"resolution":"480p","vcodec":"libx264"}`)
	var accepted expState
	if code != http.StatusAccepted || json.Unmarshal(body, &accepted) != nil || accepted.ExportID == 0 {
		t.Fatalf("start export: %d %s", code, body)
	}
	if !s.WaitBackgroundTimeout(20 * time.Second) {
		t.Fatal("export render did not exit")
	}
	file := exportPlaybackURL(accepted.ExportID)
	output := filepath.Join(data, "export", filepath.Base(file))
	meta, err := media.Probe(t.Context(), "ffprobe", output)
	if err != nil || meta.FrameCount != 30 || !meta.HasAudio || s3RMS(t, output, "0", "0.8") < 500 {
		t.Fatalf("complete video and sound must survive the database fault: %+v (%v)", meta, err)
	}
	code, body = historyRequest(t, client, http.MethodGet, endpoint, "")
	var before expState
	if code != http.StatusOK || json.Unmarshal(body, &before) != nil || before.Status == "done" || before.File != "" {
		t.Errorf("status advertised an unregistered file: %d %s", code, body)
	}
	if code, _ := historyRequest(t, client, http.MethodGet, srv.URL+file, ""); code != http.StatusForbidden {
		t.Errorf("playback exposed a file before the database committed: %d", code)
	}
	if recoverOnStartup {
		if n, err := RecoverCompletedExports(st, data); err == nil || n != 0 {
			t.Fatalf("startup while writes are blocked: %d (%v)", n, err)
		}
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		if s.shouldDeleteCleanupFile(diskstat.CategoryExport, output) {
			t.Fatal("manual cleanup would remove a completed file whose registration needs retry")
		}
	}
	if _, err := st.Exec(`DROP TRIGGER block_export_finish`); err != nil {
		t.Fatal(err)
	}
	if recoverOnStartup {
		partial, err := st.CreateExport(p.ID, "", "{}", "running")
		if err != nil {
			t.Fatal(err)
		}
		partialPath := filepath.Join(data, "export", filepath.Base(exportPlaybackURL(partial.ID)))
		s1Write(t, partialPath, "never completed")
		if n, err := RecoverCompletedExports(st, data); err != nil || n != 1 {
			t.Fatalf("startup must register exactly the proved complete export: %d (%v)", n, err)
		}
		if _, _, err := st.RecoverStaleStatus(); err != nil {
			t.Fatal(err)
		}
		if other, err := st.GetExport(partial.ID); err != nil || other == nil || other.Status != "failed" || other.File != "" {
			t.Errorf("unproved partial export was registered: %+v (%v)", other, err)
		}
		if _, err := os.Stat(partialPath); err != nil {
			t.Errorf("startup must not remove an unproved file: %v", err)
		}
		s.mu.Lock()
		s.exports[p.ID] = nil // startup has no cached status
		s.mu.Unlock()
		_, body := historyRequest(t, client, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/exports", srv.URL, p.ID), "")
		var inventory struct{ Exports []store.Export }
		if err := json.Unmarshal(body, &inventory); err != nil || len(inventory.Exports) != 2 || inventory.Exports[1].Status != "done" {
			t.Errorf("recovered export absent from history: %s", body)
		}
	} else {
		code, body = historyRequest(t, client, http.MethodGet, endpoint, "")
		var after expState
		if code != http.StatusOK || json.Unmarshal(body, &after) != nil || after.Status != "done" || after.File != file {
			t.Errorf("status failed to register the completed export after recovery: %d %s", code, body)
		}
	}
	row, err := st.GetExport(accepted.ExportID)
	if err != nil || row == nil || row.Status != "done" || row.File != file {
		t.Errorf("database did not retain the recovered export: %+v (%v)", row, err)
	}
	if code, payload := historyRequest(t, client, http.MethodGet, srv.URL+file, ""); code != http.StatusOK || len(payload) == 0 {
		t.Errorf("registered export is not playable: %d (%d bytes)", code, len(payload))
	}
}
