package agent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListDevices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/devices" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"items":[{"mac":"AA:BB:CC:11:22:33","ip":"192.168.100.105","name":"Phone","online":true,"lastSeenAt":"2026-11-27T10:00:00Z","capture":{"mac":"AA:BB:CC:11:22:33","ip":"192.168.100.105","enabled":true,"status":"active","firewallRuleApplied":true,"proxyReady":true,"policyId":null,"updatedAt":"2026-11-27T10:00:00Z","error":null}}]}`))
	}))
	defer server.Close()

	client := newTestClient(t, server)
	devices, err := client.ListDevices(context.Background())
	if err != nil {
		t.Fatalf("ListDevices() error = %v", err)
	}
	if len(devices) != 1 || devices[0].Capture.Status != CaptureActive {
		t.Fatalf("devices = %#v", devices)
	}
}

func TestCapture503PreservesState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/devices/AA:BB:CC:11:22:33/capture" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = writer.Write([]byte(`{"type":"about:blank","title":"Capture did not become active","status":503,"detail":"proxy unavailable","requestId":"host-agent","captureState":{"mac":"AA:BB:CC:11:22:33","ip":"192.168.100.105","enabled":true,"status":"failed","firewallRuleApplied":false,"proxyReady":false,"policyId":null,"updatedAt":"2026-11-27T10:00:00Z","error":"proxy unavailable"}}`))
	}))
	defer server.Close()

	state, err := newTestClient(t, server).EnableCapture(context.Background(), "AA:BB:CC:11:22:33")
	var httpError *HTTPError
	if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("error = %#v", err)
	}
	if state.Status != CaptureFailed || state.FirewallRuleApplied || state.ProxyReady {
		t.Fatalf("state = %#v", state)
	}
}

func TestCapture404IsTypedHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
		_, _ = writer.Write([]byte(`{"type":"about:blank","title":"Capture did not become active","status":404,"detail":"device not found","requestId":"host-agent"}`))
	}))
	defer server.Close()

	state, err := newTestClient(t, server).EnableCapture(context.Background(), "AA:BB:CC:11:22:33")
	var httpError *HTTPError
	if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusNotFound || httpError.Problem.Detail != "device not found" {
		t.Fatalf("error = %#v", err)
	}
	if state.MAC != "" {
		t.Fatalf("state = %#v", state)
	}
}

func TestHealth503PreservesBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = writer.Write([]byte(`{"status":"degraded","mitm":{"status":"unavailable","message":"connection refused"},"firewall":{"status":"healthy"},"checkedAt":"2026-11-27T10:00:00Z"}`))
	}))
	defer server.Close()

	health, err := newTestClient(t, server).Health(context.Background())
	if err == nil {
		t.Fatal("Health() error = nil")
	}
	if health.Status != "degraded" || health.MITM.Status != "unavailable" || health.Firewall.Status != "healthy" {
		t.Fatalf("health = %#v", health)
	}
	var httpError *HTTPError
	if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusServiceUnavailable || httpError.Cause != nil {
		t.Fatalf("error = %#v", err)
	}
}

func TestTimeoutAndUnavailable(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			time.Sleep(100 * time.Millisecond)
		}))
		defer server.Close()
		client, err := NewClientWithHTTPClient(server.URL, &http.Client{Timeout: 10 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.ListDevices(context.Background()); err == nil {
			t.Fatal("ListDevices() error = nil")
		}
	})

	t.Run("unavailable", func(t *testing.T) {
		client, err := NewClient("http://127.0.0.1:1", 50*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.ListDevices(context.Background()); err == nil {
			t.Fatal("ListDevices() error = nil")
		}
	})
}

func TestNewClientRejectsNonLoopback(t *testing.T) {
	if _, err := NewClient("http://192.168.1.1:9080", time.Second); err == nil {
		t.Fatal("NewClient() error = nil")
	}
}

func newTestClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	client, err := NewClientWithHTTPClient(server.URL, server.Client())
	if err != nil {
		t.Fatalf("NewClientWithHTTPClient() error = %v", err)
	}
	return client
}
