package config

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ListenAddress  string
	LANInterface   string
	LANPrefixes    []netip.Prefix
	RouterIPs      []netip.Addr
	ProxyAddress   string
	ProxyPort      uint16
	NftPath        string
	HookPriority   int
	DHCPLeasesPath string
	ARPPath        string
	StatePath      string
}

func Load() (Config, error) {
	config := Config{ListenAddress: getenv("NETSCOPE_LISTEN", "127.0.0.1:9080"), LANInterface: getenv("NETSCOPE_LAN_INTERFACE", "br-lan"), ProxyAddress: getenv("NETSCOPE_PROXY_ADDRESS", "127.0.0.1:8080"), NftPath: getenv("NETSCOPE_NFT_PATH", "/usr/sbin/nft"), DHCPLeasesPath: getenv("NETSCOPE_DHCP_LEASES", "/tmp/dhcp.leases"), ARPPath: getenv("NETSCOPE_ARP_PATH", "/proc/net/arp"), StatePath: getenv("NETSCOPE_STATE_PATH", "/etc/netscope/desired-state.json")}
	port, err := strconv.ParseUint(getenv("NETSCOPE_PROXY_PORT", "8080"), 10, 16)
	if err != nil || port == 0 {
		return Config{}, fmt.Errorf("invalid NETSCOPE_PROXY_PORT")
	}
	config.ProxyPort = uint16(port)
	priority, err := strconv.Atoi(getenv("NETSCOPE_HOOK_PRIORITY", "-101"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid NETSCOPE_HOOK_PRIORITY")
	}
	config.HookPriority = priority
	for _, raw := range strings.Split(getenv("NETSCOPE_LAN_PREFIXES", "192.168.100.0/24"), ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || !prefix.Addr().Is4() {
			return Config{}, fmt.Errorf("invalid LAN prefix %q", raw)
		}
		config.LANPrefixes = append(config.LANPrefixes, prefix.Masked())
	}
	for _, raw := range strings.Split(getenv("NETSCOPE_ROUTER_IPS", "192.168.100.1"), ",") {
		address, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !address.Is4() {
			return Config{}, fmt.Errorf("invalid router IP %q", raw)
		}
		config.RouterIPs = append(config.RouterIPs, address)
	}
	host, _, err := net.SplitHostPort(config.ListenAddress)
	if err != nil {
		return Config{}, fmt.Errorf("invalid NETSCOPE_LISTEN: %w", err)
	}
	listenIP := net.ParseIP(host)
	if listenIP == nil || !listenIP.IsLoopback() {
		return Config{}, fmt.Errorf("NETSCOPE_LISTEN must use a loopback address")
	}
	return config, nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
