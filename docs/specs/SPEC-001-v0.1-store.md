---
type: spec
key: SPEC-001
title: SQLite Store, Esquema y Contratos Go
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 1/7
---

# SPEC-001: SQLite Store, Esquema y Contratos Go

## 1. Contexto

Antes de implementar los servicios de negocio (`SPEC-002`) o el CLI (`SPEC-003`), `v0.1` necesita su base de persistencia SQLite con integridad estricta (CTI `JOINED`, `type_statuses`, `contents` versionados, `WAL` + `BEGIN IMMEDIATE`) y los contratos Go (`Reader`, `Writer`, `Transaction`, `Store`, modelos y errores centinela) que separan lecturas concurrentes, escrituras atómicas y dominio.

---

## 2. Alcance

### Incluido
- Inicialización de módulo Go (`go.mod`) con driver SQLite puro Go (`modernc.org/sqlite`, cero CGO).
- Descubrimiento hacia arriba de `.shipyard/` (`config.yaml` + `shipyard.db`) e inicialización (`InitWorkspace`).
- Esquema SQL embebido (`//go:embed migrations/*.sql`) en `0001_init.sql` y generación tipada con `sqlc` (`sqlc.yaml`, `queries/*.sql`, usando `sqlc.narg(...)` para filtros opcionales).
- Contratos en `internal/core/`: modelos, errores centinela (`ErrNotFound`, `ErrConflict`, `ErrInvalidInput`, `ErrNoWorkspace`, `ErrLocked`) e interfaces `Reader`, `Writer`, `Transaction` y `Store`.
- Implementación en `internal/store/sqlite/` con `var _ core.Store = (*Store)(nil)` y tests de integración (`go test -race ./...`).

### Excluido
- Lógica de casos de uso de `core.App` (`SPEC-002`).
- Comandos CLI / Cobra (`SPEC-003`).

### Archivos previstos

```text
go.mod
go.sum
internal/core/errors.go
internal/core/models.go
internal/core/store.go
internal/core/workspace.go
internal/core/workspace_test.go
internal/store/sqlite/migrations/0001_init.sql
internal/store/sqlite/queries/
internal/store/sqlite/sqlcdb/
internal/store/sqlite/store.go
internal/store/sqlite/store_test.go
sqlc.yaml
```

---

## 3. Diseño Técnico

### 3.1 Módulo Go, Workspace y Apertura SQLite

- **Módulo:** `github.com/wearemobi/shipyard` · **Go:** `1.27` (`go1.27.4` verificado en entorno).
- **Dependencias iniciales:** `modernc.org/sqlite` (sin CGO), `gopkg.in/yaml.v3` y `sqlc` (`engine: sqlite`, `sql_package: database/sql`, `sqlc.narg(...)` para filtros opcionales en `List*`/`Search*`).
- **PRAGMAs por conexión:** `journal_mode = WAL`, `foreign_keys = ON`, `busy_timeout = 5000`, y `SetMaxOpenConns(1)` para escrituras con `BEGIN IMMEDIATE`.

| Contrato | Archivo | Comportamiento |
| :--- | :--- | :--- |
| `InitWorkspace(dir, user)` | `internal/core/workspace.go` | Crea `.shipyard/config.yaml` y `.shipyard/shipyard.db` en `dir` |
| `DiscoverWorkspace(startDir)` | `internal/core/workspace.go` | Sube en el árbol de directorios estilo `.git`; devuelve `ErrNoWorkspace` si no encuentra `.shipyard/` |
| `ResolveUser(flagUser, ws)` | `internal/core/workspace.go` | Resuelve usuario por precedencia: `--user` > `SY_USER` > `config.yaml` (`user`) |
| `Open(ctx, dbPath)` | `internal/store/sqlite/store.go` | Abre SQLite, aplica PRAGMAs y retorna `*sqlite.Store` |

### 3.2 Errores centinela (`internal/core/errors.go`)

| Error | Mensaje | Cuándo se devuelve |
| :--- | :--- | :--- |
| `ErrNotFound` | `"not found"` | `sql.ErrNoRows` o key/slug inexistente |
| `ErrConflict` | `"conflict"` | Violación `UNIQUE`, `--if-version` desactualizado o `ClaimTask` ya tomado |
| `ErrInvalidInput` | `"invalid input"` | Tipo/estado inválido, parámetros vacíos o link no permitido |
| `ErrNoWorkspace` | `"no workspace found"` | No existe `.shipyard/` al subir desde `startDir` |
| `ErrLocked` | `"database locked"` | SQLite devuelve `SQLITE_BUSY` tras agotar `busy_timeout` |

### 3.3 Contratos de dominio (`internal/core/models.go`)

| Tipo / Enum | Valores / Campos clave | Propósito |
| :--- | :--- | :--- |
| `ObjectType` | `project`, `issue`, `spec`, `task`, `sprint` | Discriminador CTI en `objects.type` |
| `IssueType` | `feature`, `bug`, `chore` (defaults SDD) | Clasificación extensible de `issues.issue_type` |
| `TaskType` | `triage`, `build`, `review`, `chore` (defaults SDD) | Define el tipo de tarea y comportamiento externo (`external_ref`) |
| `ContentType` | `markdown`, `json`, `text` | Formato del cuerpo en `contents` |
| `LinkType` | `links_to`, `blocks`, `duplicates`, `supersedes` | Relación direccional estilo Jira + SDD en `links.link_type` |
| `Object` | `ID`, `Type`, `Key`, `Title`, `Namespace`, `Status`, `Release`, `Author`, `Assignee`, `Version`, `Metadata`, `ArchivedAt`, `CreatedAt`, `UpdatedAt` | Contrato base común a todo objeto |
| `Project` | `Object` + `Slug`, `RepoURL` | Producto o repositorio gestionado |
| `Issue` | `Object` + `IssueType` | Necesidad, bug o tarea de mantenimiento |
| `Task` | `Object` + `TaskType`, `ExternalRef` | Unidad atómica de trabajo (ej. build o review de PR) |
| `Sprint` | `Object` + `Goal`, `Acceptance`, `StartsAt`, `EndsAt` | Iteración time-boxed con objetivo observable |
| `Content` | `ID`, `OID`, `Version`, `ContentType`, `Body`, `Author`, `CreatedAt` | Revisión inmutable de cuerpo Markdown/JSON/text |
| `Link` | `ID`, `SrcOID`, `DstOID`, `LinkType`, `CreatedAt` | Enlace direccional entre dos `Object`s |
| `Activity` | `ID`, `OID`, `Actor`, `Action`, `Field`, `OldVal`, `NewVal`, `Summary`, `CreatedAt` | Evento append-only de auditoría |
| `ListFilter` | `Type`, `Status`, `Namespace`, `Release`, `Assignee`, `ProjectID`, `SprintID`, `Limit`, `Offset`, `SortBy`, `SortDesc` | Filtro, orden y paginación para lecturas |
| `Detail[T]` | `Item`, `Content`, `Links` | Detalle genérico con cuerpo y enlaces |
| `Page[T]` | `Items`, `Total`, `Limit`, `Offset` | Respuesta paginada genérica para listados |

### 3.4 Especificación de Interfaces (`internal/core/store.go`)

| Interfaz | Modo / Lock | Métodos | Responsabilidad |
| :--- | :--- | :--- | :--- |
| `Reader` | Solo lectura (WAL concurrente) | `IsValidStatus`, `GetObjectByID`, `GetObjectByKey`, `GetProjectByKeyOrSlug`, `GetIssueByKey`, `GetTaskByKey`, `GetSprintByKey`, `ListProjects`, `ListSprints`, `ListObjects`, `ListTasks`, `GetContent`, `ListLinks`, `SearchObjects`, `ListActivity` | Consultas paginadas/ordenadas sin bloqueo de escritura |
| `ObjectWriter` | Escritura (`BEGIN IMMEDIATE`) | `NextSequence`, `InsertObject`, `UpdateObject` | CRUD tabla base `objects` y secuencias |
| `ProjectWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertProject`, `UpdateProject` | Atributos tipados de `projects` |
| `IssueWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertIssue`, `UpdateIssue` | Atributos tipados de `issues` |
| `TaskWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertTask`, `UpdateTask`, `ClaimTask`, `ReleaseTask` | Atributos tipados de `tasks` y claim atómico |
| `SprintWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertSprint`, `UpdateSprint` | Atributos tipados de `sprints` |
| `ContentWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertContent` | Revisiones inmutables en `contents` |
| `LinkWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertLink`, `DeleteLink` (`srcOID, linkType, dstOID`) | Enlaces direccionales en `links` |
| `ActivityWriter` | Escritura (`BEGIN IMMEDIATE`) | `InsertActivity` | Eventos append-only en `activity_log` |
| `UserWriter` | Escritura (`BEGIN IMMEDIATE`) | `EnsureUser` | Registro de handle en `users` |
| `Writer` | Escritura (`BEGIN IMMEDIATE`) | Compone los 9 `*Writer` anteriores | Contrato unificado de mutación |
| `Transaction` | Exclusiva (`BEGIN IMMEDIATE`) | Compone `Reader` + `Writer` | Lecturas consistentes y escrituras atómicas en una tx |
| `Store` | Punto de entrada | Compone `Reader` + `Migrate`, `Write(ctx, fn)`, `Close` | Lecturas directas y ejecución transaccional |

### 3.5 Diccionario de Datos (`0001_init.sql`)

#### Tablas de soporte y catálogo

| Tabla | Columna | Tipo | Restricciones | Descripción |
| :--- | :--- | :--- | :--- | :--- |
| `users` | `handle` | `TEXT` | `PRIMARY KEY` | Identificador corto (ej. `alice`, `bob`) |
| | `display_name` | `TEXT` | — | Nombre legible opcional |
| | `created_at` | `TEXT` | `NOT NULL` | Fecha ISO-8601 UTC |
| `sequences` | `type` | `TEXT` | `PRIMARY KEY` | Tipo de objeto (`project`, `issue`, `spec`, `task`, `sprint`) |
| | `next_val` | `INTEGER` | `NOT NULL DEFAULT 1` | Próximo correlativo disponible (nunca se reutiliza) |
| `type_statuses` | `type` | `TEXT` | `PRIMARY KEY (type, status)` | Tipo de objeto |
| | `status` | `TEXT` | `PRIMARY KEY (type, status)` | Estado permitido para ese tipo |

#### Tabla base `objects` (CTI `JOINED`)

| Columna | Tipo | Restricciones | Descripción |
| :--- | :--- | :--- | :--- |
| `id` | `TEXT` | `PRIMARY KEY` | UUID/ULID estable |
| `type` | `TEXT` | `NOT NULL`, `UNIQUE (id, type)` | Discriminador CTI |
| `key` | `TEXT` | `NOT NULL UNIQUE` | Clave legible única (`<PREFIX>-<000>`) |
| `title` | `TEXT` | `NOT NULL` | Título o nombre corto (base de búsqueda) |
| `namespace` | `TEXT` | — | Ámbito/dominio opcional (ej. `fiscal`, `pos`) |
| `status` | `TEXT` | `NOT NULL`, `FK (type, status) -> type_statuses` | Estado validado por tipo |
| `release` | `TEXT` | — | Versión/hito objetivo (ej. `v0.9.33`) |
| `author` | `TEXT` | `NOT NULL`, `FK -> users(handle)` | Handle del creador |
| `assignee` | `TEXT` | `FK -> users(handle)` | Handle del responsable asignado |
| `version` | `INTEGER` | `NOT NULL DEFAULT 1` | Versión para optimistic locking (`--if-version`) |
| `metadata` | `TEXT` | — | JSON opcional para propiedades libres no tipadas |
| `archived_at` | `TEXT` | — | Soft-archive ISO-8601 (evita `DELETE`) |
| `created_at` | `TEXT` | `NOT NULL` | Fecha creación ISO-8601 UTC |
| `updated_at` | `TEXT` | `NOT NULL` | Fecha última modificación ISO-8601 UTC |

#### Tablas hijas CTI (`FK (oid, type) -> objects(id, type) ON DELETE CASCADE`)

| Tabla | Columna | Tipo | Restricciones | Descripción |
| :--- | :--- | :--- | :--- | :--- |
| `projects` | `oid` | `TEXT` | `PRIMARY KEY`, `FK (oid, type)` | Referencia al `Object` padre |
| | `type` | `TEXT` | `NOT NULL DEFAULT 'project' CHECK (type = 'project')` | Garantiza tipo `project` |
| | `slug` | `TEXT` | `NOT NULL UNIQUE` | Identificador corto (ej. `acme-web`, `acme-api`) |
| | `repo_url` | `TEXT` | — | URL del repositorio Git |
| `issues` | `oid` | `TEXT` | `PRIMARY KEY`, `FK (oid, type)` | Referencia al `Object` padre |
| | `type` | `TEXT` | `NOT NULL DEFAULT 'issue' CHECK (type = 'issue')` | Garantiza tipo `issue` |
| | `issue_type` | `TEXT` | `NOT NULL` | Clasificación del issue (extensible; defaults SDD: `feature`, `bug`, `chore`) |
| `tasks` | `oid` | `TEXT` | `PRIMARY KEY`, `FK (oid, type)` | Referencia al `Object` padre |
| | `type` | `TEXT` | `NOT NULL DEFAULT 'task' CHECK (type = 'task')` | Garantiza tipo `task` |
| | `task_type` | `TEXT` | `NOT NULL` | Tipo extensible (defaults SDD: `triage`, `build`, `review`, `chore`) |
| | `external_ref` | `TEXT` | — | URL de PR o rama externa |
| `sprints` | `oid` | `TEXT` | `PRIMARY KEY`, `FK (oid, type)` | Referencia al `Object` padre |
| | `type` | `TEXT` | `NOT NULL DEFAULT 'sprint' CHECK (type = 'sprint')` | Garantiza tipo `sprint` |
| | `goal` | `TEXT` | `NOT NULL` | Objetivo del sprint en una frase |
| | `acceptance` | `TEXT` | — | Criterio observable de aceptación |
| | `starts_at` | `TEXT` | — | Fecha inicio ISO-8601 |
| | `ends_at` | `TEXT` | — | Fecha fin ISO-8601 |

#### Cuerpos, enlaces y auditoría

| Tabla | Columna | Tipo | Restricciones | Descripción |
| :--- | :--- | :--- | :--- | :--- |
| `contents` | `id` | `TEXT` | `PRIMARY KEY` | ID de la revisión |
| | `oid` | `TEXT` | `NOT NULL`, `FK -> objects(id) ON DELETE CASCADE` | Objeto dueño del contenido (`Issue`, `Spec`, `Task`, etc.) |
| | `version` | `INTEGER` | `NOT NULL`, `UNIQUE (oid, version)` | Correlativo propio de contenido (`1, 2, ...`, independiente de `objects.version`) |
| | `content_type` | `TEXT` | `NOT NULL DEFAULT 'markdown' CHECK (content_type IN ('markdown','json','text'))` | Formato del cuerpo |
| | `body` | `TEXT` | `NOT NULL` | Cuerpo UTF-8 completo |
| | `author` | `TEXT` | `NOT NULL`, `FK -> users(handle)` | Handle del autor de la revisión |
| | `created_at` | `TEXT` | `NOT NULL` | Fecha ISO-8601 UTC |
| `links` | `id` | `TEXT` | `PRIMARY KEY` | ID del enlace |
| | `src_oid` | `TEXT` | `NOT NULL`, `FK -> objects(id) ON DELETE CASCADE` | Objeto origen |
| | `dst_oid` | `TEXT` | `NOT NULL`, `FK -> objects(id) ON DELETE CASCADE` | Objeto destino |
| | `link_type` | `TEXT` | `NOT NULL CHECK (link_type IN ('links_to','blocks','duplicates','supersedes'))`, `UNIQUE (src_oid, dst_oid, link_type)` | Relación direccional entre objetos |
| | `created_at` | `TEXT` | `NOT NULL` | Fecha ISO-8601 UTC |
| `activity_log` | `id` | `TEXT` | `PRIMARY KEY` | ID del evento |
| | `oid` | `TEXT` | `FK -> objects(id) ON DELETE SET NULL` | Objeto afectado (`NULL` si es global) |
| | `actor` | `TEXT` | `NOT NULL`, `FK -> users(handle)` | Handle de quien ejecutó la acción |
| | `action` | `TEXT` | `NOT NULL` | `create` \| `update` \| `claim` \| `release` \| `link` \| `unlink` \| `archive` |
| | `field`, `old_val`, `new_val`, `summary` | `TEXT` | — | Detalle del cambio y resumen para `sy log` |
| | `created_at` | `TEXT` | `NOT NULL` | Fecha ISO-8601 UTC |

#### Estados semilla (`type_statuses`)

| Tipo | Estados válidos |
| :--- | :--- |
| `project` | `active`, `paused`, `archived` |
| `issue` | `triage`, `open`, `in_progress`, `done`, `canceled` |
| `spec` | `draft`, `approved`, `in_progress`, `done`, `superseded` |
| `task` | `open`, `in_progress`, `in_review`, `done`, `canceled` |
| `sprint` | `planned`, `active`, `closed` |

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-001` | `build` | Módulo Go, contratos `core` y `workspace` | — |
| `TASK-002` | `build` | Migración SQLite `0001_init.sql`, `queries/*.sql` y `sqlc generate` | — |
| `TASK-003` | `build` | Implementación `sqlite.Store` y tests | `TASK-001`, `TASK-002` |
| `TASK-004` | `review` | Review PR 1/7 contra DoD (`SPEC-001`) | `TASK-003` |

---

## 5. Definition of Done (DoD)

- [ ] `var _ core.Store = (*sqlite.Store)(nil)` compila sin errores.
- [ ] Existen y pasan en verde los siguientes tests deterministas en `internal/store/sqlite/store_test.go` y `internal/core/workspace_test.go`:
  - `TestMigrateAndPragmas`: verifica `WAL`, `foreign_keys = ON` y semillas en `type_statuses` y `sequences`.
  - `TestCTIIntegrity`: verifica rechazo de `type/status` inválido, rechazo de `author`/`assignee` inexistente en `users(handle)`, y rechazo de mismatch entre `objects.type` y tabla hija (`projects`/`issues`/`tasks`/`sprints`).
  - `TestOptimisticLocking`: `UpdateObject` con `expectedVersion` desactualizado devuelve `core.ErrConflict`.
  - `TestPaginationAndSort`: `ListObjects`, `ListTasks` y `SearchObjects` devuelven `Page[T]` ordenado y paginado; `SortBy` fuera de allowlist devuelve `core.ErrInvalidInput`.
  - `TestClaimTaskConcurrency`: 2 goroutines llaman `ClaimTask` sobre el mismo `oid`; exactamente 1 gana y la otra recibe `core.ErrConflict`.
  - `TestLinkUniqueness`: insertar un enlace duplicado `(src_oid, dst_oid, link_type)` falla con `core.ErrConflict`, y un `link_type` inválido falla con `core.ErrInvalidInput` / `CHECK`.
  - `TestWorkspaceDiscoveryAndUser`: `InitWorkspace`, `DiscoverWorkspace` subiendo directorios, `core.ErrNoWorkspace` fuera de workspace, y precedencia `ResolveUser` (`--user` > `SY_USER` > `config.yaml`).
- [ ] Comandos obligatorios en verde:
  - `sqlc generate` (sin cambios sin commitear en `sqlcdb/`)
  - `go vet ./...`
  - `go test -race -v ./internal/core/... ./internal/store/sqlite/...`

---

## 6. Anexos (Código de referencia)

### 6.1 Contratos Go (`internal/core/`)

#### `errors.go`
```go
package core

import "errors"

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
	ErrNoWorkspace  = errors.New("no workspace found")
	ErrLocked       = errors.New("database locked")
)
```

#### `workspace.go`
```go
package core

type Workspace struct {
	RootDir    string
	DBPath     string
	ConfigPath string
	User       string
}

func InitWorkspace(dir string, user string) (*Workspace, error)
func DiscoverWorkspace(startDir string) (*Workspace, error)
func ResolveUser(flagUser string, ws *Workspace) string
```

#### `models.go`
```go
package core

type ObjectType string

const (
	TypeProject ObjectType = "project"
	TypeIssue   ObjectType = "issue"
	TypeSpec    ObjectType = "spec"
	TypeTask    ObjectType = "task"
	TypeSprint  ObjectType = "sprint"
)

type IssueType string

const (
	IssueFeature IssueType = "feature"
	IssueBug     IssueType = "bug"
	IssueChore   IssueType = "chore"
)

type TaskType string

const (
	TaskTriage TaskType = "triage"
	TaskBuild  TaskType = "build"
	TaskReview TaskType = "review"
	TaskChore  TaskType = "chore"
)

type ContentType string

const (
	ContentMarkdown ContentType = "markdown"
	ContentJSON     ContentType = "json"
	ContentText     ContentType = "text"
)

type LinkType string

const (
	LinkLinksTo    LinkType = "links_to"
	LinkBlocks     LinkType = "blocks"
	LinkDuplicates LinkType = "duplicates"
	LinkSupersedes LinkType = "supersedes"
)

type Object struct {
	ID         string     `json:"id"`
	Type       ObjectType `json:"type"`
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	Namespace  *string    `json:"namespace,omitempty"`
	Status     string     `json:"status"`
	Release    *string    `json:"release,omitempty"`
	Author     string     `json:"author"`
	Assignee   *string    `json:"assignee,omitempty"`
	Version    int        `json:"version"`
	Metadata   *string    `json:"metadata,omitempty"`
	ArchivedAt *string    `json:"archived_at,omitempty"`
	CreatedAt  string     `json:"created_at"`
	UpdatedAt  string     `json:"updated_at"`
}

type Project struct {
	Object
	Slug    string  `json:"slug"`
	RepoURL *string `json:"repo_url,omitempty"`
}

type Issue struct {
	Object
	IssueType IssueType `json:"issue_type"`
}

type Task struct {
	Object
	TaskType    TaskType `json:"task_type"`
	ExternalRef *string  `json:"external_ref,omitempty"`
}

type Sprint struct {
	Object
	Goal       string  `json:"goal"`
	Acceptance *string `json:"acceptance,omitempty"`
	StartsAt   *string `json:"starts_at,omitempty"`
	EndsAt     *string `json:"ends_at,omitempty"`
}

type Content struct {
	ID          string      `json:"id"`
	OID         string      `json:"oid"`
	Version     int         `json:"version"`
	ContentType ContentType `json:"content_type"`
	Body        string      `json:"body"`
	Author      string      `json:"author"`
	CreatedAt   string      `json:"created_at"`
}

type Link struct {
	ID        string   `json:"id"`
	SrcOID    string   `json:"src_oid"`
	DstOID    string   `json:"dst_oid"`
	LinkType  LinkType `json:"link_type"`
	CreatedAt string   `json:"created_at"`
}

type Activity struct {
	ID        string  `json:"id"`
	OID       *string `json:"oid,omitempty"`
	Actor     string  `json:"actor"`
	Action    string  `json:"action"`
	Field     *string `json:"field,omitempty"`
	OldVal    *string `json:"old_val,omitempty"`
	NewVal    *string `json:"new_val,omitempty"`
	Summary   *string `json:"summary,omitempty"`
	CreatedAt string  `json:"created_at"`
}

type ListFilter struct {
	Type      *ObjectType
	Status    *string
	Namespace *string
	Release   *string
	Assignee  *string
	ProjectID *string
	SprintID  *string
	Limit     int
	Offset    int
	SortBy    string // allowlist: created_at | updated_at | key | status | title
	SortDesc  bool
}

type Detail[T any] struct {
	Item    T        `json:"item"`
	Content *Content `json:"content,omitempty"`
	Links   []Link   `json:"links,omitempty"`
}

type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}
```

#### `store.go`
```go
package core

import "context"

// Reader agrupa consultas de solo lectura (WAL concurrente, sin lock de escritura).
type Reader interface {
	IsValidStatus(ctx context.Context, t ObjectType, status string) (bool, error)
	GetObjectByID(ctx context.Context, id string) (*Object, error)
	GetObjectByKey(ctx context.Context, key string) (*Object, error)
	GetProjectByKeyOrSlug(ctx context.Context, ref string) (*Project, error)
	GetIssueByKey(ctx context.Context, key string) (*Issue, error)
	GetTaskByKey(ctx context.Context, key string) (*Task, error)
	GetSprintByKey(ctx context.Context, key string) (*Sprint, error)
	ListProjects(ctx context.Context) ([]Project, error)
	ListSprints(ctx context.Context) ([]Sprint, error)
	ListObjects(ctx context.Context, filter ListFilter) (Page[Object], error)
	ListTasks(ctx context.Context, filter ListFilter, taskType *TaskType) (Page[Task], error)
	GetContent(ctx context.Context, oid string, version *int) (*Content, error)
	ListLinks(ctx context.Context, oid string) ([]Link, error)
	SearchObjects(ctx context.Context, query string, filter ListFilter) (Page[Object], error)
	ListActivity(ctx context.Context, oid *string, limit int) ([]Activity, error)
}

// ObjectWriter gestiona la tabla base objects y las secuencias de keys.
type ObjectWriter interface {
	NextSequence(ctx context.Context, t ObjectType) (int, error)
	InsertObject(ctx context.Context, o Object) error
	UpdateObject(ctx context.Context, o Object, expectedVersion int) error
}

// ProjectWriter persiste atributos tipados de Project.
type ProjectWriter interface {
	InsertProject(ctx context.Context, p Project) error
	UpdateProject(ctx context.Context, p Project) error
}

// IssueWriter persiste atributos tipados de Issue.
type IssueWriter interface {
	InsertIssue(ctx context.Context, i Issue) error
	UpdateIssue(ctx context.Context, i Issue) error
}

// TaskWriter persiste atributos tipados de Task y asignación atómica (claim/release).
type TaskWriter interface {
	InsertTask(ctx context.Context, t Task) error
	UpdateTask(ctx context.Context, t Task) error
	ClaimTask(ctx context.Context, oid string, assignee string, now string) error
	ReleaseTask(ctx context.Context, oid string, now string) error
}

// SprintWriter persiste atributos tipados de Sprint.
type SprintWriter interface {
	InsertSprint(ctx context.Context, s Sprint) error
	UpdateSprint(ctx context.Context, s Sprint) error
}

// ContentWriter agrega revisiones inmutables en contents.
type ContentWriter interface {
	InsertContent(ctx context.Context, c Content) error
}

// LinkWriter crea y elimina enlaces direccionales entre Objects.
type LinkWriter interface {
	InsertLink(ctx context.Context, l Link) error
	DeleteLink(ctx context.Context, srcOID string, linkType LinkType, dstOID string) error
}

// ActivityWriter registra eventos append-only en activity_log.
type ActivityWriter interface {
	InsertActivity(ctx context.Context, a Activity) error
}

// UserWriter garantiza la existencia del handle de usuario en users.
type UserWriter interface {
	EnsureUser(ctx context.Context, handle string, now string) error
}

// Writer agrupa los repositorios CRUD mutantes.
type Writer interface {
	ObjectWriter
	ProjectWriter
	IssueWriter
	TaskWriter
	SprintWriter
	ContentWriter
	LinkWriter
	ActivityWriter
	UserWriter
}

// Transaction combina lecturas consistentes (Reader) y escrituras (Writer)
// dentro de una transacción exclusiva BEGIN IMMEDIATE.
type Transaction interface {
	Reader
	Writer
}

// Store expone lecturas directas (Reader) y escrituras atómicas (Write).
type Store interface {
	Reader
	Migrate(ctx context.Context) error
	Write(ctx context.Context, fn func(tx Transaction) error) error
	Close() error
}
```

### 6.2 Migración SQLite (`internal/store/sqlite/migrations/0001_init.sql`)

```sql
-- =============================================================================
-- ShipYard v0.1 — Initial SQLite Schema (0001_init.sql)
-- =============================================================================
-- PRAGMAs por conexión (aplicar al abrir):
--   PRAGMA journal_mode = WAL;     -- Lecturas concurrentes sin bloquear
--   PRAGMA foreign_keys = ON;      -- Desactivado por defecto en SQLite
--   PRAGMA busy_timeout = 5000;    -- Espera breve ante contención
-- Todas las escrituras se ejecutan en una sola transacción BEGIN IMMEDIATE.

-- -----------------------------------------------------------------------------
-- 1. Identidad, secuencias y catálogo de estados por tipo
-- -----------------------------------------------------------------------------

CREATE TABLE users (
    handle       TEXT PRIMARY KEY,
    display_name TEXT,
    created_at   TEXT NOT NULL
);

CREATE TABLE sequences (
    type     TEXT PRIMARY KEY,
    next_val INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE type_statuses (
    type   TEXT NOT NULL,
    status TEXT NOT NULL,
    PRIMARY KEY (type, status)
);

-- -----------------------------------------------------------------------------
-- 2. Tabla base CTI (Class Table Inheritance / JOINED)
-- -----------------------------------------------------------------------------

CREATE TABLE objects (
    id          TEXT PRIMARY KEY,
    type        TEXT NOT NULL,
    key         TEXT NOT NULL UNIQUE,
    title       TEXT NOT NULL,
    namespace   TEXT,
    status      TEXT NOT NULL,
    release     TEXT,
    author      TEXT NOT NULL,
    assignee    TEXT,
    version     INTEGER NOT NULL DEFAULT 1,
    metadata    TEXT,
    archived_at TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,

    UNIQUE (id, type),
    FOREIGN KEY (type, status) REFERENCES type_statuses (type, status),
    FOREIGN KEY (author) REFERENCES users (handle),
    FOREIGN KEY (assignee) REFERENCES users (handle)
);

-- -----------------------------------------------------------------------------
-- 3. Tablas hijas tipadas
-- -----------------------------------------------------------------------------

CREATE TABLE projects (
    oid      TEXT PRIMARY KEY,
    type     TEXT NOT NULL DEFAULT 'project' CHECK (type = 'project'),
    slug     TEXT NOT NULL UNIQUE,
    repo_url TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE issues (
    oid        TEXT PRIMARY KEY,
    type       TEXT NOT NULL DEFAULT 'issue' CHECK (type = 'issue'),
    issue_type TEXT NOT NULL,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE tasks (
    oid          TEXT PRIMARY KEY,
    type         TEXT NOT NULL DEFAULT 'task' CHECK (type = 'task'),
    task_type    TEXT NOT NULL,
    external_ref TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE sprints (
    oid        TEXT PRIMARY KEY,
    type       TEXT NOT NULL DEFAULT 'sprint' CHECK (type = 'sprint'),
    goal       TEXT NOT NULL,
    acceptance TEXT,
    starts_at  TEXT,
    ends_at    TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 4. Cuerpos versionados, enlaces direccionales y log general
-- -----------------------------------------------------------------------------

CREATE TABLE contents (
    id           TEXT PRIMARY KEY,
    oid          TEXT NOT NULL,
    version      INTEGER NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'markdown' CHECK (content_type IN ('markdown', 'json', 'text')),
    body         TEXT NOT NULL,
    author       TEXT NOT NULL,
    created_at   TEXT NOT NULL,

    UNIQUE (oid, version),
    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (author) REFERENCES users (handle)
);

CREATE TABLE links (
    id         TEXT PRIMARY KEY,
    src_oid    TEXT NOT NULL,
    dst_oid    TEXT NOT NULL,
    link_type  TEXT NOT NULL CHECK (link_type IN ('links_to', 'blocks', 'duplicates', 'supersedes')),
    created_at TEXT NOT NULL,

    UNIQUE (src_oid, dst_oid, link_type),
    FOREIGN KEY (src_oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (dst_oid) REFERENCES objects (id) ON DELETE CASCADE
);

CREATE TABLE activity_log (
    id         TEXT PRIMARY KEY,
    oid        TEXT,
    actor      TEXT NOT NULL,
    action     TEXT NOT NULL,
    field      TEXT,
    old_val    TEXT,
    new_val    TEXT,
    summary    TEXT,
    created_at TEXT NOT NULL,

    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE SET NULL,
    FOREIGN KEY (actor) REFERENCES users (handle)
);

-- -----------------------------------------------------------------------------
-- 5. Índices operativos y restricciones parciales
-- -----------------------------------------------------------------------------

CREATE INDEX idx_objects_type_status  ON objects (type, status) WHERE archived_at IS NULL;
CREATE INDEX idx_objects_assignee     ON objects (assignee)     WHERE archived_at IS NULL;
CREATE INDEX idx_objects_release      ON objects (release)      WHERE archived_at IS NULL;
CREATE INDEX idx_links_dst            ON links (dst_oid, link_type);
CREATE INDEX idx_activity_created     ON activity_log (created_at DESC);
CREATE INDEX idx_activity_oid         ON activity_log (oid, created_at DESC);

-- -----------------------------------------------------------------------------
-- 6. Datos semilla v0.1
-- -----------------------------------------------------------------------------

INSERT INTO type_statuses (type, status) VALUES
    -- Project
    ('project', 'active'),
    ('project', 'paused'),
    ('project', 'archived'),

    -- Issue
    ('issue', 'triage'),
    ('issue', 'open'),
    ('issue', 'in_progress'),
    ('issue', 'done'),
    ('issue', 'canceled'),

    -- Spec
    ('spec', 'draft'),
    ('spec', 'approved'),
    ('spec', 'in_progress'),
    ('spec', 'done'),
    ('spec', 'superseded'),

    -- Task
    ('task', 'open'),
    ('task', 'in_progress'),
    ('task', 'in_review'),
    ('task', 'done'),
    ('task', 'canceled'),

    -- Sprint
    ('sprint', 'planned'),
    ('sprint', 'active'),
    ('sprint', 'closed');

INSERT INTO sequences (type, next_val) VALUES
    ('project', 1),
    ('issue',   1),
    ('spec',    1),
    ('task',    1),
    ('sprint',  1);
```
