package websocket

import (
	"log/slog"
	"sync"
)

type Hub struct {
	mu        sync.Mutex
	clients   map[uint64]*client
	nextID    uint64
	queueSize int
	closed    bool
}

func NewHub(queueSize int) *Hub {
	if queueSize < 1 {
		queueSize = 1
	}
	return &Hub{clients: make(map[uint64]*client), queueSize: queueSize}
}

// Publish serializes an event once and never waits for a client. A subscriber
// whose queue is full is removed so it cannot apply backpressure to ingestion.
func (hub *Hub) Publish(eventType string, payload any) {
	encoded, err := encodeEvent(eventType, payload)
	if err != nil {
		slog.Error("encode WebSocket event", "type", eventType, "error", err)
		return
	}

	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.closed {
		return
	}
	for id, subscriber := range hub.clients {
		select {
		case subscriber.events <- encoded:
		default:
			subscriber.overflowed.Store(true)
			delete(hub.clients, id)
			close(subscriber.events)
		}
	}
}

func (hub *Hub) Subscribe() *Subscription {
	subscriber := &client{events: make(chan []byte, hub.queueSize)}
	hub.mu.Lock()
	hub.nextID++
	id := hub.nextID
	if hub.closed {
		close(subscriber.events)
	} else {
		hub.clients[id] = subscriber
	}
	hub.mu.Unlock()
	return &Subscription{hub: hub, id: id, client: subscriber}
}

func (hub *Hub) remove(id uint64) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	subscriber, exists := hub.clients[id]
	if !exists {
		return
	}
	delete(hub.clients, id)
	close(subscriber.events)
}

func (hub *Hub) ActiveClients() int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return len(hub.clients)
}

func (hub *Hub) Close() {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.closed {
		return
	}
	hub.closed = true
	for id, subscriber := range hub.clients {
		delete(hub.clients, id)
		close(subscriber.events)
	}
}
