---
type: spec
key: SPEC-022
title: CI, lint and format baseline
project: shipyard
issues:
  - ISSUE-032
release: v0.5.2
status: approved
author: carlos
---

# SPEC-022: CI, lint and format baseline

## 1. Contexto

La auditoría Go de v0.5.1 encontró `internal/core/report.go` sin `gofmt`, 4 hallazgos de `golangci-lint` (3 `ineffassign` en tests y `SA9004` en `internal/core/enrichment.go`) y el repositorio no tiene workflow de CI que ejecute vet, lint, tests con race, govulncheck y build en cada PR. `ISSUE-024` cubre el workflow de publicación de binarios; el gate de calidad de PRs queda separado en `ISSUE-032`.

## 2. Alcance (In Scope)

1. **Formato:**
   - `gofmt -w internal/core/report.go` (alineación de campos del struct `ReportSummary`).
2. **Lint:**
   - `internal/core/enrichment.go`: corregir `SA9004` separando/fijando correctamente las constantes (`commentSequenceType` / `maxTagNameLength`).
   - `internal/cli/enrichment_test.go:66,74`: dejar de reasignar `stderr` sin uso (afirmar o descartar explícitamente).
   - `internal/core/knowledge_test.go:132`: eliminar la asignación inefectiva de `updated`.
3. **CI (`.github/workflows/ci.yml`):**
   - Triggers: `pull_request` y `push` a `main`.
   - Job `quality` con Go `1.27.x`, cache de módulos, y pasos:
     - `test -z "$(gofmt -l .)"` (falla si hay archivos sin formatear)
     - `go vet ./...`
     - `golangci-lint run ./...` (versión fijada)
     - `go test -race -count=1 ./...`
     - `govulncheck ./...` (versión fijada)
     - `CGO_ENABLED=0 go build ./cmd/sy`
   - Sin secretos ni permisos de escritura; únicamente `contents: read`.
4. **Documentación (opcional si hace falta):**
   - Sin cambios de README salvo que se decida incluir badge; no requerido.

## 3. Fuera de alcance (Out of Scope)

- Workflow de release, tags y binarios cross-compiled (`ISSUE-024`).
- Cambios funcionales en producción fuera del fix de lint/constantes.
- Configuración de linters nuevos o reglas más estrictas (`gosec`, `revive`, etc.).
- Cobertura mínima obligatoria en CI.

## 4. Archivos permitidos

- `internal/core/report.go`
- `internal/core/enrichment.go`
- `internal/cli/enrichment_test.go`
- `internal/core/knowledge_test.go`
- `.github/workflows/ci.yml`
- `.golangci.yml` (solo si es necesario para fijar la versión de linters)

## 5. Definition of Done (DoD)

- [ ] `gofmt -l .` no devuelve archivos.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `golangci-lint run ./...` reporta 0 issues.
- [ ] `go test -race -count=1 ./...` pasa.
- [ ] `govulncheck ./...` pasa sin vulnerabilidades.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
- [ ] El workflow de CI se ejecuta en el PR y queda en verde.
