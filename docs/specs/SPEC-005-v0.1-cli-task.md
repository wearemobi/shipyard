---
type: spec
key: SPEC-005
title: CLI Tasks (task)
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 5/7
depends_on:
  - SPEC-004
---

# SPEC-005: CLI Tasks (`task`)

## 1. Contexto

Sobre `SPEC-004`, este mini-SPEC agrega la gestión de tareas (`sy task`: `create`, `list`, `show`, `update`, `claim`, `release`) incluyendo `task_type`, `external_ref` (URL de PR/rama) y `--body`/`--body-file`.

---

## 2. Alcance

### Incluido
- Comandos `sy task` (`create`, `list`, `show`, `update`, `claim`, `release`).
- Reutilización de `BindListFlags`, `ToFilter`, `ReadBody`, `Response[T]` y `ExitCode` de `SPEC-003`; salida vía `cmd.OutOrStdout()`.

### Excluido
- `sprint`, `link`/`unlink`, `board`, `review` (`SPEC-006`) y `search`, `log` (`SPEC-007`).

### Archivos previstos

```text
internal/cli/root.go          # registrar subcomando task
internal/cli/task.go
internal/cli/task_test.go
```

---

## 3. Diseño Técnico

| Comando | Args | Flags principales | Acción |
| :--- | :--- | :--- | :--- |
| `sy task create` | — | `--type <triage\|build\|review\|chore>` *(req)*, `--title` *(req)*, `--spec`, `--issue`, `--project`, `--body` \| `--body-file`, `--ref`, `--assignee`, `--sprint`, `--metadata` | `CreateTask` |
| `sy task list` | — | `--type`, `BindListFlags` + `ToFilter` | `ListTasks` |
| `sy task show` | `<key>` | `--md`, `--version` | `GetTask` |
| `sy task update` | `<key>` | `--status`, `--ref`, `--assignee`, `--body` \| `--body-file`, `--metadata`, `--if-version` | `UpdateObject` |
| `sy task claim` | `<key>` | — | `ClaimTask` |
| `sy task release` | `<key>` | — | `ReleaseTask` |

- **`--body` / `--body-file`:** excluyentes entre sí (`MarkFlagsMutuallyExclusive("body", "body-file")`).
- **Validadores `Args`:** `list` usa `cobra.NoArgs`; `show`, `update`, `claim`, `release` usan `cobra.ExactArgs(1)`.

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-013` | `build` | Comandos `sy task` + tests | `SPEC-004` |
| `TASK-014` | `review` | Review PR 5/7 contra DoD (`SPEC-005`) | `TASK-013` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde en `internal/cli/task_test.go` (vía `cli.Execute` en directorio temporal):
  - `TestCLITaskCreateUpdateAndShowMD`: `task create --ref` → `task update` → `task show --md` / `--json` (`Response[T]`) y `--if-version` devolviendo exit `4` (`CONFLICT`).
  - `TestCLITaskClaimAndRelease`: `sy task claim`, conflicto en segundo claim (exit `4`) y `sy task release`.
- [ ] Comandos obligatorios en verde:
  - `go vet ./...`
  - `go test -race -v ./internal/cli/...`
