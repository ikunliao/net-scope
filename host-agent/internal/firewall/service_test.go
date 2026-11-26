package firewall

import (
	"context"
	"net/netip"
	"strings"
	"testing"
)

type fakeRunner struct {
	output []byte
	calls  [][]string
	input  []byte
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.output, nil
}
func (f *fakeRunner) RunInput(_ context.Context, input []byte, name string, args ...string) ([]byte, error) {
	f.input = append([]byte(nil), input...)
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.output, nil
}

func testService(t *testing.T, runner *fakeRunner) *Service {
	service, err := NewService(Config{NftPath: "/usr/sbin/nft", LANInterface: "br-lan", LANPrefixes: []netip.Prefix{netip.MustParsePrefix("192.168.100.0/24")}, RouterIPs: []netip.Addr{netip.MustParseAddr("192.168.100.1")}, ProxyPort: 8080, HookPriority: -101}, runner)
	if err != nil {
		t.Fatal(err)
	}
	return service
}
func TestInspectFirewall4AcceptsActualPreroutingNAT(t *testing.T) {
	runner := &fakeRunner{output: []byte(`{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"dstnat","type":"nat","hook":"prerouting","prio":-100}}]}`)}
	if err := testService(t, runner).InspectFirewall4(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestInspectFirewall4RejectsUnknownLayout(t *testing.T) {
	runner := &fakeRunner{output: []byte(`{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"forward","type":"filter","hook":"forward","prio":0}}]}`)}
	if err := testService(t, runner).InspectFirewall4(context.Background()); err == nil {
		t.Fatal("expected unknown firewall4 layout to be rejected")
	}
}
func TestRulesetIsScopedAndFailOpen(t *testing.T) {
	rules := testService(t, &fakeRunner{}).renderRuleset()
	for _, expected := range []string{`table inet netscope`, `iifname != "br-lan" return`, `ip saddr != @capture_devices_v4 return`, `ip daddr @excluded_lan_v4 return`, `tcp dport { 80, 443 } redirect to :8080`} {
		if !strings.Contains(rules, expected) {
			t.Errorf("missing %q in ruleset:\n%s", expected, rules)
		}
	}
	if strings.Contains(rules, "flush ruleset") {
		t.Fatal("must never flush the global ruleset")
	}
}
func TestInvalidInterfaceRejected(t *testing.T) {
	_, err := NewService(Config{LANInterface: `br-lan"; flush ruleset`, LANPrefixes: []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}, RouterIPs: []netip.Addr{netip.MustParseAddr("192.168.1.1")}, ProxyPort: 8080}, &fakeRunner{})
	if err == nil {
		t.Fatal("expected interface injection to be rejected")
	}
}
