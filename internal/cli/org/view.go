package org

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

type viewOptions struct {
	hostname string
	noPager  bool
	json     *output.JSONFlags
}

func newViewCmd(f *app.Factory) *cobra.Command {
	var o viewOptions
	cmd := &cobra.Command{
		Use:   "view <org>",
		Short: "View an organization",
		Example: `  fjo org view my-org
  fjo org view my-org --json name,visibility,website`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runView(cmd.Context(), f, o, args[0])
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.OrgFields)
	return cmd
}

func runView(ctx context.Context, f *app.Factory, o viewOptions, arg string) error {
	name, err := parseOrgName(arg)
	if err != nil {
		return err
	}
	client, host, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	org, err := client.GetOrg(ctx, name)
	if err != nil {
		return wrapOrgNotFound(err, name)
	}
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, output.NewOrg(*org), cmdutil.JSONOptions(f))
	}
	write := func(w io.Writer) error {
		if f.IO.IsStdoutTTY() {
			printOrgTTY(w, f, host, org)
		} else {
			printOrgRaw(w, f, host, org)
		}
		return nil
	}
	return cmdutil.Page(ctx, f, o.noPager, write)
}

// orgView holds sanitized organization fields safe for terminal and line-based
// output, like repoView for repositories.
type orgView struct {
	name        string
	fullName    string
	description string
	visibility  string
	email       string
	website     string
	location    string
	created     time.Time
	url         string
	avatarURL   string
	adminCHT    bool
}

func sanitizeOrg(f *app.Factory, host string, o *api.Org) orgView {
	var created time.Time
	if o.Created != nil {
		created = *o.Created
	}
	return orgView{
		name:        cmdutil.OneLine(o.Username),
		fullName:    cmdutil.OneLine(o.FullName),
		description: cmdutil.OneLine(o.Description),
		visibility:  cmdutil.OneLine(o.Visibility),
		email:       cmdutil.OneLine(o.Email),
		website:     cmdutil.OneLine(o.Website),
		location:    cmdutil.OneLine(o.Location),
		created:     created,
		url:         orgURL(f, host, o.Username),
		avatarURL:   cmdutil.OneLine(o.AvatarURL),
		adminCHT:    o.RepoAdminChangeTeamAccess,
	}
}

func printOrgTTY(w io.Writer, f *app.Factory, host string, o *api.Org) {
	v := sanitizeOrg(f, host, o)
	fmt.Fprintln(w, v.name)
	if v.fullName != "" {
		fmt.Fprintln(w, v.fullName)
	}
	if v.description != "" {
		fmt.Fprintln(w, v.description)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Visibility: %s\n", v.visibility)
	if v.website != "" {
		fmt.Fprintf(w, "  Website: %s\n", v.website)
	}
	if v.location != "" {
		fmt.Fprintf(w, "  Location: %s\n", v.location)
	}
	if v.email != "" {
		fmt.Fprintf(w, "  Email: %s\n", v.email)
	}
	if v.adminCHT {
		fmt.Fprintf(w, "  Repo admins can change team access: yes\n")
	}
	if !v.created.IsZero() {
		fmt.Fprintf(w, "  Created: %s\n", v.created.Format("2006-01-02"))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "View this organization on Forgejo: %s\n", v.url)
}

// printOrgRaw prints stable "key:\tvalue" lines for scripts (gh style).
func printOrgRaw(w io.Writer, f *app.Factory, host string, o *api.Org) {
	v := sanitizeOrg(f, host, o)
	created := ""
	if !v.created.IsZero() {
		created = v.created.UTC().Format(time.RFC3339)
	}
	for _, kv := range [][2]string{
		{"name", v.name},
		{"full_name", v.fullName},
		{"description", v.description},
		{"visibility", v.visibility},
		{"email", v.email},
		{"website", v.website},
		{"location", v.location},
		{"repo_admin_change_team_access", fmt.Sprint(v.adminCHT)},
		{"created_at", created},
		{"url", v.url},
	} {
		fmt.Fprintf(w, "%s:\t%s\n", kv[0], kv[1])
	}
}
