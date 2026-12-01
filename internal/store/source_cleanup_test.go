package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSourceCleanupSchemaIsMigrated(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "app.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	assertSourceCleanupSchema(t, s)
	if err := s.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	assertSourceCleanupSchema(t, reopened)
}

func assertSourceCleanupSchema(t *testing.T, s *Store) {
	t.Helper()
	rows, err := s.db.Query("PRAGMA table_info(source_cleanup_jobs)")
	if err != nil {
		t.Fatalf("inspect source_cleanup_jobs: %v", err)
	}
	defer rows.Close()

	want := map[string]bool{
		"id":         false,
		"source_id":  false,
		"paths_json": false,
		"status":     false,
		"attempts":   false,
		"last_error": false,
		"created_at": false,
		"updated_at": false,
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatalf("scan source_cleanup_jobs schema: %v", err)
		}
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read source_cleanup_jobs schema: %v", err)
	}
	for name, found := range want {
		if !found {
			t.Errorf("source_cleanup_jobs missing column %q", name)
		}
	}
}

func TestSourceCleanupManifestRoundTrip(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	source, err := s.CreateSource(project.ID, "/media/input.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}

	manifest, err := s.CreateSourceCleanupManifest(source.ID, []SourceCleanupPath{
		{Path: "/media/input.mp4"},
		{Path: "/data/strip/1", IsDir: true},
	})
	if err != nil {
		t.Fatalf("create cleanup manifest: %v", err)
	}
	if manifest.Status != "pending" || manifest.SourceID != source.ID || len(manifest.Paths) != 2 {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	pending, err := s.ListPendingSourceCleanup()
	if err != nil {
		t.Fatalf("list pending cleanup: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != manifest.ID {
		t.Fatalf("unexpected pending manifests: %+v", pending)
	}
	if err := s.MarkSourceCleanupRunning(manifest.ID); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if err := s.UpdateSourceCleanupStatus(manifest.ID, "failed", "remove failed"); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	pending, err = s.ListPendingSourceCleanup()
	if err != nil {
		t.Fatalf("list recovered cleanup: %v", err)
	}
	if len(pending) != 1 || pending[0].Status != "failed" || pending[0].Attempts != 1 || pending[0].LastError != "remove failed" {
		t.Fatalf("failed manifest should be retryable: %+v", pending)
	}
}

func TestSourcePathLeaseReadDifferentPathsCanRunTogether(t *testing.T) {
	s := newTestStore(t)
	first := s.AcquireSourcePathRead([]string{"/cleanup/a.mp4"})
	defer first.Release()

	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		second := s.AcquireSourcePathRead([]string{"/cleanup/b.mp4"})
		close(started)
		second.Release()
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("different paths should not block each other")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("different-path read lease did not finish")
	}
}

func TestSourcePathLeaseWriteBlocksRead(t *testing.T) {
	s := newTestStore(t)
	writeLease := s.AcquireSourcePathWrite([]SourceCleanupPath{{Path: "/cleanup/shared.mp4"}})
	defer writeLease.Release()

	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		close(started)
		readLease := s.AcquireSourcePathRead([]string{"/cleanup/shared.mp4"})
		readLease.Release()
		close(done)
	}()
	<-started

	select {
	case <-done:
		t.Fatal("read lease acquired while write lease was held")
	case <-time.After(50 * time.Millisecond):
	}
	writeLease.Release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("read lease did not proceed after write release")
	}
}

func TestSourcePathLeaseWriteBlocksReadThroughFileAlias(t *testing.T) {
	s := newTestStore(t)
	dir := t.TempDir()
	path, alias := filepath.Join(dir, "original.mp4"), filepath.Join(dir, "alias.mp4")
	if err := os.WriteFile(path, []byte("media"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, alias); err != nil {
		t.Skipf("file aliases unavailable: %v", err)
	}
	lease := s.AcquireSourcePathWrite([]SourceCleanupPath{{Path: path}})
	defer lease.Release()
	done := make(chan struct{})
	go func() {
		read := s.AcquireSourcePathRead([]string{alias})
		read.Release()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("an aliased source was opened before the cleanup lease was released")
	case <-time.After(50 * time.Millisecond):
	}
	lease.Release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the aliased source remained blocked")
	}
}

func TestSourcePathLeaseSortsMultiplePathsAndReleasesIdempotently(t *testing.T) {
	s := newTestStore(t)
	const rounds = 20
	var wg sync.WaitGroup
	for i := 0; i < rounds; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			lease := s.AcquireSourcePathWrite([]SourceCleanupPath{
				{Path: "/cleanup/b.mp4"},
				{Path: "/cleanup/a.mp4"},
			})
			lease.Release()
			lease.Release()
		}()
		go func() {
			defer wg.Done()
			lease := s.AcquireSourcePathWrite([]SourceCleanupPath{
				{Path: "/cleanup/a.mp4"},
				{Path: "/cleanup/b.mp4"},
			})
			lease.Release()
		}()
	}
	wg.Wait()
	if got := len(s.sourcePathLeases.entries); got != 0 {
		t.Fatalf("released leases should be removed, got %d entries", got)
	}
}

func TestDeleteOrphanReturnsCleanupManifest(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	source, err := s.CreateSource(project.ID, "/cleanup/orphan.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := s.UpdateSourceMeta(source.ID, SourceMeta{
		Proxy720: "/cleanup/proxy.mp4", Proxy480: "/cleanup/proxy480.mp4",
		StripDir: "/cleanup/strip", WaveformPath: "/cleanup/waveform.json",
	}); err != nil {
		t.Fatalf("update source: %v", err)
	}

	deleted, batch, err := s.DeleteOrphanSourceWithCleanup(source.ID, project.ID)
	if err != nil {
		t.Fatalf("delete orphan with cleanup: %v", err)
	}
	if !deleted || batch == nil || batch.Lease == nil || len(batch.Manifests) != 1 {
		t.Fatalf("unexpected orphan deletion result: deleted=%t batch=%+v", deleted, batch)
	}
	defer batch.Release()
	if len(batch.Manifests[0].Paths) != 5 || batch.Manifests[0].Status != "pending" {
		t.Fatalf("unexpected cleanup manifest: %+v", batch.Manifests[0])
	}
	if _, err := s.GetSource(source.ID); err != sql.ErrNoRows {
		t.Fatalf("source should be deleted, err=%v", err)
	}
	pending, err := s.ListPendingSourceCleanup()
	if err != nil {
		t.Fatalf("list pending cleanup: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("orphan manifest should be pending, got %d", len(pending))
	}
}

func TestCleanupLeaseDoesNotHoldStoreMutex(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	source, err := s.CreateSource(project.ID, "/cleanup/locked.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	deleted, batch, err := s.DeleteOrphanSourceWithCleanup(source.ID, project.ID)
	if err != nil || !deleted || batch == nil {
		t.Fatalf("delete orphan: deleted=%t batch=%+v err=%v", deleted, batch, err)
	}
	defer batch.Release()

	done := make(chan error, 1)
	go func() {
		_, err := s.CreateSource(project.ID, "/cleanup/other.mp4")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("different-path source registration: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("different-path source registration blocked by cleanup lease")
	}
}

func TestSamePathRegistrationWaitsForCleanupLease(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	source, err := s.CreateSource(project.ID, "/cleanup/locked.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	deleted, batch, err := s.DeleteOrphanSourceWithCleanup(source.ID, project.ID)
	if err != nil || !deleted || batch == nil {
		t.Fatalf("delete orphan: deleted=%t batch=%+v err=%v", deleted, batch, err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := s.CreateSource(project.ID, "/cleanup/locked.mp4")
		done <- err
	}()
	select {
	case <-done:
		batch.Release()
		t.Fatal("same-path source registration bypassed cleanup lease")
	case <-time.After(50 * time.Millisecond):
	}
	batch.Release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("same-path source registration after release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("same-path source registration did not proceed after release")
	}
}

func TestDeleteProjectReturnsCleanupManifests(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	for _, path := range []string{"/cleanup/a.mp4", "/cleanup/b.mp4"} {
		if _, err := s.CreateSource(project.ID, path); err != nil {
			t.Fatalf("create source %q: %v", path, err)
		}
	}

	batch, err := s.DeleteProjectWithCleanup(project.ID)
	if err != nil {
		t.Fatalf("delete project with cleanup: %v", err)
	}
	if batch == nil || batch.Lease == nil || len(batch.Manifests) != 2 {
		t.Fatalf("unexpected project cleanup result: %+v", batch)
	}
	defer batch.Release()
	if _, err := s.GetProject(project.ID); err == nil {
		t.Fatal("project should be deleted")
	}
	for _, manifest := range batch.Manifests {
		if manifest.Status != "pending" || len(manifest.Paths) != 5 {
			t.Fatalf("unexpected project manifest: %+v", manifest)
		}
	}
}

func TestDeleteProjectCleanupManifestInsertFailureRollsBack(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("cleanup rollback")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if _, err := s.CreateSource(project.ID, "/cleanup/rollback.mp4"); err != nil {
		t.Fatalf("create source: %v", err)
	}
	if _, err := s.Exec("DROP TABLE source_cleanup_jobs"); err != nil {
		t.Fatalf("drop cleanup table: %v", err)
	}
	if _, err := s.DeleteProjectWithCleanup(project.ID); err == nil {
		t.Fatal("manifest insert failure should abort project deletion")
	}
	if _, err := s.GetProject(project.ID); err != nil {
		t.Fatalf("project should remain after manifest insert failure: %v", err)
	}
	sources, err := s.ListSources(project.ID)
	if err != nil || len(sources) != 1 {
		t.Fatalf("source should remain after rollback: count=%d err=%v", len(sources), err)
	}
}

func assertSourcePathWriterWaits(t *testing.T, s *Store, path string, writer func() error) {
	t.Helper()
	lease := s.AcquireSourcePathWrite([]SourceCleanupPath{{Path: path}})
	done := make(chan error, 1)
	go func() { done <- writer() }()
	select {
	case err := <-done:
		lease.Release()
		t.Fatalf("writer bypassed cleanup lease: err=%v", err)
	case <-time.After(50 * time.Millisecond):
	}
	lease.Release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("writer after cleanup lease release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("writer did not proceed after cleanup lease release")
	}
}

func TestSourcePathWriterCreateAndMetaWait(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("writers")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	assertSourcePathWriterWaits(t, s, "/cleanup/new.mp4", func() error {
		_, err := s.CreateSource(project.ID, "/cleanup/new.mp4")
		return err
	})

	source, err := s.CreateSource(project.ID, "/cleanup/meta.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	assertSourcePathWriterWaits(t, s, source.Path, func() error {
		return s.UpdateSourceMeta(source.ID, SourceMeta{Proxy720: "/cleanup/meta-proxy.mp4"})
	})
}

func TestSourcePathWriterDuplicateAndRelinkWait(t *testing.T) {
	s := newTestStore(t)
	projectA, err := s.CreateProject("A")
	if err != nil {
		t.Fatalf("create project A: %v", err)
	}
	projectB, err := s.CreateProject("B")
	if err != nil {
		t.Fatalf("create project B: %v", err)
	}
	source, err := s.CreateSource(projectA.ID, "/cleanup/duplicate.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	assertSourcePathWriterWaits(t, s, source.Path, func() error {
		_, err := s.DuplicateSourceToProject(source.ID, projectB.ID)
		return err
	})
	assertSourcePathWriterWaits(t, s, source.Path, func() error {
		return s.RelinkSource(source.ID, "/cleanup/relinked.mp4", SourceMeta{Status: "ready"})
	})
}

func TestSourcePathWriterTransferWaits(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("transfer")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	source, err := s.CreateSource(project.ID, "/cleanup/transfer.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	assertSourcePathWriterWaits(t, s, source.Path, func() error {
		_, err := s.TransferSourcePathsTx([]TransferPathUpdate{{
			SourceID: source.ID, Field: "proxy_path", NewPath: "/cleanup/transfer-proxy.mp4",
		}})
		return err
	})
}

func TestSourcePathWriterDuplicateProjectWaits(t *testing.T) {
	s := newTestStore(t)
	projectA, err := s.CreateProject("A")
	if err != nil {
		t.Fatalf("create project A: %v", err)
	}
	projectB, err := s.CreateProject("B")
	if err != nil {
		t.Fatalf("create project B: %v", err)
	}
	source, err := s.CreateSource(projectA.ID, "/cleanup/project-copy.mp4")
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	if _, err := s.AppendClip(projectA.ID, source.ID, 0, 10); err != nil {
		t.Fatalf("append clip: %v", err)
	}
	assertSourcePathWriterWaits(t, s, source.Path, func() error {
		return s.DuplicateProjectData(projectA.ID, projectB.ID)
	})
}
