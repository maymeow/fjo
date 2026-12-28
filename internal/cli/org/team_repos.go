package org

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newTeamReposCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repos <command>",
		Short: "Work with the repositories of a team",
	}
	cmd.AddCommand(newTeamRepoListCmd(f), newTeamRepoAddCmd(f), newTeamRepoRemoveCmd(f))
	return cmd
}

// teamRepoName accepts "repo" or "org/repo" where org is the team's
// organization.
func teamRepoName(org, arg string) (string, error) {
	owner, name, qualified := strings.Cut(arg, "/")
	if !qualified {
		name = arg
	} else if !strings.EqualFold(owner, org) {
		return "", fjoerr.Usage("repository %q does not belong to organization %q", arg, org)
	}
	if strings.TrimSpace(name) == "" || strings.Contains(name, "/") {
		return "", fjoerr.Usage("invalid repository %q: use REPO or %s/REPO", arg, org)
	}
	return name, nil
}

func newTeamRepoListCmd(f *app.Factory) *cobra.Command {
	var o membersOptions
	cmd := &cobra.Command{
		Use:     "list <org> <team>",
		Short:   "List the repositories of a team",
		Aliases: []string{"ls"},
		Example: "  fjo org teams repos list my-org developers",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamRepoList(cmd.Context(), f, o, args[0], args[1])
		},
	}
	addListFlags(cmd, &o, "repositories", output.RepositoryFields)
	return cmd
}

func runTeamRepoList(ctx context.Context, f *app.Factory, o membersOptions, orgArg, name string) error {
	if err := cmdutil.CheckLimit(o.limit); err != nil {
		return err
	}
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	repos, err := client.ListTeamRepos(ctx, team.ID, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]output.Repository, len(repos))
		for i := range repos {
			items[i] = output.NewRepository(&repos[i])
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(repos) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "team %s has no repositories\n", cmdutil.OneLine(team.Name))
		return err
	}
	table := teamReposTable(repos)
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func teamReposTable(repos []api.Repository) output.Table {
	table := output.Table{Headers: []string{"NAME", "DESCRIPTION"}}
	for _, r := range repos {
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(cmdutil.OneLine(r.FullName)),
			output.Text(cmdutil.OneLine(r.Description)),
		})
	}
	return table
}

func newTeamRepoAddCmd(f *app.Factory) *cobra.Command {
	var hostname string
	cmd := &cobra.Command{
		Use:     "add <org> <team> <repo>",
		Short:   "Give a team access to a repository",
		Example: "  fjo org teams repos add my-org developers website",
		Args:    cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamRepoAdd(cmd.Context(), f, hostname, args[0], args[1], args[2])
		},
	}
	cmdutil.AddHostnameFlag(cmd, &hostname, false)
	return cmd
}

func runTeamRepoAdd(ctx context.Context, f *app.Factory, hostname, orgArg, name, arg string) error {
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	repo, err := teamRepoName(org, arg)
	if err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, hostname, org, name)
	if err != nil {
		return err
	}
	if err := client.AddTeamRepo(ctx, team.ID, org, repo); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Added team repository", org+"/"+repo)
	return nil
}

func newTeamRepoRemoveCmd(f *app.Factory) *cobra.Command {
	var o confirmOptions
	cmd := &cobra.Command{
		Use:     "remove <org> <team> <repo>",
		Short:   "Remove a repository from a team",
		Example: "  fjo org teams repos remove my-org developers website --yes",
		Args:    cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamRepoRemove(cmd.Context(), f, o, args[0], args[1], args[2])
		},
	}
	addConfirmFlags(cmd, &o)
	return cmd
}

func runTeamRepoRemove(ctx context.Context, f *app.Factory, o confirmOptions, orgArg, name, arg string) error {
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	repo, err := teamRepoName(org, arg)
	if err != nil {
		return err
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Remove team repository", org+"/"+repo+" from team "+name); err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	assigned, err := client.TeamHasRepo(ctx, team.ID, org, repo)
	if err != nil {
		return err
	}
	if !assigned {
		return fjoerr.New(fjoerr.KindNotFound, "team %q does not have repository %s/%s", team.Name, org, repo)
	}
	if err := client.RemoveTeamRepo(ctx, team.ID, org, repo); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Removed team repository", org+"/"+repo)
	return nil
}
