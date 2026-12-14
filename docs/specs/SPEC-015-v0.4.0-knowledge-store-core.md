---
type: spec
key: SPEC-015
title: Knowledge Schema, Store & Core (wiki, skill, profile, memory)
project: shipyard
issues:
  - ISSUE-021
release: v0.4.0
status: approved
author: carlos
---

# SPEC-015: Knowledge Schema, Store & Core (`wiki`, `skill`, `profile`, `memory`)

## 1. Contexto

Según `SHIPYARD.md`, la capa de conocimiento modela cuatro tipos de `Object` CTI que comparten versionado de cuerpos (`contents`), `links`, `search` y `activity_log` (`ISSUE-021`):
- **`Wiki`** (`WIKI-NNN`): páginas de conocimiento de larga vida (runbooks, arquitectura, guías).
- **`Skill`** (`SKILL-NNN`): instrucciones reutilizables en formato `SKILL.md` (con `slug` único).
- **`Profile`** (`PROFILE-NNN`): bundle de rol (ej. `robin`, `franky`, `nami`, con `slug` único) que agrupa instrucciones propias y enlaza `Skill`s (`profile_skills`) para inyectar contexto a un humano o agente.
- **`Memory`** (`MEMORY-NNN`): decisiones y contexto persistente (con `scope` opcional, ej. `workspace`, `project`, `architecture`).

## 2. Alcance (In Scope)

1. **Migración incremental `0003_knowledge.sql` (`user_version = 3`):**
   - Registrar `{3, "migrations/0003_knowledge.sql"}` en `Store.Migrate` (`internal/store/sqlite/store.go`).
   - Actualizar `sqlc.yaml` para incluir `0003_knowledge.sql`.
   - En `internal/store/sqlite/migrations/0003_knowledge.sql`:
     - Sembrar en `type_statuses`:
       - `wiki`: `draft`, `published`, `archived`
       - `skill`: `draft`, `active`, `deprecated`
       - `profile`: `draft`, `active`, `archived`
       - `memory`: `active`, `superseded`, `archived`
     - Sembrar en `sequences`: `wiki` (`1`), `skill` (`1`), `profile` (`1`), `memory` (`1`).
     - Tablas CTI:
       - `wikis (oid PRIMARY KEY, type DEFAULT 'wiki' CHECK(type='wiki'), slug TEXT NOT NULL UNIQUE)` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
       - `skills (oid PRIMARY KEY, type DEFAULT 'skill' CHECK(type='skill'), slug TEXT NOT NULL UNIQUE)` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
       - `profiles (oid PRIMARY KEY, type DEFAULT 'profile' CHECK(type='profile'), slug TEXT NOT NULL UNIQUE, role TEXT)` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
       - `profile_skills (profile_oid TEXT NOT NULL, skill_oid TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (profile_oid, skill_oid))` con FKs `ON DELETE CASCADE`.
       - `memories (oid PRIMARY KEY, type DEFAULT 'memory' CHECK(type='memory'), scope TEXT NOT NULL DEFAULT 'workspace')` con FK `(oid, type) -> objects(id, type) ON DELETE CASCADE`.
2. **Queries `sqlc` y `sqlite.Store`:**
   - Agregar `internal/store/sqlite/queries/knowledge.sql` y regenerar `sqlcdb` con `/home/cq/go/bin/sqlc generate`.
   - Implementar en `core.Reader` / `core.Writer` (`internal/core/store.go`) y `internal/store/sqlite/store.go`:
     - `InsertWiki`, `GetWikiByKeyOrSlug`, `ListWikis`
     - `InsertSkill`, `GetSkillByKeyOrSlug`, `ListSkills`
     - `InsertProfile`, `UpdateProfile`, `GetProfileByKeyOrSlug`, `ListProfiles`, `AddProfileSkill`, `RemoveProfileSkill`, `ListProfileSkills`
     - `InsertMemory`, `UpdateMemory`, `GetMemoryByKey`, `ListMemories`
3. **Modelos y servicios de dominio (`internal/core/models.go`, `internal/core/knowledge.go`):**
   - Constantes `TypeWiki`, `TypeSkill`, `TypeProfile`, `TypeMemory`.
   - Structs `Wiki`, `Skill`, `Profile`, `ProfileDetail` (incluye `Skills []Skill` ordenados + cuerpo propio), `Memory`.
   - Casos de uso en `core.App` (`internal/core/knowledge.go`):
     - `CreateWiki`, `GetWiki`, `ListWikis`
     - `CreateSkill`, `GetSkill`, `ListSkills`
     - `CreateProfile`, `GetProfile`, `ListProfiles`, `AddSkillToProfile`, `RemoveSkillFromProfile`, `RenderProfileBundle` (genera un documento Markdown listo para inyectar a un agente con el cuerpo del perfil + el último contenido de cada skill ordenado)
     - `CreateMemory`, `GetMemory`, `ListMemories`
     - Reutilizar `App.UpdateObject` existente para `status`/`title`/`body`/`metadata`/`assignee`/`--if-version` sobre los 4 tipos (DRY).

## 3. Fuera de alcance (Out of Scope)

- Subcomandos CLI `sy wiki`, `sy skill`, `sy profile`, `sy memory` y `sy spec --assignee` (`SPEC-016`).
- `sy mcp`, `worker`, `presets` y `transitions`.

## 4. Archivos permitidos

- `sqlc.yaml`
- `internal/store/sqlite/migrations/0003_knowledge.sql`
- `internal/store/sqlite/queries/knowledge.sql`
- `internal/store/sqlite/sqlcdb/*` (regenerado con `sqlc generate`)
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/models.go`
- `internal/core/store.go`
- `internal/core/app.go`
- `internal/core/knowledge.go`
- `internal/core/knowledge_test.go`

## 5. Definition of Done (DoD)

- [ ] `/home/cq/go/bin/sqlc generate` no deja cambios sin regenerar.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Migración incremental `v1 -> v2 -> v3` preservando datos existentes
  - CRUD + búsqueda por `key` o `slug` en `wiki`, `skill`, `profile` y `memory`
  - Asociación ordenada `AddSkillToProfile`/`RemoveSkillFromProfile` y `RenderProfileBundle`
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
