package session

import "testing"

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
