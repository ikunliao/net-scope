package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Server.Address != "0.0.0.0:9000" {
		t.Fatalf("Address = %q", cfg.Server.Address)
	}
	if cfg.Server.ShutdownTimeout != 10*time.Second {
		t.Fatalf("ShutdownTimeout = %s", cfg.Server.ShutdownTimeout)
	}
	if cfg.Log.Level != "info" {
		t.Fatalf("Log.Level = %q", cfg.Log.Level)
	}
	if cfg.Agent.BaseURL != "http://127.0.0.1:9080" || cfg.Agent.Timeout != 30*time.Second {
		t.Fatalf("Agent = %#v", cfg.Agent)
	}
	if cfg.Certificate.PublicCAPath != "/run/netscope-ca/mitmproxy-ca-cert.pem" {
		t.Fatalf("Certificate = %#v", cfg.Certificate)
	}
	if cfg.Ingestion.MaxRequestBytes != 6*1024*1024 || cfg.Ingestion.MaxBodyBytes != 2*1024*1024 {
		t.Fatalf("Ingestion = %#v", cfg.Ingestion)
	}
	if cfg.Storage.DatabasePath != "./data/netscope.db" || cfg.Storage.BodyPath != "./data/bodies" {
		t.Fatalf("Storage = %#v", cfg.Storage)
	}
}

func TestLoadEnvironmentOverridesYAML(t *testing.T) {
	path := writeConfig(t, `
server:
  address: 127.0.0.1:9100
  read_timeout: 4s
log:
  level: warn
`)
	t.Setenv("NETSCOPE_SERVER_ADDRESS", "127.0.0.1:9200")
	t.Setenv("NETSCOPE_SERVER_READ_TIMEOUT", "7s")
	t.Setenv("NETSCOPE_LOG_LEVEL", "debug")
	t.Setenv("NETSCOPE_AGENT_BASE_URL", "http://127.0.0.1:9081")
	t.Setenv("NETSCOPE_AGENT_TIMEOUT", "3s")
	t.Setenv("NETSCOPE_PUBLIC_CA_PATH", "./test-ca.pem")
	t.Setenv("NETSCOPE_INGESTION_MAX_REQUEST_BYTES", "12000")
	t.Setenv("NETSCOPE_INGESTION_MAX_BODY_BYTES", "4000")
	t.Setenv("NETSCOPE_DATABASE_PATH", "./custom/netscope.db")
	t.Setenv("NETSCOPE_BODY_PATH", "./custom/bodies")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Server.Address != "127.0.0.1:9200" {
		t.Fatalf("Address = %q", cfg.Server.Address)
	}
	if cfg.Server.ReadTimeout != 7*time.Second {
		t.Fatalf("ReadTimeout = %s", cfg.Server.ReadTimeout)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("Log.Level = %q", cfg.Log.Level)
	}
	if cfg.Agent.BaseURL != "http://127.0.0.1:9081" || cfg.Agent.Timeout != 3*time.Second {
		t.Fatalf("Agent = %#v", cfg.Agent)
	}
	if cfg.Certificate.PublicCAPath != "./test-ca.pem" {
		t.Fatalf("Certificate = %#v", cfg.Certificate)
	}
	if cfg.Ingestion.MaxRequestBytes != 12000 || cfg.Ingestion.MaxBodyBytes != 4000 {
		t.Fatalf("Ingestion = %#v", cfg.Ingestion)
	}
	if cfg.Storage.DatabasePath != "./custom/netscope.db" || cfg.Storage.BodyPath != "./custom/bodies" {
		t.Fatalf("Storage = %#v", cfg.Storage)
	}
}

func TestLoadRejectsUnknownYAMLField(t *testing.T) {
	path := writeConfig(t, "server:\n  unexpected: true\n")
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want unknown field error")
	}
}

func TestLoadRejectsInvalidEnvironmentDuration(t *testing.T) {
	t.Setenv("NETSCOPE_SERVER_IDLE_TIMEOUT", "eventually")
	if _, err := Load(""); err == nil {
		t.Fatal("Load() error = nil, want duration error")
	}
}

func TestValidateRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"address", func(cfg *Config) { cfg.Server.Address = "missing-port" }},
		{"timeout", func(cfg *Config) { cfg.Server.ReadTimeout = 0 }},
		{"log level", func(cfg *Config) { cfg.Log.Level = "verbose" }},
		{"agent URL", func(cfg *Config) { cfg.Agent.BaseURL = "unix:///tmp/agent.sock" }},
		{"agent timeout", func(cfg *Config) { cfg.Agent.Timeout = 0 }},
		{"public CA path", func(cfg *Config) { cfg.Certificate.PublicCAPath = "" }},
		{"ingestion body", func(cfg *Config) { cfg.Ingestion.MaxBodyBytes = 0 }},
		{"ingestion request", func(cfg *Config) { cfg.Ingestion.MaxRequestBytes = cfg.Ingestion.MaxBodyBytes*3 - 1 }},
		{"storage database", func(cfg *Config) { cfg.Storage.DatabasePath = "" }},
		{"storage Body", func(cfg *Config) { cfg.Storage.BodyPath = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Defaults()
			test.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("Validate() error = nil")
			}
		})
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}
