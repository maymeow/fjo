package org

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

// defaultTeamUnits are the repository sections a read or write team gets,
// because Forgejo rejects such a team without units.
var defaultTeamUnits = []string{
	"repo.code", "repo.issues", "repo.pulls", "repo.releases",
	"repo.wiki", "repo.projects", "repo.packages", "repo.actions",
}

func newTeamsCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "teams <command>",
		Short: "Work with organization teams",
		Long: `Work with the teams of an organization.

Teams are selected by name, ignoring case. Changing teams requires
organization owner permission.`,
	}
	cmd.AddCommand(
		newTeamListCmd(f),
		newTeamViewCmd(f),
		newTeamCreateCmd(f),
		newTeamEditCmd(f),
		newTeamDeleteCmd(f),
		newTeamMembersCmd(f),
		newTeamReposCmd(f),
	)
	return cmd
}

// hideInvisibleOrg turns a 403 or 404 about an organization the account cannot
// see into the organization "not found" error (B-72).
func hideInvisibleOrg(ctx context.Context, client *api.Client, org string, err error) error {
	switch fjoerr.KindOf(err) {
	case fjoerr.KindForbidden, fjoerr.KindNotFound:
		if _, getErr := client.GetOrg(ctx, org); fjoerr.KindOf(getErr) == fjoerr.KindNotFound {
			return notFoundErr(org)
		}
	}
	return err
}

// explainTeamWrite turns the 404 that Forgejo answers to a team write by a
// non-owner into a permission error. Other 404 answers are returned unchanged.
func explainTeamWrite(ctx context.Context, client *api.Client, org string, err error) error {
	if fjoerr.KindOf(err) != fjoerr.KindNotFound {
		return err
	}
	me, meErr := client.CurrentUser(ctx)
	if meErr != nil || me.IsAdmin {
		return err
	}
	perm, permErr := client.GetOrgPermissions(ctx, me.Login, org)
	if permErr != nil || perm.IsOwner {
		return err
	}
	return fjoerr.New(fjoerr.KindForbidden, "changing teams of organization %q requires owner permission", org)
}

// resolveTeam finds a team by its exact name, ignoring case. It reads the full
// team list because the server search hides other teams from non-owners.
func resolveTeam(ctx context.Context, client *api.Client, org, name string) (*api.Team, error) {
	teams, err := client.ListOrgTeams(ctx, org, 0)
	if err != nil {
		return nil, hideInvisibleOrg(ctx, client, org, err)
	}
	var matches []api.Team
	for _, t := range teams {
		if strings.EqualFold(t.Name, name) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fjoerr.New(fjoerr.KindNotFound, "team %q not found in organization %q", name, org)
	case 1:
		return &matches[0], nil
	}
	candidates := make([]string, len(matches))
	for i, t := range matches {
		candidates[i] = t.Name + " (id " + strconv.FormatInt(t.ID, 10) + ")"
	}
	return nil, fjoerr.Usage("team name %q is ambiguous: %s", name, strings.Join(candidates, ", "))
}

// teamSession resolves the API client and the team named by the <org> <team>
// arguments.
func teamSession(ctx context.Context, f *app.Factory, hostname, orgArg, name string) (*api.Client, *api.Team, error) {
	org, err := parseOrgName(orgArg)
	if err != nil {
		return nil, nil, err
	}
	if err := requireNames("team", name); err != nil {
		return nil, nil, err
	}
	client, _, err := cmdutil.ResolveHostClient(f, hostname)
	if err != nil {
		return nil, nil, err
	}
	team, err := resolveTeam(ctx, client, org, name)
	if err != nil {
		return nil, nil, err
	}
	return client, team, nil
}

// requireNames rejects empty positional arguments, given as kind/value pairs.
func requireNames(pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if strings.TrimSpace(pairs[i+1]) == "" {
			return fjoerr.Usage("%s name must not be empty", pairs[i])
		}
	}
	return nil
}

func newTeamListCmd(f *app.Factory) *cobra.Command {
	var o membersOptions
	cmd := &cobra.Command{
		Use:     "list <org>",
		Short:   "List teams of an organization",
		Aliases: []string{"ls"},
		Example: `  fjo org teams list my-org
  fjo org teams list my-org --json name,permission`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamList(cmd.Context(), f, o, args[0])
		},
	}
	addListFlags(cmd, &o, "teams", output.TeamFields)
	return cmd
}

func runTeamList(ctx context.Context, f *app.Factory, o membersOptions, orgArg string) error {
	if err := checkLimit(o.limit); err != nil {
		return err
	}
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	teams, err := client.ListOrgTeams(ctx, org, o.limit)
	if err != nil {
		return hideInvisibleOrg(ctx, client, org, err)
	}
	if o.json.Changed() {
		items := make([]output.Team, 0, len(teams))
		for _, t := range teams {
			items = append(items, output.NewTeam(t))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(teams) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "organization %s has no teams\n", cmdutil.OneLine(org))
		return err
	}
	table := teamsTable(teams)
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func teamsTable(teams []api.Team) output.Table {
	table := output.Table{Headers: []string{"NAME", "PERMISSION", "ALL REPOS", "DESCRIPTION"}}
	for _, t := range teams {
		allRepos := "no"
		if t.IncludesAllRepositories {
			allRepos = "yes"
		}
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(cmdutil.OneLine(t.Name)),
			output.Text(cmdutil.OneLine(t.Permission)),
			output.Text(allRepos),
			output.Text(cmdutil.OneLine(t.Description)),
		})
	}
	return table
}

type teamViewOptions struct {
	hostname string
	json     *output.JSONFlags
}

func newTeamViewCmd(f *app.Factory) *cobra.Command {
	var o teamViewOptions
	cmd := &cobra.Command{
		Use:   "view <org> <team>",
		Short: "View a team",
		Example: `  fjo org teams view my-org developers
  fjo org teams view my-org developers --json permission,units`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamView(cmd.Context(), f, o, args[0], args[1])
		},
	}
	cmd.Flags().StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	o.json = output.AddJSONFlags(cmd, output.TeamFields)
	return cmd
}

func runTeamView(ctx context.Context, f *app.Factory, o teamViewOptions, org, name string) error {
	_, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, output.NewTeam(*team), cmdutil.JSONOptions(f))
	}
	for _, kv := range [][2]string{
		{"name", team.Name},
		{"description", team.Description},
		{"permission", team.Permission},
		{"includes_all_repositories", strconv.FormatBool(team.IncludesAllRepositories)},
		{"can_create_org_repo", strconv.FormatBool(team.CanCreateOrgRepo)},
		{"units", strings.Join(team.Units, ", ")},
	} {
		if _, err := fmt.Fprintf(f.IO.Out, "%s:\t%s\n", kv[0], cmdutil.OneLine(kv[1])); err != nil {
			return err
		}
	}
	return nil
}

type teamFlags struct {
	hostname      string
	name          string
	description   string
	permission    string
	allRepos      bool
	createOrgRepo bool
}

func addTeamFlags(cmd *cobra.Command, o *teamFlags, permission string) {
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.StringVar(&o.description, "description", "", "Team description")
	fl.StringVar(&o.permission, "permission", permission, `Repository permission: "read", "write" or "admin"`)
	fl.BoolVar(&o.allRepos, "includes-all-repositories", false, "Give the team every repository of the organization")
	fl.BoolVar(&o.createOrgRepo, "can-create-org-repo", false, "Members may create repositories in the organization")
}

// unitsFor returns the units to send with a permission: none for "admin",
// which covers everything, otherwise the current ones or the default set.
func unitsFor(permission string, current []string) []string {
	switch {
	case permission == "admin":
		return nil
	case len(current) > 0:
		return current
	}
	return defaultTeamUnits
}

func newTeamCreateCmd(f *app.Factory) *cobra.Command {
	var o teamFlags
	cmd := &cobra.Command{
		Use:   "create <org> <team>",
		Short: "Create a team",
		Long: `Create a team in an organization.

A "read" or "write" team gets every repository section (code, issues, pull
requests, releases, wiki, projects, packages and actions).`,
		Example: `  fjo org teams create my-org developers --permission write
  fjo org teams create my-org auditors --includes-all-repositories`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamCreate(cmd.Context(), f, o, args[0], args[1])
		},
	}
	addTeamFlags(cmd, &o, "read")
	return cmd
}

func runTeamCreate(ctx context.Context, f *app.Factory, o teamFlags, orgArg, name string) error {
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	if err := requireNames("team", name); err != nil {
		return err
	}
	if err := cmdutil.CheckPermission(o.permission); err != nil {
		return err
	}
	client, host, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	team, err := client.CreateTeam(ctx, org, api.CreateTeamOptions{
		Name:                    name,
		Description:             o.description,
		Permission:              o.permission,
		IncludesAllRepositories: o.allRepos,
		CanCreateOrgRepo:        o.createOrgRepo,
		Units:                   unitsFor(o.permission, nil),
	})
	if err != nil {
		return hideInvisibleOrg(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Created team", team.Name)
	link := orgURL(f, host, "org/"+url.PathEscape(org)+"/teams/"+url.PathEscape(team.Name))
	_, err = fmt.Fprintln(f.IO.Out, cmdutil.OneLine(link))
	return err
}

type teamChanges struct {
	name, description, permission, allRepos, createOrgRepo bool
}

func newTeamEditCmd(f *app.Factory) *cobra.Command {
	var o teamFlags
	cmd := &cobra.Command{
		Use:   "edit <org> <team>",
		Short: "Edit a team",
		Long:  "Edit a team. Only the flags you pass are changed.",
		Example: `  fjo org teams edit my-org developers --permission admin
  fjo org teams edit my-org developers --name engineers`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			changed := teamChanges{
				name:          fl.Changed("name"),
				description:   fl.Changed("description"),
				permission:    fl.Changed("permission"),
				allRepos:      fl.Changed("includes-all-repositories"),
				createOrgRepo: fl.Changed("can-create-org-repo"),
			}
			return runTeamEdit(cmd.Context(), f, o, changed, args[0], args[1])
		},
	}
	addTeamFlags(cmd, &o, "")
	cmd.Flags().StringVar(&o.name, "name", "", "Rename the team")
	return cmd
}

func checkTeamChanges(o teamFlags, changed teamChanges) error {
	if changed == (teamChanges{}) {
		return fjoerr.Usage("nothing to change: pass --name, --description, --permission, --includes-all-repositories or --can-create-org-repo")
	}
	if changed.name {
		if err := requireNames("new team", o.name); err != nil {
			return err
		}
	}
	if changed.permission {
		return cmdutil.CheckPermission(o.permission)
	}
	return nil
}

// teamPatch builds the edit payload for the changed flags of team.
func teamPatch(o teamFlags, changed teamChanges, team *api.Team) api.EditTeamOptions {
	patch := api.EditTeamOptions{Name: team.Name}
	if changed.name {
		patch.Name = o.name
	}
	if changed.description {
		patch.Description = &o.description
	}
	if changed.permission {
		patch.Permission = o.permission
		patch.Units = unitsFor(o.permission, team.Units)
	}
	if changed.allRepos {
		patch.IncludesAllRepositories = &o.allRepos
		// Forgejo ignores includes_all_repositories without permission; no units keeps per-unit access.
		if !changed.permission {
			patch.Permission = team.Permission
		}
	}
	if changed.createOrgRepo {
		patch.CanCreateOrgRepo = &o.createOrgRepo
	}
	return patch
}

// checkOwnerTeam rejects changes that Forgejo accepts and then ignores for the
// owner team.
func checkOwnerTeam(team *api.Team, changed teamChanges) error {
	if team.Permission == "owner" && (changed.permission || changed.allRepos) {
		return fjoerr.Usage("the permission and repository access of team %q cannot be changed", team.Name)
	}
	return nil
}

func runTeamEdit(ctx context.Context, f *app.Factory, o teamFlags, changed teamChanges, org, name string) error {
	if err := checkTeamChanges(o, changed); err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	if err := checkOwnerTeam(team, changed); err != nil {
		return err
	}
	patch := teamPatch(o, changed, team)
	if _, err := client.EditTeam(ctx, team.ID, patch); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Updated team", patch.Name)
	return nil
}

type confirmOptions struct {
	hostname string
	yes      bool
}

func addConfirmFlags(cmd *cobra.Command, o *confirmOptions) {
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.BoolVarP(&o.yes, "yes", "y", false, "Confirm without prompting")
}

func newTeamDeleteCmd(f *app.Factory) *cobra.Command {
	var o confirmOptions
	cmd := &cobra.Command{
		Use:   "delete <org> <team>",
		Short: "Delete a team",
		Long:  "Delete a team and its repository access. This cannot be undone.",
		Example: `  fjo org teams delete my-org developers
  fjo org teams delete my-org developers --yes`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamDelete(cmd.Context(), f, o, args[0], args[1])
		},
	}
	addConfirmFlags(cmd, &o)
	return cmd
}

func runTeamDelete(ctx context.Context, f *app.Factory, o confirmOptions, org, name string) error {
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete team", org+"/"+name); err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	if err := client.DeleteTeam(ctx, team.ID); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Deleted team", team.Name)
	return nil
}
