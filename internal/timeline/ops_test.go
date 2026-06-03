package timeline

import "testing"

func clips() []TClip {
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100},
		{ID: 2, SourceID: 11, In: 0, Out: 50},
		{ID: 3, SourceID: 12, In: 0, Out: 80},
	}
}

func TestStartFrameDerivation(t *testing.T) {
	c := clips()
	if StartFrame(c, 0) != 0 || StartFrame(c, 1) != 100 || StartFrame(c, 2) != 150 {
		t.Fatalf("start frames wrong")
	}
}

func TestSplitAt(t *testing.T) {
	out, err := Split(clips(), 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 4 {
		t.Fatalf("want 4 clips, got %d", len(out))
	}
	if out[0].In != 0 || out[0].Out != 30 || out[1].In != 30 || out[1].Out != 100 {
		t.Fatalf("split bounds: %+v", out[:2])
	}
}

// 切割后左右两半都应继承原片段的变换参数（bug: 右半 C 未继承 A 的参数）
func TestSplitInheritsTransform(t *testing.T) {
	src := []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100,
			TX: 0.1, TY: -0.2, Scale: 1.5, Rotation: 90, FitMode: "cover", FlipH: true, FlipV: true},
	}
	out, err := Split(src, 1, 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("want 2 clips, got %d", len(out))
	}
	left, right := out[0], out[1]
	check := func(name string, c TClip) {
		if c.TX != 0.1 || c.TY != -0.2 || c.Scale != 1.5 || c.Rotation != 90 ||
			c.FitMode != "cover" || !c.FlipH || !c.FlipV {
			t.Fatalf("%s 未继承变换: %+v", name, c)
		}
	}
	check("left", left)
	check("right", right) // C 必须继承 A 的全部变换
	if left.In != 0 || left.Out != 40 || right.In != 40 || right.Out != 100 {
		t.Fatalf("切割边界错误: left=%+v right=%+v", left, right)
	}
	if right.ID != 0 {
		t.Fatalf("右半应为新片段(ID=0): %+v", right)
	}
}

func TestTrimRipples(t *testing.T) {
	out, _ := Trim(clips(), 0, 10, 60)
	if out[0].In != 10 || out[0].Out != 60 {
		t.Fatalf("trim: %+v", out[0])
	}
	if StartFrame(out, 1) != 50 {
		t.Fatalf("ripple after trim: %d", StartFrame(out, 1))
	}
}

func TestDeleteRipples(t *testing.T) {
	out, _ := Delete(clips(), 2)
	if len(out) != 2 || out[1].ID != 3 {
		t.Fatalf("delete: %+v", out)
	}
	if StartFrame(out, 1) != 100 {
		t.Fatalf("ripple after delete")
	}
}

func TestReorderACB(t *testing.T) {
	out, _ := Reorder(clips(), 3, 1)
	if out[0].ID != 1 || out[1].ID != 3 || out[2].ID != 2 {
		t.Fatalf("reorder: %v %v %v", out[0].ID, out[1].ID, out[2].ID)
	}
}

func TestMergeWithNext(t *testing.T) {
	c := []TClip{{ID: 1, SourceID: 10, In: 0, Out: 50}, {ID: 2, SourceID: 10, In: 50, Out: 90}}
	out, err := MergeWithNext(c, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].In != 0 || out[0].Out != 90 {
		t.Fatalf("merge: %+v", out)
	}
}

func TestMergeRejectsNonAdjacentSource(t *testing.T) {
	if _, err := MergeWithNext(clips(), 1); err == nil {
		t.Fatal("different sources should not merge")
	}
}

// 同源但不连续(切ABC删B移成CA)应合并为并集 [min(in),max(out)]，并保留第一段的 ID/变换。
func TestMergeSameSourceNonContiguousUnion(t *testing.T) {
	c := []TClip{
		{ID: 1, SourceID: 10, In: 20, Out: 30, Scale: 1.5}, // C
		{ID: 2, SourceID: 10, In: 0, Out: 10},              // A
	}
	out, err := MergeWithNext(c, 1)
	if err != nil {
		t.Fatalf("同源应可合并为并集: %v", err)
	}
	if len(out) != 1 || out[0].In != 0 || out[0].Out != 30 {
		t.Fatalf("应合并为并集 [0:30], got %+v", out)
	}
	if out[0].ID != 1 || out[0].Scale != 1.5 {
		t.Fatalf("应保留第一段 ID/变换, got %+v", out[0])
	}
}

func TestDuplicate(t *testing.T) {
	out, _ := Duplicate(clips(), 2)
	if len(out) != 4 || out[2].SourceID != 11 {
		t.Fatalf("duplicate: %+v", out)
	}
}
