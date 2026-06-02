package timeline

import "testing"

func approx(a, b float64) bool { d := a - b; return d < 1e-9 && d > -1e-9 }

func TestFitScaleContainCover(t *testing.T) {
	contain := FitScale(1920, 1080, 1080, 1920, "contain")
	cover := FitScale(1920, 1080, 1080, 1920, "cover")
	if !approx(contain, 1080.0/1920.0) {
		t.Fatalf("contain: %v", contain)
	}
	if !approx(cover, 1920.0/1080.0) {
		t.Fatalf("cover: %v", cover)
	}
}

func TestTimecodeFloor(t *testing.T) {
	if got := Timecode(95, 30); got != "00:00:03:05" {
		t.Fatalf("timecode: %s", got)
	}
	if got := Timecode(0, 30); got != "00:00:00:00" {
		t.Fatalf("zero: %s", got)
	}
	if got := Timecode(30, 30); got != "00:00:01:00" {
		t.Fatalf("one sec: %s", got)
	}
}
