package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newLogCmd(rt *runtime) *cobra.Command {
	var last int
	var limit int

	cmd := &cobra.Command{
		Use:   "log [key]",
		Short: "Show the activity timeline",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("limit") && cmd.Flags().Changed("last") && limit != last {
				return fmt.Errorf("log: --limit and --last must match when both are set: %w", core.ErrInvalidInput)
			}

			effectiveLast := last
			if cmd.Flags().Changed("limit") {
				effectiveLast = limit
			}
			if effectiveLast < 0 {
				return fmt.Errorf("log: --limit must be >= 0: %w", core.ErrInvalidInput)
			}

			app, err := rt.application()
			if err != nil {
				return err
			}

			var key *string
			if len(args) == 1 {
				key = &args[0]
			}

			activities, err := app.Log(cmd.Context(), key, effectiveLast)
			if err != nil {
				return err
			}
			if activities == nil {
				activities = []core.Activity{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, activities)
			}
			return writeLog(cmd.OutOrStdout(), activities)
		},
	}

	cmd.Flags().IntVar(&last, "last", 0, "maximum number of events")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of events")
	return cmd
}

func writeLog(w io.Writer, activities []core.Activity) error {
	rows := make([][]string, 0, len(activities))
	for _, activity := range activities {
		objectRef := stringOrEmpty(activity.ObjectKey)
		if objectRef == "" {
			objectRef = stringOrEmpty(activity.OID)
		}
		rows = append(rows, []string{
			activity.CreatedAt,
			activity.Actor,
			activity.Action,
			stringOrEmpty(activity.Field),
			stringOrEmpty(activity.OldVal),
			stringOrEmpty(activity.NewVal),
			stringOrEmpty(activity.Summary),
			objectRef,
		})
	}
	return writeTable(w, []string{"CREATED_AT", "ACTOR", "ACTION", "FIELD", "OLD", "NEW", "SUMMARY", "OBJECT"}, rows)
}
