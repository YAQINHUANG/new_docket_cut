package store

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func historyFileStore(t *testing.T, path string) *Store {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func historyCrashSeed(t *testing.T, st *Store) (int64, HistoryCommand) {
	t.Helper()
	p, err := st.CreateProject("synthetic")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(p.ID, "synthetic.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.PushHistory(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 90, 30); err != nil {
		t.Fatal(err)
	}
	meta, err := st.HistoryMeta(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID, HistoryCommand{ID: "history-crash-synthetic", Protocol: 1, ProjectID: p.ID, Action: "undo", ExpectedVersion: meta.Version, ExpectedEpoch: meta.Epoch}
}

func TestHistoryH14FileSQLiteCrashChild(t *testing.T) {
	path := os.Getenv("NDC_HISTORY_SYNTHETIC_CHILD_DB")
	if path == "" {
		t.Skip("helper")
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := st.HistoryMeta(1)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("NDC_HISTORY_SYNTHETIC_CHILD_PHASE") == "before" {
		st.SetLifecycleTestHookForTest(func(step string) {
			if step == "historyBeforeCommit" {
				fmt.Println("history-commit-boundary")
				time.Sleep(30 * time.Second)
			}
		})
	}
	cmd := HistoryCommand{ID: "history-crash-synthetic", Protocol: 1, ProjectID: 1, Action: "undo", ExpectedVersion: meta.Version, ExpectedEpoch: meta.Epoch}
	if _, err := st.RunHistoryCommand(context.Background(), cmd); err != nil {
		t.Fatal(err)
	}
	fmt.Println("history-commit-boundary")
	time.Sleep(30 * time.Second)
}

func TestHistoryH14FileSQLiteProcessTermination(t *testing.T) {
	for _, phase := range []string{"before", "after"} {
		t.Run(phase, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.db")
			st := historyFileStore(t, path)
			pid, command := historyCrashSeed(t, st)
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, exe, "-test.run=^TestHistoryH14FileSQLiteCrashChild$")
			child.Env = append(os.Environ(), "NDC_HISTORY_SYNTHETIC_CHILD_DB="+path, "NDC_HISTORY_SYNTHETIC_CHILD_PHASE="+phase)
			out, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			child.Stderr = os.Stderr
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
			read := bufio.NewScanner(out)
			if !read.Scan() || read.Text() != "history-commit-boundary" {
				t.Fatalf("child did not reach %s boundary: %q %v", phase, read.Text(), read.Err())
			}
			if err := child.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			_ = child.Wait()
			reopened := historyFileStore(t, path)
			state, err := reopened.ReadHistoryState(context.Background(), pid, command.ID)
			if err != nil {
				t.Fatal(err)
			}
			if phase == "before" && (state.Receipt != nil || len(state.Clips) != 1 || state.Version != command.ExpectedVersion) {
				t.Fatalf("precommit termination persisted state: %+v", state)
			}
			if phase == "after" && (state.Receipt == nil || state.Receipt.Outcome != "applied" || len(state.Clips) != 0) {
				t.Fatalf("committed state did not survive: %+v", state)
			}
			retry, err := reopened.RunHistoryCommand(context.Background(), command)
			if err != nil || retry.Receipt == nil || retry.Receipt.Outcome != "applied" || len(retry.Clips) != 0 || retry.Epoch != command.ExpectedEpoch+1 {
				t.Fatalf("retry changed termination outcome: %+v %v", retry, err)
			}
		})
	}
}

func TestHistoryH31FileSQLiteFullRollsBackCommand(t *testing.T) {
	st := historyFileStore(t, filepath.Join(t.TempDir(), "history.db"))
	pid, cmd := historyCrashSeed(t, st)
	var pages int
	if err := st.db.QueryRow("PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("PRAGMA max_page_count=" + strconv.Itoa(pages)); err != nil {
		t.Fatal(err)
	}
	// 只扩充隔离测试回执的索引页，无生产数据。回执 INSERT 必须真实达到 SQLITE_FULL。
	var inserted int
	for inserted < 2500 {
		_, err := st.db.Exec(`INSERT INTO history_receipts
			(operation_id,protocol,project_id,action,expected_version,expected_epoch,outcome,version,epoch)
			VALUES(?,1,?,'undo',0,0,'nothing_to_undo',0,0)`, fmt.Sprintf("synthetic-receipt-fill-%06d-%s", inserted, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), pid)
		if err != nil {
			if !isSQLiteFull(err) {
				t.Fatal(err)
			}
			break
		}
		inserted++
	}
	if inserted == 2500 {
		t.Fatal("未触发 SQLite 页数上限")
	}
	// 用长字串防止回收的少量空页槽位让最终回执通过。此场景调用 Store，不放宽 HTTP ID 校验。
	cmd.ID += ": " + string(make([]byte, 10000))
	if _, err := st.RunHistoryCommand(context.Background(), cmd); !isSQLiteFull(err) {
		t.Fatalf("want SQLITE_FULL, got %v", err)
	}
	state, err := st.ReadHistoryState(context.Background(), pid, cmd.ID)
	if err != nil || state.Receipt != nil || state.Version != cmd.ExpectedVersion || state.Epoch != cmd.ExpectedEpoch || len(state.Clips) != 1 || !state.CanUndo {
		t.Fatalf("partial command at max_page_count: %+v %v", state, err)
	}
}

func isSQLiteFull(err error) bool {
	var sqliteErr interface{ Code() int }
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&255 == 13
}

func TestHistoryH17RequiredSchemaAndRepeatedOpen(t *testing.T) {
	for _, shape := range []string{"legacy", "view", "missing-column", "missing-key"} {
		t.Run(shape, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			ddl := map[string]string{
				"legacy":         schema,
				"view":           "CREATE VIEW history_receipts AS SELECT 1",
				"missing-column": "CREATE TABLE history_receipts (operation_id TEXT PRIMARY KEY)",
				"missing-key": `CREATE TABLE history_receipts (operation_id TEXT NOT NULL,protocol INTEGER,project_id INTEGER,action TEXT,
					expected_version INTEGER,expected_epoch INTEGER,outcome TEXT,version INTEGER,epoch INTEGER)`,
			}[shape]
			if _, err := db.Exec(ddl); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			st, err := Open(path)
			if shape != "legacy" {
				if err == nil {
					st.Close()
					t.Fatalf("malformed %s accepted", shape)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			pid, cmd := historyCrashSeed(t, st)
			first, err := st.RunHistoryCommand(context.Background(), cmd)
			if err != nil {
				t.Fatal(err)
			}
			st.Close()
			st = historyFileStore(t, path)
			got, err := st.RunHistoryCommand(context.Background(), cmd)
			if err != nil || got.Receipt == nil || *got.Receipt != *first.Receipt || got.Receipt.ProjectID != pid {
				t.Fatalf("receipt lost on repeated Open: %+v %v", got, err)
			}
		})
	}
}

func TestHistoryCapacityFixedSeed(t *testing.T) {
	for _, size := range []struct {
		name             string
		clips, snapshots int
	}{
		{"S0", 32, 5}, {"S1", 256, 20}, {"S2", 1024, 50},
	} {
		t.Run(size.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "capacity.db")
			st := historyFileStore(t, path)
			p, err := st.CreateProject("合成容量数据")
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSource(p.ID, "synthetic.mp4")
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewPCG(20261128, 7))
			inputs := make([]ClipInput, size.clips)
			for i := range inputs {
				in := rng.IntN(9000)
				inputs[i] = ClipInput{SourceID: src.ID, InFrame: in, OutFrame: in + 30, FrameFPS: 30, Scale: 1, FitMode: "contain", Speed: 1, Volume: 1, Contrast: 1, Saturation: 1}
			}
			if err := st.ReplaceClips(p.ID, inputs); err != nil {
				t.Fatal(err)
			}
			// 采集有代表性的稀疏标记点和关键帧，合成 fixture 不创建磁盘媒体。
			clips, err := st.ListClips(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			for index, clip := range clips {
				if index%16 == 0 {
					if _, err := st.AddMarker(p.ID, float64(index), "synthetic", "#ff9500"); err != nil {
						t.Fatal(err)
					}
				}
				if index%4 == 0 {
					if _, err := st.AddKeyframe(clip.ID, "brightness", 0.3, 0.2, "linear"); err != nil {
						t.Fatal(err)
					}
				}
			}
			snap, err := st.snapshotProject(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < size.snapshots; i++ {
				snap.Clips[i%len(snap.Clips)].TX = rng.Float64() / 2
				raw, err := json.Marshal(snap)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',?,?)", p.ID, i+1, string(raw)); err != nil {
					t.Fatal(err)
				}
			}
			var historyBytes int64
			if err := st.db.QueryRow("SELECT COALESCE(SUM(length(json)),0) FROM snaps WHERE project_id=?", p.ID).Scan(&historyBytes); err != nil {
				t.Fatal(err)
			}
			meta, err := st.HistoryMeta(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			start := time.Now()
			state, err := st.RunHistoryCommand(ctx, HistoryCommand{ID: "synthetic-capacity-" + size.name, Protocol: 1, ProjectID: p.ID, Action: "undo", ExpectedVersion: meta.Version, ExpectedEpoch: meta.Epoch})
			if err != nil || state.Receipt == nil || state.Receipt.Outcome != "applied" {
				t.Fatalf("capacity command: %v %+v", err, state.Receipt)
			}
			storeElapsed := time.Since(start)
			serializationStart := time.Now()
			raw, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			jsonElapsed := time.Since(serializationStart)
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			rss := "unavailable"
			if proc, err := os.ReadFile("/proc/self/status"); err == nil {
				for line := range strings.SplitSeq(string(proc), "\n") {
					if value, ok := strings.CutPrefix(line, "VmRSS:"); ok {
						rss = strings.TrimSpace(value)
						break
					}
				}
			}
			stat := func(file string) int64 {
				if info, err := os.Stat(file); err == nil {
					return info.Size()
				}
				return 0
			}
			wait := st.db.Stats()
			total := storeElapsed + jsonElapsed
			t.Logf("seed=20261128/7 clips=%d markers=%d keyframes=%d snapshots=%d receipts=1 history_bytes=%d response_bytes=%d db_bytes=%d wal_bytes=%d store_with_snapshot_serialization=%s response_json=%s total=%s heap_bytes=%d rss=%s pool_wait_count=%d pool_wait_time=%s outcome=%s",
				size.clips, len(snap.Markers), len(snap.Keyframes), size.snapshots, historyBytes, len(raw), stat(path), stat(path+"-wal"), storeElapsed, jsonElapsed, total, mem.HeapAlloc, rss, wait.WaitCount, wait.WaitDuration, state.Receipt.Outcome)
			if total >= 30*time.Second {
				t.Fatal("超过客户端 30 秒预算")
			}
		})
	}
}

func TestS3LegacySnapshotKeepsProjectMetadata(t *testing.T) {
	s := newTestStore(t)
	p, err := s.CreateProject("保留现有名称")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAspectRatio(p.ID, "9:16"); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{`[]`, `{"clips":[],"markers":[],"keyframes":[]}`} {
		snapshot, err := unmarshalSnapshot(old)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.restoreProject(p.ID, snapshot); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetProject(p.ID)
		if err != nil || got.Name != p.Name || got.AspectRatio != "9:16" {
			t.Fatalf("旧快照恢复覆盖了项目属性: %+v %v", got, err)
		}
	}
}
