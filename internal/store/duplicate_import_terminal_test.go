package store

import "testing"

func TestDeleteDuplicateSourceIfCurrentGuards(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*testing.T, *Store, int64, int64, int64, int64) (int64, int64, int64, string)
		want   bool
	}{
		{name: "valid", want: true},
		{name: "stale generation", change: func(t *testing.T, st *Store, pid, srcID, candidateID, generation int64) (int64, int64, int64, string) {
			return pid, candidateID, generation + 1, "same-hash"
		}},
		{name: "referenced source", change: func(t *testing.T, st *Store, pid, srcID, candidateID, generation int64) (int64, int64, int64, string) {
			if _, err := st.AppendClip(pid, srcID, 0, 30); err != nil {
				t.Fatal(err)
			}
			return pid, candidateID, generation, "same-hash"
		}},
		{name: "candidate pending", change: func(t *testing.T, st *Store, pid, srcID, candidateID, generation int64) (int64, int64, int64, string) {
			if err := st.UpdateSourceMeta(candidateID, SourceMeta{ContentHash: "same-hash", Status: "pending"}); err != nil {
				t.Fatal(err)
			}
			return pid, candidateID, generation, "same-hash"
		}},
		{name: "candidate hash changed", change: func(t *testing.T, st *Store, pid, srcID, candidateID, generation int64) (int64, int64, int64, string) {
			if err := st.UpdateSourceMeta(candidateID, SourceMeta{ContentHash: "other-hash", Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			return pid, candidateID, generation, "same-hash"
		}},
		{name: "cross project candidate", change: func(t *testing.T, st *Store, pid, srcID, candidateID, generation int64) (int64, int64, int64, string) {
			other, err := st.CreateProject("其他项目")
			if err != nil {
				t.Fatal(err)
			}
			foreign, err := st.CreateSourceWithQuickHash(other.ID, "foreign.mp4", "quick")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(foreign.ID, SourceMeta{ContentHash: "same-hash", Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			return pid, foreign.ID, generation, "same-hash"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			project, err := st.CreateProject("测试项目")
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := st.CreateSourceWithQuickHash(project.ID, "ready.mp4", "quick")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(candidate.ID, SourceMeta{ContentHash: "same-hash", Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSourceWithQuickHash(project.ID, "pending.mp4", "quick")
			if err != nil {
				t.Fatal(err)
			}
			generation, err := st.GetSourceImportGeneration(src.ID)
			if err != nil {
				t.Fatal(err)
			}
			pid, candidateID, requestedGeneration, hash := project.ID, candidate.ID, generation, "same-hash"
			if tc.change != nil {
				pid, candidateID, requestedGeneration, hash = tc.change(t, st, pid, src.ID, candidateID, generation)
			}
			deleted, err := st.DeleteDuplicateSourceIfCurrent(src.ID, pid, requestedGeneration, candidateID, hash)
			if err != nil {
				t.Fatal(err)
			}
			if deleted != tc.want {
				t.Fatalf("删除结果: got=%t want=%t", deleted, tc.want)
			}
			_, err = st.GetSource(src.ID)
			if (err == nil) == tc.want {
				t.Fatalf("临时素材保留状态与删除结果不符: err=%v", err)
			}
		})
	}
}

func TestDeleteDuplicateSourceAndRelinkOrder(t *testing.T) {
	for _, relinkFirst := range []bool{true, false} {
		st, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		project, err := st.CreateProject("重链顺序")
		if err != nil {
			t.Fatal(err)
		}
		candidate, err := st.CreateSourceWithQuickHash(project.ID, "ready.mp4", "quick")
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(candidate.ID, SourceMeta{ContentHash: "same-hash", Status: "ready"}); err != nil {
			t.Fatal(err)
		}
		src, err := st.CreateSourceWithQuickHash(project.ID, "pending.mp4", "quick")
		if err != nil {
			t.Fatal(err)
		}
		generation, err := st.GetSourceImportGeneration(src.ID)
		if err != nil {
			t.Fatal(err)
		}
		relink := func() error { return st.RelinkSource(src.ID, "new.mp4", SourceMeta{Status: "ready"}) }
		if relinkFirst {
			if err := relink(); err != nil {
				t.Fatal(err)
			}
		}
		deleted, err := st.DeleteDuplicateSourceIfCurrent(src.ID, project.ID, generation, candidate.ID, "same-hash")
		if err != nil || deleted == relinkFirst {
			t.Fatalf("重链优先=%t 删除=%t 错误=%v", relinkFirst, deleted, err)
		}
		if !relinkFirst && relink() == nil {
			t.Fatal("删除优先后重链不应成功")
		}
		st.Close()
	}
}
