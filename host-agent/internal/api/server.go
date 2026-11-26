package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/netscope/host-agent/internal/device"
	"github.com/netscope/host-agent/internal/model"
)

type CaptureManager interface {
	Enable(context.Context, string) (model.CaptureState, error)
	Disable(context.Context, string) (model.CaptureState, error)
	State(context.Context, model.Device) model.CaptureState
}
type HealthService interface {
	CheckMitmproxy(context.Context) error
	CheckFirewall(context.Context) error
}

type Server struct {
	devices *device.Service
	capture CaptureManager
	health  HealthService
	logger  *slog.Logger
}

func NewServer(devices *device.Service, capture CaptureManager, health HealthService, logger *slog.Logger) *Server {
	return &Server{devices: devices, capture: capture, health: health, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices", s.listDevices)
	mux.HandleFunc("GET /health", s.getHealth)
	mux.HandleFunc("POST /devices/{mac}/capture", s.enableCapture)
	mux.HandleFunc("DELETE /devices/{mac}/capture", s.disableCapture)
	return s.localOnly(s.logging(mux))
}

func (s *Server) listDevices(writer http.ResponseWriter, request *http.Request) {
	if err := s.devices.RefreshDevices(); err != nil {
		s.problem(writer, http.StatusServiceUnavailable, "Device discovery failed", err)
		return
	}
	items := s.devices.ListDevices()
	views := make([]model.DeviceView, 0, len(items))
	for _, item := range items {
		views = append(views, model.DeviceView{Device: item, Capture: s.capture.State(request.Context(), item)})
	}
	s.json(writer, http.StatusOK, map[string]any{"items": views})
}
func (s *Server) getHealth(writer http.ResponseWriter, request *http.Request) {
	mitmErr := s.health.CheckMitmproxy(request.Context())
	firewallErr := s.health.CheckFirewall(request.Context())
	status := "healthy"
	if mitmErr != nil || firewallErr != nil {
		status = "degraded"
	}
	response := model.Health{Status: status, MITM: healthPart(mitmErr), Firewall: healthPart(firewallErr), CheckedAt: time.Now().UTC()}
	code := http.StatusOK
	if status != "healthy" {
		code = http.StatusServiceUnavailable
	}
	s.json(writer, code, response)
}
func (s *Server) enableCapture(writer http.ResponseWriter, request *http.Request) {
	state, err := s.capture.Enable(request.Context(), request.PathValue("mac"))
	if err != nil || state.Status != model.CaptureActive {
		s.problemWithState(writer, statusFor(err), "Capture did not become active", err, state)
		return
	}
	s.json(writer, http.StatusOK, state)
}
func (s *Server) disableCapture(writer http.ResponseWriter, request *http.Request) {
	state, err := s.capture.Disable(request.Context(), request.PathValue("mac"))
	if err != nil || state.Status != model.CaptureInactive {
		s.problemWithState(writer, statusFor(err), "Capture did not become inactive", err, state)
		return
	}
	s.json(writer, http.StatusOK, state)
}

func (s *Server) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = strings.Trim(r.RemoteAddr, "[]")
		}
		address := net.ParseIP(host)
		if address == nil || !address.IsLoopback() {
			s.problem(w, http.StatusForbidden, "Local access only", errors.New("remote clients are not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Info("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(started))
	})
}
func (s *Server) json(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func (s *Server) problem(w http.ResponseWriter, status int, title string, err error) {
	s.problemWithState(w, status, title, err, model.CaptureState{})
}
func (s *Server) problemWithState(w http.ResponseWriter, status int, title string, err error, state model.CaptureState) {
	detail := "operation failed"
	if err != nil {
		detail = err.Error()
	}
	body := map[string]any{"type": "about:blank", "title": title, "status": status, "detail": detail, "requestId": "host-agent"}
	if state.MAC != "" {
		body["captureState"] = state
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func healthPart(err error) model.ServiceHealth {
	if err == nil {
		return model.ServiceHealth{Status: "healthy"}
	}
	return model.ServiceHealth{Status: "unavailable", Message: err.Error()}
}
func statusFor(err error) int {
	if errors.Is(err, device.ErrDeviceNotFound) {
		return http.StatusNotFound
	}
	return http.StatusServiceUnavailable
}
