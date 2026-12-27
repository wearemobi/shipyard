---
type: spec
key: SPEC-024
title: HTTP API v1 contract and domain ports
project: shipyard
issues:
  - ISSUE-042
release: v0.6.0
status: approved
author: carlos
---

# SPEC-024: HTTP API v1 contract and domain ports (design only)

## 1. Contexto

Con el core normalizado (`SPEC-023`) y el contrato de rutas acordado, este SPEC fija el contrato HTTP API v1 de ShipYard **sin implementar código**: recursos tipados REST, rutas transversales `/objects/{key}/...`, vistas, envelope JSON, errores HTTP, concurrencia, límites y puertos de dominio. La implementación (`sy server`) y el transporte CLI `--remote http(s)://` quedan en SPECs posteriores.

Decisiones base:

- REST normal por recurso tipado (`/projects`, `/issues`, `/tasks`, `/board`, ...).
- `/objects/{key}/...` solo para operaciones transversales de grafo/actividad (`log`, `links`, `expand`, `comments`, `tags`).
- La API es un **wrapper fino** sobre `core.App`: sin lógica de negocio nueva; validaciones, transacciones, versionado y activity log viven en `core`.
- Sin auth real día 1, sin TLS en el server, un workspace por proceso servidor.

## 2. Alcance (In Scope)

1. Contrato de rutas, métodos HTTP, request/response JSON, parámetros de query y códigos de estado.
2. Puertos Go consumer-side en `internal/api` que `*core.App` satisface; `Authenticator`/`NoAuth`; estrategia de `core.App` por request (actor).
3. Convenciones: envelope, errores HTTP, `ETag`/`If-Match`, paginación, límites de body, JSON estricto, semántica PATCH.
4. Estructura de paquetes propuesta: `internal/api` (puertos + handlers) e `internal/wire` (envelope/errores compartidos con `cli`).
5. Lista explícita de recursos no-Object (`testruns`, `comments`, `tags`) y acciones/subrecursos.

## 3. Diseño del contrato

### 3.1 Convenciones generales

- Base path: `/api/v1`; health fuera de versión: `/healthz`, `/readyz`.
- Request/response `Content-Type: application/json` (excepto si en el futuro se agrega `Accept: text/markdown`; fuera de v1).
- Envelope estable:
  - Éxito: `{"ok":true,"data":<payload>}`
  - Error: `{"ok":false,"error":{"code":"<CODE>","message":"<mensaje legible>"}}`
- El payload reutiliza los JSON de `core`:
  - Colecciones: `core.Page[T]` `{items,total,limit,offset}`.
  - Detalle: `{item,content?,links?}` (perfiles añaden `skills`; testsuites añaden `cases`; testruns usan `TestrunDetail` con `results`).
  - Si el método core devuelve un tipo sin `Detail` (p. ej. `CreateProject`), el handler lo normaliza a `Detail` con `item` y omite `content`/`links`; si devuelve un `Detail` tipado, se usa tal cual.
- Códigos de éxito: `GET/PATCH/DELETE` y acciones → `200`; `POST` de creación → `201`.
- JSON estricto: rechazar campos desconocidos (`DisallowUnknownFields`) y JSON malformado con `400 INVALID_INPUT`.
- Body máximo: `1 MiB` (`http.MaxBytesReader`) → `413 PAYLOAD_TOO_LARGE` (o 400 si excede parseo; documentar 413).
- Timestamps/formatos: strings RFC3339 como en core; no se reinterpretan.

### 3.2 Errores HTTP

| Error de dominio (`core`) | HTTP | Code |
|---|---:|---|
| `ErrInvalidInput` / JSON inválido / campo desconocido / query inválida | 400 | `INVALID_INPUT` |
| `ErrNotFound` | 404 | `NOT_FOUND` |
| `ErrConflict` (incluye `If-Match` desactualizado, slug/tag/suite duplicado) | 409 | `CONFLICT` |
| `ErrLocked` (SQLite busy/locked) | 503 | `LOCKED` |
| Error interno / context cancelado no manejado | 500 | `INTERNAL` (mensaje genérico; detalle solo en logs del server) |
| Body > límite | 413 | `PAYLOAD_TOO_LARGE` |

- `ErrNoWorkspace` no aplica al server (falla al arrancar, no por request).
- El envelope de error usa el mismo `ErrorBody` que la CLI; el mapeo de códigos de dominio se comparte en `internal/wire`.

### 3.3 Concurrencia y versionado (`ETag`/`If-Match`)

- `GET /<resource>/{key}` devuelve cabecera `ETag: "<version>"` (versión del objeto; para recursos sin versión como comments/testruns no se envía).
- `PATCH /<resource>/{key}` acepta `If-Match: "<version>"` (o sin comillas) y lo mapea a `core.UpdateObjectInput.ExpectedVersion`. Si falta el header, comportamiento actual de core: last-write-wins. Conflicto → `409 CONFLICT`.
- Acciones no versionadas (`claim`, `release`, `link`, `unlink`, tags, comments, testruns results/complete) usan las transacciones atómicas de `core`; no requieren `If-Match`.
- La respuesta de `PATCH`/`GET` incluye el nuevo `ETag` tras actualizar.

### 3.4 Semántica PATCH (`null` vs ausente vs `""`)

- Campo **ausente** en el JSON: no se modifica.
- Campo `null` o `""` en campos opcionales limpiables (`namespace`, `release`, `assignee`, `metadata`, `external_ref`, `repo_url`, `acceptance`, `starts_at`, `ends_at`, `role`): se limpia (se mapea a `core` como puntero a `""` para que `cleanOptional` lo convierta a `nil`). El handler debe detectar presencia real (`json.RawMessage`/tipo opcional), no confiar en `*string` directo.
- Campos obligatorios (`title`, `status`, `goal`, `scope`, `issue_type`, `task_type`, `mode`): vacío/`null` → `400 INVALID_INPUT`.
- `body`: si viene, versiona contenido en `contents` (`content_type` opcional; si viene sin `body` → `INVALID_INPUT`); `body:""` crea revisión vacía (comportamiento core actual).
- Campos tipados por recurso en PATCH:
  - `/issues`: `issue_type`
  - `/tasks`: `external_ref`
  - `/projects`: `repo_url` (slug inmutable)
  - `/sprints`: `goal`, `acceptance`, `starts_at`, `ends_at`
  - `/testcases`: `mode` (vía `UpdateObjectInput.Mode` de SPEC-023)
  - `/memories`: `scope`
  - `/profiles`: `role` (slug inmutable)
  - `/wiki`, `/skills`, `/goals`, `/testsuites`: solo campos base + body.
- `slug` no es actualizable por API (no existe en `UpdateObjectInput`); documentado como inmutable.

### 3.5 Puertos de dominio y paquetes

Paquete nuevo `internal/api` (consumer-side; importa `core` y `internal/wire`; `core` no importa `api`):

```go
type ObjectAPI interface {
    GetObject(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Object], error)
    UpdateObject(ctx context.Context, input core.UpdateObjectInput) (*core.Detail[core.Object], error)
    Expand(ctx context.Context, key string) (*core.ExpandedDetail[core.Object], error)
    Log(ctx context.Context, key *string, limit int) ([]core.Activity, error)
    Link(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) (*core.Link, error)
    Unlink(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) error
}

type WorkAPI interface {
    CreateProject(ctx context.Context, input core.CreateProjectInput) (*core.Project, error)
    GetProject(ctx context.Context, ref string) (*core.Detail[core.Project], error)
    ListProjectsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Project], error)
    CreateIssue(ctx context.Context, input core.CreateIssueInput) (*core.Detail[core.Issue], error)
    GetIssue(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Issue], error)
    CreateSpec(ctx context.Context, input core.CreateSpecInput) (*core.Detail[core.Object], error)
    CreateTask(ctx context.Context, input core.CreateTaskInput) (*core.Detail[core.Task], error)
    GetTask(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Task], error)
    ListTasks(ctx context.Context, filter core.ListFilter, taskType *core.TaskType) (core.Page[core.Task], error)
    ClaimTask(ctx context.Context, key string) (*core.Task, error)
    ReleaseTask(ctx context.Context, key string) (*core.Task, error)
    CreateSprint(ctx context.Context, input core.CreateSprintInput) (*core.Detail[core.Sprint], error)
    GetSprint(ctx context.Context, key string) (*core.Detail[core.Sprint], error)
    ListSprintsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Sprint], error)
    ListObjects(ctx context.Context, filter core.ListFilter) (core.Page[core.Object], error)
    Board(ctx context.Context, filter core.ListFilter) (*core.BoardView, error)
    ReviewQueue(ctx context.Context, assignee *string) ([]core.Task, error)
    Search(ctx context.Context, query string, filter core.ListFilter) (core.Page[core.Object], error)
}
// Análogos: QAAPI, KnowledgeAPI, EnrichmentAPI, ReportAPI, HealthAPI.
```

- `GET /objects/{key}/links` se sirve desde `GetObject` (campo `links`) o `Expand`; no requiere un método core nuevo.

- `*core.App` satisface los puertos de dominio; checks de compilación `var _ WorkAPI = (*core.App)(nil)` (y análogos).
- **Actor por request**: `core.App` guarda el usuario en construcción; el server crea `core.New(store, core.WithUserContext(actor))` por request compartiendo el `core.Store` (o un wrapper que lo haga); no usar un único `App` con actor fijo para escrituras.
- **Wire compartido**: `Response[T]`, `ErrorBody`, códigos y mapeo errores→HTTP pasan a `internal/wire`; `internal/cli` lo reutiliza (output JSON actual no cambia) y `internal/api` lo usa. `internal/cli` no es importado por `api`.
- **Nota de implementación (SPEC-025)**: la lista tipada de `/issues` (`Page[Issue]` con `issue_type`) requiere un adaptador/pequeño helper core porque hoy `ListObjects` devuelve `Object`; `/specs` no tiene campos extra y puede usar `Page[Object]`. El contrato congela `Page[Issue]` para `/issues`.

### 3.6 Recursos tipados (rutas REST)

Prefijo de colección y detalle por recurso (claves globales en path: `PROJ-001`, `ISSUE-001`, `SPEC-001`, `TASK-001`, `SPRINT-001`, `TESTCASE-001`, `TESTSUITE-001`, `WIKI-001`, `SKILL-001`, `PROFILE-001`, `MEMORY-001`, `GOAL-001`):

| Recurso | Rutas | Create body (campos core) | Update/PATCH campos | Respuesta detalle |
|---|---|---|---|---|
| Projects | `GET/POST /projects`, `GET/PATCH /projects/{key}` | `slug`, `title`, `namespace?`, `repo_url?`, `metadata?` | base + `repo_url` | `Detail[Project]` |
| Issues | `GET/POST /issues`, `GET/PATCH /issues/{key}` | `project_ref`, `issue_type`, `title`, `body?`, `namespace?`, `release?`, `assignee?`, `sprint_key?`, `metadata?` | base + `issue_type` | `Detail[Issue]` |
| Specs | `GET/POST /specs`, `GET/PATCH /specs/{key}` | `title`, `issue_key?`, `project_ref?`, `body?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base | `Detail[Object]` |
| Tasks | `GET/POST /tasks`, `GET/PATCH /tasks/{key}`, `POST /tasks/{key}/claim`, `POST /tasks/{key}/release` | `task_type`, `title`, `spec_key?`, `issue_key?`, `project_ref?`, `body?`, `external_ref?`, `assignee?`, `sprint_key?`, `metadata?` | base + `external_ref` | `Detail[Task]` / acciones `Task` |
| Sprints | `GET/POST /sprints`, `GET/PATCH /sprints/{key}` | `title`, `goal`, `acceptance?`, `starts_at?`, `ends_at?`, `release?`, `metadata?` | base + `goal`/`acceptance`/`starts_at`/`ends_at` | `Detail[Sprint]` |
| Testcases | `GET/POST /testcases`, `GET/PATCH /testcases/{key}` | `title`, `mode?` (default `manual`), `spec_key?`, `project_ref?`, `body?`, `namespace?`, `release?`, `metadata?` | base + `mode` | `Detail[Testcase]` |
| Testsuites | `GET/POST /testsuites`, `GET/PATCH /testsuites/{key}`, `POST /testsuites/{key}/cases`, `DELETE /testsuites/{key}/cases/{caseKey}` | `title`, `spec_key?`, `project_ref?`, `body?`, `namespace?`, `release?`, `metadata?` | base | `TestsuiteDetail` (cases) |
| Wiki | `GET/POST /wiki`, `GET/PATCH /wiki/{key}` | `slug`, `title`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base | `Detail[Wiki]` |
| Skills | `GET/POST /skills`, `GET/PATCH /skills/{key}` | `slug`, `title`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base | `Detail[Skill]` |
| Profiles | `GET/POST /profiles`, `GET/PATCH /profiles/{key}`, `POST /profiles/{key}/skills`, `DELETE /profiles/{key}/skills/{skillRef}`, `GET /profiles/{key}/bundle` | `slug`, `title`, `role?`, `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base + `role` | `ProfileDetail` (skills) / bundle `{profile_key,bundle}` |
| Memories | `GET/POST /memories`, `GET/PATCH /memories/{key}` | `title`, `scope?` (default `workspace`), `body?`, `project_ref?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base + `scope` | `Detail[Memory]` |
| Goals | `GET/POST /goals`, `GET/PATCH /goals/{key}` | `title`, `body?`, `namespace?`, `release?`, `assignee?`, `metadata?` | base | `Detail[Goal]` |

- **Listados**: `GET /<resource>` devuelve `Page[T]` tipado; query params comunes `status`, `namespace`, `release`, `assignee`, `project`, `sprint`, `tag`, `limit`, `offset`, `sort`, `desc`. Específicos:
  - `/tasks`: `task_type` (`triage|build|review|chore`).
  - `/testcases`: `mode` (`manual|automated`).
  - `/memories`: `scope`.
  - `/projects` y `/sprints`: usan `ListProjectsPage`/`ListSprintsPage` con los mismos filtros comunes.
  - `/issues`, `/specs`: usan el filtro común; ver nota de implementación de `/issues`.
  - Defaults: `limit=50`, máximo `500`; `sort` allowlist `created_at|updated_at|key|status|title` (default `created_at`).
- **Filtro `project`/`sprint`/`tag`**: por links directos `links_to` / tags normalizados; tags se validan/minúsculas según `NormalizeTagName` (query inválida → `INVALID_INPUT`). En knowledge/QA list la normalización de tag se hará en el adaptador API o en core si el SPEC de implementación lo requiere.
- **Referencias en bodies**: `project_ref` acepta key o slug; `issue_key`/`spec_key`/`sprint_key`/`suite_key`/`case_key`/`skill_ref` aceptan key (o slug donde el core lo permita).
- **Respuestas de acciones**:
  - `POST /tasks/{key}/claim|release` → `Response[Task]`.
  - `POST /testsuites/{key}/cases` body `{"case_key":"TESTCASE-001"}` → `Response[TestsuiteDetail]`; `DELETE` → `Response[TestsuiteDetail]`.
  - `POST /profiles/{key}/skills` body `{"skill_ref":"SKILL-001"}` → `Response[ProfileDetail]`; `DELETE` → `Response[ProfileDetail]`.
  - `GET /profiles/{key}/bundle` → `Response[{"profile_key":"PROFILE-001","bundle":"# ..."}]` (markdown dentro de JSON para mantener envelope).
- **Errores de acciones**: mismas reglas (duplicado suite/skill → 409; missing → 404; tipo incorrecto → 404 como en core).

### 3.7 Rutas transversales (`/objects/{key}/...`)

Operan sobre cualquier Object existente por su key global (no crean objetos):

```text
GET    /api/v1/objects/{key}/log                  # ?last=50 (default 50, max 500) -> []Activity
GET    /api/v1/objects/{key}/expand               # ExpandedDetail[Object]
GET    /api/v1/objects/{key}/links                # []Link
POST   /api/v1/objects/{key}/links                # body {link_type, dst_key} -> Link
DELETE /api/v1/objects/{key}/links/{link_type}/{dst_key} -> {src,link_type,dst,removed:true}

GET    /api/v1/objects/{key}/comments             # []Comment
POST   /api/v1/objects/{key}/comments             # body {body} -> 201 Comment
GET    /api/v1/objects/{key}/tags                 # ObjectTags {object,tags}
POST   /api/v1/objects/{key}/tags                 # body {names:[...]} -> ObjectTags
DELETE /api/v1/objects/{key}/tags/{name}          # -> ObjectTags (NOT_FOUND si no adjunto)
```

- `link_type`: `links_to|blocks|duplicates|supersedes`; `{key}`/`{dst_key}`/`{name}` deben URL-encode según necesidad.
- `GET /objects/{key}/log` usa el timeline del objeto (incluye events de tags/comments/links); `Activity.Seq` no se expone.
- `GET /objects/{key}/links` y `expand` requieren que el objeto exista (404 si no).

### 3.8 Registros no-Object

```text
GET    /api/v1/comments/{commentKey}               # Comment
PATCH  /api/v1/comments/{commentKey}               # body {body} -> Comment
DELETE /api/v1/comments/{commentKey}               # -> {key,deleted:true}

GET    /api/v1/tags                                # []TagUsage (name + object_count)

GET    /api/v1/testruns                            # ?sprint=&suite=&release=&status=&limit=&offset= -> Page[Testrun]
POST   /api/v1/testruns                            # body {title, suite_key?, sprint_key?, release?, commit_sha?, executor?, notes?} -> 201 Testrun
GET    /api/v1/testruns/{key}                      # TestrunDetail {item,results}
POST   /api/v1/testruns/{key}/results              # body {case_key, status: pass|fail|skip, notes?} -> TestrunResult
POST   /api/v1/testruns/{key}/complete             # body {aborted: bool} -> TestrunDetail (estado derivado de resultados)
```

- `CompleteTestrun` en API expone solo `aborted` (el contrato actual de core deriva `passed`/`failed`/verdict de los resultados); los flags CLI `--verdict`/`--notes` quedan fuera del contrato (ISSUE-039).
- Testruns no son Objects: no aparecen en `/objects/{key}`, sus actividades tienen `object_key` nil; `/log` global las muestra con summary de la key del run.

### 3.9 Vistas y health

```text
GET /api/v1/board?project=&sprint=&assignee=&tag=&limit=&offset=&type=&status=...  -> BoardView
GET /api/v1/search?q=<required>&type=&namespace=&tag=&limit=&offset=&sort=&desc=   -> Page[Object]
GET /api/v1/log?key=&last=20                                                        -> []Activity
GET /api/v1/review?assignee=                                                        -> []Task
GET /api/v1/reports?sprint=<key> | ?project=<ref>                                   -> Report (JSON)
GET /api/v1/info                                                                    -> {"name":"shipyard","api_version":"v1"}
GET /healthz                                                                        -> {"ok":true,"data":{"status":"ok"}}
GET /readyz                                                                         -> {"ok":true,"data":{"status":"ready"}}
```

- `BuildReport` requiere `sprint` o `project` (si faltan → 400 `INVALID_INPUT`); render md/html sigue en CLI por ahora (fuera de API v1).
- Los caps actuales de Board/Report/ReviewQueue (500) se documentan como limitación conocida (ISSUE-037); no se cambian en este contrato.
- `GET /search` exige `q` no vacío (core devuelve `INVALID_INPUT`).

### 3.10 Auth, actor y exposición (día 1)

- `Authenticator` port: `Authenticate(ctx, *http.Request) (Principal, error)`; `Principal{Handle string}` (scopes quedan para cuando exista auth real).
- Día 1: `NoAuth{DefaultActor: <--user>}` devuelve el actor configurado; el server exige `--user` (o `SY_USER`/config) para construir el `App` por request.
- Flag opt-in `--insecure-actor` permite leer `X-Shipyard-User` por request; deshabilitado por defecto y documentado como no seguro para exposición pública.
- Bind por defecto `127.0.0.1:8080`; sin TLS en `sy server`; TLS/terminación en proxy/túnel (Caddy/nginx/Cloudflare/Tailscale). No exponer `0.0.0.0` por defecto.
- No auth real (OIDC/Google/Bearer tokens) ni TLS en este SPEC; se definirán en un SPEC posterior antes de exponer internet sin túnel protegido.

### 3.11 Estructura de paquetes y archivos futuros (para SPEC-025)

- `internal/wire`: `Response[T]`, `ErrorBody`, códigos de error, mapeo a HTTP; `cli/output.go` lo reutiliza.
- `internal/api`: puertos (`ObjectAPI`, `WorkAPI`, `QAAPI`, `KnowledgeAPI`, `EnrichmentAPI`, `ReportAPI`, `HealthAPI`, `Authenticator`), handlers, routing `net/http` std (Go 1.22+ `ServeMux` patterns).
- `internal/server` o `cmd/sy` wiring: abre store, migra, crea server, graceful shutdown (`signal.NotifyContext`), bind loopback; no se implementa en este SPEC.

## 4. Fuera de alcance (Out of Scope)

- Implementación de `sy server`, handlers, routing, middleware, auth OIDC/tokens, TLS.
- Cliente `--remote http(s)://` de la CLI (SPEC posterior).
- OpenAPI/artefactos generados (SPEC posterior si hace falta).
- Web UI, SSE/streaming, sync/offline, idempotency keys, batch endpoints.
- Cambios de core distintos de los ya hechos en SPEC-023; archive/delete, caps, `CompleteTestrun` CLI, archive semantics, etc. (issues de triage).
- Migraciones de esquema.

## 5. Archivos permitidos

- `docs/specs/SPEC-024-v0.6.0-http-api-contract.md`
- `README.md` (rango de specs)

## 6. Definition of Done (DoD)

- [ ] Contrato revisado y aprobado (PR de documentación mergeado).
- [ ] Rutas de todos los dominios, no-Objects, acciones, transversal y vistas documentadas.
- [ ] Envelope, errores HTTP, `If-Match`/`ETag`, filtros/paginación, PATCH nulo/ausente y límites documentados.
- [ ] Puertos de dominio, `Authenticator`/`NoAuth`, actor por request, bind loopback y estructura `internal/api`/`internal/wire` definidos.
- [ ] Sin cambios de código de producción en este SPEC.
