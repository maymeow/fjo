package org

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newTeamMembersCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "members <command>",
		Short: "Work with the members of a team",
	}
	cmd.AddCommand(newTeamMemberListCmd(f), newTeamMemberAddCmd(f), newTeamMemberRemoveCmd(f))
	return cmd
}

func newTeamMemberListCmd(f *app.Factory) *cobra.Command {
	var o membersOptions
	cmd := &cobra.Command{
		Use:     "list <org> <team>",
		Short:   "List the members of a team",
		Aliases: []string{"ls"},
		Example: "  fjo org teams members list my-org developers",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamMemberList(cmd.Context(), f, o, args[0], args[1])
		},
	}
	addListFlags(cmd, &o, "members", output.OrgMemberFields)
	return cmd
}

func runTeamMemberList(ctx context.Context, f *app.Factory, o membersOptions, orgArg, name string) error {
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
	members, err := client.ListTeamMembers(ctx, team.ID, o.limit)
	if err != nil {
		return err
	}
	return cmdutil.WriteUsers(ctx, f, members, o.json, o.noPager, "team "+team.Name+" has no members")
}

func newTeamMemberAddCmd(f *app.Factory) *cobra.Command {
	var hostname string
	cmd := &cobra.Command{
		Use:     "add <org> <team> <user>",
		Short:   "Add a member to a team",
		Example: "  fjo org teams members add my-org developers alice",
		Args:    cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamMemberAdd(cmd.Context(), f, hostname, args[0], args[1], args[2])
		},
	}
	cmdutil.AddHostnameFlag(cmd, &hostname, false)
	return cmd
}

func runTeamMemberAdd(ctx context.Context, f *app.Factory, hostname, orgArg, name, user string) error {
	if err := cmdutil.RequireNames("user", user); err != nil {
		return err
	}
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, hostname, org, name)
	if err != nil {
		return err
	}
	if err := client.AddTeamMember(ctx, team.ID, user); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Added team member", user)
	return nil
}

func newTeamMemberRemoveCmd(f *app.Factory) *cobra.Command {
	var o confirmOptions
	cmd := &cobra.Command{
		Use:     "remove <org> <team> <user>",
		Short:   "Remove a member from a team",
		Example: "  fjo org teams members remove my-org developers alice --yes",
		Args:    cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTeamMemberRemove(cmd.Context(), f, o, args[0], args[1], args[2])
		},
	}
	addConfirmFlags(cmd, &o)
	return cmd
}

func runTeamMemberRemove(ctx context.Context, f *app.Factory, o confirmOptions, orgArg, name, user string) error {
	if err := cmdutil.RequireNames("user", user); err != nil {
		return err
	}
	org, err := parseOrgName(orgArg)
	if err != nil {
		return err
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Remove team member", user+" from "+org+"/"+name); err != nil {
		return err
	}
	client, team, err := teamSession(ctx, f, o.hostname, org, name)
	if err != nil {
		return err
	}
	member, err := client.IsTeamMember(ctx, team.ID, user)
	if err != nil {
		return err
	}
	if !member {
		return fjoerr.New(fjoerr.KindNotFound, "%q is not a member of team %q", user, team.Name)
	}
	if err := client.RemoveTeamMember(ctx, team.ID, user); err != nil {
		return explainTeamWrite(ctx, client, org, err)
	}
	cmdutil.ReportAction(f, "Removed team member", user)
	return nil
}
