---
type: spec
key: SPEC-025
title: sy server HTTP API slice 1 (wire, work resources, transversal objects, views)
project: shipyard
issues:
  - ISSUE-003
release: v0.6.0
status: approved
author: carlos
---

# SPEC-025: `sy server` HTTP API — slice 1

## 1. Contexto

`SPEC-024` congeló el contrato HTTP API v1. Este SPEC implementa la primera rebanada vertical de `sy server` sobre `core.App` como wrapper fino:

- Paquete compartido `internal/wire` para envelope/errores (reutilizado por la CLI sin cambiar su salida).
- Servidor `net/http` con `NoAuth` + actor configurado, bind loopback, JSON estricto y `ETag`/`If-Match`.
- Recursos **Work** (`projects`, `issues`, `specs`, `tasks`, `sprints`), transversal de objetos (`log`, `expand`, `links`), vistas (`board`, `search`, `log`, `review`) y health/info.
- Capa CLI `sy server` en `internal/cli/server.go`.

QA, Knowledge, Enrichment (goals/comments/tags), Report y el cliente CLI `--remote http(s)://` se implementan en SPECs posteriores; las rutas fuera de esta rebanada devolverán `404 NOT_FOUND` hasta entonces.

## 2. Alcance (In Scope)

1. **`internal/wire`**
   - `Response[T]`, `ErrorBody`, `ErrorCode(err) string`, `HTTPStatus(err) int` con el mapeo de `SPEC-024`: `INVALID_INPUT`→400, `NOT_FOUND`→404, `CONFLICT`→409, `LOCKED`→503, default→500 (`INTERNAL`); `NO_WORKSPACE` conserva su código (no se usa en request).
   - `internal/cli/output.go` reutiliza `wire.Response`/`wire.ErrorBody`; la salida JSON de la CLI no cambia.
2. **Core: lista tipada de Issues** (prerrequisito de contrato `/issues`)
   - Query `ListIssues` en `internal/store/sqlite/queries/issues.sql` con el mismo patrón de filtros que `ListObjects` (`status`, `namespace`, `release`, `assignee`, `project_id`, `sprint_id`, `tag`) y `i.issue_type`; regenerar sqlc.
   - `Reader.ListIssues(ctx, filter) (Page[Issue], error)`, `App.ListIssues(ctx, filter)` (`normalizeFilterTag`, sort/paginación como el resto) y `sortIssues` en store.
3. **`internal/api`**
   - `ports.go`: puertos consumer-side `WorkAPI`/`ObjectAPI`, `Principal`, `Authenticator`, `NoAuth{DefaultActor string}` (incluye opción `AllowActorHeader` para `--insecure-actor`).
   - `New(store core.Store, auth Authenticator, opts ...Option) (*Server, error)`; `Handler() http.Handler`; creación de `core.App` por request con el actor resuelto (`core.WithUserContext`), compartiendo el mismo `Store`.
   - Helpers: decode JSON estricto con `http.MaxBytesReader` 1 MiB y `DisallowUnknownFields`; encode envelope con `Content-Type: application/json`; error mapping; `ETag: "<version>"` en GET detail/PATCH; parseo de `If-Match` → `ExpectedVersion`; `PATCH` con presencia real (`map[string]json.RawMessage`): ausente = sin cambio, `null`/`""` = limpiar opcionales, requeridos vacíos/null → 400; `body`/`content_type`; campos tipados por recurso según SPEC-024.
   - Rutas Work:
     - `GET/POST /api/v1/projects`, `GET/PATCH /api/v1/projects/{key}`
     - `GET/POST /api/v1/issues`, `GET/PATCH /api/v1/issues/{key}`
     - `GET/POST /api/v1/specs`, `GET/PATCH /api/v1/specs/{key}`
     - `GET/POST /api/v1/tasks`, `GET/PATCH /api/v1/tasks/{key}`, `POST /api/v1/tasks/{key}/claim`, `POST /api/v1/tasks/{key}/release`
     - `GET/POST /api/v1/sprints`, `GET/PATCH /api/v1/sprints/{key}`
     - Listados con query params comunes (`status`, `namespace`, `release`, `assignee`, `project`, `sprint`, `tag`, `limit`, `offset`, `sort`, `desc`) + `task_type` en `/tasks`; defaults `limit=50`, max 500; `sort` allowlist.
     - Respuestas: `GET/PATCH` detail tipado; `POST` creation 201 normalizado a `Detail` (`item` + `content`/`links` si el core los devuelve); acciones claim/release → `Task`; ETag/If-Match; errores según wire.
   - Rutas transversales:
     - `GET /api/v1/objects/{key}/log?last=`
     - `GET /api/v1/objects/{key}/expand`
     - `GET /api/v1/objects/{key}/links`
     - `POST /api/v1/objects/{key}/links` body `{link_type,dst_key}` → `Link`
     - `DELETE /api/v1/objects/{key}/links/{link_type}/{dst_key}` → `{src,link_type,dst,removed:true}`
   - Vistas y meta:
     - `GET /api/v1/board`, `GET /api/v1/search?q=`, `GET /api/v1/log?key=&last=`, `GET /api/v1/review?assignee=`
     - `GET /api/v1/info`, `GET /healthz`, `GET /readyz`
   - Fallback JSON `404 NOT_FOUND` para rutas no registradas; métodos no soportados → `405`/`404` envelope (documentar).
4. **CLI `sy server`**
   - Registrar `newServerCmd(rt)` en `root.go`; `runtime` guarda el usuario resuelto (`actor`) para pasarlo a `NoAuth` (o usar `core.ResolveUser`).
   - Flags: `--addr` (default `127.0.0.1:8080`), `--insecure-actor` (default false; permite `X-Shipyard-User` solo si está activo).
   - Arranca `http.Server` con timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`), `signal.NotifyContext(os.Interrupt, syscall.SIGTERM)` y shutdown ordenado (timeout ~5s); `http.ErrServerClosed` no es error.
   - No TLS, no auth real; bind loopback por defecto.
5. **Tests**
   - `internal/wire`: códigos/status mapping (`ErrInvalidInput` 400, `ErrNotFound` 404, `ErrConflict` 409, `ErrLocked` 503, default 500).
   - Core/store: `ListIssues` filtros/orden/paginación.
   - `internal/api` con `httptest`: health/info; CRUD projects/issues/specs/tasks/sprints; `GET /issues` tipado (`issue_type`); `ETag`/`If-Match` (200 y 409); PATCH limpiar `assignee`/`release` con `null`/`""` y rechazar `title:""`; claim/release; board/search/log/review; `objects/{key}/log|expand|links` POST/DELETE; errores 404/400/413/409; JSON desconocido; actor por request (`NoAuth` y header solo con opción).
   - CLI: registro de `sy server` (`--help`) y arranque/shutdown básico si es viable sin red (o test de construcción de handler/flags).
   - Suite race completa.

## 3. Fuera de alcance (Out of Scope)

- Rutas QA/Knowledge/Enrichment/Reports (`testcases`, `testsuites`, `testruns`, `wiki`, `skills`, `profiles`, `memories`, `goals`, `comments`, `tags`, `reports`) → SPEC-026.
- `--remote http(s)://` (SPEC-027), auth OIDC/Bearer real, TLS, OpenAPI, web UI, SSE.
- Pool de lectores/transacciones de lectura y lifecycle global (ISSUE-040), archive/delete, caps de board/report, cambios de CompleteTestrun CLI (ISSUE-039).
- Nuevas dependencias en `go.mod` (usar `net/http` std).
- Endpoints admin/backup.

## 4. Archivos permitidos

- `internal/wire/wire.go` (nuevo)
- `internal/wire/wire_test.go` (nuevo)
- `internal/api/ports.go` (nuevo)
- `internal/api/server.go` (nuevo)
- `internal/api/handlers_work.go` (nuevo)
- `internal/api/handlers_objects.go` (nuevo)
- `internal/api/handlers_views.go` (nuevo)
- `internal/api/server_test.go` (nuevo)
- `internal/cli/output.go`
- `internal/cli/root.go`
- `internal/cli/server.go` (nuevo)
- `internal/cli/server_test.go` (nuevo)
- `internal/core/store.go`
- `internal/core/work.go`
- `internal/core/app_test.go`
- `internal/store/sqlite/queries/issues.sql`
- `internal/store/sqlite/sqlcdb/issues.sql.go`
- `internal/store/sqlite/sqlcdb/querier.go`
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `README.md` (solo si se documenta `sy server` en instalación/quick look; opcional)

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa con tests `httptest` de los casos del alcance.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
- [ ] `sy server --help` muestra `--addr` y `--insecure-actor`; servidor bind loopback y shutdown ordenado.
- [ ] Salida JSON de la CLI existente no cambia (tests de `internal/cli` verdes).
