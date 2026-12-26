---
type: spec
key: SPEC-023
title: Core pre-API normalization (filter parity and unified testcase update)
project: shipyard
issues:
  - ISSUE-033
  - ISSUE-034
release: v0.6.0
status: approved
author: carlos
---

# SPEC-023: Core pre-API normalization

## 1. Contexto

Antes de exponer `sy server` HTTP/JSON (SPECs posteriores) la auditoría de contratos detectó dos asimetrías en `core`:

- Los listados tipados no comparten los filtros de `ListObjects`: `ListWikis`, `ListSkills`, `ListProfiles`, `ListMemories`, `ListTestcases` y `ListTestsuites` ignoran `tag` y `sprint_id`; `ListProjects` y `ListSprints` no aceptan filtros/orden/paginación ni devuelven `Page[T]` (`ISSUE-033`).
- `UpdateTestcase` duplica `UpdateObject`: `UpdateObjectInput` no soporta `Mode` y `UpdateTestcaseInput` no cubre `assignee`/`metadata`; un `PATCH` genérico necesitaría ramas especiales (`ISSUE-034`).

Se corrige en `core`/SQLite antes de implementar la API, manteniendo compatibilidad de la CLI existente.

## 2. Alcance (In Scope)

1. **Paridad de filtros tipados (`ISSUE-033`)**
   - Agregar a las queries `ListWikis`, `ListSkills`, `ListProfiles`, `ListMemories`, `ListTestcases` y `ListTestsuites` los predicados opcionales:
     - `tag`: `EXISTS (SELECT 1 FROM object_tags ot JOIN tags t ON t.id = ot.tag_id WHERE ot.oid = o.id AND t.name = sqlc.narg('tag'))`.
     - `sprint_id`: `EXISTS (SELECT 1 FROM links l WHERE l.src_oid = o.id AND l.dst_oid = sqlc.narg('sprint_id') AND l.link_type = 'links_to')`.
   - Pasar `filter.Tag` y `filter.SprintID` en los seis métodos del reader (`internal/store/sqlite/store.go`).
   - Extender las queries `ListProjects` y `ListSprints` con los filtros comunes de `ListFilter` (status, namespace, release, assignee, project_id, sprint_id, tag) siguiendo el patrón `EXISTS links` de `ListObjects`; regenerar `sqlcdb` con `sqlc generate`.
   - Nuevos métodos de aplicación/store:
     - `ListProjectsPage(ctx context.Context, filter ListFilter) (Page[Project], error)`
     - `ListSprintsPage(ctx context.Context, filter ListFilter) (Page[Sprint], error)`
     que normalizan `ListFilter` (allowlist de sort, limit/offset, default/max como el resto) y devuelven `Page[T]` tipado, ordenado y paginado.
   - Mantener `ListProjects(ctx)` y `ListSprints(ctx)` como wrappers de compatibilidad (sin cambiar la salida actual de la CLI) que devuelven los `[]T` del `Page` con filtro vacío.
2. **Update de testcase unificado (`ISSUE-034`)**
   - Agregar `Mode *TestcaseMode` a `UpdateObjectInput` (`internal/core/app.go`).
   - En `applyTypedChanges` (`internal/core/work.go`): agregar `TypeTestcase`, cargar el testcase, validar `Mode` con `isValidTestcaseMode` si viene, registrar `fieldChange{Field:"mode"}` y actualizar `typedChanges`.
   - En `persistTypedChanges`: persistir `tx.UpdateTestcase` cuando corresponda.
   - Refactorizar `UpdateTestcase` (`internal/core/qa.go`) para mapear `UpdateTestcaseInput` a `UpdateObjectInput` (Title, Status, Mode, Body, Namespace, Release, ExpectedVersion), llamar `UpdateObject` y devolver `GetTestcase` tipado; eliminar la lógica duplicada de update/content/activity.
   - Preservar errores determinísticos (`INVALID_INPUT`, `NOT_FOUND`, `CONFLICT`) y comportamiento de versionado/body/activity log.
3. **Tests**
   - Store: filtros `tag` y `sprint_id` en los seis listados tipados; `ListProjects`/`ListSprints` filtrados.
   - Core: `ListProjectsPage`/`ListSprintsPage` con filtros, sort y paginación (`Total`, `Limit`, `Offset`); wrapper de compatibilidad.
   - Core/CLI: `UpdateTestcase` (vía flujo unificado) con `mode`, `title`, `status`, `body`, `assignee`, `metadata` y `--if-version`; `UpdateObject` sobre testcase con `Mode`; activity log de `mode`; errores de modo inválido/versión.
   - Suite completa `go test -race ./...`.

## 3. Fuera de alcance (Out of Scope)

- Implementación de `sy server`, rutas, handlers, auth o OpenAPI (SPECs posteriores).
- Self-link `links_to`, archive/delete, caps de Board/Report, CompleteTestrun, inputs create asimétricos (issues de triage aparte).
- Nuevos flags CLI o cambios de formato JSON de `sy project list`/`sy sprint list` (se mantienen wrappers).
- Migraciones de esquema.

## 4. Archivos permitidos

- `internal/core/app.go`
- `internal/core/models.go`
- `internal/core/store.go`
- `internal/core/work.go`
- `internal/core/qa.go`
- `internal/store/sqlite/queries/projects.sql`
- `internal/store/sqlite/queries/sprints.sql`
- `internal/store/sqlite/queries/knowledge.sql`
- `internal/store/sqlite/queries/qa.sql`
- `internal/store/sqlite/sqlcdb/projects.sql.go`
- `internal/store/sqlite/sqlcdb/sprints.sql.go`
- `internal/store/sqlite/sqlcdb/knowledge.sql.go`
- `internal/store/sqlite/sqlcdb/qa.sql.go`
- `internal/store/sqlite/sqlcdb/querier.go`
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/app_test.go`
- `internal/core/knowledge_test.go`
- `internal/core/qa_test.go`
- `internal/cli/qa_test.go`

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - filtros `tag`/`sprint_id` en wiki/skill/profile/memory/testcase/testsuite list
  - `ListProjectsPage`/`ListSprintsPage` con filtros, orden y paginación
  - `UpdateObject`/`UpdateTestcase` unificados con `Mode`, `assignee`, `metadata`, body versionado y `--if-version`
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
