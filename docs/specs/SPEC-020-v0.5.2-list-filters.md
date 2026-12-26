---
type: spec
key: SPEC-020
title: List filters end-to-end (project, scope, mode)
project: shipyard
issues:
  - ISSUE-030
release: v0.5.2
status: approved
author: carlos
---

# SPEC-020: List filters end-to-end (`project`, `scope`, `mode`)

## 1. Contexto

Al auditar v0.5.1 se reprodujeron dos bugs de listados (`ISSUE-030`):

- `--project` en `sy wiki|skill|profile|memory|testcase|testsuite list` se valida pero se ignora: la CLI resuelve el proyecto y el store no lo pasa a la query, por lo que devuelve objetos de otros proyectos. En los `create` de knowledge (`wiki`, `skill`, `profile`, `memory`) el flag `--project` es decorativo: no enlaza el objeto.
- `sy memory list --scope` y `sy testcase list --mode` filtran en la CLI **después** de paginar en el store: el `Total` es incorrecto y faltan filas cuando hay más resultados que el límite de página.
- `CreateWiki/Skill/Profile/Memory` no reciben `ProjectRef`, por lo que `--project` no deja link `links_to` al proyecto.

## 2. Alcance (In Scope)

1. **Filtros de store/queries (`internal/store/sqlite/queries/qa.sql`, `knowledge.sql`, `internal/store/sqlite/store.go`):**
   - Agregar a `ListTestcases`, `ListTestsuites`, `ListWikis`, `ListSkills`, `ListProfiles`, `ListMemories` el predicado de proyecto:
     `EXISTS (SELECT 1 FROM links l WHERE l.src_oid = o.id AND l.dst_oid = sqlc.narg('project_id') AND l.link_type = 'links_to')`.
   - Pasar `ProjectID` desde `core.ListFilter` en esos seis métodos del reader.
   - `ListMemories`: pasar `filter.Scope` real a la query (`scope` ya existe en la query; hoy el store pasa `nil`).
   - `ListTestcases`: agregar filtro opcional `mode` a la query y pasarlo desde el filtro.
   - Regenerar `sqlcdb/*` con `sqlc generate` y commitearlo.
2. **Core (`internal/core/models.go`, `knowledge.go`, `qa.go`):**
   - Agregar `Scope *string` y `Mode *TestcaseMode` a `ListFilter` (campos opcionales; solo los usan memories/testcases).
   - `CreateWikiInput`, `CreateSkillInput`, `CreateProfileInput`, `CreateMemoryInput`: agregar `ProjectRef *string`.
   - Dentro del mismo `a.store.Write` de cada create: si `ProjectRef` viene, resolver el proyecto con `tx.GetProjectByKeyOrSlug` e insertar el link `links_to` al proyecto. Enlazar en el mismo transaction: un proyecto inexistente debe abortar todo (sin objeto, content ni activity huérfanos). Incluir el link en `Detail.Links`.
   - `ListMemories` y `ListTestcases` deben propagar `Scope`/`Mode` al store (sin filtrado posterior en CLI).
3. **CLI (`internal/cli/knowledge.go`, `qa.go`):**
   - En los `list` de wiki/skill/profile/memory/testcase/testsuite: resolver el proyecto y pasar `ProjectID` en `core.ListFilter` (no solo validar).
   - En los `create` de wiki/skill/profile/memory: pasar `ProjectRef: optionalFlag(project)` al input del core; eliminar la validación local que solo descartaba el valor.
   - `memory list --scope`: pasar `Scope` en el filtro y eliminar el filtrado en memoria sobre `page.Items`.
   - `testcase list --mode`: pasar `Mode` en el filtro y eliminar el filtrado en memoria sobre `page.Items`.
4. **Tests de regresión (TDD):**
   - Primer caso debe fallar antes del fix: crear `p1` y `p2`; crear testcase/wiki en `p1`; `list --project p2` devuelve vacío y `list --project p1` devuelve solo los de `p1`.
   - Crear con `--project p1` genera link `links_to` al proyecto; crear con proyecto inexistente falla y no deja objeto/activity/sequence incrementada.
   - `memory list --scope` y `testcase list --mode` con más filas que el límite de página devuelven `Total` correcto y la página correcta.
   - Cubrir los seis tipos: testcase, testsuite, wiki, skill, profile, memory.

## 3. Fuera de alcance (Out of Scope)

- Exponer flags nuevos (`--tag`, `--sprint`, `--limit`, `--offset`, `--sort`) en comandos de knowledge/QA que hoy no los tienen.
- Pertenencia transitiva de proyectos (`task -> spec -> issue -> project`): el filtro usa links directos `links_to`, consistente con `ListObjects`/`ListGoals`.
- Cambios de esquema o migraciones.
- Cambios a la semántica de `resolveParents` o a otros comandos.

## 4. Archivos permitidos

- `internal/core/models.go`
- `internal/core/knowledge.go`
- `internal/core/qa.go`
- `internal/store/sqlite/queries/qa.sql`
- `internal/store/sqlite/queries/knowledge.sql`
- `internal/store/sqlite/sqlcdb/qa.sql.go`
- `internal/store/sqlite/sqlcdb/knowledge.sql.go`
- `internal/store/sqlite/store.go`
- `internal/cli/knowledge.go`
- `internal/cli/qa.go`
- `internal/core/knowledge_test.go`
- `internal/core/qa_test.go`
- `internal/store/sqlite/store_test.go`
- `internal/cli/knowledge_test.go`
- `internal/cli/qa_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Filtro `--project` en `testcase`, `testsuite`, `wiki`, `skill`, `profile` y `memory` list (incluido caso vacío y proyecto inexistente)
  - `--project` en create de wiki/skill/profile/memory crea link `links_to` y es transaccional (proyecto inexistente no deja huérfanos)
  - `memory list --scope` y `testcase list --mode` con paginación: `Total` y página correctos
- [ ] `go test ./internal/store/sqlite/...` cubre los nuevos filtros de queries.
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
