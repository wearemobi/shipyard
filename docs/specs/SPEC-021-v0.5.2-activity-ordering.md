---
type: spec
key: SPEC-021
title: Deterministic activity ordering for identical timestamps
project: shipyard
issues:
  - ISSUE-031
release: v0.5.2
status: approved
author: carlos
---

# SPEC-021: Deterministic activity ordering (same-timestamp tie-break)

## 1. Contexto

`UpdateObject` registra varios cambios (title, status, body, etc.) con el mismo timestamp `now` dentro de una transacción. `ListActivity` ordena `created_at DESC, id DESC` (`internal/store/sqlite/queries/activity.sql`), donde `id` es un UUID aleatorio: el orden de los eventos de un mismo update es arbitrario. `buildRecentActivity` en `internal/core/report.go` vuelve a ordenar el merge de actividades con el mismo criterio y produce el mismo problema en reportes.

## 2. Alcance (In Scope)

1. **Query y store (`internal/store/sqlite/queries/activity.sql`, `internal/store/sqlite/store.go`, `internal/store/sqlite/sqlcdb/activity.sql.go`):**
   - `ListActivity`: seleccionar `activity_log.rowid AS seq` y ordenar `ORDER BY activity_log.created_at DESC, activity_log.rowid DESC`.
   - Regenerar `activity.sql.go` y mapear `Seq` en `reader.ListActivity`.
2. **Core (`internal/core/models.go`, `internal/core/report.go`):**
   - Agregar `Seq int64` a `Activity` con tag `json:"-"` (uso interno, no contrato JSON).
   - En `buildRecentActivity`: ordenar por `CreatedAt DESC` y, en empate, por `Seq DESC` (reemplazar el tie-break por `ID`).
3. **Tests:**
   - Store: insertar varias actividades con el mismo `created_at` y verificar orden determinista por `rowid` (orden de inserción invertido).
   - Core: `UpdateObject` con múltiples campos (title+status+body) devuelve en `Log` un orden estable y predecible.
   - Reporte: `RecentActivity` con timestamps iguales mantiene orden determinista por `Seq`.
   - CLI: `sy log` repetido sobre un update multi-campo devuelve el mismo orden.

## 3. Fuera de alcance (Out of Scope)

- Migraciones, columna `seq` persistida o secuencia global de eventos (se evaluará cuando `sy server`/SSE lo requiera).
- Cambiar el formato de timestamps o introducir reloj monotónico.
- Exponer `seq`/`rowid` en JSON o como contrato público.
- `VACUUM`/rebuild: se acepta que SQLite pueda renumerar `rowid`; solo afecta orden visual de eventos con timestamp idéntico.

## 4. Archivos permitidos

- `internal/store/sqlite/queries/activity.sql`
- `internal/store/sqlite/sqlcdb/activity.sql.go`
- `internal/store/sqlite/store.go`
- `internal/core/models.go`
- `internal/core/report.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/report_test.go`
- `internal/core/app_test.go`
- `internal/cli/e2e_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Orden determinista de `ListActivity` ante `created_at` idéntico
  - `UpdateObject` multi-campo produce orden estable de actividades
  - `RecentActivity` de `BuildReport` con timestamps iguales es determinista
  - `sy log` repetido devuelve el mismo orden
- [ ] `Activity.Seq` no aparece en la salida JSON (`json:"-"`).
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
