package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

type openAPIDocument struct {
	OpenAPI string `yaml:"openapi" json:"openapi"`
	Info    struct {
		Title   string `yaml:"title" json:"title"`
		Version string `yaml:"version" json:"version"`
	} `yaml:"info" json:"info"`
	Paths map[string]map[string]any `yaml:"paths" json:"paths"`
}

func newOpenAPITestServer(t *testing.T) *Server {
	t.Helper()

	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "shipyard.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	server, err := New(store, NoAuth{})
	if err != nil {
		t.Fatalf("new api server: %v", err)
	}
	return server
}

func TestEmbeddedOpenAPIDocument(t *testing.T) {
	rawYAML, rawJSON, err := loadEmbeddedOpenAPI()
	if err != nil {
		t.Fatalf("loadEmbeddedOpenAPI() error = %v", err)
	}

	var yamlDoc openAPIDocument
	if err := yaml.Unmarshal(rawYAML, &yamlDoc); err != nil {
		t.Fatalf("unmarshal embedded YAML: %v", err)
	}
	if !strings.HasPrefix(yamlDoc.OpenAPI, "3.1.") {
		t.Fatalf("openapi = %q, want 3.1.x", yamlDoc.OpenAPI)
	}
	if yamlDoc.Info.Title != "ShipYard API" || yamlDoc.Info.Version != "v1" {
		t.Fatalf("info = %+v", yamlDoc.Info)
	}
	if len(yamlDoc.Paths) == 0 {
		t.Fatal("embedded OpenAPI has no paths")
	}

	var jsonDoc openAPIDocument
	if err := json.Unmarshal(rawJSON, &jsonDoc); err != nil {
		t.Fatalf("unmarshal embedded JSON: %v", err)
	}
	if jsonDoc.OpenAPI != yamlDoc.OpenAPI || jsonDoc.Info.Title != yamlDoc.Info.Title {
		t.Fatalf("JSON/YAML metadata mismatch: %+v vs %+v", jsonDoc.Info, yamlDoc.Info)
	}
	if len(jsonDoc.Paths) != len(yamlDoc.Paths) {
		t.Fatalf("JSON paths = %d, YAML paths = %d", len(jsonDoc.Paths), len(yamlDoc.Paths))
	}
}

func TestOpenAPIRoutesMatchServer(t *testing.T) {
	rawYAML, _, err := loadEmbeddedOpenAPI()
	if err != nil {
		t.Fatalf("loadEmbeddedOpenAPI() error = %v", err)
	}
	var doc openAPIDocument
	if err := yaml.Unmarshal(rawYAML, &doc); err != nil {
		t.Fatalf("unmarshal OpenAPI: %v", err)
	}

	documented := map[string]struct{}{}
	for path, item := range doc.Paths {
		for method := range item {
			switch method {
			case "get", "post", "patch", "delete", "put":
				documented[strings.ToUpper(method)+" "+path] = struct{}{}
			}
		}
	}

	server := newOpenAPITestServer(t)
	registered := map[string]struct{}{}
	for _, route := range server.routes {
		registered[route.method+" "+route.path] = struct{}{}
	}
	if len(registered) == 0 {
		t.Fatal("server registered no routes")
	}

	var onlyServer []string
	for route := range registered {
		if _, ok := documented[route]; !ok {
			onlyServer = append(onlyServer, route)
		}
	}
	var onlySpec []string
	for route := range documented {
		if _, ok := registered[route]; !ok {
			onlySpec = append(onlySpec, route)
		}
	}
	sort.Strings(onlyServer)
	sort.Strings(onlySpec)
	if len(onlyServer) > 0 {
		t.Fatalf("routes registered in server but missing from openapi.yaml: %v", onlyServer)
	}
	if len(onlySpec) > 0 {
		t.Fatalf("openapi.yaml operations without registered server route: %v", onlySpec)
	}
}

func TestOpenAPISpecEndpoints(t *testing.T) {
	server := newOpenAPITestServer(t)
	handler := server.Handler()

	t.Run("yaml", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.yaml", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/yaml") {
			t.Fatalf("Content-Type = %q", got)
		}
		var doc openAPIDocument
		if err := yaml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("response is not valid YAML: %v", err)
		}
		if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) == 0 {
			t.Fatalf("unexpected OpenAPI response: version=%q paths=%d", doc.OpenAPI, len(doc.Paths))
		}
	})

	t.Run("json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("Content-Type = %q", got)
		}
		var doc openAPIDocument
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("response is not valid JSON: %v", err)
		}
		if !strings.HasPrefix(doc.OpenAPI, "3.1.") || len(doc.Paths) == 0 {
			t.Fatalf("unexpected OpenAPI response: version=%q paths=%d", doc.OpenAPI, len(doc.Paths))
		}
	})
}

func TestParseOpenAPISpecRejectsInvalidDocuments(t *testing.T) {
	if _, err := parseOpenAPISpec([]byte("not: [valid")); err == nil {
		t.Fatal("expected parse error for malformed YAML")
	}
	if _, err := parseOpenAPISpec([]byte("openapi: 3.0.0\n")); err == nil {
		t.Fatal("expected error for non-3.1 OpenAPI version")
	}
	valid, err := parseOpenAPISpec([]byte("openapi: 3.1.0\ninfo:\n  title: Test\npaths: {}\n"))
	if err != nil {
		t.Fatalf("parseOpenAPISpec(valid) error = %v", err)
	}
	if !strings.Contains(string(valid), `"openapi":"3.1.0"`) {
		t.Fatalf("normalized JSON = %s", valid)
	}
}
