package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newProjectCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage projects",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newProjectCreateCmd(rt),
		newProjectListCmd(rt),
		newProjectShowCmd(rt),
		newProjectUpdateCmd(rt),
	)
	return cmd
}

func newProjectCreateCmd(rt *runtime) *cobra.Command {
	var name, repo, namespace, metadata string

	cmd := &cobra.Command{
		Use:   "create <slug>",
		Short: "Create a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			title := strings.TrimSpace(name)
			if title == "" {
				return fmt.Errorf("project create: --name is required: %w", core.ErrInvalidInput)
			}

			project, err := app.CreateProject(cmd.Context(), core.CreateProjectInput{
				Slug:      args[0],
				Title:     title,
				Namespace: optionalFlag(namespace),
				RepoURL:   optionalFlag(repo),
				Metadata:  optionalFlag(metadata),
			})
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, *project)
			}
			return writeProject(cmd.OutOrStdout(), *project)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "project display name (required)")
	cmd.Flags().StringVar(&repo, "repo", "", "repository URL")
	cmd.Flags().StringVar(&namespace, "namespace", "", "namespace")
	cmd.Flags().StringVar(&metadata, "metadata", "", "free-form metadata")
	return cmd
}

func newProjectListCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			projects, err := app.ListProjects(cmd.Context())
			if err != nil {
				return err
			}
			if projects == nil {
				projects = []core.Project{}
			}

			if rt.jsonMode {
				return writeResponse(cmd, projects)
			}
			return writeProjectTable(cmd.OutOrStdout(), projects)
		},
	}
}

func newProjectShowCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "show <ref>",
		Short: "Show a project by key or slug",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeProject(cmd.OutOrStdout(), detail.Item)
		},
	}
}

func newProjectUpdateCmd(rt *runtime) *cobra.Command {
	var name, repo, status, namespace, metadata string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <ref>",
		Short: "Update a project by key or slug",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			input := core.UpdateObjectInput{Key: current.Item.Key}
			flags := cmd.Flags()
			if flags.Changed("name") {
				input.Title = &name
			}
			if flags.Changed("repo") {
				input.RepoURL = &repo
			}
			if flags.Changed("status") {
				input.Status = &status
			}
			if flags.Changed("namespace") {
				input.Namespace = &namespace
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

			detail, err := app.GetProject(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, detail.Item)
			}
			return writeProject(cmd.OutOrStdout(), detail.Item)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "project display name")
	cmd.Flags().StringVar(&repo, "repo", "", "repository URL")
	cmd.Flags().StringVar(&status, "status", "", "project status")
	cmd.Flags().StringVar(&namespace, "namespace", "", "namespace")
	cmd.Flags().StringVar(&metadata, "metadata", "", "free-form metadata")
	cmd.Flags().IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	return cmd
}

func writeProjectTable(w io.Writer, projects []core.Project) error {
	rows := make([][]string, 0, len(projects))
	for _, project := range projects {
		rows = append(rows, []string{
			project.Key,
			project.Slug,
			project.Title,
			project.Status,
			strconv.Itoa(project.Version),
		})
	}
	return writeTable(w, []string{"KEY", "SLUG", "TITLE", "STATUS", "VERSION"}, rows)
}

func writeProject(w io.Writer, project core.Project) error {
	pairs := [][2]string{
		{"KEY", project.Key},
		{"SLUG", project.Slug},
		{"TITLE", project.Title},
		{"STATUS", project.Status},
	}
	if project.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *project.Namespace})
	}
	if project.RepoURL != nil {
		pairs = append(pairs, [2]string{"REPO", *project.RepoURL})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(project.Version)},
		[2]string{"AUTHOR", project.Author},
		[2]string{"CREATED_AT", project.CreatedAt},
		[2]string{"UPDATED_AT", project.UpdatedAt},
	)
	return writeKeyValues(w, pairs)
}
