---
type: testrun
key: TESTRUN-003
title: Corrida QA v0.1.2
project: shipyard
release: v0.1.2
commit: 016bd48
status: passed
executor: nami
---

# TESTRUN-003: Corrida QA `v0.1.2`

- **PRs / Commit auditado:** [#11](https://github.com/wearemobi/shipyard/pull/11) (`SPEC-008`), [#12](https://github.com/wearemobi/shipyard/pull/12) (`SPEC-009`) · `016bd48` (`main`)
- **Binario:** `CGO_ENABLED=0 go install ./cmd/sy` (`/home/cq/go/bin/sy`)
- **Entorno:** Workspace [`shipyard`](../../) (`SPRINT-004`), Linux `amd64`, Go `1.27.4`
- **Issues verificados:** `ISSUE-006`, `ISSUE-008`, `ISSUE-014`, `ISSUE-016` (en `sy` / `SPRINT-004`)

## Resultados

| Check | Modo | Ejecución | Resultado | Evidencia / Notas |
| :--- | :---: | :---: | :---: | :--- |
| `go test -race -count=1 ./...` | `automated` | Go test suite | `PASS` | `internal/cli` (`2.790s`), `internal/core` (`1.619s`), `internal/store/sqlite` (`1.161s`) en `main` @ `016bd48`. |
| `ISSUE-006` (`sy log --limit`) | `manual` | CLI en vivo | `PASS` | `sy log --limit 3` retorna exactamente 3 entradas con columna `OBJECT` legible. |
| `ISSUE-008` (`SY_DIR` override) | `manual` | CLI en vivo | `PASS` | `SY_DIR=/home/cq/GitHub/shipyard /home/cq/go/bin/sy sprint list` desde `/tmp` descubre `.shipyard/` y lista los 4 sprints. |
| `ISSUE-014` (`links` + `show --expand`) | `manual` | CLI en vivo | `PASS` | `sy spec show SPEC-009 --expand` imprime `LINKS:` con `LINK_TYPE`, `DIRECTION`, `KEY`, `STATUS`, `TITLE`. |
| `ISSUE-016` (`sy board` `BLOCKED_BY`) | `manual` | CLI en vivo | `PASS` | Con `ISSUE-003 blocks ISSUE-004`, `sy board --sprint SPRINT-002` muestra `BLOCKED_BY: ISSUE-003` (luego revertido con `unlink`). |

## Hallazgos

- **0 hallazgos bloqueantes** en `v0.1.2`.

## Aceptación

- **Veredicto QA:** `PASS (5/5)` (`1/1 automated` + `4/4 manual`)
- **Aprobación del Capitán (`v0.1.2`):** `APROBADO` — `carlos` (`2026-12-13`)
