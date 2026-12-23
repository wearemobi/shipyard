---
type: spec
key: SPEC-018
title: Enrichment CLI (tag, goal, comment)
project: shipyard
issues:
  - ISSUE-025
  - ISSUE-026
  - ISSUE-027
release: v0.5.0
status: approved
author: carlos
depends_on:
  - SPEC-017
---

# SPEC-018: Enrichment CLI (`sy tag`, `sy goal`, `sy comment`)

## 1. Contexto

Sobre los servicios de `SPEC-017`, necesitamos exponer la interfaz CLI humana y `--json` para etiquetas, goals y comentarios (`ISSUE-025`, `ISSUE-026`, `ISSUE-027`), además de agregar el filtro `--tag` a `board`, `search` y los listados de `issue`/`spec`/`task`.

## 2. Alcance (In Scope)

1. **`sy tag` (`internal/cli/enrichment.go`):**
   - `sy tag add <OBJECT-KEY> <tag> [<tag>...]` (crea tags faltantes, idempotente; imprime `ObjectTags`).
   - `sy tag remove <OBJECT-KEY> <tag> [<tag>...]` (`NOT_FOUND` si no existe la asociación; imprime `ObjectTags`).
   - `sy tag list [<OBJECT-KEY>]`: sin argumento lista tags con conteo (`TAG COUNT`); con objeto lista sus tags (tabla `TAG`); en `--json` emite `Response[[]core.TagUsage]` o `Response[[]string]`/`Response[core.ObjectTags]` de forma estable.
2. **`sy goal` (`internal/cli/enrichment.go`):**
   - `sy goal create --title <t> [--body|--body-file] [--namespace <ns>] [--release <r>] [--assignee <u>] [--metadata <m>]`.
   - `sy goal list` con flags de `BindListFlags` (`--status`, `--namespace`, `--release`, `--assignee`, `--project`, `--sprint`, `--limit`, `--offset`, `--sort`, `--desc`).
   - `sy goal show <KEY> [--md] [--version <n>] [--expand]`.
   - `sy goal update <KEY> [--title] [--status] [--body|--body-file] [--assignee] [--if-version]`.
   - El trabajo se agrupa con el comando existente `sy link <obj> links_to GOAL-NNN`; `sy goal show --expand` muestra los objetos enlazados.
3. **`sy comment` (`internal/cli/enrichment.go`):**
   - `sy comment add <OBJECT-KEY> [--body <text>|--body-file <file>]` (soporta `--body -` por stdin; imprime el comentario creado).
   - `sy comment list <OBJECT-KEY>` (orden cronológico; salida humana con bloque por comentario `KEY AUTHOR CREATED_AT` + body, `--json` devuelve `Response[[]core.Comment]`).
   - `sy comment show <COMMENT-KEY>`.
   - `sy comment update <COMMENT-KEY> [--body <text>|--body-file <file>]`.
   - `sy comment delete <COMMENT-KEY>` (humano imprime confirmación; `--json` devuelve `{"key":"COMMENT-NNN","deleted":true}`).
4. **Filtro `--tag` (`internal/cli/flags.go`, `board.go`, `search.go`):**
   - Agregar `Tag string` a `ListFlags` y `--tag <name>` en `BindListFlags` (impacta `sy issue list`, `sy spec list`, `sy task list`), `sy board` y `sy search`.
   - Propagar `Tag: optionalFlag(f.Tag)` a `core.ListFilter`; el filtro no altera la paginación existente.
5. **Registro en `root.go`:**
   - Registrar `newTagCmd(rt)`, `newGoalCmd(rt)` y `newCommentCmd(rt)` en `internal/cli/root.go`.

## 3. Fuera de alcance (Out of Scope)

- Cambios de esquema, queries `sqlc` o reglas de dominio (`SPEC-017`).
- Flags `--tag` en comandos de conocimiento (`wiki`/`skill`/`profile`/`memory`) o QA (`testcase`/`testsuite`).
- Edición/borrado interactivo, replies/threading, reacciones o `sy search` sobre bodies de comentarios.
- `attachments`, Postgres adapter, auth, `worker`, `sy mcp`.

## 4. Archivos permitidos

- `internal/cli/root.go`
- `internal/cli/enrichment.go`
- `internal/cli/enrichment_test.go`
- `internal/cli/flags.go`
- `internal/cli/board.go`
- `internal/cli/search.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Flujo E2E humano y `--json` de `sy tag add/remove/list` (incluido tag inválido `INVALID_INPUT` y `NOT_FOUND` al remover inexistente)
  - Filtro `--tag` en `sy board`, `sy search`, `sy issue list`, `sy spec list` y `sy task list`
  - Flujo E2E de `sy goal create/list/show --md --expand/update` y agrupación de `ISSUE`/`SPEC`/`TASK` vía `sy link ... links_to GOAL-...`
  - Flujo E2E de `sy comment add/list/show/update/delete` con `--body`, `--body-file` y `--body -`
  - Errores determinísticos (`INVALID_INPUT`, `NOT_FOUND`, `CONFLICT`) y `sy log <OBJECT>` mostrando eventos de tags/comentarios
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
