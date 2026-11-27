package contract_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type composeDocument struct {
	Services map[string]composeService `yaml:"services"`
	Volumes  map[string]any            `yaml:"volumes"`
}

type composeService struct {
	Platform    string             `yaml:"platform"`
	NetworkMode string             `yaml:"network_mode"`
	User        string             `yaml:"user"`
	ReadOnly    bool               `yaml:"read_only"`
	SecurityOpt []string           `yaml:"security_opt"`
	CapDrop     []string           `yaml:"cap_drop"`
	Volumes     []string           `yaml:"volumes"`
	Environment map[string]string  `yaml:"environment"`
	Healthcheck composeHealthcheck `yaml:"healthcheck"`
}

type composeHealthcheck struct {
	Test []string `yaml:"test"`
}

func TestFrontendDockerPackagingContract(t *testing.T) {
	root := repositoryRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "deploy", "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read Compose file: %v", err)
	}
	var document composeDocument
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse Compose file: %v", err)
	}

	frontend, exists := document.Services["frontend"]
	if !exists {
		t.Fatal("Compose must define the frontend service")
	}
	if frontend.Platform != "linux/amd64" {
		t.Errorf("frontend platform = %q, want linux/amd64", frontend.Platform)
	}
	if frontend.NetworkMode != "host" {
		t.Errorf("frontend network_mode = %q, want host", frontend.NetworkMode)
	}
	if frontend.User == "" || frontend.User == "0" || frontend.User == "0:0" || strings.Contains(strings.ToLower(frontend.User), "root") {
		t.Errorf("frontend must use an explicit non-root user, got %q", frontend.User)
	}
	if !frontend.ReadOnly {
		t.Error("frontend root filesystem must be read-only")
	}
	if !slices.Contains(frontend.SecurityOpt, "no-new-privileges:true") || !slices.Contains(frontend.CapDrop, "ALL") {
		t.Errorf("frontend runtime hardening is incomplete: security_opt=%v cap_drop=%v", frontend.SecurityOpt, frontend.CapDrop)
	}
	if got := strings.Join(frontend.Healthcheck.Test, " " ); !strings.Contains(got, "http://127.0.0.1:8088/healthz") {
		t.Errorf("frontend healthcheck = %v, want port 8088 /healthz", frontend.Healthcheck.Test)
	}

	backend := document.Services["backend"]
	if backend.Environment["NETSCOPE_SERVER_ADDRESS"] != "127.0.0.1:9000" {
		t.Errorf("backend must be loopback-only behind the frontend proxy, got %q", backend.Environment["NETSCOPE_SERVER_ADDRESS"])
	}

	dockerfile, err := os.ReadFile(filepath.Join(root, "frontend", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Frontend Dockerfile: %v", err)
	}
	for _, required := range []string{"npm ci", "npm run build", "nginxinc/nginx-unprivileged", "USER 101:101", "EXPOSE 8088"} {
		if !strings.Contains(string(dockerfile), required) {
			t.Errorf("Frontend Dockerfile is missing %q", required)
		}
	}

	nginxConfig, err := os.ReadFile(filepath.Join(root, "frontend", "nginx.conf"))
	if err != nil {
		t.Fatalf("read Frontend nginx.conf: %v", err)
	}
	for _, required := range []string{"listen 8088", "proxy_pass http://127.0.0.1:9000", "proxy_set_header Upgrade $http_upgrade", "proxy_set_header Host $http_host", "try_files $uri $uri/ /index.html"} {
		if !strings.Contains(string(nginxConfig), required) {
			t.Errorf("Frontend nginx.conf is missing %q", required)
		}
	}
}

func TestBackendDockerPackagingContract(t *testing.T) {
	root := repositoryRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "deploy", "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read Compose file: %v", err)
	}
	var document composeDocument
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse Compose file: %v", err)
	}

	backend, exists := document.Services["backend"]
	if !exists {
		t.Fatal("Compose must define the backend service")
	}
	if backend.Platform != "linux/amd64" {
		t.Errorf("backend platform = %q, want linux/amd64", backend.Platform)
	}
	if backend.NetworkMode != "host" {
		t.Errorf("backend network_mode = %q, want host", backend.NetworkMode)
	}
	if backend.User == "" || backend.User == "0" || backend.User == "0:0" || strings.Contains(strings.ToLower(backend.User), "root") {
		t.Errorf("backend must use an explicit non-root user, got %q", backend.User)
	}
	if !backend.ReadOnly {
		t.Error("backend root filesystem must be read-only")
	}
	if !slices.Contains(backend.SecurityOpt, "no-new-privileges:true") {
		t.Errorf("backend security_opt = %v, missing no-new-privileges:true", backend.SecurityOpt)
	}
	if !slices.Contains(backend.CapDrop, "ALL") {
		t.Errorf("backend cap_drop = %v, missing ALL", backend.CapDrop)
	}
	if !slices.Contains(backend.Volumes, "netscope-backend-data:/data") {
		t.Errorf("backend volumes = %v, missing writable /data volume", backend.Volumes)
	}
	if !slices.Contains(backend.Volumes, "netscope-ca:/run/netscope-ca:ro") {
		t.Errorf("backend volumes = %v, missing read-only CA volume", backend.Volumes)
	}
	if got := strings.Join(backend.Healthcheck.Test, " "); !strings.Contains(got, "http://127.0.0.1:9000/healthz") {
		t.Errorf("backend healthcheck = %v, want /healthz", backend.Healthcheck.Test)
	}
	if _, exists := document.Volumes["netscope-backend-data"]; !exists {
		t.Error("Compose must declare netscope-backend-data")
	}
	if _, exists := document.Volumes["netscope-ca"]; !exists {
		t.Error("Compose must preserve netscope-ca")
	}

	mitm, exists := document.Services["mitmproxy"]
	if !exists {
		t.Fatal("Compose must preserve the mitmproxy service")
	}
	if mitm.NetworkMode != "host" {
		t.Errorf("mitmproxy network_mode = %q, want host", mitm.NetworkMode)
	}
	if mitm.Environment["NETSCOPE_TRANSPORT_ENABLED"] != "true" {
		t.Error("mitm transport must be enabled for Backend ingestion")
	}
	if mitm.Environment["NETSCOPE_TRANSPORT_URL"] != "http://127.0.0.1:9000/internal/v1/flows" {
		t.Errorf("unexpected mitm transport URL %q", mitm.Environment["NETSCOPE_TRANSPORT_URL"])
	}
}

func TestBackendDockerfileUsesNonRootRuntime(t *testing.T) {
	root := repositoryRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "backend", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Backend Dockerfile: %v", err)
	}
	contents := string(data)
	for _, required := range []string{
		"CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH",
		"USER 10001:10001",
		"VOLUME [\"/data\"]",
		"http://127.0.0.1:9000/healthz",
	} {
		if !strings.Contains(contents, required) {
			t.Errorf("Backend Dockerfile is missing %q", required)
		}
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate deployment contract test")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", ".."))
}
