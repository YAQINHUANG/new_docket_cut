package api

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"videoeditor/internal/store"
)

func TestTransientExportSampleReadKeepsCompletedOutput(t *testing.T) {
	const fixtureEnv = "DOCKET_TEST_COMPLETION_IO_FIXTURE"
	if data := os.Getenv(fixtureEnv); data != "" {
		// strace counts the calls on each thread. Keep the two sample reads
		// on the same thread so only inspection, after registration, gets EIO.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		st, err := store.Open(filepath.Join(data, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		s := &server{d: Deps{Store: st, DataDir: data}}
		result := s.deleteConfirmedExport(1, exportDeleteTarget{ID: 1})
		if result.Outcome != "pending" || result.Reason != "completion_unconfirmed" {
			t.Fatalf("temporary sample failure made the completed file deletable: %+v", result)
		}
		return
	}
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("requires strace to inject an EIO on one file read")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires real FFmpeg")
	}
	for _, legacy := range []bool{false, true} {
		name := "full fingerprint"
		if legacy {
			name = "legacy sample fingerprint"
		}
		t.Run(name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			if physicalCleanupCount(t, data, 1) == 0 {
				t.Skip("requires a filesystem that supports confirmed deletion")
			}
			db := filepath.Join(data, "app.db")
			st, err := store.Open(db)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			project, err := st.CreateProject("原成片可补登记")
			if err != nil || project.ID != 1 {
				t.Fatalf("fixture project: %+v, %v", project, err)
			}
			row, err := st.CreateExport(project.ID, "", "{}", "running")
			if err != nil || row.ID != 1 {
				t.Fatalf("fixture export: %+v, %v", row, err)
			}
			if err := os.Mkdir(filepath.Join(data, "export"), 0o700); err != nil {
				t.Fatal(err)
			}
			s := &server{d: Deps{Store: st, DataDir: data}}
			output, err := s.reserveExportOutput(row.ID, project.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer output.release(true)
			path := filepath.Join(data, "export", output.name)
			s3FFmpeg(t, "-y", "-f", "lavfi", "-i", "color=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads", "1", path)
			// Exactly one sample buffer avoids a second pread for a short EOF.
			if err := output.file.Truncate(64 * 1024); err != nil {
				t.Fatal(err)
			}
			receipt, err := output.completion(project.ID)
			if err != nil {
				t.Fatal(err)
			}
			if legacy {
				receipt.Fingerprint, _ = exportFingerprintDigests(receipt.Fingerprint)
			}
			if err := saveExportCompletion(output.parent, row.ID, receipt); err != nil {
				t.Fatal(err)
			}
			if _, _, err := st.RecoverStaleStatus(); err != nil {
				t.Fatal(err)
			}
			if _, err := st.Exec(`CREATE TRIGGER one_deferred_registration BEFORE UPDATE OF status ON exports
				WHEN NEW.status='done' BEGIN SELECT RAISE(ABORT, 'temporary registration write failure'); END`); err != nil {
				t.Fatal(err)
			}
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			trace := filepath.Join(data, "trace")
			cmd := exec.CommandContext(t.Context(), strace, "-f", "-qq", "-o", trace, "-e", "trace=pread64", "-P", path,
				"-e", "inject=pread64:error=EIO:when=2", binary, "-test.run=^TestTransientExportSampleReadKeepsCompletedOutput$")
			cmd.Env = append(os.Environ(), fixtureEnv+"="+data)
			out, err := cmd.CombinedOutput()
			if err != nil && strings.Contains(string(out), "ptrace") && strings.Contains(string(out), "Operation not permitted") {
				t.Skip("environment does not allow tracing the test child")
			}
			log, logErr := os.ReadFile(trace)
			if logErr != nil || strings.Count(string(log), "(INJECTED)") != 1 {
				t.Fatalf("expected one injected read error: %q (%v), child: %s", log, logErr, out)
			}
			if err != nil {
				t.Errorf("deletion request failed: %v\n%s", err, out)
			}
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				t.Fatal("the recoverable video was removed")
			}
			if _, err := st.Exec("DROP TRIGGER one_deferred_registration"); err != nil {
				t.Fatal(err)
			}
			if n, err := RecoverCompletedExports(st, data); err != nil || n != 1 {
				t.Fatalf("the completed output should register when storage is healthy: count=%d (%v)", n, err)
			}
		})
	}
}
