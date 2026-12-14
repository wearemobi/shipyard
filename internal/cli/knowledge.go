package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

func newWikiCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wiki",
		Short: "Manage wiki pages",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newWikiCreateCmd(rt),
		newWikiListCmd(rt),
		newWikiShowCmd(rt),
		newWikiUpdateCmd(rt),
	)
	return cmd
}

func newWikiCreateCmd(rt *runtime) *cobra.Command {
	var project, title, body, bodyFile, namespace string

	cmd := &cobra.Command{
		Use:   "create <slug>",
		Short: "Create a wiki page",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("wiki create: --title is required: %w", core.ErrInvalidInput)
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateWiki(cmd.Context(), core.CreateWikiInput{
				Slug:      args[0],
				Title:     titleValue,
				Body:      content,
				Namespace: optionalFlag(namespace),
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeWiki(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "wiki title (required)")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newWikiListCmd(rt *runtime) *cobra.Command {
	var project, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List wiki pages",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			filter := core.ListFilter{Status: optionalFlag(status)}
			page, err := app.ListWikis(cmd.Context(), filter)
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Wiki{}
			}
			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeWikiTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newWikiShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key|slug>",
		Short: "Show a wiki page",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetWiki(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("version") {
				obj, err := app.GetObject(cmd.Context(), detail.Item.Key, optionalVersion(cmd, version))
				if err != nil {
					return err
				}
				detail.Content = obj.Content
				detail.Links = obj.Links
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Wiki]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeWiki(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeWiki(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the wiki as markdown")
	flags.IntVar(&version, "version", 0, "read a specific body revision")
	flags.BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newWikiUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key|slug>",
		Short: "Update a wiki page",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetWiki(cmd.Context(), args[0])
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

			detail, err := app.GetWiki(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeWiki(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "wiki status")
	flags.StringVar(&title, "title", "", "wiki title")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newSkillCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Manage skills",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newSkillCreateCmd(rt),
		newSkillListCmd(rt),
		newSkillShowCmd(rt),
		newSkillUpdateCmd(rt),
	)
	return cmd
}

func newSkillCreateCmd(rt *runtime) *cobra.Command {
	var project, title, body, bodyFile, namespace string

	cmd := &cobra.Command{
		Use:   "create <slug>",
		Short: "Create a skill",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("skill create: --title is required: %w", core.ErrInvalidInput)
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateSkill(cmd.Context(), core.CreateSkillInput{
				Slug:      args[0],
				Title:     titleValue,
				Body:      content,
				Namespace: optionalFlag(namespace),
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeSkill(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "skill title (required)")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newSkillListCmd(rt *runtime) *cobra.Command {
	var project, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List skills",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			page, err := app.ListSkills(cmd.Context(), core.ListFilter{Status: optionalFlag(status)})
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Skill{}
			}
			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeSkillTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newSkillShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key|slug>",
		Short: "Show a skill",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetSkill(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("version") {
				obj, err := app.GetObject(cmd.Context(), detail.Item.Key, optionalVersion(cmd, version))
				if err != nil {
					return err
				}
				detail.Content = obj.Content
				detail.Links = obj.Links
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Skill]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeSkill(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeSkill(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the skill as markdown")
	flags.IntVar(&version, "version", 0, "read a specific body revision")
	flags.BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newSkillUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key|slug>",
		Short: "Update a skill",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetSkill(cmd.Context(), args[0])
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

			detail, err := app.GetSkill(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeSkill(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "skill status")
	flags.StringVar(&title, "title", "", "skill title")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newProfileCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "profile",
		Short: "Manage profiles",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newProfileCreateCmd(rt),
		newProfileListCmd(rt),
		newProfileShowCmd(rt),
		newProfileUpdateCmd(rt),
		newProfileAddSkillCmd(rt),
		newProfileRemoveSkillCmd(rt),
	)
	return cmd
}

func newProfileCreateCmd(rt *runtime) *cobra.Command {
	var project, title, role, body, bodyFile, namespace string

	cmd := &cobra.Command{
		Use:   "create <slug>",
		Short: "Create a profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("profile create: --title is required: %w", core.ErrInvalidInput)
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateProfile(cmd.Context(), core.CreateProfileInput{
				Slug:      args[0],
				Title:     titleValue,
				Role:      optionalFlag(role),
				Body:      content,
				Namespace: optionalFlag(namespace),
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeProfile(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "profile title (required)")
	flags.StringVar(&role, "role", "", "profile role")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&namespace, "namespace", "", "namespace")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newProfileListCmd(rt *runtime) *cobra.Command {
	var project, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List profiles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			page, err := app.ListProfiles(cmd.Context(), core.ListFilter{Status: optionalFlag(status)})
			if err != nil {
				return err
			}
			if page.Items == nil {
				page.Items = []core.Profile{}
			}
			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeProfileTable(cmd.OutOrStdout(), page.Items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newProfileShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var bundle bool

	cmd := &cobra.Command{
		Use:   "show <key|slug>",
		Short: "Show a profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			if bundle {
				rendered, err := app.RenderProfileBundle(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, map[string]string{"bundle": rendered})
				}
				_, err = io.WriteString(cmd.OutOrStdout(), rendered)
				return err
			}

			detail, err := app.GetProfile(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			if markdown {
				return writeMarkdown(cmd.OutOrStdout(), detail.Item.Key, detail.Item.Title, bodyOf(detail.Content))
			}
			return writeProfile(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the profile as markdown")
	flags.BoolVar(&bundle, "bundle", false, "print the combined profile + skills bundle as markdown")
	return cmd
}

func newProfileUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, role, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key|slug>",
		Short: "Update a profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetProfile(cmd.Context(), args[0])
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
			if flags.Changed("role") {
				input.Role = &role
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}
			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}

			detail, err := app.GetProfile(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeProfile(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "profile status")
	flags.StringVar(&title, "title", "", "profile title")
	flags.StringVar(&role, "role", "", "profile role")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newProfileAddSkillCmd(rt *runtime) *cobra.Command {
	var position int

	cmd := &cobra.Command{
		Use:   "add-skill <profile-key|slug> <skill-key|slug>",
		Short: "Attach a skill to a profile bundle",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			// position is accepted for forward compatibility; ordering is managed by core.
			_ = position

			detail, err := app.AddSkillToProfile(cmd.Context(), args[0], args[1])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeProfile(cmd.OutOrStdout(), *detail)
		},
	}

	cmd.Flags().IntVar(&position, "position", 0, "skill position (reserved)")
	return cmd
}

func newProfileRemoveSkillCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "remove-skill <profile-key|slug> <skill-key|slug>",
		Short: "Detach a skill from a profile bundle",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.RemoveSkillFromProfile(cmd.Context(), args[0], args[1])
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeProfile(cmd.OutOrStdout(), *detail)
		},
	}
	return cmd
}

func newMemoryCmd(rt *runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "memory",
		Short: "Manage memories",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newMemoryCreateCmd(rt),
		newMemoryListCmd(rt),
		newMemoryShowCmd(rt),
		newMemoryUpdateCmd(rt),
	)
	return cmd
}

func newMemoryCreateCmd(rt *runtime) *cobra.Command {
	var title, scope, project, body, bodyFile string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a memory record",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			titleValue := strings.TrimSpace(title)
			if titleValue == "" {
				return fmt.Errorf("memory create: --title is required: %w", core.ErrInvalidInput)
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			content, err := ReadBody(body, bodyFile, cmd.InOrStdin())
			if err != nil {
				return err
			}

			detail, err := app.CreateMemory(cmd.Context(), core.CreateMemoryInput{
				Title: titleValue,
				Scope: scope,
				Body:  content,
			})
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeMemory(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "memory title (required)")
	flags.StringVar(&scope, "scope", "", "memory scope (default: workspace)")
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func newMemoryListCmd(rt *runtime) *cobra.Command {
	var project, scope, status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List memories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}
			if _, err := resolveOptionalProject(cmd, app, project); err != nil {
				return err
			}
			page, err := app.ListMemories(cmd.Context(), core.ListFilter{Status: optionalFlag(status)})
			if err != nil {
				return err
			}
			items := page.Items
			if items == nil {
				items = []core.Memory{}
			}
			if want := strings.TrimSpace(scope); want != "" {
				filtered := make([]core.Memory, 0, len(items))
				for _, item := range items {
					if item.Scope == want {
						filtered = append(filtered, item)
					}
				}
				items = filtered
				page.Items = items
				page.Total = len(items)
			}
			if rt.jsonMode {
				return writeResponse(cmd, page)
			}
			return writeMemoryTable(cmd.OutOrStdout(), items)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&project, "project", "", "project key or slug")
	flags.StringVar(&scope, "scope", "", "filter by scope")
	flags.StringVar(&status, "status", "", "filter by status")
	return cmd
}

func newMemoryShowCmd(rt *runtime) *cobra.Command {
	var markdown bool
	var version int
	var expand bool

	cmd := &cobra.Command{
		Use:   "show <key>",
		Short: "Show a memory record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			detail, err := app.GetMemory(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("version") {
				obj, err := app.GetObject(cmd.Context(), detail.Item.Key, optionalVersion(cmd, version))
				if err != nil {
					return err
				}
				detail.Content = obj.Content
				detail.Links = obj.Links
			}

			if expand {
				expanded, err := app.Expand(cmd.Context(), detail.Item.Key)
				if err != nil {
					return err
				}
				if rt.jsonMode {
					return writeResponse(cmd, core.ExpandedDetail[core.Memory]{
						Item:          detail.Item,
						Content:       detail.Content,
						Links:         expanded.Links,
						LinkedObjects: expanded.LinkedObjects,
					})
				}
				if err := writeMemory(cmd.OutOrStdout(), *detail); err != nil {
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
			return writeMemory(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&markdown, "md", false, "print the memory as markdown")
	flags.IntVar(&version, "version", 0, "read a specific body revision")
	flags.BoolVar(&expand, "expand", false, "include directly linked objects")
	return cmd
}

func newMemoryUpdateCmd(rt *runtime) *cobra.Command {
	var status, title, scope, body, bodyFile string
	var expectedVersion int

	cmd := &cobra.Command{
		Use:   "update <key>",
		Short: "Update a memory record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := rt.application()
			if err != nil {
				return err
			}

			current, err := app.GetMemory(cmd.Context(), args[0])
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
			if flags.Changed("scope") {
				input.Scope = &scope
			}
			if flags.Changed("if-version") {
				input.ExpectedVersion = &expectedVersion
			}
			if _, err := app.UpdateObject(cmd.Context(), input); err != nil {
				return err
			}

			detail, err := app.GetMemory(cmd.Context(), current.Item.Key)
			if err != nil {
				return err
			}
			if rt.jsonMode {
				return writeResponse(cmd, *detail)
			}
			return writeMemory(cmd.OutOrStdout(), *detail)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&status, "status", "", "memory status")
	flags.StringVar(&title, "title", "", "memory title")
	flags.StringVar(&scope, "scope", "", "memory scope")
	flags.StringVar(&body, "body", "", "markdown body ('-' reads stdin)")
	flags.StringVar(&bodyFile, "body-file", "", "read markdown body from file")
	flags.IntVar(&expectedVersion, "if-version", 0, "only update when the current version matches")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}

func resolveOptionalProject(cmd *cobra.Command, app *core.App, ref string) (*core.Detail[core.Project], error) {
	if strings.TrimSpace(ref) == "" {
		return nil, nil
	}
	project, err := app.GetProject(cmd.Context(), ref)
	if err != nil {
		return nil, fmt.Errorf("resolve project %q: %w", strings.TrimSpace(ref), err)
	}
	return project, nil
}

func writeWikiTable(w io.Writer, items []core.Wiki) error {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Key,
			item.Slug,
			item.Title,
			item.Status,
			strconv.Itoa(item.Version),
		})
	}
	return writeTable(w, []string{"KEY", "SLUG", "TITLE", "STATUS", "VERSION"}, rows)
}

func writeWiki(w io.Writer, detail core.Detail[core.Wiki]) error {
	item := detail.Item
	pairs := [][2]string{
		{"KEY", item.Key},
		{"SLUG", item.Slug},
		{"TITLE", item.Title},
		{"STATUS", item.Status},
	}
	if item.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *item.Namespace})
	}
	if item.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *item.Release})
	}
	if item.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *item.Assignee})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(item.Version)},
		[2]string{"AUTHOR", item.Author},
		[2]string{"CREATED_AT", item.CreatedAt},
		[2]string{"UPDATED_AT", item.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}

func writeSkillTable(w io.Writer, items []core.Skill) error {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Key,
			item.Slug,
			item.Title,
			item.Status,
			strconv.Itoa(item.Version),
		})
	}
	return writeTable(w, []string{"KEY", "SLUG", "TITLE", "STATUS", "VERSION"}, rows)
}

func writeSkill(w io.Writer, detail core.Detail[core.Skill]) error {
	item := detail.Item
	pairs := [][2]string{
		{"KEY", item.Key},
		{"SLUG", item.Slug},
		{"TITLE", item.Title},
		{"STATUS", item.Status},
	}
	if item.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *item.Namespace})
	}
	if item.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *item.Release})
	}
	if item.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *item.Assignee})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(item.Version)},
		[2]string{"AUTHOR", item.Author},
		[2]string{"CREATED_AT", item.CreatedAt},
		[2]string{"UPDATED_AT", item.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}

func writeProfileTable(w io.Writer, items []core.Profile) error {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Key,
			item.Slug,
			item.Title,
			valueOrDash(item.Role),
			item.Status,
			strconv.Itoa(item.Version),
		})
	}
	return writeTable(w, []string{"KEY", "SLUG", "TITLE", "ROLE", "STATUS", "VERSION"}, rows)
}

func writeProfile(w io.Writer, detail core.ProfileDetail) error {
	item := detail.Item
	pairs := [][2]string{
		{"KEY", item.Key},
		{"SLUG", item.Slug},
		{"TITLE", item.Title},
		{"STATUS", item.Status},
	}
	if item.Role != nil {
		pairs = append(pairs, [2]string{"ROLE", *item.Role})
	}
	if item.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *item.Namespace})
	}
	if item.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *item.Release})
	}
	if item.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *item.Assignee})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(item.Version)},
		[2]string{"AUTHOR", item.Author},
		[2]string{"CREATED_AT", item.CreatedAt},
		[2]string{"UPDATED_AT", item.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	if len(detail.Skills) > 0 {
		if _, err := fmt.Fprintln(w, "\nSKILLS:"); err != nil {
			return fmt.Errorf("write skills header: %w", err)
		}
		rows := make([][]string, 0, len(detail.Skills))
		for _, skill := range detail.Skills {
			rows = append(rows, []string{skill.Key, skill.Slug, skill.Title})
		}
		if err := writeTable(w, []string{"KEY", "SLUG", "TITLE"}, rows); err != nil {
			return err
		}
	}
	return writeBody(w, bodyOf(detail.Content))
}

func writeMemoryTable(w io.Writer, items []core.Memory) error {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Key,
			item.Scope,
			item.Title,
			item.Status,
			strconv.Itoa(item.Version),
		})
	}
	return writeTable(w, []string{"KEY", "SCOPE", "TITLE", "STATUS", "VERSION"}, rows)
}

func writeMemory(w io.Writer, detail core.Detail[core.Memory]) error {
	item := detail.Item
	pairs := [][2]string{
		{"KEY", item.Key},
		{"TITLE", item.Title},
		{"SCOPE", item.Scope},
		{"STATUS", item.Status},
	}
	if item.Namespace != nil {
		pairs = append(pairs, [2]string{"NAMESPACE", *item.Namespace})
	}
	if item.Release != nil {
		pairs = append(pairs, [2]string{"RELEASE", *item.Release})
	}
	if item.Assignee != nil {
		pairs = append(pairs, [2]string{"ASSIGNEE", *item.Assignee})
	}
	pairs = append(pairs,
		[2]string{"VERSION", strconv.Itoa(item.Version)},
		[2]string{"AUTHOR", item.Author},
		[2]string{"CREATED_AT", item.CreatedAt},
		[2]string{"UPDATED_AT", item.UpdatedAt},
	)
	if err := writeKeyValues(w, pairs); err != nil {
		return err
	}
	return writeBody(w, bodyOf(detail.Content))
}
