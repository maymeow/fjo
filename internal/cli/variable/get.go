package variable

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

type getOptions struct {
	repo string
	json *output.JSONFlags
}

func newGetCmd(f *app.Factory) *cobra.Command {
	var o getOptions
	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Get an Actions variable of a repository",
		Example: `  fjo variable get TOKEN -R owner/repo
  fjo variable get TOKEN -R owner/repo --json name,value`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	o.json = addVariableJSONFlags(cmd)
	return cmd
}

func runGet(ctx context.Context, f *app.Factory, o getOptions, name string) error {
	if err := cmdutil.RequireNames("variable", name); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	item, err := client.GetRepoVariable(ctx, ref.Owner, ref.Name, name)
	if err != nil {
		return err
	}
	v := NewView(*item)
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, v, cmdutil.JSONOptions(f))
	}
	_, err = fmt.Fprintln(f.IO.Out, v.Value)
	return err
}
