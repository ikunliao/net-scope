package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ikunliao/net-scope/backend/internal/agent"
)

type fakeAgentClient struct {
	devices      []agent.Device
	state        agent.CaptureState
	captureError error
}

func (fake *fakeAgentClient) ListDevices(context.Context) ([]agent.Device, error) {
	return fake.devices, nil
}

func (fake *fakeAgentClient) Health(context.Context) (agent.Health, error) {
	return agent.Health{}, nil
}

func (fake *fakeAgentClient) EnableCapture(context.Context, string) (agent.CaptureState, error) {
	return fake.state, fake.captureError
}

func (fake *fakeAgentClient) DisableCapture(context.Context, string) (agent.CaptureState, error) {
	return fake.state, fake.captureError
}

func TestListMapsAgentDeviceWithoutInventingMetrics(t *testing.T) {
	seenAt := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	service := NewDeviceService(&fakeAgentClient{devices: []agent.Device{{
		MAC: "AA:BB:CC:11:22:33", IP: "192.168.100.105", Name: "Phone", Online: true, LastSeenAt: seenAt,
		Capture: agent.CaptureState{MAC: "AA:BB:CC:11:22:33", Status: agent.CaptureInactive},
	}}})
	devices, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Type != "unknown" || devices[0].LastSeenAt == nil || !devices[0].LastSeenAt.Equal(seenAt) {
		t.Fatalf("devices = %#v", devices)
	}
}

func TestEnableRequiresConfirmedActiveState(t *testing.T) {
	valid := agent.CaptureState{MAC: "AA:BB:CC:11:22:33", IP: "192.168.100.105", UpdatedAt: time.Now().UTC()}
	tests := []struct {
		name  string
		state agent.CaptureState
		want  bool
	}{
		{"active", mergeState(valid, agent.CaptureState{Enabled: true, Status: agent.CaptureActive, FirewallRuleApplied: true, ProxyReady: true}), false},
		{"proxy not ready", mergeState(valid, agent.CaptureState{Enabled: true, Status: agent.CaptureActive, FirewallRuleApplied: true, ProxyReady: false}), true},
		{"applying", mergeState(valid, agent.CaptureState{Enabled: true, Status: agent.CaptureApplying, FirewallRuleApplied: true, ProxyReady: true}), true},
		{"missing identity", agent.CaptureState{Enabled: true, Status: agent.CaptureActive, FirewallRuleApplied: true, ProxyReady: true}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewDeviceService(&fakeAgentClient{state: test.state}).EnableCapture(context.Background(), "AA:BB:CC:11:22:33")
			if errors.Is(err, ErrCaptureNotConverged) != test.want {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestDisableRequiresConfirmedInactiveState(t *testing.T) {
	valid := agent.CaptureState{MAC: "AA:BB:CC:11:22:33", IP: "192.168.100.105", UpdatedAt: time.Now().UTC()}
	tests := []struct {
		name  string
		state agent.CaptureState
		want  bool
	}{
		{"inactive", mergeState(valid, agent.CaptureState{Enabled: false, Status: agent.CaptureInactive, FirewallRuleApplied: false}), false},
		{"rule remains", mergeState(valid, agent.CaptureState{Enabled: false, Status: agent.CaptureInactive, FirewallRuleApplied: true}), true},
		{"disabling", mergeState(valid, agent.CaptureState{Enabled: false, Status: agent.CaptureDisabling, FirewallRuleApplied: false}), true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewDeviceService(&fakeAgentClient{state: test.state}).DisableCapture(context.Background(), "AA:BB:CC:11:22:33")
			if errors.Is(err, ErrCaptureNotConverged) != test.want {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func mergeState(base, values agent.CaptureState) agent.CaptureState {
	values.MAC = base.MAC
	values.IP = base.IP
	values.UpdatedAt = base.UpdatedAt
	return values
}
