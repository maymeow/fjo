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

type editOptions struct {
	hostname       string
	fullName       string
	description    string
	website        string
	location       string
	email          string
	visibility     string
	adminChangeCHT bool

	fullNameSet    bool
	descriptionSet bool
	websiteSet     bool
	locationSet    bool
	emailSet       bool
	visibilitySet  bool
	adminCHTSet    bool
}

func newEditCmd(f *app.Factory) *cobra.Command {
	var o editOptions
	cmd := &cobra.Command{
		Use:   "edit <org>",
		Short: "Edit organization properties",
		Long: `Edit the properties of an organization. Only the flags you pass are changed.

Requires organization owner permission; accounts without it get exit 11,
also on a private organization they cannot see.`,
		Example: `  fjo org edit my-org --description "New description"
  fjo org edit my-org --full-name "My Org" --visibility private
  fjo org edit my-org --website https://example.com`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			o.fullNameSet = fl.Changed("full-name")
			o.descriptionSet = fl.Changed("description")
			o.websiteSet = fl.Changed("website")
			o.locationSet = fl.Changed("location")
			o.emailSet = fl.Changed("email")
			o.visibilitySet = fl.Changed("visibility")
			o.adminCHTSet = fl.Changed("repo-admin-change-team-access")
			return runEdit(cmd.Context(), f, o, args[0])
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

func runEdit(ctx context.Context, f *app.Factory, o editOptions, name string) error {
	if strings.TrimSpace(name) == "" {
		return fjoerr.Usage("organization name must not be empty")
	}
	if !o.fullNameSet && !o.descriptionSet && !o.websiteSet && !o.locationSet && !o.emailSet && !o.visibilitySet && !o.adminCHTSet {
		return fjoerr.Usage("nothing to change: pass --full-name, --description, --website, --location, --email, --visibility or --repo-admin-change-team-access")
	}
	var patch api.EditOrgOptions
	if o.fullNameSet {
		patch.FullName = &o.fullName
	}
	if o.descriptionSet {
		patch.Description = &o.description
	}
	if o.websiteSet {
		patch.Website = &o.website
	}
	if o.locationSet {
		patch.Location = &o.location
	}
	if o.emailSet {
		patch.Email = &o.email
	}
	if o.visibilitySet {
		if err := checkVisibility(o.visibility); err != nil {
			return err
		}
		patch.Visibility = &o.visibility
	}
	if o.adminCHTSet {
		patch.RepoAdminChangeTeamAccess = &o.adminChangeCHT
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	if _, err := client.EditOrg(ctx, name, patch); err != nil {
		return wrapOrgNotFound(err, name)
	}
	cmdutil.ReportAction(f, "Updated organization", name)
	return nil
}
