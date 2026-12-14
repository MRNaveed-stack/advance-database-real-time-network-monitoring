package sse

import (
	"sync"
)

type Event struct {
	ID   string
	Type string
	Data []byte
}
type Hub struct {
	mu          sync.RWMutex
	next        uint64
	subscribers map[uint64]chan Event
}

func NewHub() *Hub { return &Hub{subscribers: map[uint64]chan Event{}} }
func (h *Hub) Subscribe(buffer int) (<-chan Event, func()) {
	if buffer < 1 {
		buffer = 1
	}
	ch := make(chan Event, buffer)
	h.mu.Lock()
	h.next++
	id := h.next
	h.subscribers[id] = ch
	h.mu.Unlock()
	var once sync.Once
	cancel := func() { once.Do(func() { h.mu.Lock(); delete(h.subscribers, id); close(ch); h.mu.Unlock() }) }
	return ch, cancel
}
func (h *Hub) Publish(e Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.subscribers {
		select {
		case ch <- e:
		default:
		}
	}
}
