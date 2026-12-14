---
type: spec
key: SPEC-014
title: Sprint & Project Reports (sy report --format md|html|json)
project: shipyard
issues:
  - ISSUE-010
release: v0.3.0
status: approved
author: carlos
depends_on:
  - SPEC-012
---

# SPEC-014: Sprint & Project Reports (`sy report`)

## 1. Contexto

Al cerrar un sprint o auditar un proyecto, queremos generar un reporte autocontenido desde SQLite sin mantener documentos a mano (`ISSUE-010`): estado de objetos, métricas de flujo derivadas directamente de `activity_log` (sin hooks) y resumen de corridas QA (`SPEC-012`), exportable en Markdown, HTML y JSON.

## 2. Alcance (In Scope)

1. **Servicio de agregación en `core.App` (`internal/core/report.go`):**
   - `BuildReport(ctx context.Context, input ReportInput) (*Report, error)` aceptando `--sprint <KEY>` y/o `--project <KEY|SLUG>` (requiere al menos uno; si ninguno se pasa, retorna `ErrInvalidInput`).
   - El struct `Report` incluye:
     - Metadatos (`GeneratedAt`, `Sprint *Sprint`, `Project *Project`).
     - `Summary`: total de objetos, conteos por `type` y por `status`, porcentaje de ítems terminales (`done`/`closed`).
     - `FlowMetrics`: `AvgLeadTimeHours` (creación → `done`) y `AvgCycleTimeHours` (primera transición a `in_progress` → `done`), calculados sobre `activity_log` (usando punteros `*float64` `omitempty` cuando no haya ítems completados).
     - `Columns []BoardColumn` y `BlockedBy map[string][]string` (reutilizando `App.Board`).
     - `QA`: lista de `TestrunDetail` asociados al sprint/release con totales agregados (`Runs`, `Passed`, `Failed`, `Skipped`).
     - `RecentActivity []Activity` (últimos 20 eventos relevantes).
2. **Arquitectura de renderizado DRY (`ReportRenderer`) y comando CLI `sy report` (`internal/cli/report.go`):**
   - Definir la interfaz idiomática `ReportRenderer` (`Render(w io.Writer, report core.Report) error`) con implementaciones desacopladas (`markdownRenderer`, `htmlRenderer`, `jsonRenderer`) resueltas vía factory (`newReportRenderer(format string)`), manteniendo toda la agregación en `core.App.BuildReport` (DRY, fácil de extender con nuevos formatos sin tocar el comando).
   - `sy report [--sprint <KEY>] [--project <KEY|SLUG>] [--format md|html|json] [--out <file>]`
   - Default `--format md` (si `--json` global está activo, fuerza formato JSON `Response[core.Report]`).
   - Si `--out <file>` se provee, escribe al archivo (creando carpetas padre) e imprime la ruta generada; si se omite, escribe a `stdout`.
   - **Renderizado HTML (`html/template` de stdlib, cero dependencias ni CDN):**
     - Archivo HTML único autocontenido, responsive, con CSS inline (soporte `prefers-color-scheme: dark/light`), auto-escaping contra XSS, tarjetas KPI arriba (total, % completado, lead/cycle time, veredicto QA), tabla por estado con badge `BLOCKED_BY`, tabla de `Testruns`/resultados QA y actividad reciente.
   - **Renderizado Markdown:**
     - Documento limpio con frontmatter YAML mínimo, resumen KPI, tablas por estado, sección QA y actividad reciente (compatible con bitácoras en `docs/`).

## 3. Fuera de alcance (Out of Scope)

- Hooks de eventos en tiempo real (`ISSUE-009`).
- Gráficos JS externos o dependencias frontend (`node`/`pnpm`).

## 4. Archivos permitidos

- `internal/core/report.go`
- `internal/core/report_test.go`
- `internal/cli/root.go`
- `internal/cli/report.go`
- `internal/cli/report_test.go`

## 5. Definition of Done (DoD)

- [ ] `go vet ./...` pasa sin advertencias.
- [ ] `go test -race -count=1 ./...` pasa cubriendo:
  - Cálculo exacto de `Summary`, `FlowMetrics` (`lead`/`cycle` time) y sección `QA` en `core/report_test.go`
  - Renderizado `md`, `html` (verificando HTML válido y escaping de caracteres `<script>` en títulos) y `json` (`Response[core.Report]`)
  - Escritura a `--out <file>` y rechazo cuando faltan `--sprint`/`--project` o `--format` inválido (`exit 2`)
- [ ] `CGO_ENABLED=0 go build ./cmd/sy` compila limpio.
