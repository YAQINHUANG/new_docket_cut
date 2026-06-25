package session

import (
	"testing"
	"time"
)

func TestAcquireAndRelease(t *testing.T) {
	l := New()
	ok, holder := l.Acquire(7, "tokenA")
	if !ok || holder != "" {
		t.Fatalf("首次获取应成功, got %v %q", ok, holder)
	}
	ok, holder = l.Acquire(7, "tokenB")
	if ok || holder != "tokenA" {
		t.Fatalf("不同 token 再获取应失败且返回 holder, got %v %q", ok, holder)
	}
	l.Release(7, "tokenA")
	ok, holder = l.Acquire(7, "tokenB")
	if !ok || holder != "" {
		t.Fatalf("释放后应可获取, got %v %q", ok, holder)
	}
}

// TestRefreshExtendsTTL 验证 Refresh 续期：Acquire → 时间快进 → Refresh →
// 再快进 → 锁仍由原 token 持有（未过期）(H-1)。
// 直接修改 acquiredAt 模拟时间流逝，避免依赖真实 sleep，测试稳定且快速。
func TestRefreshExtendsTTL(t *testing.T) {
	l := NewWithTTL(100 * time.Millisecond)
	ok, _ := l.Acquire(42, "tokenA")
	if !ok {
		t.Fatal("首次 acquire 应成功")
	}
	// 时间快进到接近过期：距过期仅剩 10ms（若无 Refresh，再过 50ms 将过期）
	l.mu.Lock()
	e := l.held[42]
	e.acquiredAt = time.Now().Add(-90 * time.Millisecond)
	l.held[42] = e
	l.mu.Unlock()

	// Refresh 续期：acquiredAt 应重置为当前时间
	l.Refresh(42, "tokenA")

	// 再模拟快进 50ms（若无 Refresh，原锁已过期 50ms；有 Refresh 距续期 50ms < 100ms TTL）
	l.mu.Lock()
	e = l.held[42]
	e.acquiredAt = e.acquiredAt.Add(-50 * time.Millisecond)
	l.held[42] = e
	l.mu.Unlock()

	// 此时 tokenB 应无法抢占，证明 Refresh 已续期
	ok, holder := l.Acquire(42, "tokenB")
	if ok || holder != "tokenA" {
		t.Fatalf("Refresh 后 tokenA 应续期仍持有锁, got ok=%v holder=%q", ok, holder)
	}
}
