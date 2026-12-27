---
type: spec
key: SPEC-026
title: sy server HTTP API slice 2 (QA, knowledge, enrichment, reports)
project: shipyard
issues:
  - ISSUE-003
release: v0.6.0
status: approved
author: carlos
---

# SPEC-026: `sy server` HTTP API — slice 2

## 1. Contexto

`SPEC-025` implementó la base HTTP (`internal/wire`, `internal/api`, `sy server`) y los recursos Work + transversal `log/expand/links` + vistas. Este SPEC completa la implementación del contrato `SPEC-024` para los dominios restantes:

- **QA**: testcases, testsuites (+ cases), testruns (+ results/complete).
- **Knowledge**: wiki, skills, profiles (+ skills/bundle), memories.
- **Enrichment**: goals, tags, comments.
- **Reports**: `GET /api/v1/reports` (JSON).
- Rutas transversales de enrichment bajo `/objects/{key}/comments` y `/objects/{key}/tags`.
- Comentarios top-level `/api/v1/comments/{commentKey}` y tags global `/api/v1/tags`.

Sigue siendo un wrapper fino sobre `core.App`; se reutilizan los helpers de `internal/api/server.go` (decode estricto, envelope, errores, `If-Match`, `ETag`, parseo de filtros) y `internal/wire`.

## 2. Alcance (In Scope)

1. **Puertos (`internal/api/ports.go`)**
   - Agregar interfaces consumer-side `QAAPI`, `KnowledgeAPI`, `EnrichmentAPI`, `ReportAPI` con los métodos de `core.App` usados por estos handlers; checks de compilación `var _ QAAPI = (*core.App)(nil)` (y análogos).
2. **QA (`internal/api/handlers_qa.go`)**
   - `GET/POST /api/v1/testcases`, `GET/PATCH /api/v1/testcases/{key}`
     - Create body: `title`, `mode?` (default `manual`), `spec_key?`, `project_ref?`, `body?`, `namespace?`, `release?`, `metadata?`; 201 `Detail[Testcase]`.
     - List: `Page[Testcase]` con filtros comunes + `mode`; `Get`: `Detail[Testcase]`; `PATCH`: base + `mode` (vía `UpdateObject`), `If-Match`/ETag, devuelve `Detail[Testcase]`.
   - `GET/POST /api/v1/testsuites`, `GET/PATCH /api/v1/testsuites/{key}`, `POST /api/v1/testsuites/{key}/cases`, `DELETE /api/v1/testsuites/{key}/cases/{caseKey}`
     - Create body: `title`, `spec_key?`, `project_ref?`, `body?`, `namespace?`, `release?`, `metadata?`; 201 `Detail[Testsuite]`.
     - List `Page[Testsuite]` (filtros comunes); `GET`/`PATCH` devuelven `TestsuiteDetail` (incluye `cases`; PATCH base con `If-Match`).
     - Add case body `{"case_key":"TESTCASE-001"}` → 200 `TestsuiteDetail`; DELETE → 200 `TestsuiteDetail`; errores de duplicado/missing según core (409/404).
   - `GET/POST /api/v1/testruns`, `GET /api/v1/testruns/{key}`, `POST /api/v1/testruns/{key}/results`, `POST /api/v1/testruns/{key}/complete`
     - Create body: `title`, `suite_key?`, `sprint_key?`, `release?`, `commit_sha?`, `executor?`, `notes?`; 201 `Testrun`.
     - List query: `sprint`, `suite`, `release`, `status`, `limit`, `offset`; `Page[Testrun]`.
     - `GET` → `TestrunDetail` (`item` + `results`).
     - `POST .../results` body `{"case_key":"TESTCASE-001","status":"pass|fail|skip","notes"?}` → 201 `TestrunResult`.
     - `POST .../complete` body `{"aborted":bool}` (required JSON object) → 200 `TestrunDetail`; el estado se deriva de los resultados en core.
3. **Knowledge (`internal/api/handlers_knowledge.go`)**
   - `GET/POST /api/v1/wiki`, `GET/PATCH /api/v1/wiki/{key}` (Create: `slug`, `title`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?`; detail `Detail[Wiki]`; list `Page[Wiki]`).
   - `GET/POST /api/v1/skills`, `GET/PATCH /api/v1/skills/{key}` (análogo `Skill`).
   - `GET/POST /api/v1/profiles`, `GET/PATCH /api/v1/profiles/{key}`, `POST /api/v1/profiles/{key}/skills`, `DELETE /api/v1/profiles/{key}/skills/{skillRef}`, `GET /api/v1/profiles/{key}/bundle`
     - Create body: `slug`, `title`, `role?`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?`; 201 `ProfileDetail`.
     - List `Page[Profile]`; GET/PATCH → `ProfileDetail` (PATCH base + `role`, `If-Match`).
     - Skills: POST body `{"skill_ref":"SKILL-001"}` → 200 `ProfileDetail`; DELETE → 200 `ProfileDetail`.
     - Bundle: GET → 200 `{"profile_key":"PROFILE-001","bundle":"# ..."}`.
   - `GET/POST /api/v1/memories`, `GET/PATCH /api/v1/memories/{key}` (Create: `title`, `scope?` default `workspace`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?`; list filters incl. `scope`; PATCH base + `scope`; detail `Detail[Memory]`).
4. **Enrichment (`internal/api/handlers_enrichment.go`)**
   - `GET/POST /api/v1/goals`, `GET/PATCH /api/v1/goals/{key}` (Create: `title`, `body?`, `namespace?`, `release?`, `assignee?`, `metadata?`; list `Page[Goal]`; detail `Detail[Goal]`; PATCH base).
   - `GET /api/v1/tags` → `[]TagUsage`.
   - `GET/POST /api/v1/objects/{key}/tags`, `DELETE /api/v1/objects/{key}/tags/{name}`
     - GET → `ObjectTags`; POST body `{"names":["backend","urgent"]}` → `ObjectTags` (200); DELETE one tag → `ObjectTags` (200; `NOT_FOUND` si no adjunto).
   - `GET/POST /api/v1/objects/{key}/comments`; `GET/PATCH/DELETE /api/v1/comments/{commentKey}`
     - List `[]Comment` (ensure `[]`), POST body `{"body":"..."}` → 201 `Comment`.
     - GET → `Comment`; PATCH body `{"body":"..."}` → `Comment` (200); DELETE → 200 `{"key":"COMMENT-001","deleted":true}`.
5. **Reports (`internal/api/handlers_reports.go`)**
   - `GET /api/v1/reports?sprint=<key>|?project=<ref>` → 200 `Report` (JSON); sin `sprint`/`project` → 400 `INVALID_INPUT`.
6. **Rutas y helpers (`internal/api/server.go`)**
   - Registrar todas las rutas en `registerRoutes`; mantener fallback JSON 404.
   - Reutilizar `decodePatchMap`/`buildBaseUpdateInput`/`parseRawString`; extender PATCH permitido en cada recurso (`mode`, `role`, `scope`) según SPEC-024.
   - `parseListFilter` ya soporta filtros comunes; para `/testruns` parsear `TestrunFilter` y resolver `sprint`/`suite` a IDs con `GetSprint`/`GetTestsuite` (mismo comportamiento que CLI).
7. **Tests (`internal/api/domains_test.go` o ampliación de `server_test.go`)**
   - QA: CRUD testcase (modo default/manual/automated, PATCH mode/If-Match), testsuite + add/remove cases + duplicate 409/missing 404, testrun create/list/filter/get/record result/complete `{aborted}` and conflict cases.
   - Knowledge: CRUD wiki/skill/profile/memory, profile add/remove skill, bundle envelope, list filters (project/tag/sprint/scope), PATCH null/empty semantics.
   - Enrichment: goal CRUD/list; tags add/list/remove + missing 404 + invalid tag 400; comments add/list/get/patch/delete + missing 404 + empty body 400.
   - Reports: project/sprint report 200 JSON, missing scope 400, nonexistent blueprint 404.
   - Regresión: `go test -race ./...` completa; `sy server --help` sigue verde.

## 3. Fuera de alcance (Out of Scope)

- `--remote http(s)://` (SPEC-027), auth real/TLS/OpenAPI/SSE/web UI.
- Cambios de contrato respecto a SPEC-024 (p. ej. `reports` md/html, `CompleteTestrun` flags CLI, archive/delete, caps de Board/Report, pool SQLite/ISSUE-040).
- Cambios en `core`/store/sqlc salvo que un bug impida cumplir el contrato (si aparece, reportar blocker antes de tocar).
- Endpoints de backup/admin.

## 4. Archivos permitidos

- `internal/api/ports.go`
- `internal/api/server.go`
- `internal/api/handlers_qa.go` (nuevo)
- `internal/api/handlers_knowledge.go` (nuevo)
- `internal/api/handlers_enrichment.go` (nuevo)
- `internal/api/handlers_reports.go` (nuevo)
- `internal/api/server_test.go`
- `internal/api/domains_test.go` (nuevo, opcional)

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa con tests `httptest` de todos los dominios del alcance.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
- [ ] Rutas de SPEC-024 fuera de slice 1 implementadas y verificadas; fallback 404 y envelope consistentes.
- [ ] Sin cambios de core/store no autorizados.
