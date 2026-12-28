package delivery

import "sync"

type Hub struct {
	mu      sync.Mutex
	clients map[chan struct{}]string
}

func (h *Hub) Subscribe(uid string) (chan struct{}, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients == nil {
		h.clients = make(map[chan struct{}]string)
	}
	c := make(chan struct{}, 1)
	h.clients[c] = uid
	return c, func() { h.mu.Lock(); delete(h.clients, c); h.mu.Unlock() }
}

func (h *Hub) notify(u string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c, id := range h.clients {
		if id == u {
			select {
			case c <- struct{}{}:
			default:
			}
		}
	}
}
