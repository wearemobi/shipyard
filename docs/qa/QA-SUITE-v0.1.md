---
type: testsuite
key: TESTSUITE-001
title: Aceptación SDD Core & Board
project: shipyard
release: v0.1.0
status: approved
author: carlos
---

# TESTSUITE-001: Aceptación SDD Core & Board

Suite de aceptación manual y automatizable (`--json`) sobre el binario compilado `sy`.

| ID | Modo | Status | Caso | Enfoque |
| :--- | :---: | :---: | :--- | :--- |
| `TESTCASE-001` | `automated` | `approved` | Iniciar un espacio de trabajo y usarlo desde cualquier carpeta del proyecto | `.shipyard/` y precedencia `--user` |
| `TESTCASE-002` | `automated` | `approved` | Crear un requerimiento, redactar su diseño y guardar nuevas versiones del texto | Flujo SDD (`Issue` → `Spec`) y `contents` |
| `TESTCASE-003` | `automated` | `approved` | Tomar una tarea, evitar que dos personas la reclamen a la vez y enviarla a revisión | `Task` (`claim`/`release`) y `sy review` |
| `TESTCASE-004` | `manual` | `approved` | Organizar el trabajo en un sprint, marcar bloqueos y ver el tablero | `Sprint`, `links_to`/`blocks` y `sy board` |
| `TESTCASE-005` | `automated` | `approved` | Buscar ítems, ordenar resultados y revisar el historial de cambios | `sy search`, `SortBy` y `activity_log` |
| `TESTCASE-006` | `automated` | `approved` | Evitar que dos personas sobrescriban cambios al mismo tiempo | `--if-version` y concurrencia SQLite |
| `TESTCASE-007` | `automated` | `approved` | Recibir respuestas consistentes para automatizaciones y scripts | `--json` (`Response[T]`) y `ExitCode` |

---

## Prerrequisitos

1. Compilar o instalar el binario `sy` siguiendo [README.md — Install](../../README.md#install).
2. Verificar que `sy` esté disponible en `$PATH` (o agregar `./bin` al `PATH` si se compiló localmente):
   ```bash
   sy --help
   ```
3. Ejecutar la corrida en un directorio temporal vacío para no crear `.shipyard/` dentro del repositorio:
   ```bash
   cd "$(mktemp -d)"
   ```

---

## Casos de Uso

### `TESTCASE-001`: Iniciar un espacio de trabajo y usarlo desde cualquier carpeta del proyecto
- **Nota técnica:** Inicialización de `.shipyard/` y resolución desde subdirectorios (estilo `.git`) + precedencia `--user`.
- **Precondición:** Carpeta temporal vacía sin `.shipyard/`.
- **Pasos:**
  1. Intentar listar proyectos fuera de un workspace: `sy project list`
  2. Inicializar el workspace en la raíz como `alice`: `sy init --user alice`
  3. Crear una subcarpeta `apps/web/` y listar proyectos desde ahí: `sy project list --json`
  4. Crear el proyecto `acme-web` sobrescribiendo el usuario a `bob`: `sy project create acme-web --name "Acme Web" --user bob`
- **Esperado:**
  - El paso 1 falla con exit code `2` (`NO_WORKSPACE`).
  - El paso 2 crea `.shipyard/config.yaml` y `.shipyard/shipyard.db`.
  - El paso 3 encuentra `.shipyard/` subiendo carpetas y responde `ok: true`.
  - El paso 4 registra `author: bob` (`--user` tiene prioridad sobre `config.yaml`).

### `TESTCASE-002`: Crear un requerimiento, redactar su diseño y guardar nuevas versiones del texto
- **Nota técnica:** Flujo SDD (`Issue` → `Spec`) y versionado de `contents` con `--body-file`, `--body -` y `--md`.
- **Precondición:** Proyecto `acme-web` (`PROJ-001`) creado.
- **Pasos:**
  1. Registrar el requerimiento desde un archivo `issue.md`:
     `sy issue create --project acme-web --type feature --title "Add contact form" --body-file issue.md --json`
  2. Redactar el diseño técnico inicial desde `spec_v1.md`:
     `sy spec create --issue ISSUE-001 --project acme-web --title "Contact form design" --body-file spec_v1.md --json`
  3. Actualizar el diseño enviando la versión 2 por entrada estándar y aprobarlo:
     `cat spec_v2.md | sy spec update SPEC-001 --body - --status approved`
  4. Consultar la versión actual y la versión 1 en formato Markdown:
     `sy spec show SPEC-001 --md` y `sy spec show SPEC-001 --md --version 1`
- **Esperado:**
  - `ISSUE-001` y `SPEC-001` quedan enlazados (`links_to`).
  - El paso 3 incrementa `objects.version` y crea la revisión `2` en `contents`.
  - El paso 4 imprime Markdown limpio (`# SPEC-001: ...`) distinto entre v2 y v1.

### `TESTCASE-003`: Tomar una tarea, evitar que dos personas la reclamen a la vez y enviarla a revisión
- **Nota técnica:** `Task`: delegación atómica (`claim`/`release`), `external_ref` y cola de `sy review`.
- **Precondición:** `SPEC-001` existente.
- **Pasos:**
  1. Crear una tarea de construcción enlazada al PR externo:
     `sy task create --spec SPEC-001 --type build --title "Implement contact form" --ref https://github.com/acme/web/pull/42`
  2. `bob` reclama la tarea: `sy task claim TASK-001 --user bob`
  3. `alice` intenta reclamar la misma tarea: `sy task claim TASK-001 --user alice`
  4. `bob` la marca lista para revisión: `sy task update TASK-001 --status in_review --user bob`
  5. Consultar la cola de revisión: `sy review --json`
  6. `bob` libera la tarea: `sy task release TASK-001 --user bob`
- **Esperado:**
  - El paso 2 asigna `TASK-001` a `bob`.
  - El paso 3 falla con exit code `4` (`CONFLICT`).
  - El paso 5 muestra `TASK-001` junto con la URL del PR en `external_ref`.
  - El paso 6 deja `assignee` en `null`.

### `TESTCASE-004`: Organizar el trabajo en un sprint, marcar bloqueos y ver el tablero
- **Nota técnica:** `Sprint`, reemplazo de sprint vigente (`links_to`), dependencias (`blocks`) y `sy board`.
- **Precondición:** `ISSUE-001`, `SPEC-001`, `TASK-001` existentes.
- **Pasos:**
  1. Crear dos sprints: `sy sprint create --title "Sprint 1" --goal "Launch contact page"` (`SPRINT-001`) y `sy sprint create --title "Sprint 2" --goal "Cleanup"` (`SPRINT-002`).
  2. Asignar la tarea al primer sprint: `sy link TASK-001 links_to SPRINT-001`
  3. Moverla por spillover al segundo sprint: `sy link TASK-001 links_to SPRINT-002`
  4. Marcar una dependencia válida y probar un auto-bloqueo inválido:
     `sy link ISSUE-001 blocks TASK-001` y `sy link TASK-001 blocks TASK-001`
  5. Ver el tablero del sprint activo: `sy board --sprint SPRINT-002`
- **Esperado:**
  - El paso 3 reemplaza el enlace a `SPRINT-001` por `SPRINT-002` (máximo un sprint vigente).
  - El auto-bloqueo `TASK-001 blocks TASK-001` falla con exit code `2` (`INVALID_INPUT`).
  - `sy board` muestra `TASK-001` en su columna de `status`.

### `TESTCASE-005`: Buscar ítems, ordenar resultados y revisar el historial de cambios
- **Nota técnica:** Búsqueda (`sy search`), paginación/orden (`SortBy` allowlist) y auditoría en `activity_log`.
- **Precondición:** Múltiples ítems con cambios de estado y asignación.
- **Pasos:**
  1. Actualizar dos campos en una sola llamada: `sy task update TASK-001 --status done --assignee alice`
  2. Consultar el historial de la tarea: `sy log TASK-001 --json`
  3. Buscar por texto con filtro y paginación: `sy search "contact" --type task --limit 5 --offset 0 --json`
  4. Probar un ordenamiento inválido: `sy issue list --sort invalid_col`
- **Esperado:**
  - El paso 2 muestra 1 entrada en `activity_log` por cada campo modificado (`status` y `assignee`).
  - El paso 3 devuelve `Page[Object]` incluyendo `TASK-001`.
  - El paso 4 falla con exit code `2` (`INVALID_INPUT`) por la allowlist de `SortBy`.

### `TESTCASE-006`: Evitar que dos personas sobrescriban cambios al mismo tiempo
- **Nota técnica:** Optimistic locking (`--if-version` → `CONFLICT`) y concurrencia SQLite (`WAL` + `BEGIN IMMEDIATE`).
- **Precondición:** `SPEC-001` en `version >= 2`.
- **Pasos:**
  1. Intentar editar `SPEC-001` enviando una versión vieja:
     `sy spec update SPEC-001 --title "Stale edit" --if-version 1 --json`
  2. Lanzar dos procesos en paralelo creando bugs al mismo tiempo:
     `sy issue create --project acme-web --type bug --title "Concurrent A"` y `sy issue create --project acme-web --type bug --title "Concurrent B"`
- **Esperado:**
  - El paso 1 falla con exit code `4` (`CONFLICT`).
  - El paso 2 crea ambos bugs con keys consecutivas sin `SQLITE_BUSY` ni colisión de secuencia.

### `TESTCASE-007`: Recibir respuestas consistentes para automatizaciones y scripts
- **Nota técnica:** Contrato `--json` (`Response[T]`) y códigos de salida deterministas (`ExitCode`).
- **Precondición:** Workspace inicializado.
- **Pasos:**
  1. Consultar un identificador inexistente: `sy spec show SPEC-999 --json`
  2. Inspeccionar las salidas `--json` de éxito y error generadas en `TESTCASE-001..006`.
- **Esperado:**
  - El paso 1 devuelve `{"ok":false,"error":{"code":"NOT_FOUND",...}}` con exit code `3`.
  - Todas las respuestas cumplen el envelope `Response[T]`.
