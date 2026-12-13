---
type: spec
key: SPEC-007
title: CLI Search y Log
project: shipyard
issue: ISSUE-001
release: v0.1.0
status: approved
author: carlos
pr: 7/7
depends_on:
  - SPEC-006
---

# SPEC-007: CLI Search y Log

## 1. Contexto

Cierra `v0.1.0` agregando las consultas transversales de búsqueda sobre `objects` (`sy search`) y timeline de auditoría (`sy log`), más la prueba end-to-end completa del *Quick look* de `README.md`.

---

## 2. Alcance

### Incluido
- Comandos `sy search` y `sy log`.
- Prueba de integración end-to-end del flujo completo `v0.1.0` en `e2e_test.go`.

### Excluido
- `sy serve` y modo `--remote` (`0.2`).

### Archivos previstos

```text
internal/cli/root.go          # registrar subcomandos search y log
internal/cli/search.go
internal/cli/log.go
internal/cli/e2e_test.go
```

---

## 3. Diseño Técnico

| Comando | Args | Flags principales | Acción |
| :--- | :--- | :--- | :--- |
| `sy search` | `<query>` | `--type`, `--namespace`, `--limit`, `--offset` | `Search` |
| `sy log` | `[key]` | `--last <n>` | `Log` |

- **Validadores `Args`:** `search` usa `cobra.ExactArgs(1)`; `log` usa `cobra.MaximumNArgs(1)`.

---

## 4. Plan de ejecución

| Key | `task_type` | Título | Depende de |
| :--- | :--- | :--- | :--- |
| `TASK-017` | `build` | Comandos `sy search`, `sy log` y test end-to-end `v0.1.0` | `SPEC-006` |
| `TASK-018` | `review` | Review PR 7/7 contra DoD (`SPEC-007`) | `TASK-017` |

---

## 5. Definition of Done (DoD)

- [ ] Existen y pasan en verde en `internal/cli/e2e_test.go`:
  - `TestCLISearchAndLog`: `sy search` filtrando por `--type`/`--namespace` y `sy log` general y por `<key>`.
  - `TestCLIQuickLookEndToEnd`: ejecuta el *Quick look* completo de `README.md` (`init` → `project` → `issue` → `spec` → `task` → `board` → `log`) con `--json` y modo humano.
- [ ] Comandos obligatorios en verde:
  - `CGO_ENABLED=0 go build ./cmd/sy`
  - `go vet ./...`
  - `go test -race -v ./...`
