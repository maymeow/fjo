package secret

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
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
		Short:   "List Actions secrets of a repository",
		Aliases: []string{"ls"},
		Example: `  fjo secret list -R owner/repo
  fjo secret list -R owner/repo --limit 10
  fjo secret list -R owner/repo --json createdAt,name`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd.Context(), f, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of secrets to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.SecretFields)
	return cmd
}

func runList(ctx context.Context, f *app.Factory, o listOptions) error {
	if err := cmdutil.CheckLimit(o.limit); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	secrets, err := client.ListRepoSecrets(ctx, ref.Owner, ref.Name, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]output.Secret, 0, len(secrets))
		for _, s := range secrets {
			items = append(items, NewView(s))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(secrets) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "repository %s has no secrets\n", cmdutil.OneLine(ref.FullName()))
		return err
	}
	table := secretTable(secrets, f.IO.IsStdoutTTY())
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func secretTable(secrets []api.Secret, tty bool) output.Table {
	table := output.Table{Headers: []string{"NAME", "CREATED"}}
	for _, s := range secrets {
		v := NewView(s)
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(v.Name),
			output.Text(cmdutil.TableTime(v.CreatedAt, tty)),
		})
	}
	return table
}
