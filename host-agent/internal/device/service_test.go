package device

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeMAC(t *testing.T) {
	mac, err := NormalizeMAC("aa:bb:cc:11:22:33")
	if err != nil || mac != "AA:BB:CC:11:22:33" {
		t.Fatalf("NormalizeMAC() = %q, %v", mac, err)
	}
	if _, err := NormalizeMAC("aa:bb; nft flush ruleset"); err == nil {
		t.Fatal("expected invalid MAC to be rejected")
	}
}

func TestRefreshDevicesMergesDHCPAndARP(t *testing.T) {
	directory := t.TempDir()
	leases := filepath.Join(directory, "dhcp.leases")
	arp := filepath.Join(directory, "arp")
	if err := os.WriteFile(leases, []byte("4102444800 aa:bb:cc:11:22:33 192.168.100.105 phone *\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(arp, []byte("IP address HW type Flags HW address Mask Device\n192.168.100.105 0x1 0x2 aa:bb:cc:11:22:33 * br-lan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	service := NewService(leases, arp)
	if err := service.RefreshDevices(); err != nil {
		t.Fatal(err)
	}
	devices := service.ListDevices()
	if len(devices) != 1 || !devices[0].Online || devices[0].Name != "phone" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
}

func TestDHCPLeaseWithoutARPIsOffline(t *testing.T) {
	directory := t.TempDir()
	leases := filepath.Join(directory, "dhcp.leases")
	arp := filepath.Join(directory, "arp")
	if err := os.WriteFile(leases, []byte("4102444800 aa:bb:cc:11:22:33 192.168.100.105 phone *\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(arp, []byte("IP address HW type Flags HW address Mask Device\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	service := NewService(leases, arp)
	if err := service.RefreshDevices(); err != nil {
		t.Fatal(err)
	}
	devices := service.ListDevices()
	if len(devices) != 1 || devices[0].Online {
		t.Fatalf("expected offline DHCP-only device: %#v", devices)
	}
}
