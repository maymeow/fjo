package org

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type createOptions struct {
	hostname       string
	fullName       string
	description    string
	website        string
	location       string
	email          string
	visibility     string
	adminChangeCHT bool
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
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.StringVar(&o.fullName, "full-name", "", "Display name of the organization")
	fl.StringVar(&o.description, "description", "", "Organization description")
	fl.StringVar(&o.website, "website", "", "Organization website URL")
	fl.StringVar(&o.location, "location", "", "Organization location")
	fl.StringVar(&o.email, "email", "", "Public contact email of the organization")
	fl.StringVar(&o.visibility, "visibility", "", `Visibility: "public", "limited" or "private"`)
	fl.BoolVar(&o.adminChangeCHT, "repo-admin-change-team-access", false, "Repository admins may change team access")
	return cmd
}

func runCreate(ctx context.Context, f *app.Factory, o createOptions, arg string) error {
	name := strings.TrimSpace(arg)
	if name == "" || strings.Contains(name, "/") {
		return fjoerr.Usage("invalid organization name %q: use a plain name, not OWNER/NAME", arg)
	}
	if o.visibility != "" {
		if err := checkVisibility(o.visibility); err != nil {
			return err
		}
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	if _, err := client.CreateOrg(ctx, api.CreateOrgOptions{
		Username:                  name,
		FullName:                  o.fullName,
		Description:               o.description,
		Website:                   o.website,
		Location:                  o.location,
		Email:                     o.email,
		Visibility:                o.visibility,
		RepoAdminChangeTeamAccess: o.adminChangeCHT,
	}); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Created organization", name)
	return nil
}
