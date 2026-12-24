package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newBoardCmd(rt *runtime) *cobra.Command {
	var flags ListFlags

	cmd := &cobra.Command{
		Use:   "board",
		Short: "Show the board grouped by status columns",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := flags.ToFilter(cmd.Context(), app)
			if err != nil {
				return err
			}

			view, err := app.Board(cmd.Context(), filter)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *view)
			}
			return writeBoard(cmd.OutOrStdout(), *view)
		},
	}

	cmd.Flags().StringVar(&flags.Sprint, "sprint", "", "filter by sprint key")
	cmd.Flags().StringVar(&flags.Project, "project", "", "filter by project key or slug")
	cmd.Flags().StringVar(&flags.Assignee, "assignee", "", "filter by assignee")
	cmd.Flags().StringVar(&flags.Tag, "tag", "", "filter by tag")
	return cmd
}

func newReviewCmd(rt *runtime) *cobra.Command {
	var assignee string

	cmd := &cobra.Command{
		Use:   "review",
		Short: "List the review queue",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			queue, err := app.ReviewQueue(cmd.Context(), optionalFlag(assignee))
			if err != nil {
				return err
			}
			if queue == nil {
				queue = []core.Task{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, queue)
			}
			return writeReview(cmd.OutOrStdout(), queue)
		},
	}

	cmd.Flags().StringVar(&assignee, "assignee", "", "filter by assignee")
	return cmd
}

func writeBoard(w io.Writer, view core.BoardView) error {
	if view.Sprint != nil {
		if _, err := fmt.Fprintf(w, "sprint: %s %s\n", view.Sprint.Key, view.Sprint.Title); err != nil {
			return fmt.Errorf("write board sprint: %w", err)
		}
	}

	for _, column := range view.Cols {
		if _, err := fmt.Fprintf(w, "[%s]\n", column.Status); err != nil {
			return fmt.Errorf("write board column %q: %w", column.Status, err)
		}

		rows := make([][]string, 0, len(column.Items))
		for _, item := range column.Items {
			blockedBy := ""
			if blockers := view.BlockedBy[item.Key]; len(blockers) > 0 {
				blockedBy = strings.Join(blockers, ", ")
			}
			rows = append(rows, []string{
				item.Key,
				string(item.Type),
				item.Title,
				stringOrEmpty(item.Assignee),
				blockedBy,
			})
		}
		if err := writeTable(w, []string{"KEY", "TYPE", "TITLE", "ASSIGNEE", "BLOCKED_BY"}, rows); err != nil {
			return err
		}
	}
	return nil
}

func writeReview(w io.Writer, queue []core.Task) error {
	rows := make([][]string, 0, len(queue))
	for _, task := range queue {
		rows = append(rows, []string{
			task.Key,
			string(task.TaskType),
			task.Status,
			stringOrEmpty(task.Assignee),
			stringOrEmpty(task.ExternalRef),
			task.Title,
		})
	}
	return writeTable(w, []string{"KEY", "TYPE", "STATUS", "ASSIGNEE", "EXTERNAL_REF", "TITLE"}, rows)
}
