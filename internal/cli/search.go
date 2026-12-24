package cli

import (
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newSearchCmd(rt *runtime) *cobra.Command {
	var objectType, namespace, tag string
	var limit, offset int

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search objects by key, title or metadata",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter := core.ListFilter{
				Namespace: optionalFlag(namespace),
				Tag:       optionalFlag(tag),
				Limit:     limit,
				Offset:    offset,
			}
			if trimmed := strings.TrimSpace(objectType); trimmed != "" {
				value := core.ObjectType(trimmed)
				filter.Type = &value
			}

			page, err := app.Search(cmd.Context(), args[0], filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Object{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeSearch(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&objectType, "type", "", "filter by object type (project|issue|spec|task|sprint)")
	flags.StringVar(&namespace, "namespace", "", "filter by namespace")
	flags.StringVar(&tag, "tag", "", "filter by tag")
	flags.IntVar(&limit, "limit", 0, "maximum number of items")
	flags.IntVar(&offset, "offset", 0, "number of items to skip")
	return cmd
}

func writeSearch(w io.Writer, objects []core.Object) error {
	rows := make([][]string, 0, len(objects))
	for _, object := range objects {
		rows = append(rows, []string{
			object.Key,
			string(object.Type),
			object.Title,
			object.Status,
			stringOrEmpty(object.Namespace),
			strconv.Itoa(object.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TYPE", "TITLE", "STATUS", "NAMESPACE", "VERSION"}, rows)
}
