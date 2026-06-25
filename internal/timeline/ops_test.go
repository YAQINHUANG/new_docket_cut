package timeline

import "testing"

// TestSplitInheritsReverse 验证 Split 拆分片段时两半都继承 Reverse 字段 (L-15)。
func TestSplitInheritsReverse(t *testing.T) {
	cs := []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100, Reverse: true},
	}
	out, err := Split(cs, 1, 50)
	if err != nil {
		t.Fatalf("Split failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	left := out[0]
	right := out[1]
	// 左半片段应继承 Reverse
	if !left.Reverse {
		t.Errorf("left clip should inherit Reverse=true, got false")
	}
	// 右半片段应继承 Reverse
	if !right.Reverse {
		t.Errorf("right clip should inherit Reverse=true, got false")
	}
	// 验证拆分位置正确
	if left.Out != 50 {
		t.Errorf("left clip Out should be 50, got %d", left.Out)
	}
	if right.In != 50 {
		t.Errorf("right clip In should be 50, got %d", right.In)
	}
}

// TestSplitNoReverse 验证非倒放片段拆分后两半 Reverse 均为 false。
func TestSplitNoReverse(t *testing.T) {
	cs := []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100, Reverse: false},
	}
	out, err := Split(cs, 1, 50)
	if err != nil {
		t.Fatalf("Split failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	if out[0].Reverse {
		t.Errorf("left clip should have Reverse=false, got true")
	}
	if out[1].Reverse {
		t.Errorf("right clip should have Reverse=false, got true")
	}
}

// TestDuplicateInheritsReverse 验证 Duplicate 复制片段时继承 Reverse 字段。
func TestDuplicateInheritsReverse(t *testing.T) {
	cs := []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100, Reverse: true},
	}
	out, err := Duplicate(cs, 1)
	if err != nil {
		t.Fatalf("Duplicate failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	if !out[1].Reverse {
		t.Errorf("duplicated clip should inherit Reverse=true, got false")
	}
}
