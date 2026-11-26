package recovery

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/netscope/host-agent/internal/device"
	"github.com/netscope/host-agent/internal/state"
)

const testMAC = "AA:BB:CC:11:22:33"

type fakeFirewall struct {
	captured    map[netip.Addr]bool
	initialized bool
	flushed     bool
}

func (f *fakeFirewall) InitRules(context.Context) error {
	f.initialized = true
	f.captured = make(map[netip.Addr]bool)
	return nil
}
func (f *fakeFirewall) EnableCapture(_ context.Context, ip netip.Addr) error {
	f.captured[ip] = true
	return nil
}
func (f *fakeFirewall) DisableCapture(_ context.Context, ip netip.Addr) error {
	delete(f.captured, ip)
	return nil
}
func (f *fakeFirewall) FlushCaptureDevices(context.Context) error {
	f.flushed = true
	f.captured = make(map[netip.Addr]bool)
	return nil
}
func (f *fakeFirewall) HasCapture(_ context.Context, ip netip.Addr) (bool, error) {
	return f.captured[ip], nil
}

type fakeHealth struct {
	mitmErr     error
	firewallErr error
}

func (h *fakeHealth) CheckMitmproxy(context.Context) error { return h.mitmErr }
func (h *fakeHealth) CheckFirewall(context.Context) error  { return h.firewallErr }

func testDevices(t *testing.T) *device.Service {
	t.Helper()
	directory := t.TempDir()
	leases := filepath.Join(directory, "dhcp.leases")
	arp := filepath.Join(directory, "arp")
	if err := os.WriteFile(leases, []byte("4102444800 aa:bb:cc:11:22:33 192.168.100.105 phone *\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(arp, []byte("IP address HW type Flags HW address Mask Device\n192.168.100.105 0x1 0x2 aa:bb:cc:11:22:33 * br-lan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	service := device.NewService(leases, arp)
	if err := service.RefreshDevices(); err != nil {
		t.Fatal(err)
	}
	return service
}

func TestEnableReturnsActiveOnlyAfterActualStateConverges(t *testing.T) {
	devices := testDevices(t)
	firewall := &fakeFirewall{captured: make(map[netip.Addr]bool)}
	health := &fakeHealth{}
	manager, err := NewManager(devices, firewall, health, state.NewStore(filepath.Join(t.TempDir(), "state.json")))
	if err != nil {
		t.Fatal(err)
	}
	result, err := manager.Enable(context.Background(), testMAC)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "active" || !result.Enabled || !result.FirewallRuleApplied || !result.ProxyReady {
		t.Fatalf("unexpected capture state: %#v", result)
	}
}

func TestProxyFailureFlushesActualStateButKeepsDesiredState(t *testing.T) {
	devices := testDevices(t)
	capturedIP := netip.MustParseAddr("192.168.100.105")
	firewall := &fakeFirewall{captured: map[netip.Addr]bool{capturedIP: true}}
	health := &fakeHealth{mitmErr: errors.New("proxy down")}
	store := state.NewStore(filepath.Join(t.TempDir(), "state.json"))
	if err := store.Save(state.DesiredState{EnabledMACs: map[string]bool{testMAC: true}}); err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(devices, firewall, health, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !firewall.flushed || len(firewall.captured) != 0 {
		t.Fatalf("expected fail-open flush, got %#v", firewall)
	}
	persisted, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !persisted.EnabledMACs[testMAC] {
		t.Fatal("desired state was lost during safe bypass")
	}
}
