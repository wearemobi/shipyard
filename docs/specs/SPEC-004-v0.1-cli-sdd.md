---
type: spec
key: SPEC-004
title: CLI SDD (issue, spec)
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 4/7
depends_on:
  - SPEC-003
---

# SPEC-004: CLI SDD (`issue`, `spec`)

## 1. Contexto

Sobre la base CLI de `SPEC-003`, este mini-SPEC agrega los comandos de especificación y backlog (`sy issue` y `sy spec`), incluyendo lectura Markdown (`--md`) y carga de cuerpos desde archivo o `stdin` (`--body-file`, `--body -`).

---

## 2. Alcance

### Incluido
- Comandos `sy issue` (`create`, `list`, `show`, `update`).
- Comandos `sy spec` (`create`, `list`, `show`, `update`).
- Reutilización de `BindListFlags`, `ToFilter`, `ReadBody`, `Response[T]` y `ExitCode` de `SPEC-003`.
- Validadores Cobra (`ExactArgs(1)`, `NoArgs`) y salida exclusivamente vía `cmd.OutOrStdout()`.

### Excluido
- `task` (`SPEC-005`), `sprint`/`link`/`board`/`review` (`SPEC-006`) y `search`/`log` (`SPEC-007`).

### Archivos previstos

```text
internal/cli/root.go          # registrar subcomandos issue y spec
internal/cli/issue.go
internal/cli/spec.go
internal/cli/sdd_test.go
```

---

## 3. Diseño Técnico

| Comando | Args | Flags principales | Acción |
| :--- | :--- | :--- | :--- |
| `sy issue create` | — | `--project` *(req)*, `--type <feature\|bug\|chore>` *(req)*, `--title` *(req)*, `--body` \| `--body-file`, `--namespace`, `--release`, `--assignee`, `--sprint`, `--metadata` | `CreateIssue` |
| `sy issue list` | — | `BindListFlags` + `ToFilter` | `ListObjects` |
| `sy issue show` | `<key>` | `--md`, `--version` | `GetIssue` |
| `sy issue update` | `<key>` | `--status`, `--type`, `--title`, `--body` \| `--body-file`, `--release`, `--assignee`, `--metadata`, `--if-version` | `UpdateObject` |
| `sy spec create` | — | `--title` *(req)*, `--issue`, `--project`, `--body` \| `--body-file`, `--release`, `--namespace`, `--metadata` | `CreateSpec` |
| `sy spec list` | — | `BindListFlags` + `ToFilter` | `ListObjects` |
| `sy spec show` | `<key>` | `--md`, `--version` | `GetObject` |
| `sy spec update` | `<key>` | `--status`, `--title`, `--body` \| `--body-file`, `--release`, `--metadata`, `--if-version` | `UpdateObject` |

- **`--md` (`sy spec show <k> --md` / `sy issue show <k> --md`):** imprime `# <KEY>: <TITLE>\n\n<BODY>` en `cmd.OutOrStdout()`.
- **`--body` / `--body-file`:** excluyentes entre sí (`MarkFlagsMutuallyExclusive("body", "body-file")`).
- **Validadores `Args`:** `list` usa `cobra.NoArgs`; `show` y `update` usan `cobra.ExactArgs(1)`.

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-011` | `build` | Comandos `sy issue` y `sy spec` + tests | `SPEC-003` |
| `TASK-012` | `review` | Review PR 4/7 contra DoD (`SPEC-004`) | `TASK-011` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde en `internal/cli/sdd_test.go` (vía `cli.Execute` en directorio temporal):
  - `TestCLIIssueAndSpecFlow`: `issue create` → `spec create --body-file` → `spec update --body -` → `spec show --md` / `issue show --md` y validación `--json` (`Response[T]`).
  - `TestCLIConflictIfVersion`: `spec update --if-version 1` tras una actualización previa devuelve exit code `4` (`CONFLICT`).
- [ ] Comandos obligatorios en verde:
  - `go vet ./...`
  - `go test -race -v ./internal/cli/...`
