---
type: spec
key: SPEC-006
title: CLI Sprint, Links, Board y Review
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 6/7
depends_on:
  - SPEC-005
---

# SPEC-006: CLI Sprint, Links, Board y Review

## 1. Contexto

Sobre `SPEC-005`, este mini-SPEC habilita el flujo operativo diario de planificación, dependencias y cola de revisión: `sy sprint`, `sy link`/`unlink`, `sy board` y `sy review`.

---

## 2. Alcance

### Incluido
- Comandos `sy sprint` (`create`, `list`, `show`, `update`).
- Comandos `sy link`, `sy unlink`, `sy board` y `sy review`.
- Reutilización de `ToFilter`, `Response[T]` y `ExitCode` de `SPEC-003`; salida vía `cmd.OutOrStdout()`.

### Excluido
- `sy search` y `sy log` (`SPEC-007`).

### Archivos previstos

```text
internal/cli/root.go          # registrar subcomandos sprint, link, unlink, board, review
internal/cli/sprint.go
internal/cli/board.go
internal/cli/board_test.go
```

---

## 3. Diseño Técnico

| Comando | Args | Flags principales | Acción |
| :--- | :--- | :--- | :--- |
| `sy sprint create` | — | `--title` *(req)*, `--goal` *(req)*, `--acceptance`, `--starts`, `--ends`, `--release`, `--metadata` | `CreateSprint` |
| `sy sprint list` | — | — | `ListSprints` |
| `sy sprint show` | `<key>` | — | `GetSprint` |
| `sy sprint update` | `<key>` | `--status`, `--goal`, `--acceptance`, `--starts`, `--ends`, `--if-version` | `UpdateObject` |
| `sy link` | `<src> <link_type> <dst>` | `link_type`: `links_to\|blocks\|duplicates\|supersedes` | `Link` |
| `sy unlink` | `<src> <link_type> <dst>` | `link_type`: `links_to\|blocks\|duplicates\|supersedes` | `Unlink` |
| `sy board` | — | `--sprint`, `--project`, `--assignee` *(vía `ToFilter`)* | `Board` |
| `sy review` | — | `--assignee` | `ReviewQueue` |

- **Validadores `Args`:** `sprint list`, `board`, `review` usan `cobra.NoArgs`; `sprint show`/`update` usan `cobra.ExactArgs(1)`; `link`/`unlink` usan `cobra.ExactArgs(3)`.

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-015` | `build` | Comandos `sprint`, `link`, `board`, `review` + tests | `SPEC-005` |
| `TASK-016` | `review` | Review PR 6/7 contra DoD (`SPEC-006`) | `TASK-015` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde en `internal/cli/board_test.go` (vía `cli.Execute` en directorio temporal):
  - `TestCLISprintBoardAndReview`: `sprint create/list/show/update`, `board` agrupado por columnas y `review` listando tareas `in_review` con `external_ref` (modo humano y `--json`).
  - `TestCLILinkAndUnlink`: `sy link` (`links_to`, `blocks`), `sy unlink`, y error `INVALID_INPUT` (`2`) ante `link_type` inválido o auto-enlace.
- [ ] Comandos obligatorios en verde:
  - `go vet ./...`
  - `go test -race -v ./internal/cli/...`
