package session

import (
	"sync"
	"time"
)

// Lock 维护项目级别的活动会话锁，支持 TTL 自动过期。
type Lock struct {
	mu   sync.Mutex
	held map[int64]lockEntry
	ttl  time.Duration // 0 表示永不过期
}

type lockEntry struct {
	token      string
	acquiredAt time.Time
}

func New() *Lock { return &Lock{held: map[int64]lockEntry{}} }

// NewWithTTL 创建带 TTL 的锁，超过 TTL 未续期自动释放。
func NewWithTTL(ttl time.Duration) *Lock {
	return &Lock{held: map[int64]lockEntry{}, ttl: ttl}
}

// Acquire 尝试获取 projectID 的锁。未被占用或自己持有 → (true, "")；他人持有 → (false, holderToken)。
func (l *Lock) Acquire(projectID int64, token string) (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.held[projectID]; ok && e.token != token {
		// 检查是否已过期
		if l.ttl > 0 && time.Since(e.acquiredAt) > l.ttl {
			delete(l.held, projectID)
		} else {
			return false, e.token
		}
	}
	l.held[projectID] = lockEntry{token: token, acquiredAt: time.Now()}
	return true, ""
}

// Release 释放该 token 持有的锁。
func (l *Lock) Release(projectID int64, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.held[projectID]; ok && e.token == token {
		delete(l.held, projectID)
	}
}

// Refresh 续期该 token 持有的锁（重置 acquiredAt）。
func (l *Lock) Refresh(projectID int64, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.held[projectID]; ok && e.token == token {
		e.acquiredAt = time.Now()
		l.held[projectID] = e
	}
}

// ForceAcquire 强制获取锁（覆盖他人持有的锁），用于"强制占用"场景。
func (l *Lock) ForceAcquire(projectID int64, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held[projectID] = lockEntry{token: token, acquiredAt: time.Now()}
}
