---
type: spec
key: SPEC-013
title: QA CLI Commands (testcase, testsuite, testrun)
project: shipyard
issues:
  - ISSUE-018
  - ISSUE-019
release: v0.3.0
status: approved
author: carlos
depends_on:
  - SPEC-012
---

# SPEC-013: QA CLI Commands (`testcase`, `testsuite`, `testrun`)

## 1. Contexto

Una vez disponibles los servicios QA en `core.App` (`SPEC-012`), necesitamos exponer la interfaz CLI humana y `--json` para gestionar el catálogo de casos, suites y corridas de aceptación directamente desde `sy` (`ISSUE-018`, `ISSUE-019`).

## 2. Alcance (In Scope)

1. **`sy testcase` (`internal/cli/qa.go`):**
   - `sy testcase create --title <t> --mode automated|manual [--project <p>] [--spec <KEY>] [--body|--body-file]`
   - `sy testcase list [--project <p>] [--status <s>] [--mode <m>]`
   - `sy testcase show <KEY> [--md] [--version <n>] [--expand]`
   - `sy testcase update <KEY> [--title] [--mode] [--status] [--body|--body-file] [--if-version]`
2. **`sy testsuite` (`internal/cli/qa.go`):**
   - `sy testsuite create --title <t> [--project <p>] [--release <r>] [--body|--body-file]`
   - `sy testsuite list [--project <p>] [--status <s>]`
   - `sy testsuite show <KEY> [--md]` (en modo humano imprime la tabla ordenada de `TESTCASE-*` pertenecientes a la suite)
   - `sy testsuite add <SUITE-KEY> <CASE-KEY> [--position <n>]`
   - `sy testsuite remove <SUITE-KEY> <CASE-KEY>`
3. **`sy testrun` (`internal/cli/qa.go`):**
   - `sy testrun create --title <t> [--suite <SUITE-KEY>] [--sprint <SPRINT-KEY>] [--release <r>] [--commit <sha>]`
   - `sy testrun list [--sprint <KEY>] [--suite <KEY>] [--release <r>] [--status <s>]`
   - `sy testrun show <RUN-KEY>` (imprime metadatos del run + tabla de resultados por `TESTCASE-*`)
   - `sy testrun record <RUN-KEY> <CASE-KEY> --status pass|fail|skip [--notes <text>]`
   - `sy testrun complete <RUN-KEY> [--status passed|failed|aborted] [--verdict <text>] [--notes <text>]`
4. **Registro en `root.go` y contratos CLI:**
   - Registrar `newTestcaseCmd(rt)`, `newTestsuiteCmd(rt)`, `newTestrunCmd(rt)` en `internal/cli/root.go`.
   - Soportar `--json` (`Response[T]`) y códigos de salida determinísticos (`0/1/2/3/4`) en todos los subcomandos.

## 3. Fuera de alcance (Out of Scope)

- Generación de reportes `sy report` (`SPEC-014`).
- Ejecución automática de scripts externos desde `sy testrun`.

## 4. Archivos permitidos

- `internal/cli/root.go`
- `internal/cli/qa.go`
- `internal/cli/qa_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo el flujo E2E (humano y `--json`) de `testcase` → `testsuite` (`add`/`remove`/`show`) → `testrun` (`create`/`record`/`complete`/`show`/`list`) y manejo de errores (`INVALID_INPUT`, `NOT_FOUND`, `CONFLICT`).
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
