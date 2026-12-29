---
type: spec
key: SPEC-028
title: OpenAPI 3.1 contract and embedded spec endpoints
project: shipyard
issues:
  - ISSUE-044
release: v0.7.0
status: approved
author: carlos
---

# SPEC-028: OpenAPI 3.1 contract and embedded spec endpoints

## 1. Contexto

La API HTTP v1 (`SPEC-024`..`SPEC-027`) está implementada y con contrato congelado en los SPECs, pero no existe un artefacto machine-readable que agentes, SDKs y la futura UI puedan consumir. Este SPEC agrega:

- Un archivo **OpenAPI 3.1 escrito a mano** como fuente de verdad del contrato HTTP.
- Dos endpoints embebidos en `sy server` para servir el contrato (`openapi.yaml` y `openapi.json`).
- Un test bidireccional que impide que el spec y las rutas registradas en el server se desalineen.

**Swagger UI, Redoc/Scalar, anotaciones `swaggo`, generación de SDKs y dependencias nuevas quedan fuera de esta fase** (KISS; el JSON es consumible por cualquier UI/validador después).

## 2. Alcance (In Scope)

1. **Archivo `docs/api/openapi.yaml` (nuevo, fuente de verdad)**
   - OpenAPI `3.1.0`, `info.title: ShipYard API`, `info.version: v1`, descripción breve de envelope/errores/límites/auth día 1.
   - `servers: [{url: "/"}]` (el cliente prefija host/puerto).
   - `components.securitySchemes.actorHeader` (`apiKey` en header `X-Shipyard-User`, opcional/NoAuth); seguridad documentada como opcional.
   - **Schemas** (`components.schemas`) espejo del JSON actual de `core`/`wire`:
     - `Response` envelope (`ok`, `data`, `error`), `ErrorBody`, `Page` (`items,total,limit,offset`), `Detail` (`item,content?,links?`).
     - `Object`, `Project`, `Issue`, `Task`, `Sprint`, `Testcase`, `Testsuite`, `TestsuiteDetail` (`item,cases,content?,links?`), `Wiki`, `Skill`, `Profile`, `ProfileDetail` (`item,skills,content?,links?`), `Memory`, `Goal`.
     - `Content`, `Link`, `Activity`, `Comment`, `TagUsage`, `ObjectTags`, `Testrun`, `TestrunResult`, `TestrunDetail`, `BoardView`, `ExpandedDetail`, `Report`.
     - Requests de creación y PATCH por recurso (campos, required, tipos, `null`/`""` documentado para clearable fields; `slug` inmutable; `body`/`content_type`).
     - `LinkRequest` (`link_type,dst_key`), `SuiteCaseRequest` (`case_key`), `ProfileSkillRequest` (`skill_ref`), `ObjectTagsRequest` (`names`), `CommentBodyRequest` (`body`), `TestrunResultRequest` (`case_key,status,notes`), `CompleteTestrunRequest` (`aborted`), `LinkRemoved`/`CommentDeleted`/`ProfileBundle`.
   - **Parameters reutilizables**: filtros comunes (`status,namespace,release,assignee,project,sprint,tag,limit,offset,sort,desc`), `type`, `mode`, `scope`, `task_type`, `version`, `last`, `assignee`, `q`, `sprint/suite/release/status` de testruns; header `If-Match`.
   - **Paths/methods** completos y alineados a SPEC-024..027:
     - health/info; projects; issues; specs; tasks (+ claim/release); sprints.
     - `/objects/{key}` (detail con `?version=`), `/objects/{key}/log|expand|links` (+ POST/DELETE), `/objects/{key}/comments`, `/objects/{key}/tags` (+ DELETE `{name}`).
     - `/testcases`, `/testsuites` (+ cases), `/testruns` (+ results/complete).
     - `/wiki`, `/skills`, `/profiles` (+ skills/bundle), `/memories`, `/goals`, `/tags`, `/comments/{commentKey}`.
     - `/board`, `/search`, `/log`, `/review`, `/reports`.
     - `GET /api/v1/openapi.yaml` y `GET /api/v1/openapi.json` (documentados en el propio spec).
   - **Responses**: envelopes de éxito con schemas correspondientes; errores comunes (`400 INVALID_INPUT`, `404 NOT_FOUND`, `409 CONFLICT`, `413 PAYLOAD_TOO_LARGE`, `500 INTERNAL`, `503 LOCKED`) con `ErrorBody`; `ETag` en GET/PATCH de recursos versionados; `If-Match` en PATCH; `Content-Type` JSON (y YAML/JSON para los endpoints de OpenAPI).
   - Sin ejemplos gigantes; ejemplos cortos opcionales.
2. **Embedding (`docs/api/embed.go` + `internal/api/openapi.go`)**
   - `docs/api/embed.go`: `package apidocs`, `//go:embed openapi.yaml`, `var YAML []byte`.
   - `internal/api/openapi.go` (nuevo): en `api.New`, parsear `apidocs.YAML` con `gopkg.in/yaml.v3` a `any` y serializar a JSON una sola vez; guardar `openapiYAML`/`openapiJSON` en `Server`; si el YAML embebido es inválido, `New` devuelve error (fail fast).
   - Handlers:
     - `GET /api/v1/openapi.yaml` → 200 `Content-Type: application/yaml; charset=utf-8` con los bytes YAML crudos (sin envelope).
     - `GET /api/v1/openapi.json` → 200 `Content-Type: application/json` con el JSON convertido (sin envelope).
     - No requieren actor/`Authenticator` (públicos como `/healthz`).
   - Sin dependencias nuevas (`gopkg.in/yaml.v3` ya está en `go.mod`).
3. **Inventario de rutas y test de sincronización (`internal/api/server.go` + tests)**
   - Refactorizar `registerRoutes` para registrar desde una tabla/lista de `route{method, path, handler}` guardada en `Server` (excluyendo el fallback `/`), de modo que los tests puedan inspeccionar las rutas reales.
   - `internal/api/openapi_test.go` (nuevo):
     - Parsear `docs/api/openapi.yaml` (YAML) y validar `openapi` 3.1.x, `info.title/version`, `paths` no vacío.
     - Comparar inventario server ↔ OpenAPI en ambos sentidos: cada `(method,path)` del server tiene operación en `paths` y cada operación documentada tiene handler registrado (normalizando patrones `{param}` idénticos). Deben incluirse los endpoints openapi.yaml/json.
     - `httptest`: GET openapi.yaml (200, content-type YAML, parsea, contiene `openapi: 3.1`), GET openapi.json (200, content-type JSON, parsea, `openapi` 3.1.x, mismo `paths` que YAML), sin actor configurado/header.
     - `New` falla si el YAML embebido no parsea (test unitario con helper de parseo si se separa en función `parseOpenAPISpec([]byte)`).
4. **Documentación**
   - `README.md`: actualizar rango a `SPEC-001..SPEC-028` y mencionar breve `GET /api/v1/openapi.json` como contrato API (sección Documentación o Install/Server si se agrega).

## 3. Fuera de alcance (Out of Scope)

- Swagger UI, Redoc, Scalar, HTML de documentación, CDN/assets frontend.
- `swaggo/swag` u otras anotaciones/codegen; generación de SDKs/clientes.
- Cambios de contrato/rutas/payloads existentes (el spec documenta lo implementado; si detecta drift, se corrige el spec salvo bug de contrato reportado).
- Auth real/Bearer/OIDC, TLS, SSE, web UI.
- Dependencias nuevas en `go.mod` (solo `gopkg.in/yaml.v3` existente).

## 4. Archivos permitidos

- `docs/api/openapi.yaml` (nuevo)
- `docs/api/embed.go` (nuevo)
- `internal/api/openapi.go` (nuevo)
- `internal/api/openapi_test.go` (nuevo)
- `internal/api/server.go`
- `internal/api/server_test.go`
- `internal/api/domains_test.go`
- `README.md`

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa; `openapi_test.go` valida 3.1, rutas bidireccionales server↔spec y endpoints embebidos.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
- [ ] `curl http://127.0.0.1:8080/api/v1/openapi.json` devuelve JSON OpenAPI 3.1 válido sin auth.
- [ ] Sin dependencias nuevas en `go.mod` ni Swagger UI.
