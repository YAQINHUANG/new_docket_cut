package jobs

import "log"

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
}

func New(workers int, handler func(Job)) *Queue {
	q := &Queue{ch: make(chan item, 256), handler: handler}
	for i := 0; i < workers; i++ {
		go func() {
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

func (q *Queue) Submit(j Job, done func()) { q.ch <- item{job: j, done: done} }
func (q *Queue) Close()                    { close(q.ch) }
