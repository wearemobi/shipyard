---
type: spec
key: SPEC-016
title: Knowledge CLI Commands & spec --assignee fix
project: shipyard
issues:
  - ISSUE-020
  - ISSUE-021
release: v0.4.0
status: approved
author: carlos
depends_on:
  - SPEC-015
---

# SPEC-016: Knowledge CLI Commands & `sy spec --assignee` Fix

## 1. Contexto

Sobre los servicios de `SPEC-015`, necesitamos exponer los subcomandos CLI (`sy wiki`, `sy skill`, `sy profile`, `sy memory`) con salida humana, `--md` y `--json` (`ISSUE-021`), además de resolver el hallazgo de dogfooding `ISSUE-020` agregando `--assignee` en `sy spec create` y `sy spec update`.

## 2. Alcance (In Scope)

1. **`sy wiki` (`internal/cli/knowledge.go`):**
   - `sy wiki create <slug> --title <t> [--project <p>] [--namespace <ns>] [--body|--body-file]`
   - `sy wiki list [--project <p>] [--status <s>]`
   - `sy wiki show <key|slug> [--md] [--version <n>] [--expand]`
   - `sy wiki update <key|slug> [--title] [--status] [--body|--body-file] [--if-version]`
2. **`sy skill` (`internal/cli/knowledge.go`):**
   - `sy skill create <slug> --title <t> [--project <p>] [--body|--body-file]` (soporta pasar un `SKILL.md` por `--body-file`)
   - `sy skill list [--project <p>] [--status <s>]`
   - `sy skill show <key|slug> [--md] [--version <n>] [--expand]`
   - `sy skill update <key|slug> [--title] [--status] [--body|--body-file] [--if-version]`
3. **`sy profile` (`internal/cli/knowledge.go`):**
   - `sy profile create <slug> --title <t> [--role <r>] [--project <p>] [--body|--body-file]`
   - `sy profile list [--project <p>] [--status <s>]`
   - `sy profile show <key|slug> [--md] [--bundle]` (`--bundle` imprime el Markdown combinado del perfil + sus skills ordenados vía `RenderProfileBundle`, listo para inyectar a un agente)
   - `sy profile update <key|slug> [--title] [--role] [--status] [--body|--body-file] [--if-version]`
   - `sy profile add-skill <profile-key|slug> <skill-key|slug> [--position <n>]`
   - `sy profile remove-skill <profile-key|slug> <skill-key|slug>`
4. **`sy memory` (`internal/cli/knowledge.go`):**
   - `sy memory create --title <t> [--scope <s|workspace>] [--project <p>] [--body|--body-file]`
   - `sy memory list [--project <p>] [--scope <s>] [--status <s>]`
   - `sy memory show <key> [--md] [--version <n>] [--expand]`
   - `sy memory update <key> [--title] [--scope] [--status] [--body|--body-file] [--if-version]`
5. **`ISSUE-020` — Flag `--assignee` en `sy spec` (`internal/cli/spec.go`):**
   - Agregar `--assignee string` en `sy spec create` (y propagar en `CreateSpecInput` si aún no está, o `UpdateObjectInput` en `sy spec update`).
   - En `sy spec list` y `sy spec show`, asegurar que se muestre `ASSIGNEE`.
6. **Registro en `root.go`:**
   - Registrar `newWikiCmd(rt)`, `newSkillCmd(rt)`, `newProfileCmd(rt)`, `newMemoryCmd(rt)` en `internal/cli/root.go`.

## 3. Fuera de alcance (Out of Scope)

- `sy mcp` (`ISSUE-022`) y `worker` (`ISSUE-023`).
- Sincronización bidireccional automática con `.agents/skills/` en disco (`v0.6`).

## 4. Archivos permitidos

- `internal/cli/root.go`
- `internal/cli/knowledge.go`
- `internal/cli/knowledge_test.go`
- `internal/cli/spec.go`
- `internal/cli/sdd_test.go`
- `internal/core/app.go` (solo si `CreateSpecInput` necesita `Assignee *string`)
- `internal/core/work.go` (solo si `CreateSpec` necesita pasar `Assignee`)

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Flujo E2E (humano, `--md`, `--bundle`, `--json`) de `wiki`, `skill`, `profile` (`add-skill`/`remove-skill`/`show --bundle`) y `memory`
  - `sy spec create --assignee robin` y `sy spec update SPEC-001 --assignee robin` reflejado en `sy spec show` y `sy board`
  - Errores determinísticos (`INVALID_INPUT`, `NOT_FOUND`, `CONFLICT`)
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
