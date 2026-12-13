---
type: testrun
key: TESTRUN-001
testsuite: TESTSUITE-001
title: Corrida QA v0.1.0
project: shipyard
release: v0.1.0
commit: d8c2f47
status: passed
executor: robin
---

# TESTRUN-001: Corrida QA `v0.1.0`

- **Suite:** [QA-SUITE-v0.1.md](QA-SUITE-v0.1.md) (`TESTSUITE-001`)
- **Commit auditado:** `d8c2f47` (`main`)
- **Binario:** `CGO_ENABLED=0 go build -o /tmp/sy ./cmd/sy`
- **Entorno:** Directorio temporal limpio (`mktemp -d`), Linux `amd64`, Go `1.27`
- **Issue de seguimiento:** [ISSUE-002](../issues/ISSUE-002-v0.1-qa-findings.md)

## Resultados

| ID | Modo | Ejecución | Resultado | Evidencia / Notas |
| :--- | :---: | :---: | :---: | :--- |
| `TESTCASE-001` | `automated` | CLI script | `PASS` | `project list` fuera de workspace → exit `2` (`no workspace found`); `init --user alice` crea `config.yaml` + `shipyard.db`; desde `apps/web` descubre `.shipyard/` (`ok: true`); `--user bob` registra `author: "bob"`. |
| `TESTCASE-002` | `automated` | CLI script | `PASS` | `ISSUE-001` y `SPEC-001` enlazados (`links_to`); `spec update --body -` sube a `version: 2` y `status: approved`; `show --md` vs `--md --version 1` devuelven v2 y v1 respectivamente. |
| `TESTCASE-003` | `automated` | CLI script | `PASS` | `claim` por `bob` → `assignee: "bob"`; `claim` por `alice` → exit `4` (`CONFLICT`); `sy review --json` lista `TASK-001` con `external_ref`; `release` limpia `assignee`. |
| `TESTCASE-004` | `manual` | Manual (`carlos`) | `PASS` | `SPRINT-001` y `SPRINT-002` creados; `link TASK-001 links_to SPRINT-002` reemplaza `SPRINT-001`; `TASK-001 blocks TASK-001` → exit `2` (`self link is not allowed`); `sy board --sprint SPRINT-002` muestra `TASK-001` bajo `[open]` y `SPRINT-001` queda vacío. |
| `TESTCASE-005` | `automated` | CLI script | `PASS` | `task update --status done --assignee alice` genera 2 entradas en `activity_log` (`status` y `assignee`); `search "contact" --type task` devuelve `Page[Object]` con `TASK-001`; `--sort invalid_col` → exit `2` (`INVALID_INPUT`). |
| `TESTCASE-006` | `automated` | CLI script | `PASS` | `spec update --if-version 1` sobre v2 → exit `4` (`CONFLICT`); 2 procesos paralelos crean `ISSUE-002` e `ISSUE-003` con exit `0`, sin `SQLITE_BUSY` ni colisión. |
| `TESTCASE-007` | `automated` | CLI script | `PASS` | `spec show SPEC-999 --json` → `{"ok":false,"error":{"code":"NOT_FOUND",...}}` con exit `3`; todas las salidas cumplen `Response[T]`. |

## Hallazgos

- **F-01** (`docs/build`, resuelto en [ISSUE-002](../issues/ISSUE-002-v0.1-qa-findings.md)): Se agregó `## Install` en `README.md`, `## Prerrequisitos` en `QA-SUITE-v0.1.md` y `.gitignore`.
- **F-02** (`docs/qa`, resuelto en [ISSUE-002](../issues/ISSUE-002-v0.1-qa-findings.md)): Se ajustó el modo de `TESTCASE-002` y `TESTCASE-003` a `automated`, dejando `TESTCASE-004` como `manual`.
- **0 hallazgos funcionales** en los 7 casos de uso de `TESTSUITE-001`.

## Aceptación

- **Veredicto QA:** `PASS (7/7)` (`6/6 automated` + `1/1 manual`)
- **Aprobación del Capitán (`v0.1.0`):** `APROBADO` — `carlos` (`2026-12-13`)
