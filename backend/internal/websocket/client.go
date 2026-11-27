package websocket

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	coderwebsocket "github.com/coder/websocket"
)

type client struct {
	events     chan []byte
	overflowed atomic.Bool
}

type Subscription struct {
	hub    *Hub
	id     uint64
	client *client
	once   sync.Once
}

func (subscription *Subscription) Events() <-chan []byte {
	return subscription.client.events
}

func (subscription *Subscription) Overflowed() bool {
	return subscription.client.overflowed.Load()
}

func (subscription *Subscription) Close() {
	subscription.once.Do(func() {
		subscription.hub.remove(subscription.id)
	})
}

type Handler struct {
	hub          *Hub
	pingInterval time.Duration
	writeTimeout time.Duration
}

func NewHandler(hub *Hub, pingInterval, writeTimeout time.Duration) *Handler {
	return &Handler{hub: hub, pingInterval: pingInterval, writeTimeout: writeTimeout}
}

func (handler *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	connection, err := coderwebsocket.Accept(writer, request, nil)
	if err != nil {
		return
	}
	defer connection.CloseNow()

	subscription := handler.hub.Subscribe()
	defer subscription.Close()
	readContext := connection.CloseRead(request.Context())
	ticker := time.NewTicker(handler.pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-readContext.Done():
			return
		case payload, open := <-subscription.Events():
			if !open {
				status := coderwebsocket.StatusGoingAway
				reason := "server shutting down"
				if subscription.Overflowed() {
					status = coderwebsocket.StatusPolicyViolation
					reason = "client event queue overflow"
				}
				_ = connection.Close(status, reason)
				return
			}
			if err := writeWithTimeout(request.Context(), connection, handler.writeTimeout, payload); err != nil {
				return
			}
		case <-ticker.C:
			pingContext, cancel := context.WithTimeout(request.Context(), handler.writeTimeout)
			err := connection.Ping(pingContext)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func writeWithTimeout(parent context.Context, connection *coderwebsocket.Conn, timeout time.Duration, payload []byte) error {
	writeContext, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	return connection.Write(writeContext, coderwebsocket.MessageText, payload)
}
