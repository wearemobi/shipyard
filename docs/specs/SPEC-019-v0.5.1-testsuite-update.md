---
type: spec
key: SPEC-019
title: CLI sy testsuite update (title, status, body, if-version)
project: shipyard
issues:
  - ISSUE-029
release: v0.5.1
status: approved
author: carlos
---

# SPEC-019: CLI `sy testsuite update` (`title`, `status`, `body`, `if-version`)

## 1. Contexto

Al cerrar `v0.5.0` (`TESTSUITE-001/002` archivados, `TESTSUITE-003` aprobado) se detectó que `sy testsuite` no expone `update` (`ISSUE-029`) y hubo que actualizar SQLite manualmente. Los estados `draft` | `approved` | `archived` ya existen en `type_statuses`, y `App.UpdateObject` ya soporta `title`, `status`, `body` versionado en `contents`, `--if-version` y `activity_log`; falta habilitar `TypeTestsuite` en la actualización base y exponer el subcomando CLI.

## 2. Alcance (In Scope)

1. **Core (`internal/core/work.go`):**
   - Incluir `TypeTestsuite` en el case base-only de `applyTypedChanges` (`TypeSpec, TypeWiki, TypeSkill, TypeGoal, TypeTestsuite`) para que `App.UpdateObject` acepte actualizaciones de atributos base y cuerpo versionado sobre testsuites, validando status contra `type_statuses` y registrando cambios en `activity_log`.
2. **CLI (`internal/cli/qa.go`):**
   - Registrar `newTestsuiteUpdateCmd(rt)` en `newTestsuiteCmd`.
   - `sy testsuite update <KEY> [--title <t>] [--status <s>] [--body|--body-file] [--if-version <n>]`:
     - Resuelve el testsuite actual con `App.GetTestsuite`, arma `core.UpdateObjectInput` con los flags provistos (usando `ReadBody` para `--body`/`--body-file`/`--body -`), llama `App.UpdateObject` y recarga con `App.GetTestsuite`.
     - Salida humana con `writeTestsuite` y `--json` con `Response[core.TestsuiteDetail]`.
     - Errores determinísticos: estado inválido → `INVALID_INPUT` (exit 2), testsuite inexistente → `NOT_FOUND` (exit 3), `--if-version` desactualizado → `CONFLICT` (exit 4).
     - `--body` y `--body-file` mutuamente excluyentes.

## 3. Fuera de alcance (Out of Scope)

- Nuevas tablas, migraciones o queries `sqlc`.
- `sy testsuite update --assignee`/`--release` u otros campos no pedidos en `ISSUE-029`.
- Cambios a `sy testcase`, `sy testrun`, `sy report`, tags/goals/comments (`v0.5.0`).
- Transiciones automáticas de estado o endpoints remotos nuevos (el reenvío `ssh://` existente aplica sin cambios).

## 4. Archivos permitidos

- `internal/core/work.go`
- `internal/cli/qa.go`
- `internal/cli/qa_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - `sy testsuite update` humano y `--json` sobre `title`, `status` (`draft` → `approved` → `archived`), `body` versionado (`v1` → `v2`) y `--if-version`
  - Errores determinísticos: estado inválido (`INVALID_INPUT`), testsuite inexistente (`NOT_FOUND`), versión desactualizada (`CONFLICT`)
  - Entrada de `activity_log` por campo actualizado y cuerpo versionado en `contents`
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
