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

// TestQueueTrySubmitFull v4.7 P1-JOB-1：通道满时 TrySubmit 立即返回 false，不阻塞。
func TestQueueTrySubmitFull(t *testing.T) {
	started := make(chan struct{})
	block := make(chan struct{})
	q := New(1, func(j Job) {
		close(started)
		<-block // 卡住唯一 worker，填满缓冲
	})
	// 先塞满：1 个在跑 + 256 缓冲
	if !q.TrySubmit(Job{ID: 0}, nil) {
		t.Fatal("first TrySubmit should succeed")
	}
	<-started
	for i := 1; i <= 256; i++ {
		if !q.TrySubmit(Job{ID: int64(i)}, nil) {
			t.Fatalf("buffer fill TrySubmit #%d should succeed", i)
		}
	}
	// 再提交应立即失败且不阻塞
	done := make(chan struct{})
	go func() {
		ok := q.TrySubmit(Job{ID: 999}, nil)
		if ok {
			t.Error("TrySubmit on full queue should return false")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("TrySubmit blocked on full queue (expected non-blocking)")
	}
	close(block)
	q.Close()
}

// TestQueueTrySubmitAfterClose v4.9 P1-JOB-1：Close 后 TrySubmit 返回 false 且不 panic。
func TestQueueTrySubmitAfterClose(t *testing.T) {
	q := New(1, func(j Job) {})
	q.Close()
	// 连续多次：验证幂等 Close + 关闭后入队安全
	q.Close()
	ok := q.TrySubmit(Job{ID: 1}, nil)
	if ok {
		t.Fatal("TrySubmit after Close should return false")
	}
	// Submit 也不应 panic
	q.Submit(Job{ID: 2}, nil)
}

// TestQueueCloseWaitsForInFlight v5.0 P1-JOB-1：Close 须等在途 job（含 done）完成后再返回。
func TestQueueCloseWaitsForInFlight(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var doneRan atomic.Bool
	q := New(1, func(j Job) {
		close(started)
		<-release
	})
	q.Submit(Job{ID: 1}, func() { doneRan.Store(true) })
	<-started
	closed := make(chan struct{})
	go func() {
		q.Close()
		close(closed)
	}()
	// Close 应阻塞直到 release
	select {
	case <-closed:
		t.Fatal("Close returned before in-flight job finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not return after job finished")
	}
	if !doneRan.Load() {
		t.Fatal("done callback must run before Close returns")
	}
}

// TestQueueCloseTimeoutReturns 验证关停兜底不会因单个 worker 永久阻塞而无限等待。
func TestQueueCloseTimeoutReturns(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	q := New(1, func(Job) {
		close(started)
		<-release
	})
	if !q.TrySubmit(Job{ID: 1}, nil) {
		t.Fatal("submit job")
	}
	<-started
	if q.CloseTimeout(30 * time.Millisecond) {
		t.Fatal("CloseTimeout returned success while worker was blocked")
	}
	close(release)
	if !q.CloseTimeout(time.Second) {
		t.Fatal("CloseTimeout did not observe worker completion")
	}
}
