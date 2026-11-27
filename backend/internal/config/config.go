package config

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultAddress         = "0.0.0.0:9000"
	defaultReadTimeout     = 10 * time.Second
	defaultWriteTimeout    = 30 * time.Second
	defaultIdleTimeout     = 60 * time.Second
	defaultShutdownTimeout = 10 * time.Second
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Agent     AgentConfig     `yaml:"agent"`
	Certificate CertificateConfig `yaml:"certificate"`
	Ingestion IngestionConfig `yaml:"ingestion"`
	Realtime  RealtimeConfig  `yaml:"realtime"`
	Storage   StorageConfig   `yaml:"storage"`
	Log       LogConfig       `yaml:"log"`
}

type ServerConfig struct {
	Address         string        `yaml:"address"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

type LogConfig struct {
	Level string `yaml:"level"`
}

type AgentConfig struct {
	BaseURL string        `yaml:"base_url"`
	Timeout time.Duration `yaml:"timeout"`
}

type CertificateConfig struct {
	PublicCAPath string `yaml:"public_ca_path"`
}

type IngestionConfig struct {
	MaxRequestBytes int64 `yaml:"max_request_bytes"`
	MaxBodyBytes    int64 `yaml:"max_body_bytes"`
}
type RealtimeConfig struct {
	ClientQueueSize int           `yaml:"client_queue_size"`
	PingInterval    time.Duration `yaml:"ping_interval"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
}

type StorageConfig struct {
	DatabasePath string `yaml:"database_path"`
	BodyPath     string `yaml:"body_path"`
}

func Defaults() Config {
	return Config{
		Server: ServerConfig{
			Address:         defaultAddress,
			ReadTimeout:     defaultReadTimeout,
			WriteTimeout:    defaultWriteTimeout,
			IdleTimeout:     defaultIdleTimeout,
			ShutdownTimeout: defaultShutdownTimeout,
		},
		Agent: AgentConfig{
			BaseURL: "http://127.0.0.1:9080",
			Timeout: 30 * time.Second,
		},
		Certificate: CertificateConfig{PublicCAPath: "/run/netscope-ca/mitmproxy-ca-cert.pem"},
		Ingestion: IngestionConfig{
			MaxRequestBytes: 6 * 1024 * 1024,
			MaxBodyBytes:    2 * 1024 * 1024,
		},
		Realtime: RealtimeConfig{
			ClientQueueSize: 64,
			PingInterval:    20 * time.Second,
			WriteTimeout:    5 * time.Second,
		},
		Storage: StorageConfig{DatabasePath: "./data/netscope.db", BodyPath: "./data/bodies"},
		Log:     LogConfig{Level: "info"},
	}
}

// Load applies defaults, then an optional YAML file, then NETSCOPE_* environment variables.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path != "" {
		if err := loadYAML(path, &cfg); err != nil {
			return Config{}, err
		}
	}
	if err := applyEnvironment(&cfg, os.LookupEnv); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate configuration: %w", err)
	}
	return cfg, nil
}

func loadYAML(path string, cfg *Config) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %q: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return fmt.Errorf("decode %q: multiple YAML documents are not supported", path)
	} else if !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %q: %w", path, err)
	}
	return nil
}

type environmentLookup func(string) (string, bool)

func applyEnvironment(cfg *Config, lookup environmentLookup) error {
	if value, ok := lookup("NETSCOPE_SERVER_ADDRESS"); ok {
		cfg.Server.Address = value
	}
	if value, ok := lookup("NETSCOPE_LOG_LEVEL"); ok {
		cfg.Log.Level = value
	}
	if value, ok := lookup("NETSCOPE_AGENT_BASE_URL"); ok {
		cfg.Agent.BaseURL = value
	}
	if value, ok := lookup("NETSCOPE_PUBLIC_CA_PATH"); ok {
		cfg.Certificate.PublicCAPath = value
	}
	if value, ok := lookup("NETSCOPE_DATABASE_PATH"); ok {
		cfg.Storage.DatabasePath = value
	}
	if value, ok := lookup("NETSCOPE_BODY_PATH"); ok {
		cfg.Storage.BodyPath = value
	}
	if value, ok := lookup("NETSCOPE_WS_CLIENT_QUEUE_SIZE"); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("parse NETSCOPE_WS_CLIENT_QUEUE_SIZE: %w", err)
		}
		cfg.Realtime.ClientQueueSize = parsed
	}
	integers := []struct {
		name   string
		target *int64
	}{
		{"NETSCOPE_INGESTION_MAX_REQUEST_BYTES", &cfg.Ingestion.MaxRequestBytes},
		{"NETSCOPE_INGESTION_MAX_BODY_BYTES", &cfg.Ingestion.MaxBodyBytes},
	}
	for _, item := range integers {
		value, ok := lookup(item.name)
		if !ok {
			continue
		}
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("parse %s: %w", item.name, err)
		}
		*item.target = parsed
	}
	durations := []struct {
		name   string
		target *time.Duration
	}{
		{"NETSCOPE_SERVER_READ_TIMEOUT", &cfg.Server.ReadTimeout},
		{"NETSCOPE_SERVER_WRITE_TIMEOUT", &cfg.Server.WriteTimeout},
		{"NETSCOPE_SERVER_IDLE_TIMEOUT", &cfg.Server.IdleTimeout},
		{"NETSCOPE_SERVER_SHUTDOWN_TIMEOUT", &cfg.Server.ShutdownTimeout},
		{"NETSCOPE_AGENT_TIMEOUT", &cfg.Agent.Timeout},
		{"NETSCOPE_WS_PING_INTERVAL", &cfg.Realtime.PingInterval},
		{"NETSCOPE_WS_WRITE_TIMEOUT", &cfg.Realtime.WriteTimeout},
	}
	for _, item := range durations {
		value, ok := lookup(item.name)
		if !ok {
			continue
		}
		duration, err := time.ParseDuration(value)
		if err != nil {
			return fmt.Errorf("parse %s: %w", item.name, err)
		}
		*item.target = duration
	}
	return nil
}

func (cfg Config) Validate() error {
	if strings.TrimSpace(cfg.Server.Address) == "" {
		return errors.New("server.address is required")
	}
	if _, _, err := net.SplitHostPort(cfg.Server.Address); err != nil {
		return fmt.Errorf("server.address must be host:port: %w", err)
	}
	for name, value := range map[string]time.Duration{
		"server.read_timeout":     cfg.Server.ReadTimeout,
		"server.write_timeout":    cfg.Server.WriteTimeout,
		"server.idle_timeout":     cfg.Server.IdleTimeout,
		"server.shutdown_timeout": cfg.Server.ShutdownTimeout,
	} {
		if value <= 0 {
			return fmt.Errorf("%s must be greater than zero", name)
		}
	}
	switch strings.ToLower(cfg.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log.level must be one of debug, info, warn, error")
	}
	agentURL, err := url.Parse(cfg.Agent.BaseURL)
	if err != nil || (agentURL.Scheme != "http" && agentURL.Scheme != "https") || agentURL.Host == "" {
		return errors.New("agent.base_url must be an absolute http or https URL")
	}
	if agentURL.User != nil || agentURL.RawQuery != "" || agentURL.Fragment != "" {
		return errors.New("agent.base_url must not include credentials, query, or fragment")
	}
	agentHost := agentURL.Hostname()
	agentAddress := net.ParseIP(agentHost)
	if !strings.EqualFold(agentHost, "localhost") && (agentAddress == nil || !agentAddress.IsLoopback()) {
		return errors.New("agent.base_url must use a loopback host")
	}
	if cfg.Agent.Timeout <= 0 {
		return errors.New("agent.timeout must be greater than zero")
	}
	if strings.TrimSpace(cfg.Certificate.PublicCAPath) == "" {
		return errors.New("certificate.public_ca_path is required")
	}
	if cfg.Ingestion.MaxBodyBytes <= 0 {
		return errors.New("ingestion.max_body_bytes must be greater than zero")
	}
	if cfg.Ingestion.MaxRequestBytes < cfg.Ingestion.MaxBodyBytes*3 {
		return errors.New("ingestion.max_request_bytes must be at least three times max_body_bytes")
	}
	if cfg.Realtime.ClientQueueSize < 1 {
		return errors.New("realtime.client_queue_size must be greater than zero")
	}
	if cfg.Realtime.PingInterval <= 0 || cfg.Realtime.WriteTimeout <= 0 {
		return errors.New("realtime ping_interval and write_timeout must be greater than zero")
	}
	if strings.TrimSpace(cfg.Storage.DatabasePath) == "" || strings.TrimSpace(cfg.Storage.BodyPath) == "" {
		return errors.New("storage.database_path and storage.body_path are required")
	}
	return nil
}
