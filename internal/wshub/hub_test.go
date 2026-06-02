package wshub

import "testing"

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
