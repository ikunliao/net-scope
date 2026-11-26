package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/netscope/host-agent/internal/api"
	"github.com/netscope/host-agent/internal/config"
	"github.com/netscope/host-agent/internal/device"
	"github.com/netscope/host-agent/internal/execx"
	"github.com/netscope/host-agent/internal/firewall"
	"github.com/netscope/host-agent/internal/health"
	"github.com/netscope/host-agent/internal/recovery"
	"github.com/netscope/host-agent/internal/state"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	devices := device.NewService(cfg.DHCPLeasesPath, cfg.ARPPath)
	fw, err := firewall.NewService(firewall.Config{NftPath: cfg.NftPath, LANInterface: cfg.LANInterface, LANPrefixes: cfg.LANPrefixes, RouterIPs: cfg.RouterIPs, ProxyPort: cfg.ProxyPort, HookPriority: cfg.HookPriority}, execx.OSRunner{})
	if err != nil {
		logger.Error("invalid firewall configuration", "error", err)
		os.Exit(1)
	}
	healthService := health.NewService(cfg.ProxyAddress, fw)
	manager, err := recovery.NewManager(devices, fw, healthService, state.NewStore(cfg.StatePath))
	if err != nil {
		logger.Error("load desired state", "error", err)
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := manager.RestoreRules(ctx); err != nil {
		logger.Warn("initial reconciliation entered safe bypass", "error", err)
	}
	reloadSignals := make(chan os.Signal, 1)
	signal.Notify(reloadSignals, syscall.SIGHUP)
	defer signal.Stop(reloadSignals)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-reloadSignals:
				if err := manager.RestoreRules(ctx); err != nil {
					logger.Warn("firewall reload recovery failed; safe bypass enforced", "error", err)
				} else {
					logger.Info("firewall rules restored")
				}
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := manager.Reconcile(ctx); err != nil {
					logger.Warn("reconcile failed; safe bypass enforced", "error", err)
				}
			}
		}
	}()
	server := &http.Server{Addr: cfg.ListenAddress, Handler: api.NewServer(devices, manager, healthService, logger).Handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		logger.Info("host agent listening", "address", cfg.ListenAddress)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			cancel()
		}
	}()
	<-ctx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = manager.SafeBypass(shutdownCtx, errors.New("agent stopping"))
	_ = server.Shutdown(shutdownCtx)
}
