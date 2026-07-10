package wshub

import (
	"sync"
	"testing"
	"time"
)

func TestBroadcastToProject(t *testing.T) {
	h := New()
	ch := h.Subscribe(7)
	h.Publish(7, []byte(`{"a":1}`))
	select {
	case msg := <-ch:
		if string(msg) != `{"a":1}` {
			t.Fatalf("msg: %s", msg)
		}
	default:
		t.Fatal("expected message")
	}
	h.Publish(9, []byte("x"))
	select {
	case <-ch:
		t.Fatal("should not receive other project's message")
	default:
	}
	h.Unsubscribe(7, ch)
}

// TestPublishUnsubscribeConcurrent 验证 v4.4 ASP-1 / v4.5 P1-TEST-1：
// Publish 持 RLock 发送期间与 Unsubscribe close 并发，不得 panic（send on closed channel）。
func TestPublishUnsubscribeConcurrent(t *testing.T) {
	h := New()
	const rounds = 50 // 足以触发交错；过大只会刷满 channel 产生海量 drop 日志
	var wg sync.WaitGroup
	errCh := make(chan any, 1)

	for i := 0; i < rounds; i++ {
		ch := h.Subscribe(1)
		wg.Add(2)
		go func(ch chan []byte) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					select {
					case errCh <- r:
					default:
					}
				}
			}()
			for j := 0; j < 50; j++ {
				h.Publish(1, []byte("x"))
			}
		}(ch)
		go func(ch chan []byte) {
			defer wg.Done()
			time.Sleep(time.Microsecond) // 提高与 Publish 交错概率
			h.Unsubscribe(1, ch)
		}(ch)
	}
	wg.Wait()
	select {
	case r := <-errCh:
		t.Fatalf("Publish/Unsubscribe concurrent panic: %v", r)
	default:
	}
}
