package store

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestHistoryH26StartupFencesLiveAndLegacySnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	st := historyFileStore(t, path)
	project, err := st.CreateProject("synthetic migration")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, "synthetic.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("UPDATE sources SET fps=60 WHERE id=?", src.ID); err != nil {
		t.Fatal(err)
	}
	clip, err := st.AppendClip(project.ID, src.ID, 0, 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKeyframe(clip.ID, "rotation", 0.5, 2, "linear"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKeyframe(clip.ID, "unsupported", 0.5, 2, "linear"); err != nil {
		t.Fatal(err)
	}
	old, err := st.HistoryMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.PushHistory(project.ID); err != nil {
		t.Fatal(err)
	}
	old, err = st.HistoryMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if err := st.MigrateFrameFPS(30); err != nil {
		t.Fatal(err)
	}
	live, err := st.ReadHistoryState(context.Background(), project.ID, "")
	if err != nil || live.Epoch != old.Epoch+2 || live.Version != old.Version+2 || len(live.Clips) != 1 || live.Clips[0].FrameFPS != 60 || live.Clips[0].OutFrame != 60 {
		t.Fatalf("startup result: %+v %v", live, err)
	}
	stale := HistoryCommand{ID: "startup-history-old-intent", Protocol: 1, ProjectID: project.ID, Action: "undo", ExpectedVersion: old.Version, ExpectedEpoch: old.Epoch}
	prior, err := st.RunHistoryCommand(context.Background(), stale)
	if err != nil || prior.Receipt == nil || prior.Receipt.Outcome != "conflict" {
		t.Fatalf("old intent applied: %+v %v", prior, err)
	}
	latest := stale
	latest.ID = "startup-history-fresh-intent"
	latest.ExpectedVersion = live.Version
	latest.ExpectedEpoch = live.Epoch
	got, err := st.RunHistoryCommand(context.Background(), latest)
	if err != nil || len(got.Clips) != 1 || got.Clips[0].FrameFPS != 60 || got.Clips[0].OutFrame != 60 || got.Keyframes == nil || len(*got.Keyframes) != 1 || (*got.Keyframes)[0].Property != "rotation" {
		t.Fatalf("undo reintroduced old data: %+v %v", got, err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if err := st.MigrateFrameFPS(30); err != nil {
		t.Fatal(err)
	}
	repeat, err := st.HistoryMeta(project.ID)
	if err != nil || repeat != got.HistoryMeta {
		t.Fatalf("idempotent migration advanced generation: %+v %v", repeat, err)
	}
}

func TestHistoryA04LegacyReferenceSurvivesRollbackAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	st := historyFileStore(t, path)
	p, err := st.CreateProject("legacy history")
	if err != nil {
		t.Fatal(err)
	}
	s, err := st.CreateSource(p.ID, "synthetic.mp4")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal([]ClipInput{{SourceID: s.ID, InFrame: 0, OutFrame: 15, FrameFPS: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("INSERT INTO snaps(project_id,stack,seq,json) VALUES(?,'undo',1,?)", p.ID, string(legacy)); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st = historyFileStore(t, path)
	if candidates, err := st.OrphanSources(p.ID); err != nil || len(candidates) != 0 {
		t.Fatalf("legacy source became candidate: %+v %v", candidates, err)
	}
	if deleted, batch, err := st.DeleteOrphanSourceWithCleanup(s.ID, p.ID); deleted || batch != nil || err != ErrSourceReferencedByHistory {
		t.Fatalf("protected source: %t %+v %v", deleted, batch, err)
	}
	if err := st.Undo(p.ID); err != nil {
		t.Fatal(err)
	}
	clips, err := st.ListClips(p.ID)
	if err != nil || len(clips) != 1 || clips[0].SourceID != s.ID {
		t.Fatalf("legacy restore: %+v %v", clips, err)
	}
}

func TestHistoryH33IsolatedOldProcess(t *testing.T) {
	mode := os.Getenv("NDC_H33_SYNTHETIC_PROCESS")
	if mode == "" {
		t.Skip("helper")
	}
	if mode == "holds-db" {
		conn, err := sql.Open("sqlite", os.Getenv("NDC_H33_SYNTHETIC_DB"))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.Ping(); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Println("ready")
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryH33IsolatedUpgradePreflight(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("隔离检查使用 Linux 子进程的 procfs")
	}
	path := filepath.Join(t.TempDir(), "synthetic.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(schema); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}

	verifiedStopped := 0
	for _, test := range []struct{ name, want string }{
		{"holds-db", "仍持库"},
		{"alive-without-db", "未停止"},
		{"check-unavailable", "无法核验"},
	} {
		t.Run(test.name, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, exe, "-test.run=^TestHistoryH33IsolatedOldProcess$")
			child.Env = append(os.Environ(), "NDC_H33_SYNTHETIC_PROCESS="+test.name, "NDC_H33_SYNTHETIC_DB="+path)
			stdin, err := child.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			child.Stderr = os.Stderr
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdin.Close(); _ = child.Wait() }()
			ready := bufio.NewScanner(stdout)
			if !ready.Scan() || ready.Text() != "ready" {
				t.Fatalf("child startup: %q %v", ready.Text(), ready.Err())
			}
			fdDir := fmt.Sprintf("/proc/%d/fd", child.Process.Pid)
			checkHandles := func() ([]os.DirEntry, error) {
				if test.name == "check-unavailable" {
					return nil, fs.ErrPermission
				}
				return os.ReadDir(fdDir)
			}
			// 隔离演练只检查本测试创建的进程。所有拒绝分支都发生在打开新 Store 之前。
			preflight := func(stopped bool) string {
				fds, err := checkHandles()
				if stopped && errors.Is(err, fs.ErrNotExist) {
					return ""
				}
				if err != nil {
					return "无法核验"
				}
				for _, fd := range fds {
					target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
					if errors.Is(err, fs.ErrNotExist) {
						continue
					}
					if err != nil {
						return "无法核验"
					}
					if target == path || target == path+"-wal" || target == path+"-shm" {
						return "仍持库"
					}
				}
				if !stopped {
					return "未停止"
				}
				return "无法核验"
			}
			if result := preflight(false); result != test.want {
				if result == "无法核验" {
					t.Skip("隔离环境无法读取自建测试进程的文件句柄")
				}
				t.Fatalf("拒绝分支: got %q want %q", result, test.want)
			}
			if err := stdin.Close(); err != nil {
				t.Fatal(err)
			}
			if err := child.Wait(); err != nil {
				t.Fatal(err)
			}
			if test.name == "check-unavailable" {
				if result := preflight(true); result != test.want {
					t.Fatalf("进程停止仍无法核验时应保持拒绝: %q", result)
				}
				return
			}
			if result := preflight(true); result != "" {
				t.Fatalf("关闭自建子进程后应完成检查: %q", result)
			}
			verifiedStopped++
		})
	}
	if verifiedStopped != 2 {
		t.Skip("旧进程的关闭与文件句柄未能完整核验，保留临时旧库")
	}

	// 三个拒绝分支完成后，确认临时库仍为旧结构，然后才运行迁移。
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	var receipts int
	if err := old.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='history_receipts'").Scan(&receipts); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	if receipts != 0 {
		t.Fatal("拒绝分支不应提前迁移旧库")
	}
	st := historyFileStore(t, path)
	if err := st.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='history_receipts'").Scan(&receipts); err != nil || receipts != 1 {
		t.Fatalf("确认关闭后运行隔离迁移: receipts=%d err=%v", receipts, err)
	}
}
