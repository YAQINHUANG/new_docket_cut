package jobs

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQueueConcurrencyCap(t *testing.T) {
	var running, maxSeen int32
	var mu sync.Mutex
	q := New(2, func(j Job) {
		n := atomic.AddInt32(&running, 1)
		mu.Lock()
		if n > maxSeen {
			maxSeen = n
		}
		mu.Unlock()
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&running, -1)
	})
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		q.Submit(Job{ID: int64(i)}, func() { wg.Done() })
	}
	wg.Wait()
	if maxSeen > 2 {
		t.Fatalf("concurrency exceeded cap: %d", maxSeen)
	}
	q.Close()
}

// TestQueueWorkerPanicRecover 验证单个 job panic 不会导致 worker 永久退出 (P2-1)。
// 修复前：worker panic 后会直接退出，后续所有 job 都无法被处理。
// 修复后：worker 内部 per-job recover，panic 后继续处理下一个 job。
func TestQueueWorkerPanicRecover(t *testing.T) {
	var processed int32
	q := New(1, func(j Job) {
		if j.ID == 1 {
			panic("simulated panic for job 1")
		}
		atomic.AddInt32(&processed, 1)
	})
	var wg sync.WaitGroup
	// job 1 panic，job 2/3 应正常处理
	for i := 1; i <= 3; i++ {
		wg.Add(1)
		idx := int64(i)
		q.Submit(Job{ID: idx}, func() { wg.Done() })
	}
	wg.Wait()
	if got := atomic.LoadInt32(&processed); got != 2 {
		t.Fatalf("expected 2 processed jobs after panic recovery, got %d", got)
	}
	q.Close()
}
