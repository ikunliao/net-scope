package contract_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"github.com/ikunliao/net-scope/backend/internal/server"
)

type apiSpec struct {
	OpenAPI    string                    `yaml:"openapi"`
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas   map[string]any `yaml:"schemas"`
		Responses map[string]any `yaml:"responses"`
	} `yaml:"components"`
}

var methods = map[string]struct{}{"get": {}, "post": {}, "put": {}, "patch": {}, "delete": {}, "options": {}, "head": {}, "trace": {}}

var implementedRoutes = []struct{ method, path, operationID string }{
	{"get", "/healthz", "getProcessHealth"},
	{"get", "/devices", "listDevices"},
	{"post", "/devices/{mac}/capture", "enableDeviceCapture"},
	{"delete", "/devices/{mac}/capture", "disableDeviceCapture"},
	{"post", "/internal/v1/flows", "ingestFlowEvent"},
	{"get", "/flows", "listFlows"},
	{"get", "/flows/{id}", "getFlow"},
	{"delete", "/flows/{id}", "deleteFlow"},
	{"get", "/certificates", "listCertificates"},
	{"get", "/certificates/ca", "downloadCaCertificate"},
	{"get", "/ws", "connectRealtimeEvents"},
}

func TestOpenAPIIsTheSingleSpecification(t *testing.T) {
	_, root := loadSpec(t)
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "dist", "coverage":
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var header struct {
			OpenAPI string `yaml:"openapi"`
		}
		if yaml.Unmarshal(data, &header) == nil && header.OpenAPI != "" {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan repository: %v", err)
	}
	sort.Strings(found)
	if want := []string{"docs/api/openapi.yaml"}; !reflect.DeepEqual(found, want) {
		t.Fatalf("OpenAPI must have exactly one source, got %v", found)
	}
}

func TestImplementedRoutesAreDocumented(t *testing.T) {
	spec, _ := loadSpec(t)
	if spec.OpenAPI != "3.1.0" {
		t.Fatalf("expected OpenAPI 3.1.0, got %q", spec.OpenAPI)
	}
	for _, route := range implementedRoutes {
		item, ok := spec.Paths[route.path]
		if !ok {
			t.Errorf("%s %s is absent from OpenAPI", strings.ToUpper(route.method), route.path)
			continue
		}
		op, ok := item[route.method].(map[string]any)
		if !ok {
			t.Errorf("%s %s has no OpenAPI operation", strings.ToUpper(route.method), route.path)
			continue
		}
		if got, _ := op["operationId"].(string); got != route.operationID {
			t.Errorf("%s %s operationId = %q, want %q", strings.ToUpper(route.method), route.path, got, route.operationID)
		}
	}
	assertRootServer(t, spec, "/healthz")
	assertRootServer(t, spec, "/internal/v1/flows")
}

func TestEveryRegisteredRouteIsDocumented(t *testing.T) {
	router, ok := newRouter().(chi.Routes)
	if !ok {
		t.Fatal("server router does not expose registered Chi routes")
	}
	spec, _ := loadSpec(t)
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		method = strings.ToLower(method)
		if _, ok := methods[method]; !ok {
			return nil
		}
		specPath := strings.TrimPrefix(route, "/api/v1")
		if route == "/api/v1" {
			specPath = "/"
		}
		item, exists := spec.Paths[specPath]
		if !exists {
			t.Errorf("registered route %s %s is absent from OpenAPI", strings.ToUpper(method), route)
			return nil
		}
		if _, exists := item[method].(map[string]any); !exists {
			t.Errorf("registered route %s %s has no OpenAPI operation", strings.ToUpper(method), route)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk registered routes: %v", err)
	}
}

func TestOperationIDsAreUnique(t *testing.T) {
	spec, _ := loadSpec(t)
	seen := map[string]string{}
	for path, item := range spec.Paths {
		for method, raw := range item {
			if _, ok := methods[strings.ToLower(method)]; !ok {
				continue
			}
			op, ok := raw.(map[string]any)
			if !ok {
				t.Errorf("%s %s is not an operation", strings.ToUpper(method), path)
				continue
			}
			id, _ := op["operationId"].(string)
			location := strings.ToUpper(method) + " " + path
			if id == "" {
				t.Errorf("%s has no operationId", location)
				continue
			}
			if previous, duplicate := seen[id]; duplicate {
				t.Errorf("operationId %q is duplicated by %s and %s", id, previous, location)
			}
			seen[id] = location
		}
	}
}

func TestHealthRouteMatchesContract(t *testing.T) {
	recorder := httptest.NewRecorder()
	newRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /healthz returned %d", recorder.Code)
	}
	var body struct {
		Status    string    `json:"status"`
		Service   string    `json:"service"`
		CheckedAt time.Time `json:"checkedAt"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body.Status != "ok" || body.Service != "netscope-backend" || body.CheckedAt.IsZero() {
		t.Fatalf("unexpected health response: %#v", body)
	}
	if body.CheckedAt.Location() != time.UTC {
		t.Fatalf("checkedAt must be UTC, got %s", body.CheckedAt.Location())
	}
}

func TestUnimplementedOperationsCannotReportSuccess(t *testing.T) {
	router := newRouter()
	tests := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/flows/019b2ce1-0000-7000-8000-000000000001/replay"},
		{http.MethodPost, "/api/v1/replay"},
		{http.MethodGet, "/api/v1/system/stats"},
	}
	for _, test := range tests {
		t.Run(test.method+"_"+test.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil))
			if recorder.Code >= 200 && recorder.Code < 400 {
				t.Fatalf("unimplemented route returned false success %d", recorder.Code)
			}
		})
	}
}

func TestGoBoundaryJSONFieldsExistInOpenAPI(t *testing.T) {
	spec, root := loadSpec(t)
	properties := map[string]struct{}{}
	for _, schema := range spec.Components.Schemas {
		collectProperties(schema, properties)
	}
	for _, response := range spec.Components.Responses {
		collectProperties(response, properties)
	}
	files := []string{"backend/internal/api/dto/device.go", "backend/internal/api/dto/certificate.go", "backend/internal/api/response/problem.go", "backend/internal/flow/model.go", "backend/internal/ingestion/model.go", "backend/internal/websocket/event.go"}
	for _, relative := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, filepath.FromSlash(relative)), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", relative, err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			field, ok := node.(*ast.Field)
			if !ok || field.Tag == nil {
				return true
			}
			literal, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				t.Errorf("decode tag in %s: %v", relative, err)
				return true
			}
			name := strings.Split(reflect.StructTag(literal).Get("json"), ",")[0]
			if name != "" && name != "-" {
				if _, ok := properties[name]; !ok {
					t.Errorf("Go boundary field %q in %s is absent from OpenAPI", name, relative)
				}
			}
			return true
		})
	}
}

func TestRequiredFieldsAreDeclaredProperties(t *testing.T) {
	spec, _ := loadSpec(t)
	for name, schema := range spec.Components.Schemas {
		validateRequired(t, name, schema)
	}
}

func newRouter() http.Handler {
	return server.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, nil, nil)
}

func loadSpec(t *testing.T) (apiSpec, string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate test source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	data, err := os.ReadFile(filepath.Join(root, "docs", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var spec apiSpec
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	return spec, root
}

func assertRootServer(t *testing.T, spec apiSpec, path string) {
	t.Helper()
	servers, ok := spec.Paths[path]["servers"].([]any)
	if !ok || len(servers) != 1 {
		t.Fatalf("%s must define one server override", path)
	}
	server, ok := servers[0].(map[string]any)
	if !ok || server["url"] != "/" {
		t.Fatalf("%s must use root server", path)
	}
}

func collectProperties(value any, names map[string]struct{}) {
	switch v := value.(type) {
	case map[string]any:
		if p, ok := v["properties"].(map[string]any); ok {
			for name, child := range p {
				names[name] = struct{}{}
				collectProperties(child, names)
			}
		}
		for key, child := range v {
			if key != "properties" {
				collectProperties(child, names)
			}
		}
	case []any:
		for _, child := range v {
			collectProperties(child, names)
		}
	}
}

func validateRequired(t *testing.T, location string, value any) {
	t.Helper()
	switch v := value.(type) {
	case map[string]any:
		required, has := v["required"].([]any)
		properties, hasProperties := v["properties"].(map[string]any)
		if has {
			if !hasProperties {
				t.Errorf("%s has required without properties", location)
			} else {
				seen := map[string]struct{}{}
				for _, raw := range required {
					name, ok := raw.(string)
					if !ok {
						t.Errorf("%s has non-string required field", location)
						continue
					}
					if _, duplicate := seen[name]; duplicate {
						t.Errorf("%s repeats required field %q", location, name)
					}
					seen[name] = struct{}{}
					if _, exists := properties[name]; !exists {
						t.Errorf("%s requires undeclared property %q", location, name)
					}
				}
			}
		}
		for key, child := range v {
			validateRequired(t, location+"."+key, child)
		}
	case []any:
		for index, child := range v {
			validateRequired(t, location+"["+strconv.Itoa(index)+"]", child)
		}
	}
}
