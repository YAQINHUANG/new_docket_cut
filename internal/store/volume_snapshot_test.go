package store

import "testing"

func TestSnapshotVolumeMissingAndExplicitZero(t *testing.T) {
	for _, payload := range []string{
		`[{"source_id":1},{"source_id":2,"volume":0},{"source_id":3,"volume":1}]`,
		`{"clips":[{"source_id":1},{"source_id":2,"volume":0},{"source_id":3,"volume":1}]}`,
	} {
		snap, err := unmarshalSnapshot(payload)
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Clips) != 3 {
			t.Fatalf("快照片段数量: %+v", snap)
		}
		for i, want := range []float64{1, 0, 1} {
			if snap.Clips[i].Volume != want {
				t.Errorf("片段%d音量: got=%v want=%v payload=%s", i, snap.Clips[i].Volume, want, payload)
			}
		}
	}
}
