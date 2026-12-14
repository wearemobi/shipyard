---
type: spec
key: SPEC-008
title: CLI log --limit & worktree workspace discovery
project: shipyard
issues:
  - ISSUE-006
  - ISSUE-008
release: v0.1.2
status: approved
author: carlos
---

# SPEC-008: CLI `log --limit` & Worktree Workspace Discovery

## 1. Contexto

Al dogfoodear `sy` en `shipyard` aparecieron dos fricciones de ergonomía en CLI y workspace (`ISSUE-006`, `ISSUE-008`):
1. `sy log` ya soporta `--last`, pero `--limit` es la convención estándar en herramientas CLI y fallaba con `unknown flag: --limit`.
2. `DiscoverWorkspace` sube por el árbol de directorios buscando `.shipyard/`, por lo que requiere estar dentro del árbol del workspace (o pasar un override explícito desde worktrees hermanos u otras carpetas).

## 2. Alcance (In Scope)

1. **`ISSUE-006` — Soporte `--limit` en `sy log` (`internal/cli/log.go`):**
   - Agregar `--limit int` en `newLogCmd` junto a `--last` (manteniendo retrocompatibilidad completa con `--last`).
   - Si ambos flags se pasan con valores distintos (`cmd.Flags().Changed("limit") && cmd.Flags().Changed("last") && limit != last`), retornar `core.ErrInvalidInput` (exit `2`).
   - Si el valor efectivo es `< 0`, retornar `core.ErrInvalidInput` (exit `2`).
2. **`ISSUE-008` — Descubrimiento explícito vía `SY_DIR` (`internal/core/workspace.go`):**
   - En `DiscoverWorkspace(startDir string)`:
     1. Si `SY_DIR` está definido (no vacío tras `TrimSpace`), resolver `<SY_DIR>/.shipyard/` y retornar `ErrNoWorkspace` si no existe (manteniendo `sy` agnóstico al VCS, sin acoplarse a `.git`).
     2. En caso contrario, subir por los directorios padres de `startDir` (comportamiento actual).

## 3. Fuera de alcance (Out of Scope)

- Cambios en SQLite, `sqlc` o `core.App`.
- Modo remoto (`--remote` / `sy serve` en `v0.2.0`).

## 4. Archivos permitidos

- `internal/cli/log.go`
- `internal/cli/e2e_test.go`
- `internal/core/workspace.go`
- `internal/core/workspace_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - `sy log --limit` (incluyendo conflicto `--limit` vs `--last` y valor `< 0`)
  - `DiscoverWorkspace` con `SY_DIR` (válido e inválido) sin fallback acoplado a Git
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
