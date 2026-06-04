package diskstat

import "testing"

func TestFreeRatio(t *testing.T) {
	r, err := FreeRatio(".")
	if err != nil {
		t.Fatal(err)
	}
	if r <= 0 || r > 1 {
		t.Fatalf("free ratio 应在 (0,1] 区间, got %f", r)
	}
}

func TestLowSpace(t *testing.T) {
	if !LowSpace(0.1, 0.2) {
		t.Fatal("0.1 < 0.2 → true")
	}
	if LowSpace(0.5, 0.2) {
		t.Fatal("0.5 >= 0.2 → false")
	}
}
