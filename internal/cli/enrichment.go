package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newTagCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tag",
		Short: "Manage plain labels on objects",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTagAddCmd(rt),
		newTagRemoveCmd(rt),
		newTagListCmd(rt),
	)
	return cmd
}

func newTagAddCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "add <OBJECT-KEY> <tag> [<tag>...]",
		Short: "Attach one or more tags to an object",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			result, err := app.AddTags(cmd.Context(), args[0], args[1:])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *result)
			}
			return writeObjectTags(cmd.OutOrStdout(), *result)
		},
	}
}

func newTagRemoveCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <OBJECT-KEY> <tag> [<tag>...]",
		Short: "Detach one or more tags from an object",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			result, err := app.RemoveTags(cmd.Context(), args[0], args[1:])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *result)
			}
			return writeObjectTags(cmd.OutOrStdout(), *result)
		},
	}
}

func newTagListCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "list [<OBJECT-KEY>]",
		Short: "List tags or the tags attached to an object",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				result, err := app.ListObjectTags(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, *result)
				}
				return writeObjectTagNames(cmd.OutOrStdout(), result.Tags)
			}
			usage, err := app.ListTags(cmd.Context())
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, usage)
			}
			return writeTagUsageTable(cmd.OutOrStdout(), usage)
		},
	}
}

func newGoalCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "goal",
		Short: "Manage goals",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newGoalCreateCmd(rt),
		newGoalListCmd(rt),
		newGoalShowCmd(rt),
		newGoalUpdateCmd(rt),
	)
	return cmd
}

func newGoalCreateCmd(rt *runtime) *cobra.Command {
	var title, body, bodyFile, namespace, release, assignee, metadata string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a goal",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("goal create: --title is required: %w", core.ErrInvalidInput)
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}
			detail, err := app.CreateGoal(cmd.Context(), core.CreateGoalInput{
				Title:     titleValue,
				Body:      content,
				Namespace: optionalFlag(namespace),
				Release:   optionalFlag(release),
				Assignee:  optionalFlag(assignee),
				Metadata:  optionalFlag(metadata),
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeGoal(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "goal title (required)")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.StringVar(&metadata, "metadata", "", "free-form metadata")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newGoalListCmd(rt *runtime) *cobra.Command {
	var list ListFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List goals",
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
			page, err := app.ListGoals(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Goal{}
			}
			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeGoalTable(cmd.OutOrStdout(), page.Items)
		},
	}

	BindListFlags(cmd, &list)
	return cmd
}

func newGoalShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <KEY>",
		Short: "Show a goal by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			detail, err := app.GetGoal(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("version") {
				versioned, err := app.GetObject(cmd.Context(), detail.Item.Key, optionalVersion(cmd, version))
				if err != nil {
					return err
				}
				detail.Content = versioned.Content
			}
			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Goal]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeGoal(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeGoal(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the goal as markdown")
	flags.IntVar(&version, "version", 0, "read a specific body revision")
	flags.BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newGoalUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, body, bodyFile, assignee string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <KEY>",
		Short: "Update a goal by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			current, err := app.GetGoal(cmd.Context(), args[0])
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
			if flags.Changed("title") {
				input.Title = &title
			}
			if flags.Changed("assignee") {
				input.Assignee = &assignee
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}
			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}
			detail, err := app.GetGoal(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeGoal(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "goal title")
	flags.StringVar(&status, "status", "", "goal status: active|achieved|archived")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.StringVar(&assignee, "assignee", "", "assignee handle")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newCommentCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment",
		Short: "Manage flat comments on objects",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newCommentAddCmd(rt),
		newCommentListCmd(rt),
		newCommentShowCmd(rt),
		newCommentUpdateCmd(rt),
		newCommentDeleteCmd(rt),
	)
	return cmd
}

func newCommentAddCmd(rt *runtime) *cobra.Command {
	var body, bodyFile string

	cmd := &cobra.Command{
		Use:   "add <OBJECT-KEY>",
		Short: "Add a comment to an object",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}
			bodyValue := ""
			if content != nil {
				bodyValue = *content
			}
			comment, err := app.AddComment(cmd.Context(), core.AddCommentInput{
				ObjectKey: args[0],
				Body:      bodyValue,
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *comment)
			}
			return writeComment(cmd.OutOrStdout(), *comment)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&body, "body", "", "comment body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read comment body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newCommentListCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "list <OBJECT-KEY>",
		Short: "List comments on an object",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			comments, err := app.ListComments(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if comments == nil {
				comments = []core.Comment{}
			}
			if rt.jsonMode {
				return writeResponse(cmd, comments)
			}
			return writeCommentList(cmd.OutOrStdout(), comments)
		},
	}
}

func newCommentShowCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "show <COMMENT-KEY>",
		Short: "Show a comment by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			comment, err := app.GetComment(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *comment)
			}
			return writeComment(cmd.OutOrStdout(), *comment)
		},
	}
}

func newCommentUpdateCmd(rt *runtime) *cobra.Command {
	var body, bodyFile string

	cmd := &cobra.Command{
		Use:   "update <COMMENT-KEY>",
		Short: "Update a comment by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}
			bodyValue := ""
			if content != nil {
				bodyValue = *content
			}
			comment, err := app.UpdateComment(cmd.Context(), args[0], bodyValue)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *comment)
			}
			return writeComment(cmd.OutOrStdout(), *comment)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&body, "body", "", "comment body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read comment body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newCommentDeleteCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <COMMENT-KEY>",
		Short: "Delete a comment by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			key := strings.TrimSpace(args[0])
			if err := app.DeleteComment(cmd.Context(), key); err != nil {
				return err
			}
			result := struct {
				Key     string `json:"key"`
				Deleted bool   `json:"deleted"`
			}{Key: key, Deleted: true}
			if rt.jsonMode {
				return writeResponse(cmd, result)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", key); err != nil {
				return fmt.Errorf("write comment delete: %w", err)
			}
			return nil
		},
	}
}

func writeObjectTags(w io.Writer, result core.ObjectTags) error {
	return writeKeyValues(w, [][2]string{
		{"OBJECT", result.Object},
		{"TAGS", strings.Join(result.Tags, ", ")},
	})
}

func writeObjectTagNames(w io.Writer, tags []string) error {
	rows := make([][]string, 0, len(tags))
	for _, tag := range tags {
		rows = append(rows, []string{tag})
	}
	return writeTable(w, []string{"TAG"}, rows)
}

func writeTagUsageTable(w io.Writer, usage []core.TagUsage) error {
	rows := make([][]string, 0, len(usage))
	for _, item := range usage {
		rows = append(rows, []string{item.Name, strconv.Itoa(item.ObjectCount)})
	}
	return writeTable(w, []string{"TAG", "COUNT"}, rows)
}

func writeGoalTable(w io.Writer, goals []core.Goal) error {
	rows := make([][]string, 0, len(goals))
	for _, goal := range goals {
		rows = append(rows, []string{
			goal.Key,
			goal.Title,
			goal.Status,
			valueOrDash(goal.Release),
			valueOrDash(goal.Assignee),
			strconv.Itoa(goal.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "RELEASE", "ASSIGNEE", "VERSION"}, rows)
}

func writeGoal(w io.Writer, detail core.Detail[core.Goal]) error {
	goal := detail.Item
	pairs := [][2]string{
		{"KEY", goal.Key},
		{"TITLE", goal.Title},
		{"STATUS", goal.Status},
	}
	if goal.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *goal.Namespace})
	}
	if goal.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *goal.Release})
	}
	if goal.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *goal.Assignee})
	}
	if goal.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *goal.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(goal.Version)},
		[2]string{"AUTHOR", goal.Author},
		[2]string{"CREATED_AT", goal.CreatedAt},
		[2]string{"UPDATED_AT", goal.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}

func writeComment(w io.Writer, comment core.Comment) error {
	pairs := [][2]string{
		{"KEY", comment.Key},
		{"OBJECT", comment.ObjectKey},
		{"AUTHOR", comment.Author},
		{"CREATED_AT", comment.CreatedAt},
		{"UPDATED_AT", comment.UpdatedAt},
	}
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, &comment.Body)
}

func writeCommentList(w io.Writer, comments []core.Comment) error {
	for _, comment := range comments {
		if _, err := fmt.Fprintf(w, "%s %s %s\n%s\n\n", comment.Key, comment.Author, comment.CreatedAt, comment.Body); err != nil {
			return fmt.Errorf("write comment %q: %w", comment.Key, err)
		}
	}
	return nil
}
