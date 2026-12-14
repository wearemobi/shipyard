package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newIssueCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue",
		Short: "Manage issues",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newIssueCreateCmd(rt),
		newIssueListCmd(rt),
		newIssueShowCmd(rt),
		newIssueUpdateCmd(rt),
	)
	return cmd
}

func newIssueCreateCmd(rt *runtime) *cobra.Command {
	var project, issueType, title, body, bodyFile string
	var namespace, release, assignee, sprint, metadata string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an issue",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			projectRef := strings.TrimSpace(project)
			if projectRef == "" {
				return fmt.Errorf("issue create: --project is required: %w", core.ErrInvalidInput)
			}
			kind, err := parseIssueType(issueType)
			if err != nil {
				return fmt.Errorf("issue create: %w", err)
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("issue create: --title is required: %w", core.ErrInvalidInput)
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateIssue(cmd.Context(), core.CreateIssueInput{
				ProjectRef: projectRef,
				IssueType:  kind,
				Title:      titleValue,
				Body:       content,
				Namespace:  optionalFlag(namespace),
				Release:    optionalFlag(release),
				Assignee:   optionalFlag(assignee),
				SprintKey:  optionalFlag(sprint),
				Metadata:   optionalFlag(metadata),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeIssue(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "project key or slug (required)")
	flags.StringVar(&issueType, "type", "", "issue type: feature|bug|chore (required)")
	flags.StringVar(&title, "title", "", "issue title (required)")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&sprint, "sprint", "", "sprint key")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newIssueListCmd(rt *runtime) *cobra.Command {
	var list ListFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List issues",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := list.ToFilter(cmd.Context(), app)
			if err != nil {
				return err
			}
			objectType := core.TypeIssue
			filter.Type = &objectType

			page, err := app.ListObjects(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Object{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeIssueTable(cmd.OutOrStdout(), page.Items)
		},
	}

	BindListFlags(cmd, &list)
	return cmd
}

func newIssueShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show an issue by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetIssue(cmd.Context(), args[0], optionalVersion(cmd, version))
			if err != nil {
				return err
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Issue]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeIssue(cmd.OutOrStdout(), *detail); err != nil {
					return err
				}
				return writeExpandedLinks(cmd.OutOrStdout(), detail.Item.ID, expanded.Links, expanded.LinkedObjects)
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			if markdown {
				return writeMarkdown(cmd.OutOrStdout(), detail.Item.Key, detail.Item.Title, bodyOf(detail.Content))
			}
			return writeIssue(cmd.OutOrStdout(), *detail)
		},
	}

	cmd.Flags().BoolVar(&markdown, "md", false, "print the issue as markdown")
	cmd.Flags().IntVar(&version, "version", 0, "read a specific body revision")
	cmd.Flags().BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newIssueUpdateCmd(rt *runtime) *cobra.Command {
	var status, issueType, title, body, bodyFile string
	var release, assignee, metadata string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update an issue by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetIssue(cmd.Context(), args[0], nil)
			if err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			input := core.UpdateObjectInput{Key: current.Item.Key, Body: content}
			flags := cmd.Flags()
			if flags.Changed("status") {
				input.Status = &status
			}
			if flags.Changed("type") {
				kind, err := parseIssueType(issueType)
				if err != nil {
					return fmt.Errorf("issue update: %w", err)
				}
				input.IssueType = &kind
			}
			if flags.Changed("title") {
				input.Title = &title
			}
			if flags.Changed("release") {
				input.Release = &release
			}
			if flags.Changed("assignee") {
				input.Assignee = &assignee
			}
			if flags.Changed("metadata") {
				input.Metadata = &metadata
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}

			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}

			detail, err := app.GetIssue(cmd.Context(), current.Item.Key, nil)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeIssue(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "issue status")
	flags.StringVar(&issueType, "type", "", "issue type: feature|bug|chore")
	flags.StringVar(&title, "title", "", "issue title")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

// parseIssueType valida el flag --type contra los tipos de Issue admitidos.
func parseIssueType(raw string) (core.IssueType, error) {
	kind := core.IssueType(strings.TrimSpace(raw))
	switch kind {
	case core.IssueFeature, core.IssueBug, core.IssueChore:
		return kind, nil
	default:
		return "", fmt.Errorf("invalid issue type %q (want feature|bug|chore): %w", raw, core.ErrInvalidInput)
	}
}

func writeExpandedLinks(w io.Writer, itemID string, links []core.Link, linkedObjects []core.Object) error {
	linkedByID := make(map[string]core.Object, len(linkedObjects))
	for _, object := range linkedObjects {
		linkedByID[object.ID] = object
	}

	if _, err := fmt.Fprintln(w, "LINKS:"); err != nil {
		return fmt.Errorf("write links header: %w", err)
	}

	rows := make([][]string, 0, len(links))
	for _, link := range links {
		direction := "out"
		otherID := link.DstOID
		otherKey := link.DstKey
		if link.DstOID == itemID {
			direction = "in"
			otherID = link.SrcOID
			otherKey = link.SrcKey
		}

		status := ""
		title := ""
		if other, ok := linkedByID[otherID]; ok {
			if otherKey == "" {
				otherKey = other.Key
			}
			status = other.Status
			title = other.Title
		}

		rows = append(rows, []string{
			string(link.LinkType),
			direction,
			otherKey,
			status,
			title,
		})
	}

	return writeTable(w, []string{"LINK_TYPE", "DIRECTION", "KEY", "STATUS", "TITLE"}, rows)
}

// optionalVersion convierte --version en puntero solo cuando fue provisto.
func optionalVersion(cmd *cobra.Command, version int) *int {
	if !cmd.Flags().Changed("version") {
		return nil
	}
	return &version
}

// bodyOf extrae el cuerpo de una revisión de contenido, si existe.
func bodyOf(content *core.Content) *string {
	if content == nil {
		return nil
	}
	return &content.Body
}

// writeBody imprime el cuerpo de un objeto precedido por una línea en blanco.
func writeBody(w io.Writer, body *string) error {
	if body == nil || *body == "" {
		return nil
	}
	if _, err := fmt.Fprintf(w, "\n%s", *body); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	if !strings.HasSuffix(*body, "\n") {
		if _, err := fmt.Fprintln(w); err != nil {
			return fmt.Errorf("write body trailer: %w", err)
		}
	}
	return nil
}

func writeIssueTable(w io.Writer, issues []core.Object) error {
	rows := make([][]string, 0, len(issues))
	for _, issue := range issues {
		rows = append(rows, []string{
			issue.Key,
			issue.Title,
			issue.Status,
			valueOrDash(issue.Release),
			valueOrDash(issue.Assignee),
			strconv.Itoa(issue.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "RELEASE", "ASSIGNEE", "VERSION"}, rows)
}

func writeIssue(w io.Writer, detail core.Detail[core.Issue]) error {
	issue := detail.Item
	pairs := [][2]string{
		{"KEY", issue.Key},
		{"TYPE", string(issue.IssueType)},
		{"TITLE", issue.Title},
		{"STATUS", issue.Status},
	}
	if issue.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *issue.Namespace})
	}
	if issue.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *issue.Release})
	}
	if issue.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *issue.Assignee})
	}
	if issue.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *issue.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(issue.Version)},
		[2]string{"AUTHOR", issue.Author},
		[2]string{"CREATED_AT", issue.CreatedAt},
		[2]string{"UPDATED_AT", issue.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}

// valueOrDash normaliza punteros opcionales en tablas legibles.
func valueOrDash(value *string) string {
	if value == nil {
		return "-"
	}
	return *value
}
