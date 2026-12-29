package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"

	apidocs "github.com/wearemobi/shipyard/docs/api"
)

func loadEmbeddedOpenAPI() ([]byte, []byte, error) {
	rawYAML := append([]byte(nil), apidocs.YAML...)
	jsonBytes, err := parseOpenAPISpec(rawYAML)
	if err != nil {
		return nil, nil, err
	}
	return rawYAML, jsonBytes, nil
}

func parseOpenAPISpec(rawYAML []byte) ([]byte, error) {
	var document any
	if err := yaml.Unmarshal(rawYAML, &document); err != nil {
		return nil, fmt.Errorf("parse embedded openapi.yaml: %w", err)
	}
	root, ok := document.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parse embedded openapi.yaml: root must be an object")
	}
	version, _ := root["openapi"].(string)
	if !strings.HasPrefix(version, "3.1.") {
		return nil, fmt.Errorf("parse embedded openapi.yaml: unsupported openapi version %q", version)
	}
	normalized, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("encode embedded openapi.json: %w", err)
	}
	return normalized, nil
}

func (s *Server) handleOpenAPIYAML(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(s.openapiYAML); err != nil {
		log.Printf("api write openapi.yaml: %v", err)
	}
}

func (s *Server) handleOpenAPIJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(s.openapiJSON); err != nil {
		log.Printf("api write openapi.json: %v", err)
	}
}
