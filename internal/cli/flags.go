package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

// ListFlags captura flags compartidos de listado antes de resolver Project/Sprint a IDs.
type ListFlags struct {
	Status    string
	Namespace string
	Release   string
	Assignee  string
	Project   string
	Sprint    string
	Tag       string
	Limit     int
	Offset    int
	SortBy    string
	SortDesc  bool
}

// BindListFlags registra los flags de filtrado, paginación y orden.
func BindListFlags(cmd *cobra.Command, f *ListFlags) {
	flags := cmd.Flags()
	flags.StringVar(&f.Status, "status", "", "filter by status")
	flags.StringVar(&f.Namespace, "namespace", "", "filter by namespace")
	flags.StringVar(&f.Release, "release", "", "filter by release")
	flags.StringVar(&f.Assignee, "assignee", "", "filter by assignee")
	flags.StringVar(&f.Project, "project", "", "filter by project key or slug")
	flags.StringVar(&f.Sprint, "sprint", "", "filter by sprint key")
	flags.StringVar(&f.Tag, "tag", "", "filter by tag")
	flags.IntVar(&f.Limit, "limit", 0, "maximum number of items")
	flags.IntVar(&f.Offset, "offset", 0, "number of items to skip")
	flags.StringVar(&f.SortBy, "sort", "", "sort by created_at|updated_at|key|status|title")
	flags.BoolVar(&f.SortDesc, "desc", false, "sort in descending order")
}

// ToFilter resuelve las referencias de Project/Sprint a IDs y construye el filtro.
func (f ListFlags) ToFilter(ctx context.Context, app application) (core.ListFilter, error) {
	filter := core.ListFilter{
		Status:    optionalFlag(f.Status),
		Namespace: optionalFlag(f.Namespace),
		Release:   optionalFlag(f.Release),
		Assignee:  optionalFlag(f.Assignee),
		Tag:       optionalFlag(f.Tag),
		Limit:     f.Limit,
		Offset:    f.Offset,
		SortBy:    strings.TrimSpace(f.SortBy),
		SortDesc:  f.SortDesc,
	}

	if app == nil && (strings.TrimSpace(f.Project) != "" || strings.TrimSpace(f.Sprint) != "") {
		return core.ListFilter{}, fmt.Errorf("resolve list filters: core app is unavailable")
	}

	if ref := strings.TrimSpace(f.Project); ref != "" {
		project, err := app.GetProject(ctx, ref)
		if err != nil {
			return core.ListFilter{}, fmt.Errorf("resolve project %q: %w", ref, err)
		}
		filter.ProjectID = &project.Item.ID
	}
	if ref := strings.TrimSpace(f.Sprint); ref != "" {
		sprint, err := app.GetSprint(ctx, ref)
		if err != nil {
			return core.ListFilter{}, fmt.Errorf("resolve sprint %q: %w", ref, err)
		}
		filter.SprintID = &sprint.Item.ID
	}
	return filter, nil
}

// ReadBody resuelve --body, --body-file o "--body -" (stdin).
func ReadBody(body, bodyFile string, stdin io.Reader) (*string, error) {
	switch {
	case body != "" && bodyFile != "":
		return nil, fmt.Errorf("read body: --body and --body-file are mutually exclusive: %w", core.ErrInvalidInput)
	case bodyFile != "":
		raw, err := os.ReadFile(bodyFile)
		if err != nil {
			return nil, fmt.Errorf("read body file %q: %w", bodyFile, err)
		}
		content := string(raw)
		return &content, nil
	case body == "-":
		if stdin == nil {
			return nil, fmt.Errorf("read body from stdin: stdin is unavailable: %w", core.ErrInvalidInput)
		}
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read body from stdin: %w", err)
		}
		content := string(raw)
		return &content, nil
	case body != "":
		return &body, nil
	default:
		return nil, nil
	}
}

// optionalFlag normaliza un flag string vacío a nil.
func optionalFlag(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// firstNonEmpty returns the first value with content after trimming.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
