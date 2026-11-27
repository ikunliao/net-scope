package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/ikunliao/net-scope/backend/internal/flow"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
)

const (
	EventFlowCreated         = "flow.created"
	EventDeviceUpdated       = "device.updated"
	EventCaptureStateChanged = "capture.state_changed"
	EventSystemStats         = "system.stats"
)

type Publisher interface {
	Publish(eventType string, payload any)
}

type Event struct {
	EventID    string    `json:"eventId"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurredAt"`
	Payload    any       `json:"payload"`
}

func newEvent(eventType string, payload any) Event {
	return Event{
		EventID:    uuid.NewString(),
		Type:       eventType,
		OccurredAt: time.Now().UTC(),
		Payload:    payload,
	}
}

func encodeEvent(eventType string, payload any) ([]byte, error) {
	return json.Marshal(newEvent(eventType, payload))
}

type FlowSummaryReader interface {
	GetSummary(context.Context, string) (flow.Summary, error)
}

type FlowObserver struct {
	publisher Publisher
	summaries FlowSummaryReader
}

func NewFlowObserver(publisher Publisher, summaries FlowSummaryReader) *FlowObserver {
	return &FlowObserver{publisher: publisher, summaries: summaries}
}

// FlowCreated is called only after the first event for a Flow has committed.
// Failure to build a WebSocket projection never changes ingestion success.
func (observer *FlowObserver) FlowCreated(ctx context.Context, envelope ingestion.Envelope) {
	summary, err := observer.summaries.GetSummary(ctx, envelope.ID)
	if err != nil {
		slog.Warn("build flow.created payload", "flow_id", envelope.ID, "error", err)
		return
	}
	observer.publisher.Publish(EventFlowCreated, summary)
}
