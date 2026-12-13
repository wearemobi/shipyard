---
type: testrun
key: TESTRUN-002
title: Corrida QA v0.1.1
project: shipyard
release: v0.1.1
commit: 0fe4ad0
status: passed
executor: robin
---

# TESTRUN-002: Corrida QA `v0.1.1`

- **PR / Commit auditado:** [#10](https://github.com/wearemobi/shipyard/pull/10) · `0fe4ad0` (`main`)
- **Binario:** `CGO_ENABLED=0 go install ./cmd/sy` (`/home/cq/go/bin/sy`)
- **Entorno:** Workspace [`shipyard`](../../) (`SPRINT-003`), Linux `amd64`, Go `1.27.4`
- **Issues verificados:** `ISSUE-005`, `ISSUE-007` (en `sy` / `SPRINT-003`)

## Resultados

| Check | Modo | Ejecución | Resultado | Evidencia / Notas |
| :--- | :---: | :---: | :---: | :--- |
| `go test -race -count=1 ./...` | `automated` | Go test suite | `PASS` | `internal/cli`, `internal/core`, `internal/store/sqlite` en `main` @ `0fe4ad0`. |
| `ISSUE-005` (`sy log` `object_key`) | `manual` | CLI en vivo | `PASS` | `sy log --last 5` muestra `TASK-001`, `ISSUE-017`, `ISSUE-016`, `ISSUE-007` en columna `OBJECT`; `sy log --last 2 --json` incluye `"object_key": "TASK-001"`. |
| `ISSUE-007` (estados válidos en error) | `manual` | CLI en vivo | `PASS` | `sy issue update ISSUE-005 --status bogus` → exit `2` con `(valid: triage, open, in_progress, done, canceled): invalid input`. |

## Hallazgos

- **0 hallazgos bloqueantes** en `v0.1.1`.

## Aceptación

- **Veredicto QA:** `PASS (3/3)` (`1/1 automated` + `2/2 manual`)
- **Aprobación del Capitán (`v0.1.1`):** `APROBADO` — `carlos` (`2026-12-13`)
