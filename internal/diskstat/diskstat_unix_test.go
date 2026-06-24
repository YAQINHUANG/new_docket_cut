//go:build !windows

package diskstat

import "testing"

func TestFreeRatioZeroTotal(t *testing.T) {
	ratio := safeDiv(0, 0)
	if ratio != 0 {
		t.Errorf("expected 0 for 0/0, got %v", ratio)
	}
	ratio = safeDiv(100, 0)
	if ratio != 0 {
		t.Errorf("expected 0 for 100/0, got %v", ratio)
	}
	ratio = safeDiv(50, 100)
	if ratio != 0.5 {
		t.Errorf("expected 0.5 for 50/100, got %v", ratio)
	}
}
