---
type: spec
key: SPEC-027
title: CLI --remote http(s):// HTTP client transport
project: shipyard
issues:
  - ISSUE-043
release: v0.6.0
status: approved
author: carlos
---

# SPEC-027: CLI `--remote http(s)://` HTTP client transport

## 1. Contexto

`SPEC-024`/`025`/`026` implementaron `sy server` HTTP/JSON y `--remote ssh://` ya funciona como proxy de operador. Este SPEC agrega el transporte **HTTP(S)** a la CLI: los comandos locales existentes deben poder ejecutarse contra un workspace servidor remoto (`--remote https://host[:port][/prefix]`, `SY_REMOTE`, o `config.yaml`) sin abrir ni migrar SQLite local y manteniendo envelope JSON, errores y exit codes estables.

Decisiones:

- Sin auth real/TLS en este SPEC: el cliente envía actor (`X-Shipyard-User`) y el server lo honra solo con `--insecure-actor`; `NoAuth` default sigue usando su actor configurado. TLS lo termina proxy/túnel.
- Sin offline/sync/caché local de datos.
- `--remote ssh://` se conserva intacto.
- Se agrega un endpoint de soporte al API: `GET /api/v1/objects/{key}?version=N` (`Detail[Object]`) para el método genérico `GetObject` que usa la CLI (p. ej. `--version` en knowledge/goal/testcase/spec).

## 2. Alcance (In Scope)

1. **Workspace/remote target (`internal/core/workspace.go` + tests)**
   - Extender `RemoteTarget`/`ParseRemoteTarget` para aceptar `ssh://`, `http://` y `https://`:
     - `ssh://` mantiene exactamente el comportamiento/validaciones actuales y `String()` canónico.
     - `http(s)://[host][:port][/prefix]`: sin credenciales en URL, sin query/fragment, sin caracteres de control; `http://` permitido solo para hosts loopback (`localhost`, `127.0.0.1`); `https://` para cualquier host; puerto validado; path opcional (base prefix) normalizado.
   - `InitRemoteWorkspace`/`sy init --remote https://...` escriben solo `.shipyard/config.yaml` (sin DB local); precedencia `--remote > SY_REMOTE > config.yaml` sin cambios.
2. **API support endpoint (`internal/api`)**
   - `GET /api/v1/objects/{key}?version=N` → `Response[Detail[Object]]` (usa `GetObject`, ETag de versión, 404/400/headers consistentes); registrar ruta en `server.go`; test en API.
3. **Interfaz de aplicación CLI (`internal/cli/application.go`, `root.go`, `flags.go`, `knowledge.go`, `qa.go`)**
   - Definir `application` (consumer-side) con todos los métodos de `core.App` usados por la CLI; `var _ application = (*core.App)(nil)`.
   - `runtime.app` pasa a `application`; `rt.application()` devuelve `application`; helpers `ListFlags.ToFilter`, `newKnowledgeListFilter`, `newQAListFilter`, `newTestrunFilter` aceptan `application`.
   - `prepare()`:
     - si remote está vacío → flujo local actual.
     - si `ssh://` → `runRemote` actual sin cambios.
     - si `http(s)://` → resuelve actor (`core.ResolveUser`), construye `remotehttp.Client` y lo asigna a `rt.app`; **no** abre/migra SQLite ni crea `rt.store`.
   - Backups sobre HTTP: `sy backup` falla con error claro (no hay endpoint de backup); `sy init` sigue local (`localCommand`).
4. **Cliente HTTP (`internal/remotehttp/client.go`)**
   - `New(target core.RemoteTarget, actor string) (*Client, error)` con `*http.Client` timeout 30s, `Accept: application/json`, `Content-Type: application/json` en cuerpos, base path prefix del target y `X-Shipyard-User: <actor>` si actor no vacío.
   - Helper `do(ctx, method, path, query, body, out)`:
     - resuelve URL base+prefix, codifica query, envía JSON (si body no nil), lee envelope `wire.Response[T]`, decodifica `data` en `out`, y mapea errores HTTP/envelope a errores de dominio (`INVALID_INPUT`→`core.ErrInvalidInput`, `NOT_FOUND`→`core.ErrNotFound`, `CONFLICT`→`core.ErrConflict`, `LOCKED`→`core.ErrLocked`, resto error interno legible) para que `cli.ExitCode` conserve 2/3/4/5.
   - Implementa toda la interfaz `application` mapeando a los endpoints de SPEC-024 desplegados:
     - **Work**: `Create*/Get*/List*` projects/issues/specs/tasks/sprints; `UpdateObject` despacha por prefijo de key (`PROJ`, `ISSUE`, `SPEC`, `TASK`, `SPRINT`, `TESTCASE`, `TESTSUITE`, `WIKI`, `SKILL`, `PROFILE`, `MEMORY`, `GOAL`) al `PATCH` tipado correspondiente enviando solo campos no-nil + `If-Match` desde `ExpectedVersion`; `UpdateTestcase` usa `PATCH /testcases/{key}`; `Claim/ReleaseTask`; `ListObjects` para `issue`→`/issues` y `spec`→`/specs`; `ListTasks` (`task_type`); `ListProjects`/`ListSprints` desempaquetan `Page.items` (`limit=500&sort=key` para compatibilidad CLI).
     - **Views/transversal**: `Board`, `Search`, `Log`, `ReviewQueue`, `Expand`, `Link`, `Unlink`, `GetObject` → `/objects/{key}?version=`.
     - **QA/Knowledge/Enrichment/Report**: `testcases`, `testsuites` (+cases), `testruns` (+results/complete `{aborted}`), `wiki/skills/profiles` (+skills/bundle)/`memories`, `goals`, `tags` (global/objeto), `comments` (objeto/top-level), `BuildReport`.
   - **Caché de referencias por ID**: `GetProject`/`GetSprint`/`GetTestsuite`/`GetTestsuite` guardan `id → key/ref`; al serializar `ListFilter.ProjectID/SprintID`, `TestrunFilter.SprintOID/SuiteOID` se traducen al query param `project`/`sprint`/`suite` (la API resuelve key/slug, no UUID). Si no hay caché, intentar resolver vía llamada previa o devolver `INVALID_INPUT` claro.
   - Serialización de `ListFilter` a query: `status`, `namespace`, `release`, `assignee`, `project`, `sprint`, `tag`, `scope`, `mode`, `type`, `limit`, `offset`, `sort`, `desc`; `task_type` aparte; valores omitidos si nil.
   - Respuestas de creación normalizadas al tipo esperado por `application` (p. ej. `CreateProject` desempaqueta `Detail[Project].item`; `CreateTestrun` devuelve `Testrun` directo; `CreateProfile` devuelve `ProfileDetail`).
5. **Tests**
   - `internal/core/workspace_test.go`: parseo http/https (loopback http permitido, http no-loopback rechazado, https ok, path prefix, credenciales/query/fragment/control chars rechazados, `String()` canónico, init remote config-only).
   - `internal/api/server_test.go` o test nuevo: `GET /api/v1/objects/{key}?version=` devuelve `Detail[Object]` y 404/400.
   - `internal/remotehttp/client_test.go` o `internal/cli/remote_http_test.go`:
     - CLI `sy --remote <httptest URL> project/issue/spec/task/sprint` CRUD + list filters + `--version` + `--json` y salida humana; errores exit codes 2/3/4 (si se puede forzar conflicto con `--if-version`).
     - CLI QA/knowledge/enrichment/report básicos contra API en memoria.
     - `sy init --remote https://...` escribe config sin DB; `prepare` no abre SQLite local.
     - `--remote ssh` sigue funcionando (tests existentes verdes).
     - `sy backup --remote http...` devuelve error claro.
   - Suite race completa.

## 3. Fuera de alcance (Out of Scope)

- Auth real (OIDC/Bearer/TLS), TLS termination, OpenAPI, SSE, offline/sync/cache local del workspace.
- Endpoints admin/backup HTTP.
- Cambios de contrato de datos o core/store/sqlc (salvo workspace remote parsing; si aparece blocker, reportar).
- Modificar el protocolo `ssh://` (solo mantener compatibilidad).

## 4. Archivos permitidos

- `internal/core/workspace.go`
- `internal/core/workspace_test.go`
- `internal/cli/application.go` (nuevo)
- `internal/cli/root.go`
- `internal/cli/flags.go`
- `internal/cli/knowledge.go`
- `internal/cli/qa.go`
- `internal/cli/remote.go` (solo si hace falta separar despacho; opcional)
- `internal/remotehttp/client.go` (nuevo)
- `internal/remotehttp/client_test.go` (nuevo)
- `internal/cli/remote_http_test.go` (nuevo)
- `internal/api/server.go`
- `internal/api/handlers_objects.go`
- `internal/api/server_test.go`
- `README.md` (documentar `--remote http(s)://` si se agrega sección)

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa cubriendo parseo remote, API object detail y CLI HTTP remote (Work + QA/knowledge/enrichment/report) con exit codes/envelope.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
- [ ] Tests existentes de `--remote ssh://` y CLI local verdes sin regresiones.
- [ ] `sy init --remote https://...` crea solo config; `sy --remote http(s)://` no abre SQLite local y propaga actor vía `X-Shipyard-User`.
