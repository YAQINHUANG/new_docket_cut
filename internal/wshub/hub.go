package wshub

import (
	"log"
	"sync"
)

type Hub struct {
	mu   sync.Mutex
	subs map[int64]map[chan []byte]struct{}
}

func New() *Hub { return &Hub{subs: map[int64]map[chan []byte]struct{}{}} }

func (h *Hub) Subscribe(projectID int64) chan []byte {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	if h.subs[projectID] == nil {
		h.subs[projectID] = map[chan []byte]struct{}{}
	}
	h.subs[projectID][ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) Unsubscribe(projectID int64, ch chan []byte) {
	h.mu.Lock()
	if m := h.subs[projectID]; m != nil {
		delete(m, ch)
	}
	h.mu.Unlock()
	close(ch)
}

func (h *Hub) Publish(projectID int64, msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[projectID] {
		select {
		case ch <- msg:
		default:
			// 订阅者 channel 缓冲已满，消息被丢弃；记录日志便于排查前端收不到更新的问题
			log.Printf("wshub: drop message for project %d (subscriber channel full)", projectID)
		}
	}
}
