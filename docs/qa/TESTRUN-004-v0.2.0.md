---
type: testrun
key: TESTRUN-004
title: Corrida QA v0.2.0
project: shipyard
release: v0.2.0
commit: d1487ea
status: passed
executor: nami
---

# TESTRUN-004: Corrida QA `v0.2.0`

- **PRs / Commit auditado:** [#13](https://github.com/wearemobi/shipyard/pull/13) (`SPEC-011`), [#14](https://github.com/wearemobi/shipyard/pull/14) (`SPEC-010`) · `d1487ea` (`main`)
- **Binario:** `CGO_ENABLED=0 go install ./cmd/sy` (`/home/cq/go/bin/sy`)
- **Entorno:** Workspace [`shipyard`](../../) (`SPRINT-002`), Linux `amd64`, Go `1.27.4`
- **Issues verificados:** `ISSUE-004`, `ISSUE-017` (en `sy` / `SPRINT-002`)

## Resultados

| Check | Modo | Ejecución | Resultado | Evidencia / Notas |
| :--- | :---: | :---: | :---: | :--- |
| `go test -race -count=1 ./...` | `automated` | Go test suite | `PASS` | `internal/cli` (`3.162s`), `internal/core` (`1.648s`), `internal/store/sqlite` (`1.244s`) en `main` @ `d1487ea` (incluye tests `remote_test.go` con runner SSH inyectado y `backup_test.go`). |
| `ISSUE-017` (`sy backup`) | `manual` | CLI en vivo | `PASS` | `sy backup` crea `.shipyard/backups/shipyard-20261214-172406.db` (`380928` bytes) en caliente sobre WAL. |
| `ISSUE-004` (`sy init --remote`) | `manual` | CLI en vivo | `PASS` | `sy init --user walter --remote ssh://mc@mac-mini/Users/carlos/shipyard-central` crea únicamente `.shipyard/config.yaml` (`user` + `remote`), sin `shipyard.db`. |
| `ISSUE-004` (validación esquema `--remote`) | `manual` | CLI en vivo | `PASS` | `sy --remote http://bad board` → exit `2` (`unsupported scheme "http" (want ssh://): invalid input`). |
| `ISSUE-004` (E2E real Linux → macOS `water7`) | `manual` | `carlos` (`~/Demo` → `water7`) | `PASS` | `sy --remote ssh://mc@water7/Users/mc/SY project create demo --name "Demo"` crea `PROJ-001` en `/Users/mc/SY` sobre SSH. |

## Hallazgos

- **0 hallazgos bloqueantes** en `v0.2.0`.

## Aceptación

- **Veredicto QA:** `PASS (5/5)` (`1/1 automated` + `4/4 manual`)
- **Aprobación del Capitán (`v0.2.0`):** `APROBADO` — `carlos` (`2026-12-14`)
