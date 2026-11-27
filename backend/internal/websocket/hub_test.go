package websocket

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHubBroadcastsUniqueUTCEventsToMultipleClients(t *testing.T) {
	hub := NewHub(4)
	first := hub.Subscribe()
	second := hub.Subscribe()
	defer first.Close()
	defer second.Close()

	hub.Publish(EventFlowCreated, map[string]string{"id": "flow-1"})
	firstEvent := receiveEvent(t, first.Events())
	secondEvent := receiveEvent(t, second.Events())
	if firstEvent.EventID != secondEvent.EventID {
		t.Fatalf("broadcast event IDs differ: %q != %q", firstEvent.EventID, secondEvent.EventID)
	}
	if firstEvent.Type != EventFlowCreated {
		t.Fatalf("event type = %q", firstEvent.Type)
	}
	if firstEvent.OccurredAt.Location() != time.UTC {
		t.Fatalf("occurredAt location = %v", firstEvent.OccurredAt.Location())
	}
	if _, err := uuid.Parse(firstEvent.EventID); err != nil {
		t.Fatalf("eventId is not a UUID: %v", err)
	}

	hub.Publish(EventFlowCreated, map[string]string{"id": "flow-2"})
	next := receiveEvent(t, first.Events())
	_ = receiveEvent(t, second.Events())
	if next.EventID == firstEvent.EventID {
		t.Fatal("consecutive events reused eventId")
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "Z\"") {
		t.Fatalf("UTC timestamp is not encoded with Z: %s", encoded)
	}
}

func TestHubDropsSlowSubscriberWithoutBlockingPublisher(t *testing.T) {
	hub := NewHub(1)
	slow := hub.Subscribe()
	hub.Publish(EventFlowCreated, 1)
	started := time.Now()
	hub.Publish(EventFlowCreated, 2)
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("publish blocked for %s", elapsed)
	}
	if hub.ActiveClients() != 0 {
		t.Fatalf("active clients = %d, want 0", hub.ActiveClients())
	}
	if !slow.Overflowed() {
		t.Fatal("slow subscription was not marked overflowed")
	}
	_ = receiveEvent(t, slow.Events())
	if _, open := <-slow.Events(); open {
		t.Fatal("overflowed subscription channel is still open")
	}
}

func TestSubscriptionCloseIsIdempotent(t *testing.T) {
	hub := NewHub(1)
	subscription := hub.Subscribe()
	subscription.Close()
	subscription.Close()
	if hub.ActiveClients() != 0 {
		t.Fatalf("active clients = %d", hub.ActiveClients())
	}
}

func receiveEvent(t *testing.T, events <-chan []byte) Event {
	t.Helper()
	select {
	case payload, open := <-events:
		if !open {
			t.Fatal("event channel closed")
		}
		var event Event
		if err := json.Unmarshal(payload, &event); err != nil {
			t.Fatalf("decode event: %v", err)
		}
		return event
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		return Event{}
	}
}
