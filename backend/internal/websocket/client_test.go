package websocket

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coderwebsocket "github.com/coder/websocket"
)

func TestHandlerPingDeliveryAndDisconnectCleanup(t *testing.T) {
	hub := NewHub(8)
	server := httptest.NewServer(NewHandler(hub, 10*time.Millisecond, time.Second))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	connection, _, err := coderwebsocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}

	type readResult struct {
		payload []byte
		err     error
	}
	read := make(chan readResult, 1)
	go func() {
		_, payload, readErr := connection.Read(ctx)
		read <- readResult{payload: payload, err: readErr}
	}()

	waitFor(t, time.Second, func() bool { return hub.ActiveClients() == 1 })
	time.Sleep(40 * time.Millisecond)
	hub.Publish(EventFlowCreated, map[string]string{"id": "flow-live"})
	result := <-read
	if result.err != nil {
		t.Fatalf("read after server pings: %v", result.err)
	}
	var event Event
	if err := json.Unmarshal(result.payload, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != EventFlowCreated {
		t.Fatalf("event type = %q", event.Type)
	}
	if err := connection.Close(coderwebsocket.StatusNormalClosure, "test complete"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Second, func() bool { return hub.ActiveClients() == 0 })
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
