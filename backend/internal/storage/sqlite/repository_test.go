package sqlite

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ikunliao/net-scope/backend/internal/flow"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	"github.com/ikunliao/net-scope/backend/internal/storage/body"
)

func TestRepositoryPersistsIngestionAcrossRestart(t *testing.T) {
	root := t.TempDir()
	databasePath := filepath.Join(root, "data", "netscope.db")
	bodyPath := filepath.Join(root, "data", "bodies")
	repository, closeDatabase := openTestRepository(t, databasePath, bodyPath)
	envelope := testEnvelope("018f5f0e-7b2e-7000-8000-000000000001", ingestion.PhaseCompleted, "GET", "example.com", 200, []byte("request text"), []byte{0, 1, 2})
	result, err := repository.Accept(context.Background(), envelope)
	if err != nil || result.Duplicate || result.CurrentPhase != ingestion.PhaseCompleted {
		t.Fatalf("Accept() = %#v, %v", result, err)
	}
	closeDatabase()

	repository, closeDatabase = openTestRepository(t, databasePath, bodyPath)
	defer closeDatabase()
	result, err = repository.Accept(context.Background(), envelope)
	if err != nil || !result.Duplicate {
		t.Fatalf("duplicate after restart = %#v, %v", result, err)
	}
	detail, err := repository.Get(context.Background(), envelope.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Request.Body == nil || detail.Request.Body.Encoding != "utf8" || detail.Request.Body.Value == nil || *detail.Request.Body.Value != "request text" {
		t.Fatalf("request Body = %#v", detail.Request.Body)
	}
	if detail.Response == nil || detail.Response.Body == nil || detail.Response.Body.Encoding != "base64" || detail.Response.Body.Value == nil || *detail.Response.Body.Value != base64.StdEncoding.EncodeToString([]byte{0, 1, 2}) {
		t.Fatalf("response Body = %#v", detail.Response)
	}
	if detail.StatusCode == nil || *detail.StatusCode != 200 || detail.Phase != "completed" {
		t.Fatalf("detail = %#v", detail)
	}
}

func TestRepositoryListFiltersAndCursorPagination(t *testing.T) {
	repository, closeDatabase := openTestRepository(t, filepath.Join(t.TempDir(), "db.sqlite"), filepath.Join(t.TempDir(), "bodies"))
	defer closeDatabase()
	ctx := context.Background()
	items := []ingestion.Envelope{
		testEnvelope("018f5f0e-7b2e-7000-8000-000000000001", ingestion.PhaseCompleted, "GET", "example.com", 200, nil, nil),
		testEnvelope("018f5f0e-7b2e-7000-8000-000000000002", ingestion.PhaseCompleted, "POST", "api.example.com", 404, nil, nil),
		testEnvelope("018f5f0e-7b2e-7000-8000-000000000003", ingestion.PhaseError, "GET", "failed.example.com", 0, nil, nil),
	}
	for index := range items {
		started := time.Date(2026, 11, 27, 10, index, 0, 0, time.UTC)
		items[index].Timing.StartedAt = &started
		if _, err := repository.Accept(ctx, items[index]); err != nil {
			t.Fatal(err)
		}
	}
	first, err := repository.List(ctx, flow.Filter{Limit: 1, Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || !first.HasMore || first.NextCursor == nil || first.Items[0].Host != "failed.example.com" {
		t.Fatalf("first = %#v", first)
	}
	second, err := repository.List(ctx, flow.Filter{Limit: 1, Method: "GET", Cursor: *first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || second.HasMore || second.Items[0].Host != "example.com" {
		t.Fatalf("second = %#v", second)
	}
	status, err := repository.List(ctx, flow.Filter{Limit: 10, StatusClass: 4, Host: "api.example.com"})
	if err != nil || len(status.Items) != 1 || status.Items[0].Method != "POST" {
		t.Fatalf("status = %#v, %v", status, err)
	}
}

func TestRepositoryAcceptsOutOfOrderAndRejectsConflict(t *testing.T) {
	repository, closeDatabase := openTestRepository(t, filepath.Join(t.TempDir(), "db.sqlite"), filepath.Join(t.TempDir(), "bodies"))
	defer closeDatabase()
	ctx := context.Background()
	completed := testEnvelope("018f5f0e-7b2e-7000-8000-000000000001", ingestion.PhaseCompleted, "GET", "example.com", 200, nil, nil)
	if _, err := repository.Accept(ctx, completed); err != nil {
		t.Fatal(err)
	}
	created := testEnvelope(completed.ID, ingestion.PhaseCreated, "GET", "example.com", 0, nil, nil)
	result, err := repository.Accept(ctx, created)
	if err != nil || result.CurrentPhase != ingestion.PhaseCompleted {
		t.Fatalf("late created = %#v, %v", result, err)
	}
	errorEnvelope := testEnvelope(completed.ID, ingestion.PhaseError, "GET", "example.com", 0, nil, nil)
	if _, err := repository.Accept(ctx, errorEnvelope); !errors.Is(err, ingestion.ErrConflict) {
		t.Fatalf("terminal conflict = %v", err)
	}
}

func TestRepositoryDeleteRemovesDatabaseAndBodyFiles(t *testing.T) {
	root := t.TempDir()
	repository, closeDatabase := openTestRepository(t, filepath.Join(root, "netscope.db"), filepath.Join(root, "bodies"))
	defer closeDatabase()
	envelope := testEnvelope("018f5f0e-7b2e-7000-8000-000000000001", ingestion.PhaseCompleted, "GET", "example.com", 200, []byte("delete me"), nil)
	if _, err := repository.Accept(context.Background(), envelope); err != nil {
		t.Fatal(err)
	}
	if err := repository.Delete(context.Background(), envelope.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get(context.Background(), envelope.ID); !errors.Is(err, flow.ErrNotFound) {
		t.Fatalf("Get after delete = %v", err)
	}
	if err := filepath.Walk(filepath.Join(root, "bodies"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Ext(path) == ".body" {
			t.Errorf("Body remains: %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := repository.Delete(context.Background(), envelope.ID); !errors.Is(err, flow.ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
}

func TestRepositoryDeleteFlowWithoutBodyRows(t *testing.T) {
	repository, closeDatabase := openTestRepository(t, filepath.Join(t.TempDir(), "db.sqlite"), filepath.Join(t.TempDir(), "bodies"))
	defer closeDatabase()
	envelope := testEnvelope("018f5f0e-7b2e-7000-8000-000000000001", ingestion.PhaseCreated, "GET", "example.com", 0, nil, nil)
	if _, err := repository.Accept(context.Background(), envelope); err != nil {
		t.Fatal(err)
	}
	if err := repository.Delete(context.Background(), envelope.ID); err != nil {
		t.Fatal(err)
	}
}

func openTestRepository(t *testing.T, databasePath, bodyPath string) (*Repository, func()) {
	t.Helper()
	bodyStore, err := body.New(bodyPath)
	if err != nil {
		t.Fatal(err)
	}
	database, err := Open(context.Background(), databasePath)
	if err != nil {
		t.Fatal(err)
	}
	return NewRepository(database, bodyStore), func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	}
}

func testEnvelope(id string, phase ingestion.Phase, method, host string, status int, requestBody, responseBody []byte) ingestion.Envelope {
	started := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	completed := started.Add(125 * time.Millisecond)
	duration := int64(125)
	requestMetadata := &ingestion.BodyMetadata{Size: int64(len(requestBody)), ContentType: "text/plain", CapturedSize: int64(len(requestBody))}
	if requestBody != nil {
		encoded := base64.StdEncoding.EncodeToString(requestBody)
		requestMetadata.ContentBase64 = &encoded
	}
	envelope := ingestion.Envelope{SchemaVersion: 1, Phase: phase, ID: id, ConnectionID: "connection-1", ClientIP: "192.168.100.105", ClientPort: 51822, ServerIP: "93.184.216.34", ServerPort: 443,
		Request: &ingestion.Request{Method: method, URL: "https://" + host + "/path", Scheme: "https", Host: host, Path: "/path", HTTPVersion: "HTTP/2", Headers: map[string]json.RawMessage{"Accept": json.RawMessage("\"application/json\"")}, Query: map[string]json.RawMessage{}, Cookies: map[string]string{}, Body: requestMetadata},
		Timing:  &ingestion.Timing{StartedAt: &started}, TLS: &ingestion.TLSMetadata{Enabled: true}}
	if phase == ingestion.PhaseCompleted {
		responseMetadata := &ingestion.BodyMetadata{Size: int64(len(responseBody)), ContentType: "application/octet-stream", CapturedSize: int64(len(responseBody))}
		if responseBody != nil {
			encoded := base64.StdEncoding.EncodeToString(responseBody)
			responseMetadata.ContentBase64 = &encoded
		}
		envelope.Response = &ingestion.Response{StatusCode: status, StatusMessage: "OK", HTTPVersion: "HTTP/2", Headers: map[string]json.RawMessage{"Content-Type": json.RawMessage("\"application/octet-stream\"")}, Cookies: map[string]string{}, Body: responseMetadata}
		envelope.Timing.CompletedAt = &completed
		envelope.Timing.DurationMS = &duration
	}
	if phase == ingestion.PhaseError {
		message := "upstream failed"
		envelope.Error = &message
	}
	return envelope
}
