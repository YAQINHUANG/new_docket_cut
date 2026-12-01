package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestStageExportSourcesKeepsSnapshotAfterSourceMutation(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	original := []byte("stable-export-source")
	if err := os.WriteFile(sourcePath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	contentHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{d: Deps{DataDir: tmp}}
	sources := []*store.Source{{ID: 1, Path: sourcePath, ContentHash: contentHash}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}

	_, cleanup, err := s.stageExportSources(context.Background(), make(chan struct{}), sources, ec, 1)
	if err != nil {
		t.Fatalf("stage export source: %v", err)
	}
	defer cleanup()
	if ec[0].SrcPath == sourcePath {
		t.Fatal("staging must replace the original source path")
	}
	if got, err := os.ReadFile(ec[0].SrcPath); err != nil || string(got) != string(original) {
		t.Fatalf("staged content mismatch: err=%v got=%q", err, got)
	}
	if err := os.WriteFile(sourcePath, []byte("mutated-after-stage"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(ec[0].SrcPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("staged source changed with original: got=%q", got)
	}
}

func TestStageExportSourcesRejectsCancelledTask(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	if err := os.WriteFile(sourcePath, []byte("cancelled-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancelCh := make(chan struct{})
	close(cancelCh)
	s := &server{d: Deps{DataDir: tmp}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}
	_, _, err := s.stageExportSources(context.Background(), cancelCh, []*store.Source{{ID: 1, Path: sourcePath}}, ec, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestStageExportSourcesRejectsChangedRawContent(t *testing.T) {
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "source.mp4")
	if err := os.WriteFile(sourcePath, []byte("original-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	expectedHash, err := media.ContentHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	quickHash, err := media.QuickHash(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte("changed-export-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &server{d: Deps{DataDir: tmp}}
	ec := []media.ExportClipV2{{SrcPath: sourcePath}}
	_, _, err = s.stageExportSources(context.Background(), make(chan struct{}), []*store.Source{{ID: 1, Path: sourcePath, ContentHash: expectedHash}}, ec, 1)
	if err == nil || !strings.Contains(err.Error(), "changed while staging") {
		t.Fatalf("want changed-content error, got %v", err)
	}
	ec = []media.ExportClipV2{{SrcPath: sourcePath}}
	_, cleanup, err := s.stageExportSources(context.Background(), make(chan struct{}), []*store.Source{{ID: 1, Path: sourcePath, QuickHash: quickHash}}, ec, 2)
	defer cleanup()
	if err == nil {
		t.Error("legacy original changed before staging was accepted for encoding")
	}
}
