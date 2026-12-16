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
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type listOptions struct {
	hostname string
	user     string
	limit    int
	noPager  bool
	json     *output.JSONFlags
}

func newListCmd(f *app.Factory) *cobra.Command {
	var o listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List organizations",
		Long: `List the organizations a user belongs to, or those of the authenticated
user when --user is omitted.

The CREATED column is empty on Forgejo 15, which does not report it.`,
		Example: `  fjo org list
  fjo org list --user alice
  fjo org list --json name,visibility`,
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd.Context(), f, o)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.StringVar(&o.user, "user", "", "List the organizations this user belongs to (default: authenticated user)")
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of organizations to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.OrgFields)
	return cmd
}

func runList(ctx context.Context, f *app.Factory, o listOptions) error {
	if o.limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", o.limit)
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	orgs, err := client.ListOrgs(ctx, o.user, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]output.Org, 0, len(orgs))
		for _, item := range orgs {
			items = append(items, output.NewOrg(item))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(orgs) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "no organizations found\n")
		return err
	}
	table := orgTable(orgs, f.IO.IsStdoutTTY())
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func orgTable(orgs []api.Org, tty bool) output.Table {
	table := output.Table{Headers: []string{"NAME", "DESCRIPTION", "VISIBILITY", "CREATED"}}
	for _, o := range orgs {
		created := ""
		if o.Created != nil && !o.Created.IsZero() {
			created = o.Created.UTC().Format(time.RFC3339)
			if tty {
				created = output.TimeAgo(*o.Created)
			}
		}
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(cmdutil.OneLine(o.Username)),
			output.Text(cmdutil.OneLine(o.Description)),
			output.Text(cmdutil.OneLine(o.Visibility)),
			output.Text(created),
		})
	}
	return table
}
