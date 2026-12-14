package cli

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

type reportRenderer interface {
	Render(w io.Writer, report core.Report) error
}

func newReportRenderer(format string) (reportRenderer, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "md", "markdown":
		return markdownRenderer{}, nil
	case "html":
		return htmlRenderer{}, nil
	case "json":
		return jsonRenderer{}, nil
	default:
		return nil, fmt.Errorf("unsupported report format %q (valid: md, html, json): %w", format, core.ErrInvalidInput)
	}
}

func newReportCmd(rt *runtime) *cobra.Command {
	var sprint string
	var project string
	var format string
	var out string

	cmd := &cobra.Command{
		Use:   "report",
		Short: "Generate a sprint or project report",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			report, err := app.BuildReport(cmd.Context(), core.ReportInput{
				SprintKey:  sprint,
				ProjectRef: project,
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeReportOutput(cmd, out, func(w io.Writer) error {
					return writeJSON(w, Response[core.Report]{OK: true, Data: report})
				})
			}

			renderer, err := newReportRenderer(format)
			if err != nil {
				return err
			}

			return writeReportOutput(cmd, out, func(w io.Writer) error {
				return renderer.Render(w, *report)
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&sprint, "sprint", "", "sprint key to report on")
	flags.StringVar(&project, "project", "", "project key or slug to report on")
	flags.StringVar(&format, "format", "md", "output format (md|html|json)")
	flags.StringVar(&out, "out", "", "write the report to a file (prints the generated path)")

	return cmd
}

func writeReportOutput(cmd *cobra.Command, out string, render func(io.Writer) error) error {
	cleanedOut := strings.TrimSpace(out)
	if cleanedOut == "" {
		return render(cmd.OutOrStdout())
	}

	if err := os.MkdirAll(filepath.Dir(cleanedOut), 0o755); err != nil {
		return fmt.Errorf("create report output directory for %q: %w", cleanedOut, err)
	}

	file, err := os.Create(cleanedOut)
	if err != nil {
		return fmt.Errorf("create report output %q: %w", cleanedOut, err)
	}

	renderErr := render(file)
	closeErr := file.Close()
	if renderErr != nil {
		return renderErr
	}
	if closeErr != nil {
		return fmt.Errorf("close report output %q: %w", cleanedOut, closeErr)
	}

	if _, err := fmt.Fprintln(cmd.OutOrStdout(), cleanedOut); err != nil {
		return fmt.Errorf("write report output path: %w", err)
	}
	return nil
}

type markdownRenderer struct{}

func (markdownRenderer) Render(w io.Writer, report core.Report) error {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("type: report\n")
	if report.Sprint != nil {
		fmt.Fprintf(&b, "sprint: %q\n", report.Sprint.Key)
	}
	if report.Project != nil {
		fmt.Fprintf(&b, "project: %q\n", report.Project.Key)
	}
	fmt.Fprintf(&b, "generated_at: %q\n", report.GeneratedAt)
	b.WriteString("---\n\n")

	title := "ShipYard Report"
	switch {
	case report.Sprint != nil && report.Project != nil:
		title = fmt.Sprintf("ShipYard Report — %s / %s", report.Sprint.Key, report.Project.Key)
	case report.Sprint != nil:
		title = fmt.Sprintf("ShipYard Report — %s %s", report.Sprint.Key, report.Sprint.Title)
	case report.Project != nil:
		title = fmt.Sprintf("ShipYard Report — %s %s", report.Project.Key, report.Project.Title)
	}
	fmt.Fprintf(&b, "# %s\n\n", title)

	b.WriteString("## Summary\n\n")
	fmt.Fprintf(&b, "- Total objects: %d\n", report.Summary.Total)
	fmt.Fprintf(&b, "- Terminal (done/closed): %d (%.1f%%)\n", report.Summary.TerminalCount, report.Summary.TerminalPct)
	fmt.Fprintf(&b, "- Non-terminal: %d\n", report.Summary.NonTerminal)
	fmt.Fprintf(&b, "- Lead time (avg hours): %s\n", formatOptionalHours(report.FlowMetrics.AvgLeadTimeHours))
	fmt.Fprintf(&b, "- Cycle time (avg hours): %s\n", formatOptionalHours(report.FlowMetrics.AvgCycleTimeHours))
	fmt.Fprintf(&b, "- QA runs: %d (passed=%d failed=%d skipped=%d)\n\n", report.QA.Totals.Runs, report.QA.Totals.Passed, report.QA.Totals.Failed, report.QA.Totals.Skipped)

	b.WriteString("### By Type\n\n")
	b.WriteString("| TYPE | COUNT |\n|---|---:|\n")
	for _, entry := range sortedCountEntries(report.Summary.ByType) {
		fmt.Fprintf(&b, "| %s | %d |\n", entry.Key, entry.Value)
	}
	if len(report.Summary.ByType) == 0 {
		b.WriteString("| (none) | 0 |\n")
	}
	b.WriteString("\n")

	b.WriteString("### By Status\n\n")
	b.WriteString("| STATUS | COUNT |\n|---|---:|\n")
	for _, entry := range sortedCountEntries(report.Summary.ByStatus) {
		fmt.Fprintf(&b, "| %s | %d |\n", entry.Key, entry.Value)
	}
	if len(report.Summary.ByStatus) == 0 {
		b.WriteString("| (none) | 0 |\n")
	}
	b.WriteString("\n")

	b.WriteString("## Board\n\n")
	if len(report.Columns) == 0 {
		b.WriteString("_No objects in scope._\n\n")
	}
	for _, col := range report.Columns {
		fmt.Fprintf(&b, "### %s (%d)\n\n", col.Status, len(col.Items))
		b.WriteString("| KEY | TYPE | TITLE | ASSIGNEE | BLOCKED_BY |\n|---|---|---|---|---|\n")
		for _, item := range col.Items {
			blockedBy := strings.Join(report.BlockedBy[item.Key], ", ")
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				escapeMarkdownTable(item.Key),
				escapeMarkdownTable(string(item.Type)),
				escapeMarkdownTable(item.Title),
				escapeMarkdownTable(stringOrEmpty(item.Assignee)),
				escapeMarkdownTable(blockedBy),
			)
		}
		if len(col.Items) == 0 {
			b.WriteString("| (none) | - | - | - | - |\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## QA\n\n")
	fmt.Fprintf(&b, "Totals: %d runs, %d passed, %d failed, %d skipped\n\n", report.QA.Totals.Runs, report.QA.Totals.Passed, report.QA.Totals.Failed, report.QA.Totals.Skipped)
	b.WriteString("| RUN | STATUS | VERDICT | EXECUTOR | RELEASE |\n|---|---|---|---|---|\n")
	for _, run := range report.QA.Runs {
		verdict := ""
		if run.Item.Verdict != nil {
			verdict = *run.Item.Verdict
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			escapeMarkdownTable(run.Item.Key),
			escapeMarkdownTable(string(run.Item.Status)),
			escapeMarkdownTable(verdict),
			escapeMarkdownTable(run.Item.Executor),
			escapeMarkdownTable(stringOrEmpty(run.Item.Release)),
		)
	}
	if len(report.QA.Runs) == 0 {
		b.WriteString("| (none) | - | - | - | - |\n")
	}
	b.WriteString("\n")

	b.WriteString("## Recent Activity\n\n")
	b.WriteString("| TIME | KEY | ACTION | FIELD | SUMMARY |\n|---|---|---|---|---|\n")
	for _, activity := range report.RecentActivity {
		key := ""
		if activity.ObjectKey != nil {
			key = *activity.ObjectKey
		}
		field := ""
		if activity.Field != nil {
			field = *activity.Field
		}
		summary := ""
		if activity.Summary != nil {
			summary = *activity.Summary
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			escapeMarkdownTable(activity.CreatedAt),
			escapeMarkdownTable(key),
			escapeMarkdownTable(activity.Action),
			escapeMarkdownTable(field),
			escapeMarkdownTable(summary),
		)
	}
	if len(report.RecentActivity) == 0 {
		b.WriteString("| (none) | - | - | - | - |\n")
	}
	b.WriteString("\n")

	_, err := io.WriteString(w, b.String())
	return err
}

type jsonRenderer struct{}

func (jsonRenderer) Render(w io.Writer, report core.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

type htmlRenderer struct{}

func (htmlRenderer) Render(w io.Writer, report core.Report) error {
	tmpl, err := template.New("report").Funcs(template.FuncMap{
		"join": strings.Join,
		"opt":  stringOrEmpty,
		"optStr": func(v *string) string {
			if v == nil {
				return ""
			}
			return *v
		},
		"hours":   formatOptionalHours,
		"pct":     func(v float64) string { return fmt.Sprintf("%.1f%%", v) },
		"counts":  sortedCountEntries,
		"blocked": func(blockedBy map[string][]string, key string) string { return strings.Join(blockedBy[key], ", ") },
	}).Parse(reportHTMLTemplate)
	if err != nil {
		return fmt.Errorf("parse report html template: %w", err)
	}
	return tmpl.Execute(w, report)
}

type countEntry struct {
	Key   string
	Value int
}

func sortedCountEntries(m map[string]int) []countEntry {
	entries := make([]countEntry, 0, len(m))
	for key, value := range m {
		entries = append(entries, countEntry{Key: key, Value: value})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Value == entries[j].Value {
			return entries[i].Key < entries[j].Key
		}
		return entries[i].Value > entries[j].Value
	})
	return entries
}

func formatOptionalHours(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *v)
}

func escapeMarkdownTable(value string) string {
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	return value
}

const reportHTMLTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>ShipYard Report</title>
  <style>
    :root {
      color-scheme: light dark;
      --bg: #f6f8fa;
      --fg: #1f2328;
      --muted: #656d76;
      --card: #ffffff;
      --border: #d0d7de;
      --accent: #0969da;
      --good: #1a7f37;
      --bad: #cf222e;
      --warn: #9a6700;
      --badge-bg: #ddf4ff;
      --badge-fg: #0969da;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #0d1117;
        --fg: #e6edf3;
        --muted: #8b949e;
        --card: #161b22;
        --border: #30363d;
        --accent: #4493f8;
        --good: #3fb950;
        --bad: #f85149;
        --warn: #d29922;
        --badge-bg: #1f3a5f;
        --badge-fg: #79c0ff;
      }
    }
    * { box-sizing: border-box; }
    body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif; background: var(--bg); color: var(--fg); line-height: 1.5; }
    main { max-width: 1200px; margin: 0 auto; padding: 24px 16px 48px; }
    h1 { margin: 0 0 4px; font-size: 28px; }
    h2 { margin-top: 32px; margin-bottom: 12px; font-size: 20px; border-bottom: 1px solid var(--border); padding-bottom: 6px; }
    h3 { margin-top: 20px; margin-bottom: 8px; font-size: 16px; color: var(--muted); }
    .meta { color: var(--muted); margin: 0 0 24px; font-size: 14px; }
    .kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; margin: 16px 0 24px; }
    .card { background: var(--card); border: 1px solid var(--border); border-radius: 8px; padding: 14px 16px; }
    .card .label { display: block; font-size: 12px; color: var(--muted); text-transform: uppercase; letter-spacing: .04em; }
    .card .value { display: block; font-size: 24px; font-weight: 600; margin-top: 4px; }
    .good { color: var(--good); }
    .bad { color: var(--bad); }
    .warn { color: var(--warn); }
    table { width: 100%; border-collapse: collapse; background: var(--card); border: 1px solid var(--border); border-radius: 6px; overflow: hidden; margin-bottom: 16px; font-size: 14px; }
    th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid var(--border); vertical-align: top; }
    th { background: rgba(127,127,127,0.06); font-weight: 600; font-size: 12px; text-transform: uppercase; letter-spacing: .03em; color: var(--muted); }
    tr:last-child td { border-bottom: none; }
    .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; background: var(--badge-bg); color: var(--badge-fg); font-size: 12px; white-space: nowrap; }
    .empty { color: var(--muted); font-style: italic; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
    @media (max-width: 640px) {
      h1 { font-size: 22px; }
      .card .value { font-size: 20px; }
      th, td { padding: 6px 8px; font-size: 13px; }
    }
  </style>
</head>
<body>
<main>
  <h1>ShipYard Report</h1>
  <p class="meta">
    Generated at {{.GeneratedAt}}
    {{if .Sprint}} · Sprint: {{.Sprint.Key}} — {{.Sprint.Title}}{{end}}
    {{if .Project}} · Project: {{.Project.Key}} — {{.Project.Title}}{{end}}
  </p>

  <div class="kpis">
    <div class="card"><span class="label">Total objects</span><span class="value">{{.Summary.Total}}</span></div>
    <div class="card"><span class="label">Completed</span><span class="value">{{pct .Summary.TerminalPct}}</span></div>
    <div class="card"><span class="label">Avg lead time (h)</span><span class="value">{{hours .FlowMetrics.AvgLeadTimeHours}}</span></div>
    <div class="card"><span class="label">Avg cycle time (h)</span><span class="value">{{hours .FlowMetrics.AvgCycleTimeHours}}</span></div>
    <div class="card"><span class="label">QA verdict</span><span class="value {{if gt .QA.Totals.Failed 0}}bad{{else if gt .QA.Totals.Runs 0}}good{{end}}">{{.QA.Totals.Passed}}P / {{.QA.Totals.Failed}}F / {{.QA.Totals.Skipped}}S</span></div>
  </div>

  <h2>Summary</h2>
  <table>
    <thead><tr><th>Type</th><th>Count</th></tr></thead>
    <tbody>
      {{range counts .Summary.ByType}}<tr><td>{{.Key}}</td><td>{{.Value}}</td></tr>{{else}}<tr><td colspan="2" class="empty">No objects</td></tr>{{end}}
    </tbody>
  </table>
  <table>
    <thead><tr><th>Status</th><th>Count</th></tr></thead>
    <tbody>
      {{range counts .Summary.ByStatus}}<tr><td>{{.Key}}</td><td>{{.Value}}</td></tr>{{else}}<tr><td colspan="2" class="empty">No objects</td></tr>{{end}}
    </tbody>
  </table>

  <h2>Board</h2>
  {{if not .Columns}}<p class="empty">No objects in scope.</p>{{end}}
  {{range .Columns}}
  <h3>{{.Status}} ({{len .Items}})</h3>
  <table>
    <thead><tr><th>Key</th><th>Type</th><th>Title</th><th>Assignee</th><th>Blocked by</th></tr></thead>
    <tbody>
      {{range .Items}}
      <tr>
        <td class="mono">{{.Key}}</td>
        <td>{{.Type}}</td>
        <td>{{.Title}}</td>
        <td>{{opt .Assignee}}</td>
        <td>{{ $b := blocked $.BlockedBy .Key }}{{if $b}}<span class="badge">{{$b}}</span>{{end}}</td>
      </tr>
      {{else}}<tr><td colspan="5" class="empty">No items</td></tr>{{end}}
    </tbody>
  </table>
  {{end}}

  <h2>QA Runs</h2>
  <p class="meta">Totals: {{.QA.Totals.Runs}} runs, {{.QA.Totals.Passed}} passed, {{.QA.Totals.Failed}} failed, {{.QA.Totals.Skipped}} skipped</p>
  <table>
    <thead><tr><th>Run</th><th>Status</th><th>Verdict</th><th>Executor</th><th>Release</th></tr></thead>
    <tbody>
      {{range .QA.Runs}}
      <tr>
        <td class="mono">{{.Item.Key}}</td>
        <td>{{.Item.Status}}</td>
        <td>{{optStr .Item.Verdict}}</td>
        <td>{{.Item.Executor}}</td>
        <td>{{opt .Item.Release}}</td>
      </tr>
      {{else}}<tr><td colspan="5" class="empty">No QA runs</td></tr>{{end}}
    </tbody>
  </table>

  <h2>Recent Activity</h2>
  <table>
    <thead><tr><th>Time</th><th>Key</th><th>Action</th><th>Field</th><th>Summary</th></tr></thead>
    <tbody>
      {{range .RecentActivity}}
      <tr>
        <td class="mono">{{.CreatedAt}}</td>
        <td class="mono">{{optStr .ObjectKey}}</td>
        <td>{{.Action}}</td>
        <td>{{optStr .Field}}</td>
        <td>{{optStr .Summary}}</td>
      </tr>
      {{else}}<tr><td colspan="5" class="empty">No recent activity</td></tr>{{end}}
    </tbody>
  </table>
</main>
</body>
</html>`
