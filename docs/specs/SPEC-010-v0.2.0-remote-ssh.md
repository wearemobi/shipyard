---
type: spec
key: SPEC-010
title: CLI --remote mode over ssh://
project: shipyard
issues:
  - ISSUE-004
release: v0.2.0
status: approved
author: carlos
---

# SPEC-010: CLI `--remote` Mode over `ssh://`

## 1. Contexto

Para operar un workspace centralizado de `sy` desde otra máquina (ej. portátil/Linux hacia un Mac Mini por Tailscale + SSH) sin exponer un servidor HTTP ni construir autenticación propia, `sy` necesita un modo remoto transparente sobre `ssh://` (`ISSUE-004`).

## 2. Alcance (In Scope)

1. **Resolución de destino remoto (`--remote` > `SY_REMOTE` > `config.yaml`) e `init --remote`:**
   - Agregar flag persistente `--remote string` en `root.go`.
   - Soportar `remote` en `.shipyard/config.yaml` (`workspaceConfig` y `Workspace.Remote`).
   - Cuando `--remote` o `SY_REMOTE` estén definidos, **no** exigir `.shipyard/` local.
   - En `sy init` (`internal/cli/init.go`), agregar flag `--remote string`: si se provee, validar el destino `ssh://...` y crear **únicamente `.shipyard/config.yaml`** (`user` + `remote`) sin inicializar una `shipyard.db` local (evitando bases fantasmas en clientes remotos).
   - Formatos aceptados para `ssh://`:
     - `ssh://[user@]host[:port]/abs/or/relative/path` (el path se envía como `SY_DIR`).
     - Esquemas no soportados (ej. `http://`, `https://`, vacíos malformados) deben fallar con `core.ErrInvalidInput` (exit `2`).
2. **Validación y seguridad del comando SSH:**
   - Validar que `host`, `user`, `port` y `path` no contengan `\r`, `\n`, `\x00`, ni comiencen con `-` (evitar argument injection en `ssh`).
   - Escapar con POSIX single-quoting (`'...'`) la invocación remota (`SY_DIR=... SY_USER=... sy ...`) para evitar shell injection.
   - No ejecutar modo remoto para subcomandos locales (`init`, `completion`, `help`).
3. **Ejecución remota transparente (`internal/cli/remote.go`):**
   - Invocar `ssh` del sistema (`exec.CommandContext`) con `[-p <port>]` (si aplica) y `[user@]host`.
   - Reenviar `args` originales eliminando `--remote` / `--remote=...`.
   - Si viene `--body-file <path>` (distinto de `-`), leer el archivo **en local** y reescribirlo a `--body -` enviando su contenido por `stdin` al proceso remoto.
   - Propagar `stdout`, `stderr` y el exit code remoto (mapeando fallo de transporte SSH `255` o error al lanzar `ssh` a exit `1` con mensaje claro).
   - Permitir inyectar el binario/runner SSH en `runtime` para pruebas unitarias/E2E deterministas sin red.

## 3. Fuera de alcance (Out of Scope)

- Servidor HTTP `sy server` ni transporte `http://` / `https://` (`ISSUE-003`).
- Gestión de llaves SSH o implementación SSH en Go puro (`golang.org/x/crypto/ssh`).
- Cambios en SQLite o `core.App`.

## 4. Archivos permitidos

- `internal/core/workspace.go`
- `internal/core/workspace_test.go`
- `internal/cli/root.go`
- `internal/cli/init.go`
- `internal/cli/base_test.go`
- `internal/cli/remote.go`
- `internal/cli/remote_test.go`
- `internal/cli/flags.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - `sy init --remote ssh://...` creando solo `.shipyard/config.yaml` (sin `shipyard.db`) y rechazo de URL inválida
  - Precedencia `--remote > SY_REMOTE > config.yaml`
  - Parseo y validación de URLs `ssh://` (con/sin user y port, rechazo de `-` leading y esquemas inválidos)
  - POSIX quoting de `SY_DIR`, `SY_USER` y args con espacios/comillas
  - Traducción de `--body-file` local a `--body -` por `stdin`
  - Propagación de `stdout`, `stderr` y exit codes (`0`, `2`, `3`, `4`, y fallo SSH)
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
