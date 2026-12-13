---
type: spec
key: SPEC-002
title: Core Services (core.App)
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 2/7
depends_on:
  - SPEC-001
---

# SPEC-002: Core Services (`core.App`)

## 1. Contexto

Con el esquema SQLite y los contratos `Reader`/`Writer`/`Transaction`/`Store` definidos en `SPEC-001`, este SPEC implementa la capa de servicios de negocio (`*core.App`): generación atómica de keys `<PREFIX>-<000>`, versionado de cuerpos en `contents`, validación de `LinkType`, `EnsureUser` para integridad referencial, `claim`/`release` de tareas, vista de `Board`, cola de `Review`, búsqueda y `activity_log`.

---

## 2. Alcance

### Incluido
- Constructor `core.New(store Store, opts ...Option) (*App, error)` sin `init()` ni estado global.
- Casos de uso completos para `Project`, `Issue`, `Spec`, `Task`, `Sprint`, `Link`, `Board`, `ReviewQueue`, `Search` y `Log`.
- Validación de `link_type` y escritura atómica del `activity_log` dentro de cada `Store.Write`.
- Tests de integración contra `sqlite.Store` (`go test -race -v ./internal/core/...`).

### Excluido
- CLI / Cobra / formateo de flags (`SPEC-003`).

### Archivos previstos

```text
internal/core/app.go
internal/core/work.go
internal/core/links.go
internal/core/views.go
internal/core/app_test.go
```

---

## 3. Diseño Técnico

### 3.1 Construcción de `*core.App`

| Símbolo | Firma / Propósito | Comportamiento |
| :--- | :--- | :--- |
| `Option` | `func(*App) error` | Opción funcional validada al construir |
| `UserContext` | `struct { User string }` | Contexto de identidad actual (extensible a `Profile`/`Worker` en `0.4`) |
| `WithUserContext(uc)` | Fija el `UserContext` en `App` | Falla con `ErrInvalidInput` si `uc.User` viene vacío |
| `New(store, opts...)` | Constructor explícito | Valida `store != nil` y aplica opciones |

### 3.2 Contratos públicos de `*core.App`

#### Mutaciones (`Store.Write` + `BEGIN IMMEDIATE`)

| Método | Input | Retorno | Regla principal |
| :--- | :--- | :--- | :--- |
| `CreateProject` | `CreateProjectInput` | `*Project` | Genera `PROJ-000`, valida `slug` único, registra `create` |
| `CreateIssue` | `CreateIssueInput` | `*Detail[Issue]` | Genera `ISSUE-000`, exige `IssueType` y proyecto; asegura `EnsureUser` (`actor`/`assignee`), enlaza `links_to` |
| `CreateSpec` | `CreateSpecInput` | `*Detail[Object]` | Genera `SPEC-000`, estado `draft`, guarda `Body` v1 en `contents` (`ContentMarkdown` por defecto), enlaza `links_to` |
| `CreateTask` | `CreateTaskInput` | `*Detail[Task]` | Genera `TASK-000`, `TaskType` gobierna `ExternalRef`, asegura `EnsureUser`, enlaza `links_to` |
| `CreateSprint` | `CreateSprintInput` | `*Detail[Sprint]` | Genera `SPRINT-000`, estado inicial `planned`, requiere `Goal` |
| `UpdateObject` | `UpdateObjectInput` | `*Detail[Object]` | Valida `type_statuses` y `--if-version` (`ErrConflict`); asegura `EnsureUser`; actualiza tabla hija (`projects`/`issues`/`tasks`/`sprints`) si aplica; si cambia `Body` inserta nueva versión en `contents`; registra 1 fila en `activity_log` por cada campo modificado |
| `ClaimTask` | `key` | `*Task` | Atómico: asegura `EnsureUser` y asigna al actor solo si `assignee IS NULL`; si ya tiene dueño devuelve `ErrConflict` |
| `ReleaseTask` | `key` | `*Task` | Libera `assignee` (`NULL`) y registra `release` |
| `Link` | `srcKey, linkType, dstKey` | `*Link` | Valida `LinkType` (`links_to`, `blocks`, `duplicates`, `supersedes`) y regla de sprint único |
| `Unlink` | `srcKey, linkType, dstKey` | `error` | Elimina enlace y registra `unlink` |

#### Consultas (`Reader` — WAL concurrente sin lock de escritura)

| Método | Parámetros | Retorno | Regla principal |
| :--- | :--- | :--- | :--- |
| `ListProjects` | — | `[]Project` | Lista proyectos activos |
| `GetProject` | `ref` (key o slug) | `*Detail[Project]` | Devuelve `ErrNotFound` si no existe |
| `GetIssue` | `key, contentVersion` | `*Detail[Issue]` | Devuelve `Issue` tipado + última revisión de `contents` + `links` |
| `GetTask` | `key, contentVersion` | `*Detail[Task]` | Devuelve `Task` tipado + última revisión de `contents` + `links` |
| `GetSprint` | `key` | `*Detail[Sprint]` | Devuelve `Sprint` tipado (`Goal`, `Acceptance`, fechas) + `links` |
| `GetObject` | `key, contentVersion` | `*Detail[Object]` | Devuelve `Object` + última revisión de `contents` (`ORDER BY version DESC LIMIT 1`, o la solicitada) + `links` |
| `ListObjects` | `ListFilter` | `Page[Object]` | Filtra, ordena (`SortBy`/`SortDesc` con allowlist) y pagina (`Limit`/`Offset`) |
| `ListTasks` | `ListFilter, *TaskType` | `Page[Task]` | Filtra, ordena y pagina tareas incluyendo `task_type` y `external_ref` |
| `ListSprints` | — | `[]Sprint` | Lista sprints |
| `Board` | `ListFilter` | `*BoardView` | Agrupa objetos activos por columna de `status` |
| `ReviewQueue` | `*assignee` | `[]Task` | Tasks no archivadas con `status = 'in_review'` o (`task_type = 'review'` y `status IN ('open','in_progress')`) |
| `Search` | `query, ListFilter` | `Page[Object]` | Busca en `objects.key`, `objects.title` y `objects.metadata` (paginado) |
| `Log` | `*key, limit` | `[]Activity` | Timeline general o filtrado por objeto |

### 3.3 Semántica de `LinkType`

| `link_type` | Uso en ShipYard | Regla especial |
| :--- | :--- | :--- |
| `links_to` | Pertenencia o relación (`task -> spec`, `spec -> issue`, `issue -> project`, `item -> sprint`) | Si `dst` es `sprint`, reemplaza el link previo a sprint del mismo origen (máximo un sprint vigente) |
| `blocks` | Dependencia bloqueante (`A blocks B` ⇔ `B depends_on A`) | Se guarda una sola dirección canónica (`blocks`); no permite auto-enlace (`src == dst` → `ErrInvalidInput`) |
| `duplicates` | Higiene de triage (`ISSUE-005 duplicates ISSUE-001`) | No permite auto-enlace |
| `supersedes` | Sucesión documental (`SPEC-002 supersedes SPEC-001`) | Mismo `type` en origen y destino |

Cualquier otro `link_type` devuelve `ErrInvalidInput`.

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-005` | `build` | Bootstrap `core.App`, opciones y helpers de keys/links | `SPEC-001` |
| `TASK-006` | `build` | Casos de uso de escritura (`Project`, `Issue`, `Spec`, `Task`, `Sprint`) | `TASK-005` |
| `TASK-007` | `build` | Vistas de lectura (`Board`, `ReviewQueue`, `Search`, `Log`) y tests | `TASK-006` |
| `TASK-008` | `review` | Review PR 2/7 contra DoD (`SPEC-002`) | `TASK-007` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde los siguientes tests deterministas en `internal/core/app_test.go` contra `sqlite.Store`:
  - `TestEndToEndSDDFlow`: `WithUserContext` + `CreateProject` → `CreateIssue` → `CreateSpec` (v1) → `UpdateObject` (v2 en `contents`) → `CreateTask` (`build`, `ExternalRef`) → `GetIssue`/`GetTask`/`GetSprint` (`*Detail[T]`) → `Board` → `ReviewQueue` → `Search` → `Log`.
  - `TestUserContextValidation`: `core.New` con `WithUserContext` vacío devuelve `ErrInvalidInput`.
  - `TestKeyGenerationAtomic`: múltiples creaciones generan `<PREFIX>-001`, `<PREFIX>-002` sin huecos ni duplicados.
  - `TestClaimAndReleaseTask`: `ClaimTask` asigna al actor; segundo actor recibe `ErrConflict`; `ReleaseTask` libera y permite nuevo claim.
  - `TestOptimisticLockConflict`: `UpdateObject` con `ExpectedVersion` viejo devuelve `ErrConflict`.
  - `TestLinkValidation`: `links_to`, `blocks`, `duplicates`, `supersedes` funcionan; auto-enlace y reasignación de sprint vigente respetan las reglas; tipos inválidos devuelven `ErrInvalidInput`.
  - `TestActivityLogTrail`: cada mutación deja su evento con `actor`, `action` y `oid`; `UpdateObject` con múltiples campos registra **1 fila por campo modificado**.
- [ ] Comandos obligatorios en verde:
  - `go vet ./...`
  - `go test -race -v ./internal/core/...`

---

## 6. Anexos (Código de referencia)

### 6.1 Constructor y DTOs (`internal/core/app.go`)

```go
package core

type UserContext struct {
	User string
}

type Option func(*App) error

func WithUserContext(uc UserContext) Option
func New(store Store, opts ...Option) (*App, error)

type CreateProjectInput struct {
	Slug      string
	Title     string
	Namespace *string
	RepoURL   *string
	Metadata  *string
}

type CreateIssueInput struct {
	ProjectRef string
	IssueType  IssueType
	Title      string
	Body       *string
	Namespace  *string
	Release    *string
	Assignee   *string
	SprintKey  *string
	Metadata   *string
}

type CreateSpecInput struct {
	IssueKey   *string
	ProjectRef *string
	Title      string
	Body       *string
	Namespace  *string
	Release    *string
	Metadata   *string
}

type CreateTaskInput struct {
	SpecKey     *string
	IssueKey    *string
	ProjectRef  *string
	TaskType    TaskType
	Title       string
	Body        *string
	ExternalRef *string
	Assignee    *string
	SprintKey   *string
	Metadata    *string
}

type CreateSprintInput struct {
	Title      string
	Goal       string
	Acceptance *string
	StartsAt   *string
	EndsAt     *string
	Release    *string
	Metadata   *string
}

type UpdateObjectInput struct {
	Key             string
	Title           *string
	Status          *string
	Namespace       *string
	Release         *string
	Assignee        *string
	RepoURL         *string
	IssueType       *IssueType
	ExternalRef     *string
	Body            *string
	ContentType     *ContentType
	Goal            *string
	Acceptance      *string
	StartsAt        *string
	EndsAt          *string
	Metadata        *string
	ExpectedVersion *int
}

type BoardColumn struct {
	Status string   `json:"status"`
	Items  []Object `json:"items"`
}

type BoardView struct {
	Sprint *Sprint       `json:"sprint,omitempty"`
	Cols   []BoardColumn `json:"columns"`
}
```
