package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/store"
)

func confirmedOrphanPayload(path string) string {
	return fmt.Sprintf(`{"confirm":true,"path":%s}`, strconv.Quote(path))
}

type confirmedDeletionRequest func(string, string, ...int64) (int, []byte)

func requireCleanupJSON[T any](t *testing.T, request confirmedDeletionRequest, path, payload string) T {
	t.Helper()
	code, body := request(path, payload)
	var result T
	if err := json.Unmarshal(body, &result); code != 200 || err != nil {
		t.Fatalf("%s: %d %s (%v)", path, code, body, err)
	}
	return result
}

func checkFixtureBytes(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%q: got %q %v, want %q", path, data, err, want)
	}
}

func markExportFixtureVerified(t *testing.T, st *store.Store, data string, row *store.Export) {
	t.Helper()
	root, err := openExportRoot(data)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name := filepath.Base(row.File)
	info, err := root.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	recordStagingOwnerAt(root, name, exportOutputKind(row.ProjectID), name, info)
	file, info, err := openRegularFileInRoot(root, name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	digest, err := fingerprintCompletedOutput(file, info)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Exec("UPDATE exports SET output_fingerprint=? WHERE id=?", digest, row.ID); err != nil {
		t.Fatal(err)
	}
}

func TestS3ExportDeletionReceipts(t *testing.T) {
	testRoot := t
	data, other := canonicalTransferTempDir(t), canonicalTransferTempDir(t)
	if !confirmedCleanupSupported || physicalCleanupCount(t, data, 1) != 1 {
		t.Skip("identity-bound physical cleanup unavailable")
	}
	dbPath := filepath.Join(t.TempDir(), "s3.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s, request := s1StorageServer(t, st, data, other)
	p, err := st.CreateProject("synthetic export receipts")
	if err != nil {
		t.Fatal(err)
	}
	material := filepath.Join(data, "uploads", "fixture.mp4")
	s1Write(t, material, "original material")
	if _, err := st.CreateSource(p.ID, material); err != nil {
		t.Fatal(err)
	}

	add := func(name, status string, present bool) exportDeleteTarget {
		t.Helper()
		file := "/files/export/" + name
		if present {
			s1Write(t, filepath.Join(data, "export", name), name)
		}
		row, err := st.CreateExport(p.ID, file, "{}", status)
		if err != nil {
			t.Fatal(err)
		}
		if present && status == "done" {
			markExportFixtureVerified(t, st, data, row)
		}
		return exportDeleteTarget{ID: row.ID, File: file}
	}
	good := add("good.mp4", "done", true)
	shared := add("shared.mp4", "done", true)
	otherReference := add("shared.mp4", "done", false)
	absent := add("missing.mp4", "done", false)
	pending := add("pending.mp4", "done", true)
	failed := add("failed.mp4", "done", true)
	active := add("working.mp4", "running", true)
	sourceAlias := add("another-source.mp4", "done", true)
	late := add("added-after-opening-confirmation.mp4", "done", true)
	if _, err := st.CreateSource(p.ID, filepath.Join(data, "export", "another-source.mp4")); err != nil {
		t.Fatal(err)
	}
	if code, body := request(fmt.Sprintf("DELETE /api/exports/%d", good.ID), `{"confirm":false,"file":"/files/export/good.mp4"}`); code != 400 {
		t.Fatalf("unconfirmed deletion=%d %s", code, body)
	}
	checkFixtureBytes(t, filepath.Join(data, "export", "good.mp4"), "good.mp4")
	if row, err := st.GetExport(good.ID); err != nil || row == nil {
		t.Fatalf("unconfirmed row=%+v %v", row, err)
	}

	s.removeExportForDeletion = func(parent *os.Root, name string, expected os.FileInfo) error {
		switch name {
		case "pending.mp4":
			return errCleanupQuarantined
		case "failed.mp4":
			return errors.New("simulated filesystem I/O failure")
		default:
			return removeConfirmedCleanupEntry(parent, name, expected)
		}
	}
	type reply struct{ Results []store.ExportDeletion }
	type inventory struct {
		Exports   []store.Export
		Deletions []store.ExportDeletion
	}
	listPath := fmt.Sprintf("/api/projects/%d/exports", p.ID)
	targets := []exportDeleteTarget{good, shared, absent, pending, failed, active, sourceAlias}
	payload, err := json.Marshal(struct {
		Confirm bool                 `json:"confirm"`
		Targets []exportDeleteTarget `json:"targets"`
	}{true, targets})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"deleted", "protected", "missing", "pending", "failed", "protected", "protected"}
	for _, phase := range []string{"confirm", "replay after restart"} {
		t.Run(phase, func(t *testing.T) {
			if phase != "confirm" {
				if err := st.Close(); err != nil {
					t.Fatal(err)
				}
				st, err = store.Open(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				// Repeating a confirmation of a pending file may retry that same
				// identity, so keep the same isolated I/O faults for this replay.
				if _, err := RecoverSourceCleanup(st, data, []string{other}); err != nil {
					t.Fatal(err)
				}
				reopened, rerequest := s1StorageServer(testRoot, st, data, other)
				reopened.removeExportForDeletion = s.removeExportForDeletion
				request = rerequest
				got := requireCleanupJSON[inventory](t, request, "GET "+listPath, "")
				if len(got.Deletions) != len(targets) {
					t.Fatalf("reopened receipts=%+v", got.Deletions)
				}
			}
			response := requireCleanupJSON[reply](t, request, "DELETE "+listPath, string(payload))
			if len(response.Results) != len(want) {
				t.Fatalf("results=%+v", response.Results)
			}
			for i, result := range response.Results {
				if result.ExportID != targets[i].ID || result.Outcome != want[i] {
					t.Errorf("result %d=%+v, want %s", i, result, want[i])
				}
			}
			for _, target := range append(targets, late, otherReference) {
				row, err := st.GetExport(target.ID)
				if err != nil || (row == nil) != (target == good) {
					t.Errorf("row %d=%+v %v", target.ID, row, err)
				}
				name := filepath.Base(target.File)
				path := filepath.Join(data, "export", name)
				if target == good || target == absent {
					if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("expected absent %q, got %v", path, err)
					}
				} else {
					checkFixtureBytes(t, path, name)
				}
			}
			checkFixtureBytes(t, material, "original material")
		})
	}
	single := fmt.Sprintf("DELETE /api/exports/%d", good.ID)
	replayed := requireCleanupJSON[reply](t, request, single, `{"confirm":true,"file":"/files/export/good.mp4"}`)
	if len(replayed.Results) != 1 || replayed.Results[0].Outcome != "deleted" {
		t.Fatalf("confirmed result replay=%+v", replayed.Results)
	}
}

func TestS3ExportUnconfirmedCompletionSurvivesRestart(t *testing.T) {
	data, other := canonicalTransferTempDir(t), canonicalTransferTempDir(t)
	if !confirmedCleanupSupported || physicalCleanupCount(t, data, 1) != 1 {
		t.Skip("identity-bound physical cleanup unavailable")
	}
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("synthetic receipt recovery")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(data, "export", "checked.mp4")
	s1Write(t, f, "synthetic export bytes")
	row, err := st.CreateExport(project.ID, "/files/export/checked.mp4", "{}", "done")
	if err != nil {
		t.Fatal(err)
	}
	markExportFixtureVerified(t, st, data, row)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TRIGGER simulate_failed_finalize BEFORE DELETE ON exports BEGIN SELECT RAISE(ABORT, 'synthetic finalize I/O failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, request := s1StorageServer(t, st, data, other)
	endpoint := fmt.Sprintf("DELETE /api/exports/%d", row.ID)
	const body = `{"confirm":true,"file":"/files/export/checked.mp4"}`
	// Simulate the caller discarding the response just after the physical action.
	request(endpoint, body)
	if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("physical action did not complete: %v", err)
	}
	if _, err := db.Exec("DROP TRIGGER simulate_failed_finalize"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecoverSourceCleanup(st, data, []string{other}); err != nil {
		t.Fatal(err)
	}
	_, request = s1StorageServer(t, st, data, other)
	type reply struct{ Results []store.ExportDeletion }
	result := requireCleanupJSON[reply](t, request, endpoint, body)
	if len(result.Results) != 1 || result.Results[0].Outcome != "pending" || result.Results[0].Reason != "completion_unconfirmed" {
		t.Fatalf("missing file after a failed final commit was treated as a success: %+v", result)
	}
	if got, err := st.GetExport(row.ID); err != nil || got == nil {
		t.Fatalf("pending export row did not survive restart: %+v %v", got, err)
	}
}

func TestS3StorageCleanupAndOrphanReceipts(t *testing.T) {
	data, other := canonicalTransferTempDir(t), canonicalTransferTempDir(t)
	dbPath := filepath.Join(t.TempDir(), "orphan.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s, request := s1StorageServer(t, st, data, other)
	p, err := st.CreateProject("synthetic storage receipts")
	if err != nil {
		t.Fatal(err)
	}
	sourceFile := filepath.Join(data, "uploads", "orphan.mp4")
	sharedFile := filepath.Join(data, "uploads", "shared.mp4")
	exportFile := filepath.Join(data, "export", "kept.mp4")
	s1Write(t, sourceFile, "orphan")
	s1Write(t, sharedFile, "shared")
	s1Write(t, exportFile, "recorded export")
	if _, err := st.CreateExport(p.ID, "/files/export/kept.mp4", "{}", "done"); err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -40)
	if err := os.Chtimes(exportFile, old, old); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/storage/cleanup", "{}"); code != 400 {
		t.Fatalf("unconfirmed LRU status=%d", code)
	}
	code, content := request("/api/storage/cleanup", `{"confirm":true}`)
	if code != 200 || (!strings.Contains(string(content), `"deleted_files":0`) || !strings.Contains(string(content), `"protected_files":1`)) {
		t.Fatalf("referenced output was counted by LRU: %d %s", code, content)
	}
	checkFixtureBytes(t, exportFile, "recorded export")

	newSource := func(path string) *store.Source {
		t.Helper()
		s, err := st.CreateSource(p.ID, path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	orphan, shared := newSource(sourceFile), newSource(sharedFile)
	newSource(sharedFile)
	endpoint := func(id int64) string { return fmt.Sprintf("DELETE /api/projects/%d/orphans/%d", p.ID, id) }
	if code, _ := request(endpoint(orphan.ID), "{}"); code != 400 {
		t.Fatalf("unconfirmed orphan status=%d", code)
	}
	checkFixtureBytes(t, sourceFile, "orphan")
	type reply struct {
		Outcome string `json:"cleanup_outcome"`
		Removed bool   `json:"record_removed"`
	}
	changed := requireCleanupJSON[reply](t, request, endpoint(orphan.ID), confirmedOrphanPayload(shared.Path))
	if changed.Outcome != "protected" || changed.Removed {
		t.Fatalf("changed target=%+v", changed)
	}
	checkFixtureBytes(t, sourceFile, "orphan")
	got := requireCleanupJSON[reply](t, request, endpoint(shared.ID), confirmedOrphanPayload(shared.Path))
	if got.Outcome != "protected" || got.Removed {
		t.Fatalf("shared=%+v", got)
	}
	checkFixtureBytes(t, sharedFile, "shared")
	if result, err := st.GetSource(shared.ID); err != nil || result == nil {
		t.Fatalf("protected row=%+v %v", result, err)
	}
	activeFile := filepath.Join(data, "uploads", "active.mp4")
	s1Write(t, activeFile, "active import bytes")
	active := newSource(activeFile)
	importTask := s.newImportTask(active.ID, p.ID, 1, nil)
	got = requireCleanupJSON[reply](t, request, endpoint(active.ID), confirmedOrphanPayload(active.Path))
	if got.Outcome != "protected" || got.Removed {
		t.Fatalf("active=%+v", got)
	}
	checkFixtureBytes(t, activeFile, "active import bytes")
	s.finishImportTask(importTask)

	// Reopen before repeating a successful confirmation, and check storage's public receipt.

	if confirmedCleanupSupported && physicalCleanupCount(t, data, 1) == 1 {
		got = requireCleanupJSON[reply](t, request, endpoint(orphan.ID), confirmedOrphanPayload(orphan.Path))
		if got.Outcome != "deleted" || !got.Removed {
			t.Fatalf("orphan=%+v", got)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		st, err = store.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RecoverSourceCleanup(st, data, []string{other}); err != nil {
			t.Fatal(err)
		}
		_, request = s1StorageServer(t, st, data, other)
		replay := requireCleanupJSON[reply](t, request, endpoint(orphan.ID), confirmedOrphanPayload(orphan.Path))
		if replay != got {
			t.Fatalf("replay %+v != prior %+v", replay, got)
		}
		inventory := requireCleanupJSON[struct {
			Orphans  []store.Source
			Receipts []store.OrphanCleanupReceipt `json:"orphan_cleanup"`
		}](t, request, fmt.Sprintf("GET /api/storage?project_id=%d", p.ID), "")
		if len(inventory.Orphans) != 3 || len(inventory.Receipts) != 3 {
			t.Fatalf("received orphans and receipts after restart %+v", inventory)
		}
		assertPhysicalCleanup(t, sourceFile)
		if s, err := st.GetSource(orphan.ID); !errors.Is(err, sql.ErrNoRows) || s != nil {
			t.Fatalf("deleted row=%+v %v", s, err)
		}
	}
}

func TestS3ProjectArchiveKeepsEditorHistory(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, pid, sid := seededHistoryProject(t, srv, st, client, 1)
	state := readHistoryHTTP(t, client, base+"/clips")
	status, body := writeAtEpoch(t, client, "POST", fmt.Sprintf("%s/clips/%d/delete", base, state.Clips[0].ID), "{}", state.Epoch)
	if status != 200 {
		t.Fatalf("delete clip: %d %s", status, body)
	}
	status, body = historyRequest(t, client, "DELETE", base, "")
	if status != 200 || !strings.Contains(string(body), `"archived":true`) {
		t.Fatalf("archive: %d %s", status, body)
	}
	status, body = historyRequest(t, client, "GET", srv.URL+"/api/projects/archived", "")
	var archived struct{ Projects []store.Project }
	if status != 200 || json.Unmarshal(body, &archived) != nil || len(archived.Projects) != 1 || archived.Projects[0].ID != pid {
		t.Fatalf("archived list: %d %s", status, body)
	}
	status, body = historyRequest(t, client, "POST", base+"/restore", "{}")
	if status != 200 || !strings.Contains(string(body), `"archived":false`) {
		t.Fatalf("restore: %d %s", status, body)
	}
	restored := readHistoryHTTP(t, client, base+"/clips")
	status, body = historyRequest(t, client, "POST", base+"/undo", historyBody("archive-history-undo-01", restored))
	undone := decodeHistoryHTTP(t, status, body)
	historyOutcome(t, undone, "applied")
	if len(undone.Clips) != 1 || undone.Clips[0].SourceID != sid {
		t.Fatalf("restored project undo=%+v", undone)
	}
}
