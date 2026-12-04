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
	startedAt  time.Time
	acquiredAt time.Time
}

func New() *Lock { return &Lock{held: map[int64]lockEntry{}} }

// NewWithTTL 创建带 TTL 的锁，超过 TTL 未续期自动释放。
func NewWithTTL(ttl time.Duration) *Lock {
	return &Lock{held: map[int64]lockEntry{}, ttl: ttl}
}

// Acquire 返回是否取得编辑权。发生冲突时只返回占用开始时间。
func (l *Lock) Acquire(projectID int64, token string) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if e, ok := l.held[projectID]; ok && (l.ttl == 0 || now.Sub(e.acquiredAt) <= l.ttl) {
		if e.token != token {
			return false, e.startedAt
		}
		e.acquiredAt = now
		l.held[projectID] = e
	} else {
		l.held[projectID] = lockEntry{token: token, startedAt: now, acquiredAt: now}
	}
	return true, time.Time{}
}

// Conflict 检查当前编辑权，无占用时保留已有客户端的编辑行为。
func (l *Lock) Conflict(projectID int64, token string) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.held[projectID]
	if !ok || e.token == token || (l.ttl > 0 && time.Since(e.acquiredAt) > l.ttl) {
		return false, time.Time{}
	}
	return true, e.startedAt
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
	now := time.Now()
	l.held[projectID] = lockEntry{token: token, startedAt: now, acquiredAt: now}
}
