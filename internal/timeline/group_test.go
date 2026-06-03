package timeline

import "testing"

func gclips() []TClip {
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 10},
		{ID: 2, SourceID: 10, In: 10, Out: 20},
		{ID: 3, SourceID: 10, In: 20, Out: 30},
	}
}

func TestNewGroup(t *testing.T) {
	out, err := NewGroup(gclips(), 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	if out[1].GroupID != 7 {
		t.Fatalf("应给 clip2 设组7: %+v", out[1])
	}
	// 已分组不可再新建
	if _, err := NewGroup(out, 2, 8); err == nil {
		t.Fatal("已分组应拒绝新建")
	}
}

func TestJoinGroupAppendsToTail(t *testing.T) {
	cs, _ := NewGroup(gclips(), 1, 7)
	out, err := JoinGroup(cs, 3, 7)
	if err != nil {
		t.Fatal(err)
	}
	if out[0].ID != 1 || out[1].ID != 3 || out[2].ID != 2 {
		t.Fatalf("加入应续接到组块尾: %v", []int64{out[0].ID, out[1].ID, out[2].ID})
	}
	if out[1].GroupID != 7 {
		t.Fatalf("clip3 应属组7: %+v", out[1])
	}
}

func TestLeaveGroup(t *testing.T) {
	cs, _ := NewGroup(gclips(), 1, 7)
	cs, _ = JoinGroup(cs, 2, 7)
	out, err := LeaveGroup(cs, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range out {
		if c.ID == 1 && c.GroupID != 0 {
			t.Fatalf("clip1 应已离组: %+v", c)
		}
	}
	if _, err := LeaveGroup(gclips(), 1); err == nil {
		t.Fatal("未分组应报错")
	}
}

func grouped() []TClip {
	return []TClip{
		{ID: 1, SourceID: 10, In: 0, Out: 10, GroupID: 7},
		{ID: 2, SourceID: 10, In: 10, Out: 20, GroupID: 7},
		{ID: 3, SourceID: 10, In: 20, Out: 30},
	}
}

func TestDeleteGroup(t *testing.T) {
	out, err := DeleteGroup(grouped(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 3 {
		t.Fatalf("应只剩 clip3: %+v", out)
	}
}

func TestDuplicateGroupAfterOriginalAsNewGroup(t *testing.T) {
	out, err := DuplicateGroup(grouped(), 7, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 5 {
		t.Fatalf("应有 5 段, got %d", len(out))
	}
	if out[2].GroupID != 9 || out[3].GroupID != 9 {
		t.Fatalf("副本应为新组9: %+v", out[2:4])
	}
	if out[4].ID != 3 {
		t.Fatalf("非组片段应在副本之后: %+v", out[4])
	}
}

func TestMoveGroup(t *testing.T) {
	out, _ := MoveGroup(grouped(), 7, 1)
	if out[0].ID != 3 || out[1].ID != 1 || out[2].ID != 2 {
		t.Fatalf("右移错误: %v", []int64{out[0].ID, out[1].ID, out[2].ID})
	}
	back, _ := MoveGroup(out, 7, -1)
	if back[0].ID != 1 || back[1].ID != 2 || back[2].ID != 3 {
		t.Fatalf("左移错误: %v", []int64{back[0].ID, back[1].ID, back[2].ID})
	}
}

// bug(同 bug6 家族): 整组移动经过另一个相邻视频组时，应整体跨越该组，不能把对方组拆散。
func TestMoveGroupJumpsAdjacentGroupRight(t *testing.T) {
	cs := []TClip{
		{ID: 1, GroupID: 7}, {ID: 2, GroupID: 7}, // 组7 (A,B)
		{ID: 3, GroupID: 9}, {ID: 4, GroupID: 9}, // 组9 (C,D)
	}
	out, err := MoveGroup(cs, 7, 1) // 组7 右移 → 整体越过组9 → [C,D,A,B]
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{out[0].ID, out[1].ID, out[2].ID, out[3].ID}
	want := []int64{3, 4, 1, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("组7右移应整体越过组9得 [C,D,A,B], got %v", got)
		}
	}
}

func TestMoveGroupJumpsAdjacentGroupLeft(t *testing.T) {
	cs := []TClip{
		{ID: 3, GroupID: 9}, {ID: 4, GroupID: 9}, // 组9 (C,D)
		{ID: 1, GroupID: 7}, {ID: 2, GroupID: 7}, // 组7 (A,B)
	}
	out, err := MoveGroup(cs, 7, -1) // 组7 左移 → 整体越过组9 → [A,B,C,D]
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{out[0].ID, out[1].ID, out[2].ID, out[3].ID}
	want := []int64{1, 2, 3, 4}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("组7左移应整体越过组9得 [A,B,C,D], got %v", got)
		}
	}
}

func TestDissolve(t *testing.T) {
	out, err := Dissolve(grouped(), 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range out {
		if c.GroupID != 0 {
			t.Fatalf("解散后不应有组: %+v", c)
		}
	}
}
