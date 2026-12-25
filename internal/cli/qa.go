package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newTestcaseCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "testcase",
		Short: "Manage testcases",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTestcaseCreateCmd(rt),
		newTestcaseListCmd(rt),
		newTestcaseShowCmd(rt),
		newTestcaseUpdateCmd(rt),
	)
	return cmd
}

func newTestcaseCreateCmd(rt *runtime) *cobra.Command {
	var title, mode, project, spec, body, bodyFile string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a testcase",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("testcase create: --title is required: %w", core.ErrInvalidInput)
			}
			modeValue := strings.TrimSpace(mode)
			if modeValue == "" {
				return fmt.Errorf("testcase create: --mode is required: %w", core.ErrInvalidInput)
			}

			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateTestcase(cmd.Context(), core.CreateTestcaseInput{
				SpecKey:    optionalFlag(spec),
				ProjectRef: optionalFlag(project),
				Title:      titleValue,
				Mode:       core.TestcaseMode(modeValue),
				Body:       content,
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestcase(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "testcase title (required)")
	flags.StringVar(&mode, "mode", "", "testcase mode: automated|manual (required)")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&spec, "spec", "", "parent spec key")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTestcaseListCmd(rt *runtime) *cobra.Command {
	var project, status, mode string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List testcases",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := newQAListFilter(cmd.Context(), app, project, status)
			if err != nil {
				return err
			}

			page, err := app.ListTestcases(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Testcase{}
			}

			modeFilter := strings.TrimSpace(mode)
			if modeFilter != "" {
				filtered := make([]core.Testcase, 0, len(page.Items))
				for _, item := range page.Items {
					if string(item.Mode) == modeFilter {
						filtered = append(filtered, item)
					}
				}
				page.Items = filtered
				page.Total = len(filtered)
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeTestcaseTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "filter by project key or slug")
	flags.StringVar(&status, "status", "", "filter by status")
	flags.StringVar(&mode, "mode", "", "filter by mode: automated|manual")
	return cmd
}

func newTestcaseShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show a testcase by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetTestcase(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if cmd.Flags().Changed("version") {
				versioned, err := app.GetObject(cmd.Context(), args[0], optionalVersion(cmd, version))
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
					return writeResponse(cmd, core.ExpandedDetail[core.Testcase]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeTestcase(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeTestcase(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the testcase as markdown")
	flags.IntVar(&version, "version", 0, "read a specific body revision")
	flags.BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newTestcaseUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, mode, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a testcase by key",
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

			input := core.UpdateTestcaseInput{Key: strings.TrimSpace(args[0]), Body: content}
			flags := cmd.Flags()
			if flags.Changed("status") {
				input.Status = &status
			}
			if flags.Changed("title") {
				input.Title = &title
			}
			if flags.Changed("mode") {
				modeValue := core.TestcaseMode(strings.TrimSpace(mode))
				input.Mode = &modeValue
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}

			detail, err := app.UpdateTestcase(cmd.Context(), input)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestcase(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "testcase status")
	flags.StringVar(&title, "title", "", "testcase title")
	flags.StringVar(&mode, "mode", "", "testcase mode: automated|manual")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTestsuiteCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "testsuite",
		Short: "Manage testsuites",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTestsuiteCreateCmd(rt),
		newTestsuiteListCmd(rt),
		newTestsuiteShowCmd(rt),
		newTestsuiteUpdateCmd(rt),
		newTestsuiteAddCmd(rt),
		newTestsuiteRemoveCmd(rt),
	)
	return cmd
}

func newTestsuiteCreateCmd(rt *runtime) *cobra.Command {
	var title, project, release, body, bodyFile string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a testsuite",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("testsuite create: --title is required: %w", core.ErrInvalidInput)
			}

			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateTestsuite(cmd.Context(), core.CreateTestsuiteInput{
				ProjectRef: optionalFlag(project),
				Title:      titleValue,
				Release:    optionalFlag(release),
				Body:       content,
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestsuite(cmd.OutOrStdout(), core.TestsuiteDetail{
				Item:    detail.Item,
				Content: detail.Content,
				Links:   detail.Links,
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "testsuite title (required)")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTestsuiteListCmd(rt *runtime) *cobra.Command {
	var project, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List testsuites",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := newQAListFilter(cmd.Context(), app, project, status)
			if err != nil {
				return err
			}

			page, err := app.ListTestsuites(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Testsuite{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeTestsuiteTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "filter by project key or slug")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newTestsuiteShowCmd(rt *runtime) *cobra.Command {
	var markdown bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show a testsuite by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetTestsuite(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			if markdown {
				return writeMarkdown(cmd.OutOrStdout(), detail.Item.Key, detail.Item.Title, bodyOf(detail.Content))
			}
			return writeTestsuite(cmd.OutOrStdout(), *detail)
		},
	}

	cmd.Flags().BoolVar(&markdown, "md", false, "print the testsuite as markdown")
	return cmd
}

func newTestsuiteUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a testsuite by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetTestsuite(cmd.Context(), args[0])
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
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}

			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}

			detail, err := app.GetTestsuite(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestsuite(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "testsuite status: draft|approved|archived")
	flags.StringVar(&title, "title", "", "testsuite title")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newTestsuiteAddCmd(rt *runtime) *cobra.Command {
	var position int

	cmd := &cobra.Command{
		Use:   "add <suite-key> <case-key>",
		Short: "Add a testcase to a testsuite",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			if err := app.AddTestcaseToSuite(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}

			// Position is accepted by the CLI contract; suite membership is
			// append-ordered by the core. The flag is intentionally a no-op.
			_ = position

			detail, err := app.GetTestsuite(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestsuite(cmd.OutOrStdout(), *detail)
		},
	}

	cmd.Flags().IntVar(&position, "position", 0, "requested case position (reserved)")
	return cmd
}

func newTestsuiteRemoveCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "remove <suite-key> <case-key>",
		Short: "Remove a testcase from a testsuite",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			if err := app.RemoveTestcaseFromSuite(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}

			detail, err := app.GetTestsuite(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestsuite(cmd.OutOrStdout(), *detail)
		},
	}
	return cmd
}

func newTestrunCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "testrun",
		Short: "Manage testruns",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTestrunCreateCmd(rt),
		newTestrunListCmd(rt),
		newTestrunShowCmd(rt),
		newTestrunRecordCmd(rt),
		newTestrunCompleteCmd(rt),
	)
	return cmd
}

func newTestrunCreateCmd(rt *runtime) *cobra.Command {
	var title, suite, sprint, release, commit string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a testrun",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("testrun create: --title is required: %w", core.ErrInvalidInput)
			}

			run, err := app.CreateTestrun(cmd.Context(), core.CreateTestrunInput{
				Title:     titleValue,
				SuiteKey:  optionalFlag(suite),
				SprintKey: optionalFlag(sprint),
				Release:   optionalFlag(release),
				CommitSHA: optionalFlag(commit),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *run)
			}
			return writeTestrun(cmd.OutOrStdout(), core.TestrunDetail{Item: *run})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "testrun title (required)")
	flags.StringVar(&suite, "suite", "", "suite key")
	flags.StringVar(&sprint, "sprint", "", "sprint key")
	flags.StringVar(&release, "release", "", "release")
	flags.StringVar(&commit, "commit", "", "commit SHA")
	return cmd
}

func newTestrunListCmd(rt *runtime) *cobra.Command {
	var sprint, suite, release, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List testruns",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			filter, err := newTestrunFilter(cmd, app, sprint, suite, release, status)
			if err != nil {
				return err
			}

			page, err := app.ListTestruns(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Testrun{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeTestrunTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&sprint, "sprint", "", "filter by sprint key")
	flags.StringVar(&suite, "suite", "", "filter by suite key")
	flags.StringVar(&release, "release", "", "filter by release")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newTestrunShowCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <run-key>",
		Short: "Show a testrun by key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetTestrun(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestrun(cmd.OutOrStdout(), *detail)
		},
	}
	return cmd
}

func newTestrunRecordCmd(rt *runtime) *cobra.Command {
	var status, notes string

	cmd := &cobra.Command{
		Use:   "record <run-key> <case-key>",
		Short: "Record a testcase result in a testrun",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			statusValue := strings.TrimSpace(status)
			if statusValue == "" {
				return fmt.Errorf("testrun record: --status is required: %w", core.ErrInvalidInput)
			}

			result, err := app.RecordTestrunResult(cmd.Context(), core.RecordTestrunResultInput{
				RunKey:  args[0],
				CaseKey: args[1],
				Status:  core.TestResultStatus(statusValue),
				Notes:   optionalFlag(notes),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *result)
			}
			return writeTestrunResult(cmd.OutOrStdout(), *result)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "result status: pass|fail|skip (required)")
	flags.StringVar(&notes, "notes", "", "result notes")
	return cmd
}

func newTestrunCompleteCmd(rt *runtime) *cobra.Command {
	var status, verdict, notes string

	cmd := &cobra.Command{
		Use:   "complete <run-key>",
		Short: "Complete a testrun",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			statusValue := strings.TrimSpace(status)
			aborted := false
			switch statusValue {
			case "":
				aborted = false
			case "aborted":
				aborted = true
			case "passed", "failed":
				aborted = false
			default:
				return fmt.Errorf("testrun complete: invalid --status %q (want passed|failed|aborted): %w", statusValue, core.ErrInvalidInput)
			}

			// verdict and notes are accepted by the CLI contract; the core
			// derives the final verdict/status from recorded results.
			_ = verdict
			_ = notes

			detail, err := app.CompleteTestrun(cmd.Context(), args[0], aborted)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeTestrun(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "final status: passed|failed|aborted")
	flags.StringVar(&verdict, "verdict", "", "verdict (reserved)")
	flags.StringVar(&notes, "notes", "", "notes (reserved)")
	return cmd
}

func newQAListFilter(ctx context.Context, app *core.App, project, status string) (core.ListFilter, error) {
	filter := core.ListFilter{
		Status: optionalFlag(status),
	}
	if ref := strings.TrimSpace(project); ref != "" {
		p, err := app.GetProject(ctx, ref)
		if err != nil {
			return core.ListFilter{}, fmt.Errorf("resolve project %q: %w", ref, err)
		}
		filter.ProjectID = &p.Item.ID
	}
	return filter, nil
}

func newTestrunFilter(cmd *cobra.Command, app *core.App, sprint, suite, release, status string) (core.TestrunFilter, error) {
	filter := core.TestrunFilter{
		Release: optionalFlag(release),
	}

	if ref := strings.TrimSpace(sprint); ref != "" {
		s, err := app.GetSprint(cmd.Context(), ref)
		if err != nil {
			return core.TestrunFilter{}, fmt.Errorf("resolve sprint %q: %w", ref, err)
		}
		filter.SprintOID = &s.Item.ID
	}

	if ref := strings.TrimSpace(suite); ref != "" {
		s, err := app.GetTestsuite(cmd.Context(), ref)
		if err != nil {
			return core.TestrunFilter{}, fmt.Errorf("resolve testsuite %q: %w", ref, err)
		}
		filter.SuiteOID = &s.Item.ID
	}

	if value := strings.TrimSpace(status); value != "" {
		runStatus := core.TestrunStatus(value)
		filter.Status = &runStatus
	}

	return filter, nil
}

func writeTestcaseTable(w io.Writer, cases []core.Testcase) error {
	rows := make([][]string, 0, len(cases))
	for _, tc := range cases {
		rows = append(rows, []string{
			tc.Key,
			tc.Title,
			tc.Status,
			string(tc.Mode),
			valueOrDash(tc.Release),
			strconv.Itoa(tc.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "MODE", "RELEASE", "VERSION"}, rows)
}

func writeTestcase(w io.Writer, detail core.Detail[core.Testcase]) error {
	tc := detail.Item
	pairs := [][2]string{
		{"KEY", tc.Key},
		{"TITLE", tc.Title},
		{"STATUS", tc.Status},
		{"MODE", string(tc.Mode)},
	}
	if tc.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *tc.Namespace})
	}
	if tc.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *tc.Release})
	}
	if tc.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *tc.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(tc.Version)},
		[2]string{"AUTHOR", tc.Author},
		[2]string{"CREATED_AT", tc.CreatedAt},
		[2]string{"UPDATED_AT", tc.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}

func writeTestsuiteTable(w io.Writer, suites []core.Testsuite) error {
	rows := make([][]string, 0, len(suites))
	for _, suite := range suites {
		rows = append(rows, []string{
			suite.Key,
			suite.Title,
			suite.Status,
			valueOrDash(suite.Release),
			strconv.Itoa(suite.Version),
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "RELEASE", "VERSION"}, rows)
}

func writeTestsuite(w io.Writer, detail core.TestsuiteDetail) error {
	suite := detail.Item
	pairs := [][2]string{
		{"KEY", suite.Key},
		{"TITLE", suite.Title},
		{"STATUS", suite.Status},
	}
	if suite.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *suite.Namespace})
	}
	if suite.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *suite.Release})
	}
	if suite.Metadata != nil {
		pairs = append(pairs, [2]string{"METADATA", *suite.Metadata})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(suite.Version)},
		[2]string{"AUTHOR", suite.Author},
		[2]string{"CREATED_AT", suite.CreatedAt},
		[2]string{"UPDATED_AT", suite.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	if err := writeBody(w, bodyOf(detail.Content)); err != nil {
		return err
	}
	if len(detail.Cases) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("write testsuite cases spacer: %w", err)
	}
	return writeTestcaseTable(w, detail.Cases)
}

func writeTestrunTable(w io.Writer, runs []core.Testrun) error {
	rows := make([][]string, 0, len(runs))
	for _, run := range runs {
		rows = append(rows, []string{
			run.Key,
			run.Title,
			string(run.Status),
			valueOrDash(run.Release),
			run.Executor,
		})
	}
	return writeTable(w, []string{"KEY", "TITLE", "STATUS", "RELEASE", "EXECUTOR"}, rows)
}

func writeTestrun(w io.Writer, detail core.TestrunDetail) error {
	run := detail.Item
	pairs := [][2]string{
		{"KEY", run.Key},
		{"TITLE", run.Title},
		{"STATUS", string(run.Status)},
		{"EXECUTOR", run.Executor},
	}
	if run.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *run.Release})
	}
	if run.CommitSHA != nil {
		pairs = append(pairs, [2]string{"COMMIT", *run.CommitSHA})
	}
	if run.Verdict != nil {
		pairs = append(pairs, [2]string{"VERDICT", *run.Verdict})
	}
	if run.Notes != nil {
		pairs = append(pairs, [2]string{"NOTES", *run.Notes})
	}
	pairs = append(pairs, [2]string{"CREATED_AT", run.CreatedAt})
	if run.CompletedAt != nil {
		pairs = append(pairs, [2]string{"COMPLETED_AT", *run.CompletedAt})
	}
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	if len(detail.Results) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return fmt.Errorf("write testrun results spacer: %w", err)
	}
	return writeTestrunResultTable(w, detail.Results)
}

func writeTestrunResultTable(w io.Writer, results []core.TestrunResult) error {
	rows := make([][]string, 0, len(results))
	for _, result := range results {
		rows = append(rows, []string{
			result.CaseKey,
			result.CaseTitle,
			string(result.Status),
			valueOrDash(result.Notes),
		})
	}
	return writeTable(w, []string{"CASE", "TITLE", "STATUS", "NOTES"}, rows)
}

func writeTestrunResult(w io.Writer, result core.TestrunResult) error {
	pairs := [][2]string{
		{"RUN_ID", result.RunID},
		{"CASE", result.CaseKey},
		{"STATUS", string(result.Status)},
	}
	if result.Notes != nil {
		pairs = append(pairs, [2]string{"NOTES", *result.Notes})
	}
	pairs = append(pairs, [2]string{"CREATED_AT", result.CreatedAt})
	return writeKeyValues(w, pairs)
}
