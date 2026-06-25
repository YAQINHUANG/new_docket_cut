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

// bug6: 未分组片段 A 移动经过相邻视频组时，必须整体跨越该组，不能插入组内部。
// 场景 [A, 组(C,D)]，A 右移 → [组(C,D), A]，而非 [C, A, D]。
func groupedClips() []TClip {
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 100, GroupID: 0}, // A 未分组
		{ID: 2, SourceID: 11, In: 0, Out: 50, GroupID: 1},  // C 组1
		{ID: 3, SourceID: 12, In: 0, Out: 80, GroupID: 1},  // D 组1
	}
}

func TestMoveClipDirJumpsOverGroupRight(t *testing.T) {
	out, err := MoveClipDir(groupedClips(), 1, 1) // A 右移
	if err != nil {
		t.Fatal(err)
	}
	if out[0].ID != 2 || out[1].ID != 3 || out[2].ID != 1 {
		t.Fatalf("A 右移应跳过整组得 [C,D,A], got ids %d,%d,%d", out[0].ID, out[1].ID, out[2].ID)
	}
}

func TestMoveClipDirJumpsOverGroupLeft(t *testing.T) {
	cs := []TClip{
		{ID: 2, SourceID: 11, In: 0, Out: 50, GroupID: 1},   // C
		{ID: 3, SourceID: 12, In: 0, Out: 80, GroupID: 1},   // D
		{ID: 1, SourceID: 10, In: 0, Out: 100, GroupID: 0},  // A
	}
	out, err := MoveClipDir(cs, 1, -1) // A 左移
	if err != nil {
		t.Fatal(err)
	}
	if out[0].ID != 1 || out[1].ID != 2 || out[2].ID != 3 {
		t.Fatalf("A 左移应跳过整组得 [A,C,D], got ids %d,%d,%d", out[0].ID, out[1].ID, out[2].ID)
	}
}

func TestMoveClipDirSwapsAdjacentUngrouped(t *testing.T) {
	cs := []TClip{{ID: 1, Out: 10}, {ID: 2, Out: 20}, {ID: 3, Out: 30}}
	out, _ := MoveClipDir(cs, 1, 1) // 普通右移：与相邻单片段交换
	if out[0].ID != 2 || out[1].ID != 1 || out[2].ID != 3 {
		t.Fatalf("普通右移应交换相邻片段得 [2,1,3], got %d,%d,%d", out[0].ID, out[1].ID, out[2].ID)
	}
}

func TestMoveClipDirBoundaryNoop(t *testing.T) {
	cs := []TClip{{ID: 1, Out: 10}, {ID: 2, Out: 20}}
	out, err := MoveClipDir(cs, 1, -1) // 已在最左
	if err != nil {
		t.Fatal(err)
	}
	if out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("最左继续左移应保持不变, got %d,%d", out[0].ID, out[1].ID)
	}
}

func TestMoveClipDirRejectsGroupedMover(t *testing.T) {
	// 已分组片段应使用整组移动；单片段移动须拒绝以免破坏组连续性。
	if _, err := MoveClipDir(groupedClips(), 2, 1); err == nil {
		t.Fatal("移动已分组片段应报错")
	}
}

// bug(同 bug6 家族): 在"组内"片段之后插入新片段时，不能落到组中间破坏组连续性，
// 应落到该组块之后。
func TestInsertAfterGroupedAnchorKeepsGroupContiguous(t *testing.T) {
	cs := []TClip{
		{ID: 1, GroupID: 7}, {ID: 2, GroupID: 7}, // 组7 (A,B)
		{ID: 9, GroupID: 0},                       // X
	}
	out, err := InsertAfter(cs, 1, TClip{ID: 0, SourceID: 99}) // 在组内 A 之后粘贴
	if err != nil {
		t.Fatal(err)
	}
	if out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("组7应保持连续 [A,B,...], got %d,%d,%d,%d", out[0].ID, out[1].ID, out[2].ID, out[3].ID)
	}
	if out[2].SourceID != 99 || out[2].GroupID != 0 {
		t.Fatalf("新片段应落在组块之后且未分组: %+v", out[2])
	}
	if out[3].ID != 9 {
		t.Fatalf("X 应在最后: %+v", out[3])
	}
}

// 回归：未分组锚点的插入位置不变(紧随其后)。
func TestInsertAfterUngroupedAnchorUnchanged(t *testing.T) {
	cs := []TClip{{ID: 1}, {ID: 2}, {ID: 3}}
	out, _ := InsertAfter(cs, 1, TClip{ID: 0, SourceID: 99})
	if out[0].ID != 1 || out[1].SourceID != 99 || out[2].ID != 2 || out[3].ID != 3 {
		t.Fatalf("未分组锚点应紧随其后插入, got %v", out)
	}
}

// Split 后右半段应继承 speed/volume/muted
func TestSplitInheritsSpeedVolumeMuted(t *testing.T) {
	clips := []TClip{
		{ID: 1, SourceID: 1, In: 0, Out: 100, Speed: 2.0, Volume: 0.5, Muted: true},
	}
	out, err := Split(clips, 1, 50)
	if err != nil {
		t.Fatalf("Split failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	if out[1].Speed != 2.0 {
		t.Errorf("right half speed: got %v, want 2.0", out[1].Speed)
	}
	if out[1].Volume != 0.5 {
		t.Errorf("right half volume: got %v, want 0.5", out[1].Volume)
	}
	if !out[1].Muted {
		t.Errorf("right half muted: got false, want true")
	}
}

// Duplicate 后副本应继承 speed/volume/muted
func TestDuplicateInheritsSpeedVolumeMuted(t *testing.T) {
	clips := []TClip{
		{ID: 1, SourceID: 1, In: 0, Out: 100, Speed: 0.5, Volume: 1.5, Muted: true},
	}
	out, err := Duplicate(clips, 1)
	if err != nil {
		t.Fatalf("Duplicate failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(out))
	}
	if out[1].Speed != 0.5 {
		t.Errorf("duplicate speed: got %v, want 0.5", out[1].Speed)
	}
	if out[1].Volume != 1.5 {
		t.Errorf("duplicate volume: got %v, want 1.5", out[1].Volume)
	}
	if !out[1].Muted {
		t.Errorf("duplicate muted: got false, want true")
	}
}
