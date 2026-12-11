package org

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type membersOptions struct {
	hostname string
	limit    int
	noPager  bool
	json     *output.JSONFlags
}

func newMembersCmd(f *app.Factory) *cobra.Command {
	var o membersOptions
	cmd := &cobra.Command{
		Use:   "members <org>",
		Short: "List members of an organization",
		Long: `List the members of an organization.

Accounts that are not members of the organization see only its public
members.`,
		Example: `  fjo org members my-org
  fjo org members my-org --json login,fullName`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMembers(cmd.Context(), f, o, args[0])
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of members to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.OrgMemberFields)
	return cmd
}

func runMembers(ctx context.Context, f *app.Factory, o membersOptions, name string) error {
	if o.limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", o.limit)
	}
	client, _, err := orgClient(ctx, f, o.hostname)
	if err != nil {
		return err
	}
	members, err := client.ListOrgMembers(ctx, name, o.limit)
	if err != nil {
		return wrapOrgNotFound(err, name)
	}
	if len(members) == 0 {
		if _, err := client.GetOrg(ctx, name); err != nil {
			return wrapOrgNotFound(err, name)
		}
	}
	if o.json.Changed() {
		items := make([]output.OrgMember, 0, len(members))
		for _, m := range members {
			items = append(items, output.NewOrgMember(m))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(members) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "organization %s has no members visible to this account\n", cmdutil.OneLine(name))
		return err
	}
	table := membersTable(members)
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func membersTable(members []api.User) output.Table {
	table := output.Table{Headers: []string{"LOGIN", "FULL NAME"}}
	for _, m := range members {
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(cmdutil.OneLine(m.Login)),
			output.Text(cmdutil.OneLine(m.FullName)),
		})
	}
	return table
}
