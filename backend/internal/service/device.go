package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/ikunliao/net-scope/backend/internal/agent"
	"github.com/ikunliao/net-scope/backend/internal/api/dto"
)

var ErrCaptureNotConverged = errors.New("capture state did not converge")

type AgentClient interface {
	ListDevices(context.Context) ([]agent.Device, error)
	Health(context.Context) (agent.Health, error)
	EnableCapture(context.Context, string) (agent.CaptureState, error)
	DisableCapture(context.Context, string) (agent.CaptureState, error)
}

type DeviceService struct {
	agent AgentClient
}

func NewDeviceService(agentClient AgentClient) *DeviceService {
	return &DeviceService{agent: agentClient}
}

func (service *DeviceService) List(ctx context.Context) ([]dto.Device, error) {
	devices, err := service.agent.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]dto.Device, 0, len(devices))
	for _, device := range devices {
		item := dto.Device{
			MAC:     device.MAC,
			IP:      device.IP,
			Name:    device.Name,
			Online:  device.Online,
			Type:    "unknown",
			Capture: mapCaptureState(device.Capture),
		}
		if !device.LastSeenAt.IsZero() {
			lastSeenAt := device.LastSeenAt
			item.LastSeenAt = &lastSeenAt
		}
		result = append(result, item)
	}
	return result, nil
}

func (service *DeviceService) Health(ctx context.Context) (agent.Health, error) {
	return service.agent.Health(ctx)
}

func (service *DeviceService) EnableCapture(ctx context.Context, mac string) (dto.CaptureState, error) {
	state, err := service.agent.EnableCapture(ctx, mac)
	mapped := mapCaptureState(state)
	if err != nil {
		return mapped, err
	}
	if state.MAC == "" || state.IP == "" || state.UpdatedAt.IsZero() || !state.Enabled || state.Status != agent.CaptureActive || !state.FirewallRuleApplied || !state.ProxyReady {
		return mapped, fmt.Errorf("%w: Host Agent did not confirm active state", ErrCaptureNotConverged)
	}
	return mapped, nil
}

func (service *DeviceService) DisableCapture(ctx context.Context, mac string) (dto.CaptureState, error) {
	state, err := service.agent.DisableCapture(ctx, mac)
	mapped := mapCaptureState(state)
	if err != nil {
		return mapped, err
	}
	if state.MAC == "" || state.IP == "" || state.UpdatedAt.IsZero() || state.Enabled || state.Status != agent.CaptureInactive || state.FirewallRuleApplied {
		return mapped, fmt.Errorf("%w: Host Agent did not confirm inactive state", ErrCaptureNotConverged)
	}
	return mapped, nil
}

func mapCaptureState(state agent.CaptureState) dto.CaptureState {
	return dto.CaptureState{
		MAC:                 state.MAC,
		IP:                  state.IP,
		Enabled:             state.Enabled,
		Status:              string(state.Status),
		FirewallRuleApplied: state.FirewallRuleApplied,
		ProxyReady:          state.ProxyReady,
		PolicyID:            state.PolicyID,
		UpdatedAt:           state.UpdatedAt,
		Error:               state.Error,
	}
}
