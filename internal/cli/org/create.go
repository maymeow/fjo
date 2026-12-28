package org

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
)

type createOptions struct {
	hostname string
	props    orgProps
}

func newCreateCmd(f *app.Factory) *cobra.Command {
	var o createOptions
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create an organization",
		Long: `Create an organization. The authenticated user becomes its owner.

Without --visibility the server's default is used.`,
		Example: `  fjo org create my-org
  fjo org create my-org --full-name "My Org" --visibility limited
  fjo org create my-org --description "Team projects" --website https://example.com`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCreate(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddHostnameFlag(cmd, &o.hostname, false)
	addOrgPropertyFlags(cmd, &o.props)
	return cmd
}

func runCreate(ctx context.Context, f *app.Factory, o createOptions, arg string) error {
	name, err := parseOrgName(arg)
	if err != nil {
		return err
	}
	if o.props.visibility != "" {
		if err := checkVisibility(o.props.visibility); err != nil {
			return err
		}
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	if _, err := client.CreateOrg(ctx, api.CreateOrgOptions{
		Username:                  name,
		FullName:                  o.props.fullName,
		Description:               o.props.description,
		Website:                   o.props.website,
		Location:                  o.props.location,
		Email:                     o.props.email,
		Visibility:                o.props.visibility,
		RepoAdminChangeTeamAccess: o.props.adminChangeCHT,
	}); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Created organization", name)
	return nil
}
