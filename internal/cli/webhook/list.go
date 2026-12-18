package webhook

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type listOptions struct {
	repo    string
	limit   int
	noPager bool
	json    *output.JSONFlags
}

func newListCmd(f *app.Factory) *cobra.Command {
	var o listOptions
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List webhooks of a repository",
		Aliases: []string{"ls"},
		Example: `  fjo webhook list
  fjo webhook list -R my-org/website --json id,url,active`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd.Context(), f, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of webhooks to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, HookFields)
	return cmd
}

func runList(ctx context.Context, f *app.Factory, o listOptions) error {
	if o.limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", o.limit)
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	hooks, err := client.ListRepoHooks(ctx, ref.Owner, ref.Name, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]HookView, 0, len(hooks))
		for _, h := range hooks {
			items = append(items, newHookView(f, h))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(hooks) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "repository %s has no webhooks\n", cmdutil.OneLine(ref.FullName()))
		return err
	}
	table := hookTable(f, hooks, f.IO.IsStdoutTTY())
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func hookTable(f *app.Factory, hooks []api.Hook, tty bool) output.Table {
	table := output.Table{Headers: []string{"ID", "TYPE", "URL", "EVENTS", "ACTIVE", "CREATED"}}
	for _, h := range hooks {
		v := newHookView(f, h)
		active := "no"
		if v.Active {
			active = "yes"
		}
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(strconv.FormatInt(v.ID, 10)),
			output.Text(v.Type),
			output.Text(v.URL),
			output.Text(strings.Join(v.Events, ",")),
			output.Text(active),
			output.Text(cmdutil.TableTime(v.CreatedAt, tty)),
		})
	}
	return table
}
