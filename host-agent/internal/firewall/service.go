package firewall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/netscope/host-agent/internal/execx"
)

const (
	tableFamily = "inet"
	tableName   = "netscope"
	deviceSet   = "capture_devices_v4"
)

var interfacePattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,32}$`)

type Config struct {
	NftPath      string
	LANInterface string
	LANPrefixes  []netip.Prefix
	RouterIPs    []netip.Addr
	ProxyPort    uint16
	HookPriority int
}

type Service struct {
	config Config
	runner execx.Runner
	mu     sync.Mutex
}

func NewService(config Config, runner execx.Runner) (*Service, error) {
	if config.NftPath == "" {
		config.NftPath = "/usr/sbin/nft"
	}
	if !interfacePattern.MatchString(config.LANInterface) {
		return nil, fmt.Errorf("invalid LAN interface %q", config.LANInterface)
	}
	if config.ProxyPort == 0 {
		return nil, errors.New("proxy port must be non-zero")
	}
	if len(config.LANPrefixes) == 0 || len(config.RouterIPs) == 0 {
		return nil, errors.New("LAN prefixes and router IPs are required")
	}
	return &Service{config: config, runner: runner}, nil
}

// InspectFirewall4 verifies the target's actual fw4 layout before NetScope creates any hook.
// It intentionally fails closed on unknown layouts instead of assuming chain names or priorities.
func (s *Service) InspectFirewall4(ctx context.Context) error {
	output, err := s.runner.Run(ctx, s.config.NftPath, "-j", "list", "table", "inet", "fw4")
	if err != nil {
		return fmt.Errorf("firewall4 table is unavailable: %w", err)
	}
	var ruleset struct {
		NFTables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(output, &ruleset); err != nil {
		return fmt.Errorf("decode firewall4 ruleset: %w", err)
	}
	foundPreroutingNAT := false
	fw4Priority := 0
	for _, item := range ruleset.NFTables {
		raw, ok := item["chain"]
		if !ok {
			continue
		}
		var chain struct {
			Family   string          `json:"family"`
			Table    string          `json:"table"`
			Hook     string          `json:"hook"`
			Type     string          `json:"type"`
			Priority json.RawMessage `json:"prio"`
		}
		if json.Unmarshal(raw, &chain) != nil {
			continue
		}
		if chain.Family == "inet" && chain.Table == "fw4" && chain.Hook == "prerouting" && chain.Type == "nat" {
			priority, err := parsePriority(chain.Priority)
			if err != nil {
				return fmt.Errorf("unsupported firewall4 prerouting priority: %w", err)
			}
			foundPreroutingNAT = true
			fw4Priority = priority
			break
		}
	}
	if !foundPreroutingNAT {
		return errors.New("unsupported firewall4 layout: no inet fw4 prerouting nat base chain found")
	}
	if s.config.HookPriority >= fw4Priority {
		return fmt.Errorf("NetScope hook priority %d must run before firewall4 prerouting NAT priority %d", s.config.HookPriority, fw4Priority)
	}
	return nil
}

func parsePriority(raw json.RawMessage) (int, error) {
	value := strings.Trim(string(raw), "\"")
	if priority, err := strconv.Atoi(value); err == nil {
		return priority, nil
	}
	switch value {
	case "dstnat":
		return -100, nil
	case "filter":
		return 0, nil
	case "srcnat":
		return 100, nil
	}
	return 0, fmt.Errorf("unknown priority %q", value)
}

func (s *Service) InitRules(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.InspectFirewall4(ctx); err != nil {
		return err
	}
	// A missing table makes delete fail, so cleanup and creation use separate transactions.
	_, _ = s.runner.Run(ctx, s.config.NftPath, "delete", "table", tableFamily, tableName)
	if _, err := s.runner.RunInput(ctx, []byte(s.renderRuleset()), s.config.NftPath, "-f", "-"); err != nil {
		return fmt.Errorf("initialize NetScope rules: %w", err)
	}
	return nil
}

func (s *Service) EnableCapture(ctx context.Context, address netip.Addr) error {
	if !address.Is4() {
		return errors.New("only IPv4 capture is supported in the PoC")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	present, err := s.hasElementLocked(ctx, address)
	if err != nil {
		return fmt.Errorf("read capture state for %s: %w", address, err)
	}
	if present {
		return nil
	}
	_, err = s.runner.Run(ctx, s.config.NftPath, "add", "element", tableFamily, tableName, deviceSet, "{", address.String(), "}")
	if err != nil {
		return fmt.Errorf("enable capture for %s: %w", address, err)
	}
	return s.verifyElementLocked(ctx, address, true)
}

func (s *Service) DisableCapture(ctx context.Context, address netip.Addr) error {
	if !address.Is4() {
		return errors.New("only IPv4 capture is supported in the PoC")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	present, err := s.hasElementLocked(ctx, address)
	if err != nil {
		return fmt.Errorf("read capture state for %s: %w", address, err)
	}
	if !present {
		return nil
	}
	_, err = s.runner.Run(ctx, s.config.NftPath, "delete", "element", tableFamily, tableName, deviceSet, "{", address.String(), "}")
	if err != nil && !strings.Contains(err.Error(), "No such file or directory") {
		return fmt.Errorf("disable capture for %s: %w", address, err)
	}
	return s.verifyElementLocked(ctx, address, false)
}

func (s *Service) FlushCaptureDevices(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.runner.Run(ctx, s.config.NftPath, "flush", "set", tableFamily, tableName, deviceSet)
	return err
}

func (s *Service) CleanupRules(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.runner.Run(ctx, s.config.NftPath, "delete", "table", tableFamily, tableName)
	if err != nil && !strings.Contains(err.Error(), "No such file or directory") {
		return err
	}
	return nil
}

func (s *Service) Check(ctx context.Context) error {
	if _, err := s.runner.Run(ctx, s.config.NftPath, "list", "chain", tableFamily, tableName, "prerouting_redirect"); err != nil {
		return fmt.Errorf("NetScope redirect chain is unavailable: %w", err)
	}
	if _, err := s.runner.Run(ctx, s.config.NftPath, "list", "set", tableFamily, tableName, deviceSet); err != nil {
		return fmt.Errorf("NetScope capture set is unavailable: %w", err)
	}
	return nil
}

func (s *Service) HasCapture(ctx context.Context, address netip.Addr) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasElementLocked(ctx, address)
}

func (s *Service) verifyElementLocked(ctx context.Context, address netip.Addr, expected bool) error {
	present, err := s.hasElementLocked(ctx, address)
	if err != nil {
		return err
	}
	if present != expected {
		return fmt.Errorf("firewall state did not converge for %s: present=%t expected=%t", address, present, expected)
	}
	return nil
}

func (s *Service) hasElementLocked(ctx context.Context, address netip.Addr) (bool, error) {
	output, err := s.runner.Run(ctx, s.config.NftPath, "-j", "list", "set", tableFamily, tableName, deviceSet)
	if err != nil {
		return false, err
	}
	var document any
	if err := json.Unmarshal(output, &document); err != nil {
		return false, fmt.Errorf("decode capture set: %w", err)
	}
	return containsString(document, address.String()), nil
}

func containsString(value any, expected string) bool {
	switch item := value.(type) {
	case string:
		return item == expected
	case []any:
		for _, child := range item {
			if containsString(child, expected) {
				return true
			}
		}
	case map[string]any:
		for _, child := range item {
			if containsString(child, expected) {
				return true
			}
		}
	}
	return false
}

func (s *Service) renderRuleset() string {
	prefixes := make([]string, 0, len(s.config.LANPrefixes))
	for _, p := range s.config.LANPrefixes {
		prefixes = append(prefixes, p.String())
	}
	routers := make([]string, 0, len(s.config.RouterIPs))
	for _, ip := range s.config.RouterIPs {
		routers = append(routers, ip.String())
	}
	return fmt.Sprintf(`table inet netscope {
  set capture_devices_v4 { type ipv4_addr; flags interval; }
  set excluded_lan_v4 { type ipv4_addr; flags interval; elements = { %s }; }
  set router_v4 { type ipv4_addr; elements = { %s }; }
  chain prerouting_redirect {
    type nat hook prerouting priority %d; policy accept;
    iifname != "%s" return
    ip saddr != @capture_devices_v4 return
    ip daddr @router_v4 return
    ip daddr @excluded_lan_v4 return
    meta l4proto tcp tcp dport { 80, 443 } redirect to :%d
  }
}
`, strings.Join(prefixes, ", "), strings.Join(routers, ", "), s.config.HookPriority, s.config.LANInterface, s.config.ProxyPort)
}

func DefaultTimeoutContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 5*time.Second)
}
