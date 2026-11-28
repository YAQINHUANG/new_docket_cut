package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestHistoryH26StartupFencesLiveAndLegacySnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	st := historyFileStore(t, path)
	project, err := st.CreateProject("synthetic migration")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, "synthetic.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("UPDATE sources SET fps=60 WHERE id=?", src.ID); err != nil {
		t.Fatal(err)
	}
	clip, err := st.AppendClip(project.ID, src.ID, 0, 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKeyframe(clip.ID, "rotation", 0.5, 2, "linear"); err != nil {
		t.Fatal(err)
	}
	old, err := st.HistoryMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.PushHistory(project.ID); err != nil {
		t.Fatal(err)
	}
	old, err = st.HistoryMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if err := st.MigrateFrameFPS(30); err != nil {
		t.Fatal(err)
	}
	live, err := st.ReadHistoryState(context.Background(), project.ID, "")
	if err != nil || live.Epoch != old.Epoch+2 || live.Version != old.Version+2 || len(live.Clips) != 1 || live.Clips[0].FrameFPS != 60 || live.Clips[0].OutFrame != 60 {
		t.Fatalf("startup result: %+v %v", live, err)
	}
	stale := HistoryCommand{ID: "startup-history-old-intent", Protocol: 1, ProjectID: project.ID, Action: "undo", ExpectedVersion: old.Version, ExpectedEpoch: old.Epoch}
	prior, err := st.RunHistoryCommand(context.Background(), stale)
	if err != nil || prior.Receipt == nil || prior.Receipt.Outcome != "conflict" {
		t.Fatalf("old intent applied: %+v %v", prior, err)
	}
	latest := stale
	latest.ID = "startup-history-fresh-intent"
	latest.ExpectedVersion = live.Version
	latest.ExpectedEpoch = live.Epoch
	got, err := st.RunHistoryCommand(context.Background(), latest)
	if err != nil || len(got.Clips) != 1 || got.Clips[0].FrameFPS != 60 || got.Clips[0].OutFrame != 60 || got.Keyframes == nil || len(*got.Keyframes) != 0 {
		t.Fatalf("undo reintroduced old data: %+v %v", got, err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if err := st.MigrateFrameFPS(30); err != nil {
		t.Fatal(err)
	}
	repeat, err := st.HistoryMeta(project.ID)
	if err != nil || repeat != got.HistoryMeta {
		t.Fatalf("idempotent migration advanced generation: %+v %v", repeat, err)
	}
}

func TestHistoryA04LegacyReferenceSurvivesRollbackAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	st := historyFileStore(t, path)
	p, err := st.CreateProject("legacy history")
	if err != nil {
		t.Fatal(err)
	}
	s, err := st.CreateSource(p.ID, "synthetic.mp4")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal([]ClipInput{{SourceID: s.ID, InFrame: 0, OutFrame: 15, FrameFPS: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',1,?)", p.ID, string(legacy)); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if candidates, err := st.OrphanSources(p.ID); err != nil || len(candidates) != 0 {
		t.Fatalf("legacy source became candidate: %+v %v", candidates, err)
	}
	if deleted, batch, err := st.DeleteOrphanSourceWithCleanup(s.ID, p.ID); deleted || batch != nil || err != ErrSourceReferencedByHistory {
		t.Fatalf("protected source: %t %+v %v", deleted, batch, err)
	}
	if err := st.Undo(p.ID); err != nil {
		t.Fatal(err)
	}
	clips, err := st.ListClips(p.ID)
	if err != nil || len(clips) != 1 || clips[0].SourceID != s.ID {
		t.Fatalf("legacy restore: %+v %v", clips, err)
	}
}
