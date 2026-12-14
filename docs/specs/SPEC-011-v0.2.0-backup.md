---
type: spec
key: SPEC-011
title: Hot SQLite backup via sy backup
project: shipyard
issues:
  - ISSUE-017
release: v0.2.0
status: approved
author: carlos
---

# SPEC-011: Hot SQLite Backup via `sy backup`

## 1. Contexto

El workspace operativo vive en `.shipyard/shipyard.db` (en WAL). Antes de operaciones riesgosas o como respaldo periódico local/remoto, hace falta generar copias consistentes en caliente sin detener lecturas ni depender de herramientas externas como `sqlite3` (`ISSUE-017`).

## 2. Alcance (In Scope)

1. **`sqlite.Store.Backup(ctx context.Context, destPath string) error` (`internal/store/sqlite/store.go`):**
   - Validar que `destPath` no sea vacío y que su ruta absoluta no coincida con el archivo de base de datos abierto (evitar sobreescribir la DB activa con `ErrInvalidInput`).
   - Crear el directorio padre (`os.MkdirAll`) si no existe.
   - Ejecutar `VACUUM INTO ?` con el path destino absoluto (aprovechando el respaldo transaccional consistente en caliente de SQLite).
   - Si el archivo destino ya existe, retornar `core.ErrConflict` (o error claro mapeado) en vez de sobreescribir silenciosamente.
2. **Comando CLI `sy backup [path]` (`internal/cli/backup.go`):**
   - Registrar `newBackupCmd(rt)` en `root.go`.
   - Si se omite `[path]`, generar destino por defecto `<ws.RootDir>/.shipyard/backups/shipyard-YYYYMMDD-HHMMSS.db` (UTC).
   - Soportar `--json` (`Response[BackupResult]` con `path`, `size_bytes`, `created_at`) y salida humana (`BACKUP:`, `SIZE_BYTES:`, `CREATED_AT:`).
   - Funciona en modo local y, gracias a `SPEC-010`, también de forma transparente sobre `--remote ssh://` (ejecutándose en el host donde vive la DB central y guardando el archivo allá).

## 3. Fuera de alcance (Out of Scope)

- Rotación automática / retención de backups antiguos o subida a S3/nube.
- Comando `sy restore` (basta copiar el archivo `.db` respaldado).

## 4. Archivos permitidos

- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/cli/root.go`
- `internal/cli/backup.go`
- `internal/cli/backup_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - `Store.Backup` generando un SQLite íntegro y legible con los datos previos (aun en modo WAL)
  - Rechazo cuando `destPath` ya existe o apunta al mismo archivo `.db` abierto
  - `sy backup` con ruta por defecto bajo `.shipyard/backups/` y con ruta explícita (`--json` y humano)
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
