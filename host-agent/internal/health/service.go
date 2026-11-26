package health

import (
	"context"
	"fmt"
	"net"
	"time"
)

type FirewallChecker interface{ Check(context.Context) error }

type Service struct {
	mitmAddress string
	firewall    FirewallChecker
}

func NewService(mitmAddress string, firewall FirewallChecker) *Service {
	return &Service{mitmAddress: mitmAddress, firewall: firewall}
}

func (s *Service) CheckMitmproxy(ctx context.Context) error {
	dialer := net.Dialer{Timeout: 1200 * time.Millisecond}
	connection, err := dialer.DialContext(ctx, "tcp", s.mitmAddress)
	if err != nil {
		return fmt.Errorf("mitmproxy %s is unavailable: %w", s.mitmAddress, err)
	}
	return connection.Close()
}

func (s *Service) CheckFirewall(ctx context.Context) error { return s.firewall.Check(ctx) }
