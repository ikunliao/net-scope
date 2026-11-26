package device

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/netscope/host-agent/internal/model"
)

var ErrDeviceNotFound = errors.New("device not found")

type Service struct {
	dhcpLeasesPath string
	arpPath        string
	mu             sync.RWMutex
	devices        map[string]model.Device
}

func NewService(dhcpLeasesPath, arpPath string) *Service {
	return &Service{dhcpLeasesPath: dhcpLeasesPath, arpPath: arpPath, devices: make(map[string]model.Device)}
}

func NormalizeMAC(raw string) (string, error) {
	hardware, err := net.ParseMAC(strings.TrimSpace(raw))
	if err != nil || len(hardware) != 6 {
		return "", fmt.Errorf("invalid MAC address %q", raw)
	}
	return strings.ToUpper(hardware.String()), nil
}

func (s *Service) ListDevices() []model.Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.Device, 0, len(s.devices))
	for _, item := range s.devices {
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].MAC < result[j].MAC })
	return result
}

func (s *Service) GetDeviceByMAC(rawMAC string) (model.Device, error) {
	mac, err := NormalizeMAC(rawMAC)
	if err != nil {
		return model.Device{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.devices[mac]
	if !ok {
		return model.Device{}, ErrDeviceNotFound
	}
	return item, nil
}

func (s *Service) RefreshDevices() error {
	now := time.Now().UTC()
	dhcp, dhcpErr := readDHCPLeases(s.dhcpLeasesPath, now)
	arp, arpErr := readARP(s.arpPath)
	if dhcpErr != nil && arpErr != nil {
		return fmt.Errorf("read DHCP leases: %v; read ARP table: %v", dhcpErr, arpErr)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]model.Device, len(dhcp)+len(arp))
	for mac, item := range dhcp {
		if previous, ok := s.devices[mac]; ok && item.Name == "" {
			item.Name = previous.Name
		}
		next[mac] = item
	}
	for mac, ip := range arp {
		item, ok := next[mac]
		if !ok {
			item = model.Device{MAC: mac, Name: "Unknown device"}
		}
		item.IP = ip.String()
		item.Online = true
		item.LastSeenAt = now
		next[mac] = item
	}
	for mac, previous := range s.devices {
		if _, ok := next[mac]; !ok {
			previous.Online = false
			next[mac] = previous
		}
	}
	s.devices = next
	return nil
}

func readDHCPLeases(path string, now time.Time) (map[string]model.Device, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result := make(map[string]model.Device)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		expires, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if expires != 0 && expires <= now.Unix() {
			continue
		}
		mac, err := NormalizeMAC(fields[1])
		if err != nil {
			continue
		}
		ip, err := netip.ParseAddr(fields[2])
		if err != nil || !ip.Is4() {
			continue
		}
		name := fields[3]
		if name == "*" {
			name = "Unknown device"
		}
		// A valid DHCP lease provides identity and the latest address, but it does
		// not prove reachability. Only a complete ARP entry marks the device online.
		result[mac] = model.Device{MAC: mac, IP: ip.String(), Name: name, Online: false, LastSeenAt: now}
	}
	return result, scanner.Err()
}

func readARP(path string) (map[string]netip.Addr, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result := make(map[string]netip.Addr)
	scanner := bufio.NewScanner(file)
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 6 || fields[2] != "0x2" {
			continue
		}
		ip, err := netip.ParseAddr(fields[0])
		if err != nil || !ip.Is4() {
			continue
		}
		mac, err := NormalizeMAC(fields[3])
		if err != nil {
			continue
		}
		result[mac] = ip
	}
	return result, scanner.Err()
}
