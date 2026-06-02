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
