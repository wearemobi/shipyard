---
type: spec
key: SPEC-017
title: Enrichment Schema, Store & Core (tag, goal, comment)
project: shipyard
issues:
  - ISSUE-025
  - ISSUE-026
  - ISSUE-027
release: v0.5.0
status: approved
author: carlos
---

# SPEC-017: Enrichment Schema, Store & Core (`tag`, `goal`, `comment`)

## 1. Contexto

Para `v0.5.0` necesitamos enriquecer el modelo sin tocar los servicios ya entregados (`ISSUE-025`, `ISSUE-026`, `ISSUE-027`): etiquetas planas (`tag`) reutilizables sobre cualquier `Object`, el tipo de trabajo `Goal` para agrupar trabajo entre proyectos y comentarios planos (`Comment`, non-Object) adjuntos a cualquier objeto. Esta SPEC cubre esquema SQLite, queries `sqlc`, contratos `core` y casos de uso; la interfaz CLI queda en `SPEC-018`.

## 2. Alcance (In Scope)

1. **Migración incremental `0004_enrichment.sql` (`user_version = 4`):**
   - Registrar `{4, "migrations/0004_enrichment.sql"}` en `Store.Migrate` (`internal/store/sqlite/store.go`).
   - Actualizar `sqlc.yaml` para incluir `0004_enrichment.sql`.
   - Sembrar en `type_statuses` para `goal`: `active`, `achieved`, `archived`.
   - Sembrar en `sequences`: `goal` (`1`), `comment` (`1`).
   - Tablas:
     - `tags (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, created_at TEXT NOT NULL)`.
     - `object_tags (oid TEXT NOT NULL, tag_id TEXT NOT NULL, created_at TEXT NOT NULL, PRIMARY KEY (oid, tag_id), FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE, FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE)` con índice `(tag_id, oid)`.
     - `goals (oid TEXT PRIMARY KEY, type TEXT NOT NULL DEFAULT 'goal' CHECK (type = 'goal'), FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE)`.
     - `comments (id TEXT PRIMARY KEY, key TEXT NOT NULL UNIQUE, oid TEXT NOT NULL, author TEXT NOT NULL, body TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE, FOREIGN KEY (author) REFERENCES users (handle))` con índice `(oid, created_at ASC, key ASC)`.
2. **Modelos (`internal/core/models.go`):**
   - `TypeGoal ObjectType = "goal"`.
   - `Goal struct { Object }`.
   - `Tag struct { ID string; Name string; CreatedAt string }` y `TagUsage struct { Name string; ObjectCount int }`.
   - `Comment struct { ID, Key, OID, ObjectKey, Author, Body, CreatedAt, UpdatedAt string }` (registro non-Object, sin `status` ni `version`).
   - `ListFilter` agrega `Tag *string`.
   - `keyPrefix` agrega `TypeGoal -> "GOAL"`; `defaultStatus(TypeGoal) -> "active"`.
3. **Queries `sqlc` y `sqlite.Store`:**
   - Agregar `internal/store/sqlite/queries/enrichment.sql` y regenerar `sqlcdb` con `/home/cq/go/bin/sqlc generate`.
   - `core.Reader`:
     - Goals: `GetGoalByKey`, `ListGoals(ListFilter) (Page[Goal], error)`.
     - Tags: `ListObjectTags(objectOID) ([]Tag, error)` (orden por `name`), `ListTags() ([]TagUsage, error)` (orden por `name`, incluye conteo de objetos), `GetTagByName(name)`.
     - Comments: `GetCommentByKey(key)`, `ListComments(objectOID) ([]Comment, error)` (orden cronológico `created_at ASC, key ASC`, con `object_key` resuelto vía join a `objects`).
   - `core.Writer` / writers específicos:
     - `GoalWriter { InsertGoal(ctx, Goal) error }`.
     - `TagWriter { InsertTag(ctx, Tag) error; AddObjectTag(ctx, oid, tagID, now string) error; RemoveObjectTag(ctx, oid, tagID string) error; DeleteTagIfUnused(ctx, tagID string) error }`.
     - `CommentWriter { InsertComment(ctx, Comment) error; UpdateCommentBody(ctx, id, body, now string) error; DeleteComment(ctx, id string) error }`.
   - Filtro `Tag` en queries existentes `ListObjects` y `SearchObjects` (`queries/objects.sql`) y `ListTasks` (`queries/tasks.sql`), además de `ListGoals`: `EXISTS` sobre `object_tags JOIN tags` comparando `name` normalizado; `NULL` no filtra.
4. **Servicios de dominio (`internal/core/enrichment.go`):**
   - **Goals:**
     - `CreateGoalInput {Title, Body, Namespace, Release, Assignee, Metadata}`; `CreateGoal` crea `GOAL-NNN` en `active`, cuerpo Markdown v1 en `contents`, actividad `create`.
     - `GetGoal(ctx, key) (*Detail[Goal], error)` con contenido y links; `ListGoals(ctx, filter)`.
     - Updates vía `App.UpdateObject` existente (`title`, `status`, `body` versionado, `assignee`, `--if-version`).
   - **Tags:**
     - Normalización canónica `NormalizeTagName`: `TrimSpace`, minúsculas, no vacío, máx. 64 chars, sin espacios, patrón `^[a-z0-9][a-z0-9._:/-]*$`; inválido → `ErrInvalidInput`.
     - `AddTags(ctx, objectKey string, names []string) (*ObjectTags, error)`: resuelve el `Object` (cualquier tipo), deduplica nombres normalizados, crea tags faltantes, asocia de forma idempotente y registra actividad `tag` (`field="tags"`, `new=<name>`, summary `tag <name> added`) solo cuando se agrega de nuevo.
     - `RemoveTags(ctx, objectKey string, names []string) (*ObjectTags, error)`: si el objeto, el tag o la asociación no existen → `ErrNotFound`; elimina asociación, poda el tag huérfano (`DeleteTagIfUnused`) y registra actividad `tag` (`old=<name>`, summary `tag <name> removed`).
     - `ListObjectTags(ctx, objectKey)` y `ListTags(ctx)`; `ObjectTags { Object string `json:"object"`; Tags []string `json:"tags"` }` ordenado alfabéticamente.
   - **Comments:**
     - `AddCommentInput {ObjectKey, Body}`; `AddComment` valida body no vacío, resuelve el objeto destino (cualquier tipo, `ErrNotFound` si no existe), crea `COMMENT-NNN`, `ensureActor` como autor, registra actividad `comment` sobre el `oid` destino (summary `COMMENT-NNN added`).
     - `GetComment(ctx, key)`, `ListComments(ctx, objectKey)`.
     - `UpdateComment(ctx, key, body)` valida body no vacío, actualiza `updated_at` y registra actividad `comment` sobre el objeto destino (summary `COMMENT-NNN updated`). Sin enforcement de autoría (auth diferida).
     - `DeleteComment(ctx, key)` elimina el registro y registra actividad `comment` sobre el objeto destino (summary `COMMENT-NNN deleted`); la secuencia no se reutiliza.
   - Normalizar `ListFilter.Tag` en `App.Board`, `App.Search`, `App.ListObjects` y `App.ListTasks` antes de consultar (tag inválido → `ErrInvalidInput`).

## 3. Fuera de alcance (Out of Scope)

- Subcomandos CLI `sy tag`, `sy goal`, `sy comment` y flags `--tag` (`SPEC-018`).
- `attachments`, Postgres adapter, auth, `worker`, `sy mcp` y columnas Kanban configurables (`ISSUE-013`).
- Threading/replies en comentarios, edición colaborativa en tiempo real, búsqueda de comentarios y exportación Markdown de comentarios.
- Colores, jerarquía o renombrado de tags; versionado de comentarios en `contents` (`contents` solo para `Goal`).

## 4. Archivos permitidos

- `sqlc.yaml`
- `internal/store/sqlite/migrations/0004_enrichment.sql`
- `internal/store/sqlite/queries/enrichment.sql`
- `internal/store/sqlite/queries/objects.sql`
- `internal/store/sqlite/queries/tasks.sql`
- `internal/store/sqlite/sqlcdb/*` (regenerado con `sqlc generate`)
- `internal/store/sqlite/store.go`
- `internal/store/sqlite/store_test.go`
- `internal/core/models.go`
- `internal/core/store.go`
- `internal/core/app.go`
- `internal/core/enrichment.go`
- `internal/core/enrichment_test.go`
- `internal/core/views.go`
- `internal/core/work.go`

## 5. Definition of Done (DoD)

- [ ] `/home/cq/go/bin/sqlc generate` no deja cambios sin regenerar.
- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Migración incremental `v1 -> v2 -> v3 -> v4` preservando datos existentes
  - `Goal`: creación `GOAL-001` en `active`, cuerpo versionado, estados válidos (`active`/`achieved`/`archived`), `ListGoals`, `--if-version` (`CONFLICT`)
  - `Tag`: normalización/slug inválido (`INVALID_INPUT`), `AddTags` idempotente, dedupe, `RemoveTags` (`NOT_FOUND`), poda de tags huérfanos, `ListTags` con conteos y filtro `Tag` en `ListObjects`/`SearchObjects`/`ListTasks`/`ListGoals`
  - `Comment`: `COMMENT-NNN` secuencial, orden cronológico, alta/edición/borrado, actividad registrada en `activity_log` del objeto destino, `NOT_FOUND` en objeto/comentario inexistente, body vacío `INVALID_INPUT`
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
