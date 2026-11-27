package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ikunliao/net-scope/backend/internal/agent"
	"github.com/ikunliao/net-scope/backend/internal/api/handler"
	"github.com/ikunliao/net-scope/backend/internal/api/response"
	"github.com/ikunliao/net-scope/backend/internal/service"
)

func TestAgent503StateSurvivesPublicAPIBoundary(t *testing.T) {
	agentServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/devices/AA:BB:CC:11:22:33/capture" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = writer.Write([]byte(`{"type":"about:blank","title":"Capture did not become active","status":503,"detail":"proxy unavailable","requestId":"host-agent","captureState":{"mac":"AA:BB:CC:11:22:33","ip":"192.168.100.105","enabled":true,"status":"failed","firewallRuleApplied":false,"proxyReady":false,"policyId":null,"updatedAt":"2026-11-27T10:00:00Z","error":"proxy unavailable"}}`))
	}))
	defer agentServer.Close()

	agentClient, err := agent.NewClientWithHTTPClient(agentServer.URL, agentServer.Client())
	if err != nil {
		t.Fatal(err)
	}
	deviceHandler := handler.NewDeviceHandler(service.NewDeviceService(agentClient))
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/AA%3ABB%3ACC%3A11%3A22%3A33/capture", nil)
	NewRouter(discardLogger(), deviceHandler, nil, nil, nil).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var problem response.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.RequestID == "" || problem.CaptureState == nil || problem.CaptureState.Status != "failed" || problem.CaptureState.ProxyReady {
		t.Fatalf("problem = %#v", problem)
	}
}
