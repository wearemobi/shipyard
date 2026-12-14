---
type: spec
key: SPEC-009
title: Graph visibility — link keys, show --expand & board blocked
project: shipyard
issues:
  - ISSUE-014
  - ISSUE-016
release: v0.1.2
status: approved
author: carlos
---

# SPEC-009: Graph Visibility — Link Keys, `show --expand` & Board Blocked Indicator

## 1. Contexto

Hoy `Link` solo expone UUIDs (`src_oid`, `dst_oid`), `show --json` no resuelve objetos relacionados en una sola llamada (`ISSUE-014`), y `sy board` no indica cuando un ítem está bloqueado por una relación `blocks` activa (`ISSUE-016`).

## 2. Alcance (In Scope)

1. **`ISSUE-014` — Keys legibles en `Link` y `show --expand`:**
   - En `internal/store/sqlite/queries/links.sql` (`ListLinks`), hacer `JOIN objects src ON src.id = links.src_oid` y `JOIN objects dst ON dst.id = links.dst_oid` para devolver `src_key` y `dst_key` (usando PK de `objects`), y regenerar `sqlcdb`.
   - En `core.Link` (`internal/core/models.go`), agregar `SrcKey string` (`json:"src_key,omitempty"`) y `DstKey string` (`json:"dst_key,omitempty"`).
   - Agregar `ExpandedDetail` en `core` y método `Expand(ctx context.Context, key string) (*ExpandedDetail, error)` (o helper reutilizable) que devuelva el detalle base más los `LinkedObjects []Object` directos (1 salto, deduplicados por `id`).
   - Exponer `--expand` en `issue show`, `spec show` y `task show` (`internal/cli/issue.go`, `spec.go`, `task.go`):
     - Sin `--expand`: el contrato actual (`--json` / humano) permanece idéntico.
     - Con `--expand`: `--json` emite `ExpandedDetail` y en salida humana imprime una sección `LINKS:` con `LINK_TYPE`, `DIRECTION`, `KEY`, `STATUS`, `TITLE`.
2. **`ISSUE-016` — Indicador `blocked` derivado en `sy board`:**
   - Agregar query `ListActiveBlockers` en `internal/store/sqlite/queries/links.sql` usando `idx_links_dst` (`link_type = 'blocks'`) + `JOIN objects src ON src.id = links.src_oid` filtrando `src.archived_at IS NULL AND src.status NOT IN ('done', 'closed', 'canceled', 'superseded')`.
   - En `core.BoardView` (`internal/core/models.go` / `views.go`), agregar `BlockedBy map[string][]string` (`json:"blocked_by,omitempty"`, mapeando `dst_key -> []src_key` ordenado) poblado en `App.Board` para los ítems presentes en el board.
   - En `internal/cli/board.go` (`writeBoard`), si un ítem tiene bloqueadores activos, mostrar columna o sufijo claro (p. ej. `[blocked by: ISSUE-001]` o columna `BLOCKED_BY`).

## 3. Fuera de alcance (Out of Scope)

- Expansión recursiva multi-salto (> 1 salto).
- Agregar un estado `blocked` a `type_statuses`.

## 4. Archivos permitidos

- `internal/store/sqlite/queries/links.sql`
- `internal/store/sqlite/sqlcdb/*` (regenerado con `sqlc generate`)
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/models.go`
- `internal/core/store.go`
- `internal/core/views.go`
- `internal/core/app_test.go`
- `internal/cli/issue.go`
- `internal/cli/spec.go`
- `internal/cli/task.go`
- `internal/cli/board.go`
- `internal/cli/board_test.go`
- `internal/cli/sdd_test.go`
- `internal/cli/task_test.go`
- `internal/cli/e2e_test.go`

## 5. Definition of Done (DoD)

- [ ] `sqlc generate` no deja cambios pendientes sin regenerar.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - `src_key` / `dst_key` en `ListLinks`
  - `sy issue/spec/task show <KEY> --expand` (JSON y humano) y no-regresión sin `--expand`
  - `sy board` mostrando bloqueadores activos y ocultando el bloqueo cuando el origen pasa a `done`
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
