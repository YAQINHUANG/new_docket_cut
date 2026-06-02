package store

import "testing"

func TestReplaceClipsAndHistory(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 50}, {SourceID: 1, InFrame: 50, OutFrame: 90}})
	if v := s.ClipsCount(p.ID); v != 2 {
		t.Fatalf("want 2 clips, got %d", v)
	}
	s.PushHistory(p.ID)
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 90}})
	if s.ClipsCount(p.ID) != 1 {
		t.Fatal("want 1 after merge")
	}
	if err := s.Undo(p.ID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if s.ClipsCount(p.ID) != 2 {
		t.Fatalf("undo should restore 2 clips, got %d", s.ClipsCount(p.ID))
	}
	if err := s.Redo(p.ID); err != nil {
		t.Fatalf("redo: %v", err)
	}
	if s.ClipsCount(p.ID) != 1 {
		t.Fatal("redo should give 1 clip")
	}
}
