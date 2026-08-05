package api

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStagingProcessLockSerializesSeparateProcess(t *testing.T) {
	dataDir := t.TempDir()
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("acquire first staging lock: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestStagingProcessLockHelper", "--", dataDir)
	cmd.Env = append(os.Environ(), "V539_STAGING_LOCK_HELPER=1")
	if err := cmd.Start(); err != nil {
		release()
		t.Fatalf("start lock helper: %v", err)
	}
	marker := filepath.Join(dataDir, "helper-acquired")
	time.Sleep(150 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		release()
		_ = cmd.Process.Kill()
		t.Fatal("second process acquired staging lock before first release")
	}

	release()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("lock helper failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("lock helper did not enter critical section after release: %v", err)
	}
}

func TestStagingProcessLockHonorsCancellation(t *testing.T) {
	dataDir := t.TempDir()
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("acquire first staging lock: %v", err)
	}
	defer release()

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		secondRelease, lockErr := acquireStagingProcessLock(ctx, dataDir)
		if secondRelease != nil {
			secondRelease()
		}
		result <- lockErr
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case lockErr := <-result:
		if !errors.Is(lockErr, context.Canceled) {
			t.Fatalf("cancelled lock error = %v, want context.Canceled", lockErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled lock wait did not return")
	}
}

func TestStagingProcessLockHelper(t *testing.T) {
	if os.Getenv("V539_STAGING_LOCK_HELPER") != "1" {
		return
	}
	if len(os.Args) == 0 {
		os.Exit(2)
	}
	dataDir := os.Args[len(os.Args)-1]
	release, err := acquireStagingProcessLock(context.Background(), dataDir)
	if err != nil {
		os.Exit(3)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "helper-acquired"), []byte("ok"), 0o600); err != nil {
		release()
		os.Exit(4)
	}
	time.Sleep(50 * time.Millisecond)
	release()
}
