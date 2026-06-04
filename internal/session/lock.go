package session

import "sync"

// Lock 维护项目级别的活动会话锁。
type Lock struct {
	mu   sync.Mutex
	held map[int64]string
}

func New() *Lock { return &Lock{held: map[int64]string{}} }

// Acquire 尝试获取 projectID 的锁。未被占用或自己持有 → (true, "")；他人持有 → (false, holderToken)。
func (l *Lock) Acquire(projectID int64, token string) (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h, ok := l.held[projectID]; ok && h != token {
		return false, h
	}
	l.held[projectID] = token
	return true, ""
}

// Release 释放该 token 持有的锁。
func (l *Lock) Release(projectID int64, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[projectID] == token {
		delete(l.held, projectID)
	}
}
