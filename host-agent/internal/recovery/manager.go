package recovery

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/netscope/host-agent/internal/device"
	"github.com/netscope/host-agent/internal/model"
	"github.com/netscope/host-agent/internal/state"
)

type Firewall interface {
	InitRules(context.Context) error
	EnableCapture(context.Context, netip.Addr) error
	DisableCapture(context.Context, netip.Addr) error
	FlushCaptureDevices(context.Context) error
	HasCapture(context.Context, netip.Addr) (bool, error)
}
type Health interface {
	CheckMitmproxy(context.Context) error
	CheckFirewall(context.Context) error
}

type Manager struct {
	devices    *device.Service
	firewall   Firewall
	health     Health
	store      *state.Store
	mu         sync.Mutex
	desired    state.DesiredState
	lastErrors map[string]string
	appliedIPs map[string]netip.Addr
}

func NewManager(devices *device.Service, firewall Firewall, health Health, store *state.Store) (*Manager, error) {
	desired, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &Manager{devices: devices, firewall: firewall, health: health, store: store, desired: desired, lastErrors: make(map[string]string), appliedIPs: make(map[string]netip.Addr)}, nil
}

func (m *Manager) Enable(ctx context.Context, rawMAC string) (model.CaptureState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, err := m.devices.GetDeviceByMAC(rawMAC)
	if err != nil {
		return model.CaptureState{}, err
	}
	if !item.Online {
		return m.captureState(ctx, item, true, "device is offline"), errors.New("device is offline")
	}
	m.desired.EnabledMACs[item.MAC] = true
	if err := m.store.Save(m.desired); err != nil {
		return model.CaptureState{}, err
	}
	if err := m.applyLocked(ctx, item); err != nil {
		m.lastErrors[item.MAC] = err.Error()
		return m.captureState(ctx, item, true, err.Error()), err
	}
	delete(m.lastErrors, item.MAC)
	m.appliedIPs[item.MAC], _ = netip.ParseAddr(item.IP)
	return m.captureState(ctx, item, true, ""), nil
}

func (m *Manager) Disable(ctx context.Context, rawMAC string) (model.CaptureState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, err := m.devices.GetDeviceByMAC(rawMAC)
	if err != nil {
		return model.CaptureState{}, err
	}
	delete(m.desired.EnabledMACs, item.MAC)
	if err := m.store.Save(m.desired); err != nil {
		return model.CaptureState{}, err
	}
	address, err := netip.ParseAddr(item.IP)
	if err == nil {
		err = m.firewall.DisableCapture(ctx, address)
	}
	if err != nil {
		m.lastErrors[item.MAC] = err.Error()
		return m.captureState(ctx, item, false, err.Error()), err
	}
	delete(m.lastErrors, item.MAC)
	delete(m.appliedIPs, item.MAC)
	return m.captureState(ctx, item, false, ""), nil
}

func (m *Manager) State(ctx context.Context, item model.Device) model.CaptureState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.captureState(ctx, item, m.desired.EnabledMACs[item.MAC], m.lastErrors[item.MAC])
}

func (m *Manager) RestoreRules(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.devices.RefreshDevices(); err != nil {
		_ = m.firewall.FlushCaptureDevices(ctx)
		m.appliedIPs = make(map[string]netip.Addr)
		return err
	}
	if err := m.firewall.InitRules(ctx); err != nil {
		_ = m.firewall.FlushCaptureDevices(ctx)
		m.appliedIPs = make(map[string]netip.Addr)
		return err
	}
	m.appliedIPs = make(map[string]netip.Addr)
	if err := m.health.CheckMitmproxy(ctx); err != nil {
		_ = m.firewall.FlushCaptureDevices(ctx)
		return fmt.Errorf("safe bypass active: %w", err)
	}
	var joined error
	for mac := range m.desired.EnabledMACs {
		item, err := m.devices.GetDeviceByMAC(mac)
		if err != nil || !item.Online {
			continue
		}
		if err := m.applyLocked(ctx, item); err != nil {
			m.lastErrors[mac] = err.Error()
			joined = errors.Join(joined, err)
		} else {
			m.appliedIPs[mac], _ = netip.ParseAddr(item.IP)
			delete(m.lastErrors, mac)
		}
	}
	return joined
}

func (m *Manager) SafeBypass(ctx context.Context, reason error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for mac := range m.desired.EnabledMACs {
		m.lastErrors[mac] = reason.Error()
	}
	m.appliedIPs = make(map[string]netip.Addr)
	return m.firewall.FlushCaptureDevices(ctx)
}

func (m *Manager) Reconcile(ctx context.Context) error {
	if err := m.devices.RefreshDevices(); err != nil {
		return err
	}
	if err := m.health.CheckMitmproxy(ctx); err != nil {
		return m.SafeBypass(ctx, err)
	}
	if err := m.health.CheckFirewall(ctx); err != nil {
		return m.RestoreRules(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var joined error
	for mac, oldIP := range m.appliedIPs {
		if !m.desired.EnabledMACs[mac] {
			_ = m.firewall.DisableCapture(ctx, oldIP)
			delete(m.appliedIPs, mac)
		}
	}
	for mac := range m.desired.EnabledMACs {
		item, err := m.devices.GetDeviceByMAC(mac)
		if err != nil || !item.Online {
			if old, ok := m.appliedIPs[mac]; ok {
				_ = m.firewall.DisableCapture(ctx, old)
				delete(m.appliedIPs, mac)
			}
			continue
		}
		current, err := netip.ParseAddr(item.IP)
		if err != nil {
			joined = errors.Join(joined, err)
			continue
		}
		if old, ok := m.appliedIPs[mac]; ok && old != current {
			_ = m.firewall.DisableCapture(ctx, old)
			delete(m.appliedIPs, mac)
		}
		if _, ok := m.appliedIPs[mac]; !ok {
			if err := m.applyLocked(ctx, item); err != nil {
				m.lastErrors[mac] = err.Error()
				joined = errors.Join(joined, err)
			} else {
				m.appliedIPs[mac] = current
				delete(m.lastErrors, mac)
			}
		}
	}
	return joined
}

func (m *Manager) applyLocked(ctx context.Context, item model.Device) error {
	if err := m.health.CheckMitmproxy(ctx); err != nil {
		_ = m.firewall.FlushCaptureDevices(ctx)
		return err
	}
	address, err := netip.ParseAddr(item.IP)
	if err != nil || !address.Is4() {
		return fmt.Errorf("device has invalid IPv4 address %q", item.IP)
	}
	return m.firewall.EnableCapture(ctx, address)
}

func (m *Manager) captureState(ctx context.Context, item model.Device, enabled bool, message string) model.CaptureState {
	proxyReady := m.health.CheckMitmproxy(ctx) == nil
	firewallReady := m.health.CheckFirewall(ctx) == nil
	address, parseErr := netip.ParseAddr(item.IP)
	applied := false
	if parseErr == nil && firewallReady {
		applied, _ = m.firewall.HasCapture(ctx, address)
	}
	status := model.CaptureInactive
	if message != "" {
		status = model.CaptureFailed
	} else if enabled && applied && proxyReady {
		status = model.CaptureActive
	} else if enabled {
		status = model.CaptureApplying
	} else if applied {
		status = model.CaptureDisabling
	}
	var errorMessage *string
	if message != "" {
		errorMessage = &message
	}
	return model.CaptureState{MAC: item.MAC, IP: item.IP, Enabled: enabled, Status: status, FirewallRuleApplied: applied, ProxyReady: proxyReady, UpdatedAt: time.Now().UTC(), Error: errorMessage}
}
