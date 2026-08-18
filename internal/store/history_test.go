package store

import (
	"fmt"
	"testing"
)

func TestReplaceClipsAndHistory(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/history.mp4")
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 50}, {SourceID: src.ID, InFrame: 50, OutFrame: 90}})
	if v := s.ClipsCount(p.ID); v != 2 {
		t.Fatalf("want 2 clips, got %d", v)
	}
	s.PushHistory(p.ID)
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 90}})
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

// TestUndoDeleteBySeq 验证 Undo 用 seq 精确删除快照，而非用 json 删除 (P1-后端4)。
// 修复前：DELETE FROM snaps WHERE json=? 会删除所有 JSON 相同的快照。
// 修复后：DELETE FROM snaps WHERE seq=? 只删除最新一条快照。
func TestUndoDeleteBySeq(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")

	// 手动插入两条相同 JSON 的 undo 快照（不同 seq）
	sameJSON := `{"clips":[]}`
	if _, err := s.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?, 'undo', 1, ?)", p.ID, sameJSON); err != nil {
		t.Fatalf("insert snap 1: %v", err)
	}
	if _, err := s.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?, 'undo', 2, ?)", p.ID, sameJSON); err != nil {
		t.Fatalf("insert snap 2: %v", err)
	}

	// 调用 Undo，应只删除 seq=2 的快照（最新一条）
	if err := s.Undo(p.ID); err != nil {
		t.Fatalf("Undo: %v", err)
	}

	// 验证 undo 栈中还有 1 条快照（seq=1 未被误删）
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='undo'", p.ID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("want 1 undo snap remaining (seq=1), got %d", count)
	}
	var remainingSeq int
	if err := s.db.QueryRow("SELECT seq FROM snaps WHERE project_id=? AND stack='undo'", p.ID).Scan(&remainingSeq); err != nil {
		t.Fatalf("query seq: %v", err)
	}
	if remainingSeq != 1 {
		t.Fatalf("want remaining seq=1, got %d", remainingSeq)
	}
}

// TestRedoDeleteBySeq 验证 Redo 用 seq 精确删除快照 (P1-后端4)。
func TestRedoDeleteBySeq(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")

	// 手动插入两条相同 JSON 的 redo 快照（不同 seq）
	sameJSON := `{"clips":[]}`
	if _, err := s.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?, 'redo', 1, ?)", p.ID, sameJSON); err != nil {
		t.Fatalf("insert redo snap 1: %v", err)
	}
	if _, err := s.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?, 'redo', 2, ?)", p.ID, sameJSON); err != nil {
		t.Fatalf("insert redo snap 2: %v", err)
	}

	// 调用 Redo，应只删除 seq=2 的快照
	if err := s.Redo(p.ID); err != nil {
		t.Fatalf("Redo: %v", err)
	}

	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='redo'", p.ID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("want 1 redo snap remaining (seq=1), got %d", count)
	}
}

// TestPushHistoryTxRetains50 验证 PushHistoryTx 在超过 50 条快照时保留最近 50 条 (P1-后端4)。
// 当前公式 seq <= maxSeq-50+1 = maxSeq-49 经分析正确保留 50 条（maxSeq-48 ~ maxSeq+1），
// 任务描述称存在 off-by-one 但实际不存在；保留此测试作为回归防护。
func TestPushHistoryTxRetains50(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")

	// 推送 51 个不同的快照
	for i := 0; i < 51; i++ {
		snapJSON := fmt.Sprintf(`{"clips":[{"id":%d,"source_id":1,"in_frame":0,"out_frame":100}]}`, i)
		tx, err := s.db.Begin()
		if err != nil {
			t.Fatalf("begin %d: %v", i, err)
		}
		if err := s.PushHistoryTx(tx, p.ID, []byte(snapJSON)); err != nil {
			tx.Rollback()
			t.Fatalf("PushHistoryTx %d: %v", i, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit %d: %v", i, err)
		}
	}

	// 验证保留了 50 个快照（seq 2~51），seq=1 应被删除
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=? AND stack='undo'", p.ID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 50 {
		t.Fatalf("want 50 undo snaps retained, got %d (off-by-one)", count)
	}
	// 验证最旧的保留快照 seq=2（seq=1 被删除）
	var minSeq int
	if err := s.db.QueryRow("SELECT MIN(seq) FROM snaps WHERE project_id=? AND stack='undo'", p.ID).Scan(&minSeq); err != nil {
		t.Fatalf("min seq: %v", err)
	}
	if minSeq != 2 {
		t.Fatalf("want min seq=2 (seq=1 deleted), got %d", minSeq)
	}
}
