---
type: spec
key: SPEC-012
title: QA Schema, Store & Core (testcase, testsuite, testrun)
project: shipyard
issues:
  - ISSUE-018
  - ISSUE-019
release: v0.3.0
status: approved
author: carlos
---

# SPEC-012: QA Schema, Store & Core (`testcase`, `testsuite`, `testrun`)

## 1. Contexto

Según `SHIPYARD.md`, `v0.3.0` incorpora trazabilidad nativa de QA (`ISSUE-018`, `ISSUE-019`):
- **`Testcase`** y **`Testsuite`** son `Object`s CTI (con `key` secuencial `TESTCASE-NNN` / `TESTSUITE-NNN`, `status`, `contents` versionado y `links`).
- **`Testrun`** es un registro de ejecución (no-`Object`, con `key` legible `TESTRUN-NNN` vía `sequences`) ligado a una `testsuite` o directamente a un `sprint`/`spec`/`release`, con resultados individuales por `testcase` (`testrun_results`).

Además, `sqlite.Store.Migrate` debe evolucionar de migración única a migraciones incrementales por `PRAGMA user_version` para actualizar workspaces existentes (`v0.1`/`v0.2`) automáticamente sin pérdida de datos.

## 2. Alcance (In Scope)

1. **Migración incremental `0002_qa.sql` (`user_version = 2`):**
   - Refactorizar `Store.Migrate` (`internal/store/sqlite/store.go`) para aplicar en orden la lista embebida `[{1, "migrations/0001_init.sql"}, {2, "migrations/0002_qa.sql"}]`, ejecutando solo las pendientes (`currentVersion < m.version`).
   - Invocar `store.Migrate(cmd.Context())` en `prepare` (`internal/cli/root.go`) para migrar workspaces existentes transparentemente.
   - En `internal/store/sqlite/migrations/0002_qa.sql`:
     - Sembrar en `type_statuses`:
       - `testcase`: `draft`, `approved`, `deprecated`
       - `testsuite`: `draft`, `approved`, `archived`
     - Sembrar en `sequences`: `testcase` (`1`), `testsuite` (`1`), `testrun` (`1`).
     - Tablas CTI:
       - `testcases (oid PRIMARY KEY, type DEFAULT 'testcase' CHECK(type='testcase'), mode TEXT NOT NULL CHECK(mode IN ('automated','manual')))` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
       - `testsuites (oid PRIMARY KEY, type DEFAULT 'testsuite' CHECK(type='testsuite'))` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
       - `testsuite_cases (suite_oid TEXT NOT NULL, case_oid TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (suite_oid, case_oid))` con FKs `ON DELETE CASCADE`.
     - Tablas de ejecución:
       - `testruns (id TEXT PRIMARY KEY, key TEXT NOT NULL UNIQUE, title TEXT NOT NULL, suite_oid TEXT, sprint_oid TEXT, release TEXT, commit_sha TEXT, status TEXT NOT NULL CHECK(status IN ('running','passed','failed','aborted')), executor TEXT NOT NULL, verdict TEXT, notes TEXT, created_at TEXT NOT NULL, completed_at TEXT)` con FKs a `testsuites(oid)`, `sprints(oid)` y `users(handle)`.
       - `testrun_results (id TEXT PRIMARY KEY, run_id TEXT NOT NULL, case_oid TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('pass','fail','skip')), notes TEXT, created_at TEXT NOT NULL, UNIQUE (run_id, case_oid))` con FKs `ON DELETE CASCADE`.
     - Índices en `testruns (sprint_oid, created_at DESC)`, `testruns (release, created_at DESC)`, `testrun_results (run_id)`.
2. **Queries `sqlc` y `sqlite.Store`:**
   - Agregar `internal/store/sqlite/queries/qa.sql` y regenerar `sqlcdb` con `/home/cq/go/bin/sqlc generate`.
   - Implementar en `core.Reader` / `core.Writer` (`internal/core/store.go`) y `internal/store/sqlite/store.go`:
     - `InsertTestcase`, `UpdateTestcase`, `GetTestcaseByKey`, `ListTestcases`
     - `InsertTestsuite`, `GetTestsuiteByKey`, `ListTestsuites`, `AddSuiteCase`, `RemoveSuiteCase`, `ListSuiteCases`
     - `InsertTestrun`, `UpdateTestrun`, `GetTestrunByKey`, `ListTestruns` (filtrable por `sprint_oid`, `suite_oid`, `release`, `status`)
     - `UpsertTestrunResult`, `ListTestrunResults` (devolviendo `case_key` y `case_title` vía `JOIN objects`)
3. **Modelos y servicios de dominio (`internal/core/models.go`, `internal/core/qa.go`):**
   - Constantes `TypeTestcase`, `TypeTestsuite`, `TestcaseMode` (`automated`/`manual`), `TestrunStatus` (`running`/`passed`/`failed`/`aborted`), `TestResultStatus` (`pass`/`fail`/`skip`).
   - Structs `Testcase`, `Testsuite`, `TestsuiteDetail`, `Testrun`, `TestrunResult`, `TestrunDetail`.
   - Casos de uso en `core.App` (`internal/core/qa.go`):
     - `CreateTestcase`, `GetTestcase`, `ListTestcases`, `UpdateTestcase`
     - `CreateTestsuite`, `GetTestsuite`, `ListTestsuites`, `AddTestcaseToSuite`, `RemoveTestcaseFromSuite`
     - `CreateTestrun`, `GetTestrun`, `ListTestruns`, `RecordTestrunResult`, `CompleteTestrun` (deriva `passed`/`failed` automáticamente si no se fuerza `aborted` y registra `activity_log` cuando aplique).

## 3. Fuera de alcance (Out of Scope)

- Subcomandos CLI `sy testcase`, `sy testsuite`, `sy testrun` (`SPEC-013`).
- Generación de reportes `sy report` (`SPEC-014`).

## 4. Archivos permitidos

- `internal/store/sqlite/migrations/0002_qa.sql`
- `internal/store/sqlite/queries/qa.sql`
- `internal/store/sqlite/sqlcdb/*` (regenerado con `sqlc generate`)
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/models.go`
- `internal/core/store.go`
- `internal/core/app.go`
- `internal/core/qa.go`
- `internal/core/qa_test.go`
- `internal/cli/root.go`

## 5. Definition of Done (DoD)

- [ ] `/home/cq/go/bin/sqlc generate` no deja cambios sin regenerar.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Migración incremental `v1 -> v2` sobre una DB existente con datos previos intactos
  - CRUD completo de `testcase` y `testsuite` (orden de casos, `add`/`remove`, links a `spec`/`project`)
  - Ciclo completo de `testrun` (`create` → `record result` `pass`/`fail`/`skip` → `complete` derivando `passed`/`failed` y `aborted`)
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
