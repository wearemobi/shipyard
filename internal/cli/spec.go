package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newSpecCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "spec",
		Short: "Manage specs",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newSpecCreateCmd(rt),
		newSpecListCmd(rt),
		newSpecShowCmd(rt),
		newSpecUpdateCmd(rt),
	)
	return cmd
}

func newSpecCreateCmd(rt *runtime) *cobra.Command {
	var issue, project, title, body, bodyFile string
	var namespace, release, assignee, metadata string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a spec",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("spec create: --title is required: %w", core.ErrInvalidInput)
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateSpec(cmd.Context(), core.CreateSpecInput{
				IssueKey:   optionalFlag(issue),
				ProjectRef: optionalFlag(project),
				Title:      titleValue,
				Body:       content,
				Namespace:  optionalFlag(namespace),
				Release:    optionalFlag(release),
				Assignee:   optionalFlag(assignee),
				Metadata:   optionalFlag(metadata),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeSpec(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&issue, "issue", "", "parent issue key")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&title, "title", "", "spec title (required)")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newSpecListCmd(rt *runtime) *cobra.Command {
	var list ListFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List specs",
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
			objectType := core.TypeSpec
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
			return writeSpecTable(cmd.OutOrStdout(), page.Items)
		},
	}

	BindListFlags(cmd, &list)
	return cmd
}

func newSpecShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show a spec by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetObject(cmd.Context(), args[0], optionalVersion(cmd, version))
			if err != nil {
				return err
			}
			if err := requireSpec(detail.Item); err != nil {
				return err
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Object]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeSpec(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeSpec(cmd.OutOrStdout(), *detail)
		},
	}

	cmd.Flags().BoolVar(&markdown, "md", false, "print the spec as markdown")
	cmd.Flags().IntVar(&version, "version", 0, "read a specific body revision")
	cmd.Flags().BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newSpecUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, body, bodyFile, release, assignee, metadata string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a spec by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetObject(cmd.Context(), args[0], nil)
			if err != nil {
				return err
			}
			if err := requireSpec(current.Item); err != nil {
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

			detail, err := app.GetObject(cmd.Context(), current.Item.Key, nil)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeSpec(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "spec status")
	flags.StringVar(&title, "title", "", "spec title")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

// requireSpec rechaza keys que no correspondan a un Spec.
func requireSpec(object core.Object) error {
	if object.Type != core.TypeSpec {
		return fmt.Errorf("object %q is %q, not %q: %w", object.Key, object.Type, core.TypeSpec, core.ErrNotFound)
	}
	return nil
}

func writeSpecTable(w io.Writer, specs []core.Object) error {
	rows := make([][]string, 0, len(specs))
	for _, spec := range specs {
		rows = append(rows, []string{
			spec.Key,
			spec.Title,
			spec.Status,
			valueOrDash(spec.Release),
			valueOrDash(spec.Assignee),
			strconv.Itoa(spec.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "RELEASE", "ASSIGNEE", "VERSION"}, rows)
}

func writeSpec(w io.Writer, detail core.Detail[core.Object]) error {
	spec := detail.Item
	pairs := [][2]string{
		{"KEY", spec.Key},
		{"TITLE", spec.Title},
		{"STATUS", spec.Status},
	}
	if spec.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *spec.Namespace})
	}
	if spec.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *spec.Release})
	}
	if spec.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *spec.Assignee})
	}
	if spec.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *spec.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(spec.Version)},
		[2]string{"AUTHOR", spec.Author},
		[2]string{"CREATED_AT", spec.CreatedAt},
		[2]string{"UPDATED_AT", spec.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}
