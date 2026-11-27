package websocket_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coderwebsocket "github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/ikunliao/net-scope/backend/internal/api/handler"
	"github.com/ikunliao/net-scope/backend/internal/flow"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	"github.com/ikunliao/net-scope/backend/internal/server"
	"github.com/ikunliao/net-scope/backend/internal/storage/body"
	storageSQLite "github.com/ikunliao/net-scope/backend/internal/storage/sqlite"
	appwebsocket "github.com/ikunliao/net-scope/backend/internal/websocket"
)

func TestRESTSnapshotAndRealtimeIncrementCompose(t *testing.T) {
	ctx := context.Background()
	repository, closeRepository := newRepository(t)
	defer closeRepository()
	hub := appwebsocket.NewHub(8)
	repository.SetFlowObserver(appwebsocket.NewFlowObserver(hub, repository))
	ingestionService := ingestion.NewService(1024, repository)
	ingestionHandler := handler.NewIngestionHandler(ingestionService, 4096)
	flowHandler := handler.NewFlowHandler(repository)
	websocketHandler := appwebsocket.NewHandler(hub, time.Second, time.Second)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := httptest.NewServer(server.NewRouter(logger, nil, ingestionHandler, flowHandler, websocketHandler))
	defer httpServer.Close()

	connection, _, err := coderwebsocket.Dial(ctx, "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/v1/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.CloseNow()
	waitForClients(t, hub, 1)

	envelope := createdEnvelope(t)
	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(httpServer.URL+"/internal/v1/flows", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("ingestion status = %d", response.StatusCode)
	}

	readContext, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, eventPayload, err := connection.Read(readContext)
	if err != nil {
		t.Fatal(err)
	}
	var event struct {
		EventID    string         `json:"eventId"`
		Type       string         `json:"type"`
		OccurredAt time.Time      `json:"occurredAt"`
		Payload    map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(eventPayload, &event); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(event.EventID); err != nil {
		t.Fatalf("invalid eventId: %v", err)
	}
	if event.Type != appwebsocket.EventFlowCreated || event.OccurredAt.Location() != time.UTC {
		t.Fatalf("unexpected realtime event: %+v", event)
	}
	if event.Payload["id"] != envelope.ID {
		t.Fatalf("event Flow ID = %v, want %s", event.Payload["id"], envelope.ID)
	}

	snapshotResponse, err := http.Get(httpServer.URL + "/api/v1/flows")
	if err != nil {
		t.Fatal(err)
	}
	defer snapshotResponse.Body.Close()
	if snapshotResponse.StatusCode != http.StatusOK {
		t.Fatalf("REST snapshot status = %d", snapshotResponse.StatusCode)
	}
	var snapshot any
	if err := json.NewDecoder(snapshotResponse.Body).Decode(&snapshot); err != nil {
		t.Fatal(err)
	}
	if !containsID(snapshot, envelope.ID) {
		t.Fatalf("REST snapshot does not contain realtime Flow %s", envelope.ID)
	}

	duplicateResponse, err := http.Post(httpServer.URL+"/internal/v1/flows", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	duplicateResponse.Body.Close()
	if duplicateResponse.StatusCode != http.StatusOK {
		t.Fatalf("duplicate ingestion status = %d", duplicateResponse.StatusCode)
	}
	duplicateContext, duplicateCancel := context.WithTimeout(ctx, 75*time.Millisecond)
	defer duplicateCancel()
	if _, duplicatePayload, duplicateErr := connection.Read(duplicateContext); duplicateErr == nil {
		t.Fatalf("duplicate ingestion emitted another event: %s", duplicatePayload)
	}
}

func TestSlowRealtimeClientDoesNotBlockIngestion(t *testing.T) {
	ctx := context.Background()
	repository, closeRepository := newRepository(t)
	defer closeRepository()
	hub := appwebsocket.NewHub(1)
	repository.SetFlowObserver(appwebsocket.NewFlowObserver(hub, repository))
	slow := hub.Subscribe()
	defer slow.Close()
	service := ingestion.NewService(1024, repository)

	started := time.Now()
	if _, err := service.Accept(ctx, createdEnvelope(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Accept(ctx, createdEnvelope(t)); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("ingestion was blocked by slow realtime client for %s", elapsed)
	}
	if hub.ActiveClients() != 0 || !slow.Overflowed() {
		t.Fatalf("slow client was not removed: active=%d overflowed=%v", hub.ActiveClients(), slow.Overflowed())
	}
	page, err := repository.List(ctx, flow.Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("persisted Flow count = %d, want 2", len(page.Items))
	}
}

func newRepository(t *testing.T) (*storageSQLite.Repository, func()) {
	t.Helper()
	temporary := t.TempDir()
	database, err := storageSQLite.Open(context.Background(), filepath.Join(temporary, "netscope.db"))
	if err != nil {
		t.Fatal(err)
	}
	bodies, err := body.New(filepath.Join(temporary, "bodies"))
	if err != nil {
		database.Close()
		t.Fatal(err)
	}
	return storageSQLite.NewRepository(database, bodies), func() { database.Close() }
}

func createdEnvelope(t *testing.T) ingestion.Envelope {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	startedAt := time.Now().Add(-time.Second).UTC()
	mac := "30:C5:99:7D:AC:E8"
	return ingestion.Envelope{
		SchemaVersion: 1,
		Phase:         ingestion.PhaseCreated,
		ID:            id.String(),
		ConnectionID:  "connection-" + id.String(),
		Device:        &ingestion.DeviceRef{MAC: &mac, IP: "192.168.100.105", Name: "Test device"},
		ClientIP:      "192.168.100.105",
		ClientPort:    50123,
		ServerIP:      "93.184.216.34",
		ServerPort:    80,
		Request: &ingestion.Request{
			Method:      http.MethodGet,
			URL:         "http://example.com/",
			Scheme:      "http",
			Host:        "example.com",
			Path:        "/",
			HTTPVersion: "HTTP/1.1",
			Headers:     map[string]json.RawMessage{},
			Query:       map[string]json.RawMessage{},
			Cookies:     map[string]string{},
			Body:        &ingestion.BodyMetadata{},
		},
		Timing: &ingestion.Timing{StartedAt: &startedAt},
		TLS:    &ingestion.TLSMetadata{Enabled: false},
	}
}

func waitForClients(t *testing.T, hub *appwebsocket.Hub, count int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if hub.ActiveClients() == count {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("active clients = %d, want %d", hub.ActiveClients(), count)
}

func containsID(value any, id string) bool {
	switch typed := value.(type) {
	case map[string]any:
		if typed["id"] == id {
			return true
		}
		for _, nested := range typed {
			if containsID(nested, id) {
				return true
			}
		}
	case []any:
		for _, nested := range typed {
			if containsID(nested, id) {
				return true
			}
		}
	}
	return false
}
