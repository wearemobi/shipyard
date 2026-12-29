// Package apidocs embeds the hand-written OpenAPI contract.
package apidocs

import _ "embed"

// YAML is the OpenAPI 3.1 document for ShipYard HTTP API v1.
//
//go:embed openapi.yaml
var YAML []byte
