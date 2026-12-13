package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

// linkResult es la salida estable de `sy link` y `sy unlink`.
type linkResult struct {
	Src      string        `json:"src"`
	LinkType core.LinkType `json:"link_type"`
	Dst      string        `json:"dst"`
	Removed  bool          `json:"removed"`
}

func newSprintCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sprint",
		Short: "Manage sprints",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newSprintCreateCmd(rt),
		newSprintListCmd(rt),
		newSprintShowCmd(rt),
		newSprintUpdateCmd(rt),
	)
	return cmd
}

func newSprintCreateCmd(rt *runtime) *cobra.Command {
	var title, goal, acceptance, starts, ends, release, metadata string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a sprint",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if strings.TrimSpace(title) == "" {
				return fmt.Errorf("sprint create: --title is required: %w", core.ErrInvalidInput)
			}
			if strings.TrimSpace(goal) == "" {
				return fmt.Errorf("sprint create: --goal is required: %w", core.ErrInvalidInput)
			}

			detail, err := app.CreateSprint(cmd.Context(), core.CreateSprintInput{
				Title:      title,
				Goal:       goal,
				Acceptance: optionalFlag(acceptance),
				StartsAt:   optionalFlag(starts),
				EndsAt:     optionalFlag(ends),
				Release:    optionalFlag(release),
				Metadata:   optionalFlag(metadata),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeSprint(cmd.OutOrStdout(), detail.Item)
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "sprint title (required)")
	cmd.Flags().StringVar(&goal, "goal", "", "sprint goal (required)")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "sprint acceptance criteria")
	cmd.Flags().StringVar(&starts, "starts", "", "sprint start date")
	cmd.Flags().StringVar(&ends, "ends", "", "sprint end date")
	cmd.Flags().StringVar(&release, "release", "", "target release")
	cmd.Flags().StringVar(&metadata, "metadata", "", "free-form metadata")
	return cmd
}

func newSprintListCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List sprints",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			sprints, err := app.ListSprints(cmd.Context())
			if err != nil {
				return err
			}
			if sprints == nil {
				sprints = []core.Sprint{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, sprints)
			}
			return writeSprintTable(cmd.OutOrStdout(), sprints)
		},
	}
}

func newSprintShowCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "show <key>",
		Short: "Show a sprint by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetSprint(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeSprint(cmd.OutOrStdout(), detail.Item)
		},
	}
}

func newSprintUpdateCmd(rt *runtime) *cobra.Command {
	var status, goal, acceptance, starts, ends string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a sprint by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetSprint(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			input := core.UpdateObjectInput{Key: current.Item.Key}
			flags := cmd.Flags()
			if flags.Changed("status") {
				input.Status = &status
			}
			if flags.Changed("goal") {
				input.Goal = &goal
			}
			if flags.Changed("acceptance") {
				input.Acceptance = &acceptance
			}
			if flags.Changed("starts") {
				input.StartsAt = &starts
			}
			if flags.Changed("ends") {
				input.EndsAt = &ends
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}

			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}

			detail, err := app.GetSprint(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeSprint(cmd.OutOrStdout(), detail.Item)
		},
	}

	cmd.Flags().StringVar(&status, "status", "", "sprint status")
	cmd.Flags().StringVar(&goal, "goal", "", "sprint goal")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "sprint acceptance criteria")
	cmd.Flags().StringVar(&starts, "starts", "", "sprint start date")
	cmd.Flags().StringVar(&ends, "ends", "", "sprint end date")
	cmd.Flags().IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	return cmd
}

func newLinkCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "link <src> <link_type> <dst>",
		Short: "Create a directional link between objects",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			result := linkResult{
				Src:      strings.TrimSpace(args[0]),
				LinkType: core.LinkType(strings.TrimSpace(args[1])),
				Dst:      strings.TrimSpace(args[2]),
			}
			if _, err := app.Link(cmd.Context(), result.Src, result.LinkType, result.Dst); err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, result)
			}
			return writeLink(cmd.OutOrStdout(), "linked", result)
		},
	}
}

func newUnlinkCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "unlink <src> <link_type> <dst>",
		Short: "Remove a directional link between objects",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			result := linkResult{
				Src:      strings.TrimSpace(args[0]),
				LinkType: core.LinkType(strings.TrimSpace(args[1])),
				Dst:      strings.TrimSpace(args[2]),
				Removed:  true,
			}
			if err := app.Unlink(cmd.Context(), result.Src, result.LinkType, result.Dst); err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, result)
			}
			return writeLink(cmd.OutOrStdout(), "unlinked", result)
		},
	}
}

func writeSprintTable(w io.Writer, sprints []core.Sprint) error {
	rows := make([][]string, 0, len(sprints))
	for _, sprint := range sprints {
		rows = append(rows, []string{
			sprint.Key,
			sprint.Title,
			sprint.Goal,
			sprint.Status,
			stringOrEmpty(sprint.Release),
			stringOrEmpty(sprint.StartsAt),
			stringOrEmpty(sprint.EndsAt),
			strconv.Itoa(sprint.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "GOAL", "STATUS", "RELEASE", "STARTS", "ENDS", "VERSION"}, rows)
}

func writeSprint(w io.Writer, sprint core.Sprint) error {
	pairs := [][2]string{
		{"KEY", sprint.Key},
		{"TITLE", sprint.Title},
		{"GOAL", sprint.Goal},
		{"STATUS", sprint.Status},
	}
	if sprint.Acceptance != nil {
		pairs = append(pairs, [2]string{"ACCEPTANCE", *sprint.Acceptance})
	}
	if sprint.StartsAt != nil {
		pairs = append(pairs, [2]string{"STARTS", *sprint.StartsAt})
	}
	if sprint.EndsAt != nil {
		pairs = append(pairs, [2]string{"ENDS", *sprint.EndsAt})
	}
	if sprint.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *sprint.Release})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(sprint.Version)},
		[2]string{"AUTHOR", sprint.Author},
		[2]string{"CREATED_AT", sprint.CreatedAt},
		[2]string{"UPDATED_AT", sprint.UpdatedAt},
	)
	return writeKeyValues(w, pairs)
}

func writeLink(w io.Writer, verb string, result linkResult) error {
	if _, err := fmt.Fprintf(w, "%s %s %s %s\n", verb, result.Src, result.LinkType, result.Dst); err != nil {
		return fmt.Errorf("write link output: %w", err)
	}
	return nil
}

// stringOrEmpty normaliza un campo opcional para la salida humana.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
