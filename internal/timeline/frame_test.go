package timeline

import "testing"

func TestSecondsToFrames(t *testing.T) {
	if got := SecondsToFrames(2.0, 30); got != 60 {
		t.Fatalf("want 60 got %d", got)
	}
	if got := SecondsToFrames(0.05, 30); got != 2 {
		t.Fatalf("want 2 got %d", got)
	}
}

func TestFramesToSeconds(t *testing.T) {
	if got := FramesToSeconds(90, 30); got != 3.0 {
		t.Fatalf("want 3.0 got %v", got)
	}
}

func TestFramesToSecondsZeroFPS(t *testing.T) {
	got := FramesToSeconds(100, 0)
	if got != 0 {
		t.Errorf("expected 0 for fps=0, got %v", got)
	}
}

func TestSecondsToFramesZeroFPS(t *testing.T) {
	got := SecondsToFrames(10.0, 0)
	if got != 0 {
		t.Errorf("expected 0 for fps=0, got %v", got)
	}
}
