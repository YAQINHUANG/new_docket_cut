package wshub

import (
	"log"
	"sync"
)

type Hub struct {
	mu   sync.RWMutex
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
	// v4.4 P2-5: RLock 内遍历发送，select default 保证非阻塞（不因慢订阅者长持锁）。
	// v4.4 R1 修复：原方案在 RUnlock 后锁外发送，与 Unsubscribe 的 close(ch) 竞态导致
	// send-on-closed-channel panic。恢复锁内发送后，Unsubscribe 的 Lock 必须等所有 RLock
	// 释放才能 close，消除竞态。
	h.mu.RLock()
	for ch := range h.subs[projectID] {
		select {
		case ch <- msg:
		default:
			log.Printf("wshub: drop message for project %d (subscriber channel full)", projectID)
		}
	}
	h.mu.RUnlock()
}
