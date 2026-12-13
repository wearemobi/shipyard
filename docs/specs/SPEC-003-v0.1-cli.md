---
type: spec
key: SPEC-003
title: CLI Base (root, output, init, project)
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 3/7
depends_on:
  - SPEC-002
---

# SPEC-003: CLI Base (`root`, `output`, `init`, `project`)

## 1. Contexto

Con el store (`SPEC-001`) y `*core.App` (`SPEC-002`) listos, este primer mini-SPEC de CLI levanta la base de `sy` con `spf13/cobra`: flags globales (`--json`, `--user`), envelope `Response[T]`, helpers compartidos de flags (`ListFilter`), mapeo determinista de errores a exit codes, `sy init` y `sy project`.

---

## 2. Alcance

### Incluido
- `cmd/sy/main.go` minimalista (`os.Exit(cli.Execute(...))`).
- `root.go` (`SilenceUsage: true`, `SilenceErrors: true`, `--json`, `--user`).
- `output.go` (`Response[T]`, tablas legibles, salida `--md`, mapeo de errores a exit codes).
- `flags.go` (helpers reutilizables para `ListFilter` y `--body`/`--body-file`).
- Comandos `sy init` y `sy project` (`create`, `list`, `show`).

### Excluido
- Comandos `issue`, `spec` (`SPEC-004`) y `task`, `sprint`, `ops` (`SPEC-005`).

### Archivos previstos

```text
go.mod
go.sum
cmd/sy/main.go
internal/cli/root.go
internal/cli/output.go
internal/cli/flags.go
internal/cli/init.go
internal/cli/project.go
internal/cli/base_test.go
```

---

## 3. Diseño Técnico

### 3.1 Flags globales y helpers (`root.go`, `flags.go`)

| Elemento | Tipo / Firma | Propósito |
| :--- | :--- | :--- |
| `--json` | `bool` (persistente) | Emite `Response[T]` JSON en `stdout` |
| `--user` | `string` (persistente) | Sobrescribe usuario (`--user` > `SY_USER` > `config.yaml`) |
| `PersistentPreRunE` | hook en `root.go` | Descubre `.shipyard/` y arma `*core.App` con `WithUserContext` (se omite en `sy init` y `help`) |
| `BindListFlags(cmd, &opts)` | helper Cobra (`flags.go`) | Registra `--status`, `--namespace`, `--release`, `--assignee`, `--project`, `--sprint`, `--limit`, `--offset`, `--sort`, `--desc`; resuelve `--project`/`--sprint` a IDs vía `GetProject`/`GetSprint` |
| `ReadBody(body, bodyFile, stdin)` | helper I/O (`flags.go`) | Lee `--body-file` o `--body -` (`stdin`) |

### 3.2 Comandos de este slice

| Comando | Args | Flags principales | Acción |
| :--- | :--- | :--- | :--- |
| `sy init` | — | `--user <handle>` | `core.InitWorkspace` → `sqlite.Open` → `Store.Migrate` |
| `sy project create` | `<slug>` | `--name` *(req)*, `--repo`, `--namespace`, `--metadata` | `CreateProject` |
| `sy project list` | — | — | `ListProjects` |
| `sy project show` | `<ref>` | — | `GetProject` |
| `sy project update` | `<ref>` | `--name`, `--repo`, `--status`, `--namespace`, `--metadata`, `--if-version` | `UpdateObject` |

### 3.3 Salida y Exit Codes (`output.go`)

| Error `core` | Código JSON | Exit Code |
| :--- | :--- | :---: |
| `nil` | — | `0` |
| `ErrInvalidInput` | `INVALID_INPUT` | `2` |
| `ErrNoWorkspace` | `NO_WORKSPACE` | `2` |
| `ErrNotFound` | `NOT_FOUND` | `3` |
| `ErrConflict` | `CONFLICT` | `4` |
| `ErrLocked` | `LOCKED` | `5` |
| Otros | `INTERNAL` | `1` |

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-009` | `build` | Root Cobra, `output.go`, `flags.go`, `init` y `project` + tests | `SPEC-002` |
| `TASK-010` | `review` | Review PR 3/7 contra DoD (`SPEC-003`) | `TASK-009` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde en `internal/cli/base_test.go`:
  - `TestCLIInitAndProjectJSON`: `init` → `project create` → `project list` → `project show` → `project update` con `--json` validando `Response[T]` (`ok: true`).
  - `TestCLIErrorExitCodes`: valida `NO_WORKSPACE` (`2`), `NOT_FOUND` (`3`), `INVALID_INPUT` (`2`).
- [ ] Comandos obligatorios en verde:
  - `CGO_ENABLED=0 go build ./cmd/sy`
  - `go vet ./...`
  - `go test -race -v ./internal/cli/...`

---

## 6. Anexos (Contratos Go y salida `--json`)

### 6.1 Contratos CLI (`internal/cli/`)

```go
package cli

import (
	"context"
	"io"

	"github.com/spf13/cobra"
	"github.com/wearemobi/shipyard/internal/core"
)

// Execute es el único punto de entrada llamado por cmd/sy/main.go y por cli_test.go.
func Execute(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int

// ListFlags captura flags compartidos de listado antes de resolver Project/Sprint a IDs.
type ListFlags struct {
	Status    string
	Namespace string
	Release   string
	Assignee  string
	Project   string
	Sprint    string
	Limit     int
	Offset    int
	SortBy    string
	SortDesc  bool
}

func BindListFlags(cmd *cobra.Command, f *ListFlags)
func (f ListFlags) ToFilter(ctx context.Context, app *core.App) (core.ListFilter, error)
func ReadBody(body, bodyFile string, stdin io.Reader) (*string, error)
func ExitCode(err error) int

type Response[T any] struct {
	OK    bool       `json:"ok"`
	Data  *T         `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
```

### 6.2 Ejemplo de envelope `--json`

Éxito:
```json
{
  "ok": true,
  "data": {
    "key": "PROJ-001",
    "slug": "shipyard",
    "status": "active",
    "version": 1
  }
}
```

Error:
```json
{
  "ok": false,
  "error": {
    "code": "NOT_FOUND",
    "message": "project not found: unknown"
  }
}
```
