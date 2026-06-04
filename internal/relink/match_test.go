package relink

import "testing"

func TestMatchByHash(t *testing.T) {
	if !Match(Spec{Hash: "abc"}, Spec{Hash: "abc"}, 0.05) {
		t.Fatal("same hash should match")
	}
}

func TestMatchBySpecsWithinTolerance(t *testing.T) {
	a := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
	b := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 103}
	if !Match(a, b, 0.05) {
		t.Fatal("within 5% should match")
	}
	c := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 120}
	if Match(a, c, 0.05) {
		t.Fatal("20% off should NOT match")
	}
	d := Spec{Width: 1280, Height: 720, Fps: 30, DurationSec: 100}
	if Match(a, d, 0.05) {
		t.Fatal("different resolution should NOT match")
	}
}
