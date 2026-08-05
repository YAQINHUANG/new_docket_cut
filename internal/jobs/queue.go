package jobs

import (
	"log"
	"sync"
	"sync/atomic"
	"time"
)

type Job struct {
	ID   int64
	Kind string
}

type item struct {
	job  Job
	done func()
}

type Queue struct {
	ch      chan item
	handler func(Job)
	closed  atomic.Bool // Close 后禁止再入队，避免向已关闭 channel 发送 panic (v4.9)
	wg      sync.WaitGroup
}

func New(workers int, handler func(Job)) *Queue {
	q := &Queue{ch: make(chan item, 256), handler: handler}
	for i := 0; i < workers; i++ {
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			// 每个 job 包一层 recover，避免单任务 panic 导致 worker 永久退出 (P2-1)。
			// panic 后继续处理下一个 job，避免 channel 阻塞拖垮整个导入流程。
			for it := range q.ch {
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("jobs: worker panic on job id=%d kind=%s: %v", it.job.ID, it.job.Kind, r)
						}
					}()
					q.handler(it.job)
				}()
				if it.done != nil {
					it.done()
				}
			}
		}()
	}
	return q
}

func (q *Queue) Submit(j Job, done func()) {
	if q.closed.Load() {
		return
	}
	// 关闭竞态：Load 后 Close 仍可能 panic，recover 兜底 (v4.9 P1-JOB-1)
	defer func() { _ = recover() }()
	q.ch <- item{job: j, done: done}
}

// TrySubmit 非阻塞入队；通道已满或已关闭时立即返回 false，避免 HTTP handler 挂死/panic (v4.7/v4.9)。
func (q *Queue) TrySubmit(j Job, done func()) (ok bool) {
	if q.closed.Load() {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	select {
	case q.ch <- item{job: j, done: done}:
		return true
	default:
		return false
	}
}

// Close 关闭入队通道并等待所有 worker 退出（含在途 job 的 done 回调）(v5.0 P1-JOB-1)。
// 幂等：重复 Close 安全。须在 Store.Close 之前调用，避免导入写库与关库竞态。
func (q *Queue) Close() {
	if q.closed.CompareAndSwap(false, true) {
		close(q.ch)
	}
	q.wg.Wait()
}

// CloseTimeout 关闭入队通道并在限定时间内等待 worker 退出。
// 返回 false 时仍有 worker 在途，调用方不得关闭其可能使用的共享资源。
func (q *Queue) CloseTimeout(timeout time.Duration) bool {
	if q.closed.CompareAndSwap(false, true) {
		close(q.ch)
	}
	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()
	if timeout <= 0 {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}
