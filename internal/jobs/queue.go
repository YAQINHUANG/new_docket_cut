package jobs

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
			for it := range q.ch {
				q.handler(it.job)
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
