package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ikunliao/net-scope/backend/internal/agent"
	"github.com/ikunliao/net-scope/backend/internal/api/handler"
	"github.com/ikunliao/net-scope/backend/internal/certificate"
	"github.com/ikunliao/net-scope/backend/internal/config"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	"github.com/ikunliao/net-scope/backend/internal/logging"
	"github.com/ikunliao/net-scope/backend/internal/server"
	"github.com/ikunliao/net-scope/backend/internal/service"
	"github.com/ikunliao/net-scope/backend/internal/storage/body"
	storageSQLite "github.com/ikunliao/net-scope/backend/internal/storage/sqlite"
	appwebsocket "github.com/ikunliao/net-scope/backend/internal/websocket"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "netscope-backend: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", os.Getenv("NETSCOPE_CONFIG"), "path to the YAML configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger, err := logging.New(os.Stdout, cfg.Log.Level)
	if err != nil {
		return fmt.Errorf("configure logging: %w", err)
	}
	slog.SetDefault(logger)

	websocketHub := appwebsocket.NewHub(cfg.Realtime.ClientQueueSize)
	agentClient, err := agent.NewClient(cfg.Agent.BaseURL, cfg.Agent.Timeout)
	if err != nil {
		return fmt.Errorf("configure Host Agent client: %w", err)
	}
	deviceService := service.NewDeviceService(agentClient)
	deviceHandler := handler.NewDeviceHandler(deviceService, websocketHub)
	certificateService := certificate.NewService(cfg.Certificate.PublicCAPath)
	certificateHandler := handler.NewCertificateHandler(certificateService)
	bodyStore, err := body.New(cfg.Storage.BodyPath)
	if err != nil {
		return fmt.Errorf("configure Body storage: %w", err)
	}
	database, err := storageSQLite.Open(context.Background(), cfg.Storage.DatabasePath)
	if err != nil {
		return fmt.Errorf("configure SQLite storage: %w", err)
	}
	defer database.Close()
	flowRepository := storageSQLite.NewRepository(database, bodyStore)
	flowRepository.SetFlowObserver(appwebsocket.NewFlowObserver(websocketHub, flowRepository))
	websocketHandler := appwebsocket.NewHandler(websocketHub, cfg.Realtime.PingInterval, cfg.Realtime.WriteTimeout)
	ingestionService := ingestion.NewService(cfg.Ingestion.MaxBodyBytes, flowRepository)
	ingestionHandler := handler.NewIngestionHandler(ingestionService, cfg.Ingestion.MaxRequestBytes)
	flowHandler := handler.NewFlowHandler(flowRepository)
	router := server.NewRouter(logger, deviceHandler, ingestionHandler, flowHandler, websocketHandler, certificateHandler)
	httpServer := server.NewHTTPServer(cfg.Server, router)
	listener, err := net.Listen("tcp", cfg.Server.Address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Server.Address, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		websocketHub.Close()
	}()

	logger.Info("backend server started", "address", listener.Addr().String())
	if err := server.Serve(ctx, httpServer, listener, cfg.Server.ShutdownTimeout, logger); err != nil {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	logger.Info("backend server stopped")
	return nil
}
