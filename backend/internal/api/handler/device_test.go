package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/agent"
	"github.com/ikunliao/net-scope/backend/internal/api/dto"
	"github.com/ikunliao/net-scope/backend/internal/api/response"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

type fakeDeviceService struct {
	devices []dto.Device
	state   dto.CaptureState
	err     error
	mac     string
}

func (fake *fakeDeviceService) List(context.Context) ([]dto.Device, error) {
	return fake.devices, fake.err
}

func (fake *fakeDeviceService) EnableCapture(_ context.Context, mac string) (dto.CaptureState, error) {
	fake.mac = mac
	return fake.state, fake.err
}

func (fake *fakeDeviceService) DisableCapture(_ context.Context, mac string) (dto.CaptureState, error) {
	fake.mac = mac
	return fake.state, fake.err
}

func TestListFiltersAndPaginates(t *testing.T) {
	service := &fakeDeviceService{devices: []dto.Device{
		{MAC: "AA:BB:CC:00:00:01", Online: true, Capture: dto.CaptureState{Status: "active"}},
		{MAC: "AA:BB:CC:00:00:02", Online: true, Capture: dto.CaptureState{Status: "active"}},
		{MAC: "AA:BB:CC:00:00:03", Online: false, Capture: dto.CaptureState{Status: "inactive"}},
	}}
	router := testRouter(service)

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/api/v1/devices?online=true&captureStatus=active&limit=1", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", first.Code, first.Body.String())
	}
	var firstPage dto.DeviceList
	if err := json.Unmarshal(first.Body.Bytes(), &firstPage); err != nil {
		t.Fatal(err)
	}
	if len(firstPage.Items) != 1 || !firstPage.Page.HasMore || firstPage.Page.NextCursor == nil {
		t.Fatalf("first page = %#v", firstPage)
	}

	second := httptest.NewRecorder()
	router.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/api/v1/devices?online=true&captureStatus=active&limit=1&cursor="+*firstPage.Page.NextCursor, nil))
	var secondPage dto.DeviceList
	if err := json.Unmarshal(second.Body.Bytes(), &secondPage); err != nil {
		t.Fatal(err)
	}
	if len(secondPage.Items) != 1 || secondPage.Page.HasMore || secondPage.Items[0].MAC != "AA:BB:CC:00:00:02" {
		t.Fatalf("second page = %#v", secondPage)
	}
}

func TestCapture503IncludesActualState(t *testing.T) {
	state := dto.CaptureState{
		MAC: "AA:BB:CC:11:22:33", IP: "192.168.100.105", Enabled: true, Status: "failed",
		FirewallRuleApplied: false, ProxyReady: false, UpdatedAt: time.Now().UTC(),
	}
	service := &fakeDeviceService{
		state: state,
		err:   &agent.HTTPError{StatusCode: http.StatusServiceUnavailable, Problem: agent.Problem{Detail: "proxy unavailable"}},
	}
	recorder := httptest.NewRecorder()
	testRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/devices/AA:BB:CC:11:22:33/capture", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var problem response.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.CaptureState == nil || problem.CaptureState.Status != "failed" || problem.CaptureState.FirewallRuleApplied {
		t.Fatalf("problem = %#v", problem)
	}
}

func TestCapture404DoesNotInventState(t *testing.T) {
	service := &fakeDeviceService{err: &agent.HTTPError{StatusCode: http.StatusNotFound, Problem: agent.Problem{Detail: "device not found"}}}
	recorder := httptest.NewRecorder()
	testRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/v1/devices/AA:BB:CC:11:22:33/capture", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	var problem response.Problem
	_ = json.Unmarshal(recorder.Body.Bytes(), &problem)
	if problem.CaptureState != nil {
		t.Fatalf("captureState = %#v", problem.CaptureState)
	}
}

func TestInvalidMACRejectedBeforeService(t *testing.T) {
	service := &fakeDeviceService{}
	recorder := httptest.NewRecorder()
	testRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/devices/not-a-mac/capture", nil))
	if recorder.Code != http.StatusBadRequest || service.mac != "" {
		t.Fatalf("status = %d, mac = %q", recorder.Code, service.mac)
	}
}

func TestCaptureMACDecodesEscapedPathParameter(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("mac", "76%3AE8%3AE2%3AD3%3A62%3A9B")
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))

	mac, err := captureMAC(request)
	if err != nil {
		t.Fatalf("captureMAC() error = %v", err)
	}
	if mac != "76:E8:E2:D3:62:9B" {
		t.Fatalf("mac = %q", mac)
	}
}

func TestCaptureAcceptsURLPathEncodedMAC(t *testing.T) {
	state := dto.CaptureState{
		MAC:                 "76:E8:E2:D3:62:9B",
		IP:                  "192.168.1.244",
		Enabled:             true,
		Status:              "active",
		FirewallRuleApplied: true,
		ProxyReady:          true,
		UpdatedAt:           time.Now().UTC(),
	}
	service := &fakeDeviceService{state: state}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/76%3AE8%3AE2%3AD3%3A62%3A9B/capture", nil)
	testRouter(service).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.mac != "76:E8:E2:D3:62:9B" {
		t.Fatalf("mac = %q", service.mac)
	}
}

func TestDisableAcceptsURLPathEncodedMAC(t *testing.T) {
	state := dto.CaptureState{
		MAC:       "76:E8:E2:D3:62:9B",
		IP:        "192.168.1.244",
		Status:    "inactive",
		ProxyReady: true,
		UpdatedAt: time.Now().UTC(),
	}
	service := &fakeDeviceService{state: state}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/76%3AE8%3AE2%3AD3%3A62%3A9B/capture", nil)
	testRouter(service).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.mac != "76:E8:E2:D3:62:9B" {
		t.Fatalf("mac = %q", service.mac)
	}
}

func TestAgentUnavailableReturns503(t *testing.T) {
	service := &fakeDeviceService{err: errors.New("connection refused")}
	recorder := httptest.NewRecorder()
	testRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func testRouter(service DeviceService) http.Handler {
	router := chi.NewRouter()
	router.Use(appmiddleware.RequestID)
	router.Mount("/api/v1/devices", NewDeviceHandler(service).Routes())
	return router
}

type recordingEventPublisher struct {
	eventType string
	payload   any
}

func (publisher *recordingEventPublisher) Publish(eventType string, payload any) {
	publisher.eventType = eventType
	publisher.payload = payload
}

func TestCapturePublishesActualState(t *testing.T) {
	state := dto.CaptureState{
		MAC:                 "30:C5:99:7D:AC:E8",
		Enabled:             true,
		Status:              "active",
		FirewallRuleApplied: true,
		ProxyReady:          true,
	}
	service := &fakeDeviceService{state: state}
	publisher := &recordingEventPublisher{}
	router := chi.NewRouter()
	router.Mount("/api/v1/devices", NewDeviceHandler(service, publisher).Routes())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/30:C5:99:7D:AC:E8/capture", nil)
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if publisher.eventType != "capture.state_changed" {
		t.Fatalf("event type = %q", publisher.eventType)
	}
	published, ok := publisher.payload.(dto.CaptureState)
	if !ok {
		t.Fatalf("payload type = %T", publisher.payload)
	}
	if published != state {
		t.Fatalf("published state = %+v, want %+v", published, state)
	}
}
