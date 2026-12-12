package repo

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newCollaboratorCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "collaborator <command>",
		Short: "Work with repository collaborators",
		Long: `Work with the collaborators of a repository.

The repository is taken from -R/--repo or the current directory. Changing
collaborators requires admin permission on the repository.`,
	}
	cmd.AddCommand(
		newCollaboratorListCmd(f),
		newCollaboratorAddCmd(f),
		newCollaboratorRemoveCmd(f),
		newCollaboratorPermissionCmd(f),
	)
	return cmd
}

func requireUser(user string) error {
	if strings.TrimSpace(user) == "" {
		return fjoerr.Usage("user name must not be empty")
	}
	return nil
}

type collaboratorListOptions struct {
	repo    string
	limit   int
	noPager bool
	json    *output.JSONFlags
}

func newCollaboratorListCmd(f *app.Factory) *cobra.Command {
	var o collaboratorListOptions
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List collaborators of a repository",
		Aliases: []string{"ls"},
		Example: `  fjo repo collaborator list
  fjo repo collaborator list -R my-org/website --json login`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runCollaboratorList(cmd.Context(), f, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of collaborators to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.OrgMemberFields)
	return cmd
}

func runCollaboratorList(ctx context.Context, f *app.Factory, o collaboratorListOptions) error {
	if o.limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", o.limit)
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	users, err := client.ListCollaborators(ctx, ref.Owner, ref.Name, o.limit)
	if err != nil {
		return err
	}
	return cmdutil.WriteUsers(ctx, f, users, o.json, o.noPager, "repository "+ref.FullName()+" has no collaborators")
}

type collaboratorAddOptions struct {
	repo       string
	permission string
}

func newCollaboratorAddCmd(f *app.Factory) *cobra.Command {
	var o collaboratorAddOptions
	cmd := &cobra.Command{
		Use:   "add <user>",
		Short: "Add a collaborator or change their permission",
		Example: `  fjo repo collaborator add alice
  fjo repo collaborator add bob --permission read -R my-org/website`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCollaboratorAdd(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().StringVar(&o.permission, "permission", "write", `Permission: "read", "write" or "admin"`)
	return cmd
}

func runCollaboratorAdd(ctx context.Context, f *app.Factory, o collaboratorAddOptions, user string) error {
	if err := requireUser(user); err != nil {
		return err
	}
	if err := cmdutil.CheckPermission(o.permission); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	if err := client.AddCollaborator(ctx, ref.Owner, ref.Name, user, o.permission); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Added collaborator", user)
	return nil
}

type collaboratorRemoveOptions struct {
	repo string
	yes  bool
}

func newCollaboratorRemoveCmd(f *app.Factory) *cobra.Command {
	var o collaboratorRemoveOptions
	cmd := &cobra.Command{
		Use:     "remove <user>",
		Short:   "Remove a collaborator",
		Example: "  fjo repo collaborator remove alice --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCollaboratorRemove(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "Confirm the removal without prompting")
	return cmd
}

func runCollaboratorRemove(ctx context.Context, f *app.Factory, o collaboratorRemoveOptions, user string) error {
	if err := requireUser(user); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Remove collaborator", user+" from "+ref.String()); err != nil {
		return err
	}
	collaborator, err := client.IsCollaborator(ctx, ref.Owner, ref.Name, user)
	if err != nil {
		return err
	}
	if !collaborator {
		return fjoerr.New(fjoerr.KindNotFound, "%q is not a collaborator of %s", user, ref.FullName())
	}
	if err := client.RemoveCollaborator(ctx, ref.Owner, ref.Name, user); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Removed collaborator", user)
	return nil
}

type collaboratorPermissionOptions struct {
	repo string
	json *output.JSONFlags
}

func newCollaboratorPermissionCmd(f *app.Factory) *cobra.Command {
	var o collaboratorPermissionOptions
	cmd := &cobra.Command{
		Use:   "permission <user>",
		Short: "Show the permission a user has on a repository",
		Example: `  fjo repo collaborator permission alice
  fjo repo collaborator permission alice --json permission --jq .permission`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCollaboratorPermission(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	o.json = output.AddJSONFlags(cmd, output.CollaboratorPermissionFields)
	return cmd
}

func runCollaboratorPermission(ctx context.Context, f *app.Factory, o collaboratorPermissionOptions, user string) error {
	if err := requireUser(user); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	perm, err := client.GetCollaboratorPermission(ctx, ref.Owner, ref.Name, user)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, output.NewCollaboratorPermission(*perm), cmdutil.JSONOptions(f))
	}
	_, err = fmt.Fprintln(f.IO.Out, cmdutil.OneLine(perm.Permission))
	return err
}
