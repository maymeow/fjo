package sshkey

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type listOptions struct {
	hostname string
	limit    int
	noPager  bool
	json     *output.JSONFlags
}

func newListCmd(f *app.Factory) *cobra.Command {
	var o listOptions
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List your SSH keys",
		Aliases: []string{"ls"},
		Example: `  fjo ssh-key list
  fjo ssh-key list --json databaseId,title,fingerprint`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd.Context(), f, o)
		},
	}
	cmdutil.AddHostnameFlag(cmd, &o.hostname, false)
	fl := cmd.Flags()
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of keys to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.SSHKeyFields)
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
	keys, err := client.ListUserKeys(ctx, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]output.SSHKey, 0, len(keys))
		for _, k := range keys {
			items = append(items, output.NewSSHKey(k))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(keys) == 0 {
		_, err := fmt.Fprintln(f.IO.ErrOut, "no SSH keys found")
		return err
	}
	table := keyTable(keys, f.IO.IsStdoutTTY())
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func keyTable(keys []api.PublicKey, tty bool) output.Table {
	table := output.Table{Headers: []string{"ID", "TITLE", "FINGERPRINT", "CREATED"}}
	for _, k := range keys {
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(strconv.FormatInt(k.ID, 10)),
			output.Text(cmdutil.OneLine(k.Title)),
			output.Text(cmdutil.OneLine(k.Fingerprint)),
			output.Text(cmdutil.TableTime(k.CreatedAt, tty)),
		})
	}
	return table
}
