package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ikunliao/net-scope/backend/internal/api/response"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

func TestIngestionAcceptsAndDeduplicatesMitmEnvelope(t *testing.T) {
	store := ingestion.NewMemoryStore(10)
	handler := testIngestionHandler(store, 1<<20, 1024)
	payload := completedFlowPayload()

	firstRecorder := httptest.NewRecorder()
	handler.ServeHTTP(firstRecorder, ingestionRequest(payload))
	if firstRecorder.Code != http.StatusAccepted {
		t.Fatalf("first status = %d, body = %s", firstRecorder.Code, firstRecorder.Body.String())
	}

	secondRecorder := httptest.NewRecorder()
	handler.ServeHTTP(secondRecorder, ingestionRequest(payload))
	if secondRecorder.Code != http.StatusOK {
		t.Fatalf("duplicate status = %d, body = %s", secondRecorder.Code, secondRecorder.Body.String())
	}
	var result ingestion.Result
	if err := json.Unmarshal(secondRecorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Duplicate || result.CurrentPhase != ingestion.PhaseCompleted || store.Count() != 1 {
		t.Fatalf("result = %#v, count = %d", result, store.Count())
	}
}

func TestIngestionRejectsUnknownField(t *testing.T) {
	payload := strings.Replace(completedFlowPayload(), `"schema_version":1`, `"unknown":true,"schema_version":1`, 1)
	recorder := httptest.NewRecorder()
	testIngestionHandler(ingestion.NewMemoryStore(10), 1<<20, 1024).ServeHTTP(recorder, ingestionRequest(payload))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestIngestionValidationProblemDoesNotEchoBody(t *testing.T) {
	payload := strings.Replace(completedFlowPayload(), `"method":"GET"`, `"method":"bad method"`, 1)
	recorder := httptest.NewRecorder()
	testIngestionHandler(ingestion.NewMemoryStore(10), 1<<20, 1024).ServeHTTP(recorder, ingestionRequest(payload))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var problem response.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if len(problem.Errors) == 0 || strings.Contains(recorder.Body.String(), "c2VjcmV0") {
		t.Fatalf("problem = %s", recorder.Body.String())
	}
}

func TestIngestionEnforcesRequestLimitAndContentType(t *testing.T) {
	t.Run("too large", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		testIngestionHandler(ingestion.NewMemoryStore(10), 32, 8).ServeHTTP(recorder, ingestionRequest(completedFlowPayload()))
		if recorder.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("content type", func(t *testing.T) {
		request := ingestionRequest(completedFlowPayload())
		request.Header.Set("Content-Type", "text/plain")
		recorder := httptest.NewRecorder()
		testIngestionHandler(ingestion.NewMemoryStore(10), 1<<20, 1024).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("status = %d", recorder.Code)
		}
	})
}

func TestIngestionRejectsNonLoopbackClient(t *testing.T) {
	request := ingestionRequest(completedFlowPayload())
	request.RemoteAddr = "192.168.100.20:12345"
	recorder := httptest.NewRecorder()
	testIngestionHandler(ingestion.NewMemoryStore(10), 1<<20, 1024).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestIngestionMapsConflict(t *testing.T) {
	handler := testIngestionHandler(errorAcceptor{err: ingestion.ErrConflict}, 1<<20, 1024)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, ingestionRequest(completedFlowPayload()))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

type errorAcceptor struct{ err error }

func (acceptor errorAcceptor) Accept(context.Context, ingestion.Envelope) (ingestion.Result, error) {
	return ingestion.Result{}, acceptor.err
}

func testIngestionHandler(acceptor FlowAcceptor, maxRequestBytes, maxBodyBytes int64) http.Handler {
	service := ingestion.NewService(maxBodyBytes, acceptor)
	return appmiddleware.RequestID(NewIngestionHandler(service, maxRequestBytes))
}

func ingestionRequest(payload string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/internal/v1/flows", bytes.NewBufferString(payload))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = "127.0.0.1:12345"
	return request
}

func completedFlowPayload() string {
	return `{
  "schema_version":1,
  "phase":"completed",
  "id":"018f5f0e-7b2e-7000-8000-000000000001",
  "connection_id":"connection-1",
  "device":null,
  "client_ip":"192.168.100.105",
  "client_port":51822,
  "server_ip":"93.184.216.34",
  "server_port":443,
  "request":{"method":"GET","url":"https://example.com/path?q=1","scheme":"https","host":"example.com","path":"/path?q=1","http_version":"HTTP/2","headers":{"Accept":"application/json"},"query":{"q":"1"},"cookies":{},"body":{"size":6,"content_type":"text/plain","captured_size":6,"truncated":false,"omitted_for_safety":false,"content_base64":"c2VjcmV0"}},
  "response":{"status_code":200,"status_message":"OK","http_version":"HTTP/2","headers":{},"cookies":{},"body":{"size":0,"content_type":"","captured_size":0,"truncated":false,"omitted_for_safety":false}},
  "timing":{"started_at":"2026-11-27T10:00:00Z","completed_at":"2026-11-27T10:00:00.125Z","duration_ms":125},
  "tls":{"enabled":true,"version":"TLSv1.3"},
  "is_websocket":false,
  "error":null
}`
}
