package api

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/store"
)

func TestS1CleanupUsesRelativeRootAndKeepsRecoveryCopy(t *testing.T) {
	_, st, data, target, _ := s1Fixture(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	configured, err := filepath.Rel(cwd, data)
	if err != nil {
		t.Fatal(err)
	}
	_, request := s1StorageServer(t, st, configured, target)
	legacy := filepath.Join(data, "proxy", "999999.mp4")
	orphan := filepath.Join(data, "proxy", "999998-import-1234567890-3.mp4")
	recoveryRel := filepath.Join("proxy", "999997-import-1234567890-4.mp4")
	recovery := filepath.Join(data, recoveryRel)
	for _, file := range []string{legacy, orphan, recovery} {
		s1Write(t, file, "synthetic")
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(recovery, old, old); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateStorageTransfer("synthetic-recovery", transferUnit{
		Target: target, Rel: recoveryRel, Stage: filepath.Join(".transfer-synthetic", "payload"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CommitStorageTransfer("synthetic-recovery", nil); err != nil {
		t.Fatal(err)
	}
	if code, body := request("/api/storage/cleanup", `{"confirm":true}`); code != 200 {
		t.Fatalf("cleanup %d: %s", code, body)
	}
	for _, file := range []string{legacy, orphan} {
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("orphan not removed: %s: %v", filepath.Base(file), err)
		}
	}
	startup, err := CleanupStaleImportArtifacts(configured, st, 24*time.Hour)
	if err != nil || startup.Removed != 0 || startup.Failed != 0 {
		t.Fatalf("startup cleanup: %+v: %v", startup, err)
	}
	if data, err := os.ReadFile(recovery); err != nil || string(data) != "synthetic" {
		t.Fatalf("recovery copy was changed: %q %v", data, err)
	}
}

func TestS1CleanupReferenceLeaseCoversMissingAliasMember(t *testing.T) {
	data := t.TempDir()
	canonical := filepath.Join(data, "strip")
	if err := os.Mkdir(canonical, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(canonical, alias); err != nil {
		t.Skipf("需要支持目录符号链接: %v", err)
	}
	if !store.SourcePathsOverlap(filepath.Join(alias, "yet-to-be-written.jpg"), canonical) {
		t.Fatal("未发布的别名目录成员未纳入规范化范围")
	}
}
