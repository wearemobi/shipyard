package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newTaskCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Manage tasks",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTaskCreateCmd(rt),
		newTaskListCmd(rt),
		newTaskShowCmd(rt),
		newTaskUpdateCmd(rt),
		newTaskClaimCmd(rt),
		newTaskReleaseCmd(rt),
	)
	return cmd
}

func newTaskCreateCmd(rt *runtime) *cobra.Command {
	var taskType, title, spec, issue, project, body, bodyFile, ref, assignee, sprint, metadata string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a task",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			trimmedTitle := strings.TrimSpace(title)
			if trimmedTitle == "" {
				return fmt.Errorf("task create: --title is required: %w", core.ErrInvalidInput)
			}
			trimmedType := strings.TrimSpace(taskType)
			if trimmedType == "" {
				return fmt.Errorf("task create: --type is required: %w", core.ErrInvalidInput)
			}

			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateTask(cmd.Context(), core.CreateTaskInput{
				SpecKey:     optionalFlag(spec),
				IssueKey:    optionalFlag(issue),
				ProjectRef:  optionalFlag(project),
				TaskType:    core.TaskType(trimmedType),
				Title:       trimmedTitle,
				Body:        content,
				ExternalRef: optionalFlag(ref),
				Assignee:    optionalFlag(assignee),
				SprintKey:   optionalFlag(sprint),
				Metadata:    optionalFlag(metadata),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeTask(cmd.OutOrStdout(), detail.Item)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&taskType, "type", "", "task type (triage|build|review|chore) (required)")
	flags.StringVar(&title, "title", "", "task title (required)")
	flags.StringVar(&spec, "spec", "", "parent spec key")
	flags.StringVar(&issue, "issue", "", "parent issue key")
	flags.StringVar(&project, "project", "", "parent project key or slug")
	flags.StringVar(&body, "body", "", "task body markdown (use - for stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read the task body from a file")
	flags.StringVar(&ref, "ref", "", "external reference (PR or branch URL)")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&sprint, "sprint", "", "sprint key")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTaskListCmd(rt *runtime) *cobra.Command {
	var taskType string
	var listFlags ListFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := listFlags.ToFilter(cmd.Context(), app)
			if err != nil {
				return err
			}

			var typeFilter *core.TaskType
			if trimmed := strings.TrimSpace(taskType); trimmed != "" {
				value := core.TaskType(trimmed)
				typeFilter = &value
			}

			page, err := app.ListTasks(cmd.Context(), filter, typeFilter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Task{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeTaskTable(cmd.OutOrStdout(), page.Items)
		},
	}

	cmd.Flags().StringVar(&taskType, "type", "", "filter by task type")
	BindListFlags(cmd, &listFlags)
	return cmd
}

func newTaskShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show a task by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			var contentVersion *int
			if cmd.Flags().Changed("version") {
				contentVersion = &version
			}

			detail, err := app.GetTask(cmd.Context(), args[0], contentVersion)
			if err != nil {
				return err
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Task]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeTask(cmd.OutOrStdout(), detail.Item); err != nil {
					return err
				}
				return writeExpandedLinks(cmd.OutOrStdout(), detail.Item.ID, expanded.Links, expanded.LinkedObjects)
			}

			if markdown {
				var content *string
				if detail.Content != nil {
					content = &detail.Content.Body
				}
				return writeMarkdown(cmd.OutOrStdout(), detail.Item.Key, detail.Item.Title, content)
			}
			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeTask(cmd.OutOrStdout(), detail.Item)
		},
	}

	cmd.Flags().BoolVar(&markdown, "md", false, "render the task as markdown")
	cmd.Flags().IntVar(&version, "version", 0, "show a specific content version")
	cmd.Flags().BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newTaskUpdateCmd(rt *runtime) *cobra.Command {
	var status, ref, assignee, body, bodyFile, metadata string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a task by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			input := core.UpdateObjectInput{Key: args[0]}
			flags := cmd.Flags()
			if flags.Changed("status") {
				input.Status = &status
			}
			if flags.Changed("ref") {
				input.ExternalRef = &ref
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
			if flags.Changed("body") || flags.Changed("body-file") {
				content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
				if err != nil {
					return err
				}
				input.Body = content
			}

			updated, err := app.UpdateObject(cmd.Context(), input)
			if err != nil {
				return err
			}

			detail, err := app.GetTask(cmd.Context(), updated.Item.Key, nil)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeTask(cmd.OutOrStdout(), detail.Item)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "task status")
	flags.StringVar(&ref, "ref", "", "external reference (PR or branch URL)")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&body, "body", "", "task body markdown (use - for stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read the task body from a file")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTaskClaimCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "claim <key>",
		Short: "Claim an unassigned task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			task, err := app.ClaimTask(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *task)
			}
			return writeTask(cmd.OutOrStdout(), *task)
		},
	}
}

func newTaskReleaseCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "release <key>",
		Short: "Release a claimed task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			task, err := app.ReleaseTask(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *task)
			}
			return writeTask(cmd.OutOrStdout(), *task)
		},
	}
}

func writeTaskTable(w io.Writer, tasks []core.Task) error {
	rows := make([][]string, 0, len(tasks))
	for _, task := range tasks {
		rows = append(rows, []string{
			task.Key,
			string(task.TaskType),
			task.Title,
			task.Status,
			optionalValue(task.Assignee),
			optionalValue(task.ExternalRef),
			strconv.Itoa(task.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TYPE", "TITLE", "STATUS", "ASSIGNEE", "REF", "VERSION"}, rows)
}

func writeTask(w io.Writer, task core.Task) error {
	pairs := [][2]string{
		{"KEY", task.Key},
		{"TYPE", string(task.TaskType)},
		{"TITLE", task.Title},
		{"STATUS", task.Status},
	}
	if task.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *task.Assignee})
	}
	if task.ExternalRef != nil {
		pairs = append(pairs, [2]string{"REF", *task.ExternalRef})
	}
	if task.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *task.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(task.Version)},
		[2]string{"AUTHOR", task.Author},
		[2]string{"CREATED_AT", task.CreatedAt},
		[2]string{"UPDATED_AT", task.UpdatedAt},
	)
	return writeKeyValues(w, pairs)
}

func optionalValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
