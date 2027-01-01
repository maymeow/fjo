package variable

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
)

type deleteOptions struct {
	repo string
	yes  bool
}

func newDeleteCmd(f *app.Factory) *cobra.Command {
	var o deleteOptions
	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a repository Actions variable",
		Example: `  fjo variable delete TOKEN -R owner/repo
  fjo variable delete TOKEN -R owner/repo --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "Confirm the deletion without prompting")
	return cmd
}

func runDelete(ctx context.Context, f *app.Factory, o deleteOptions, name string) error {
	if err := cmdutil.RequireNames("variable", name); err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete variable", name+" from "+ref.String()); err != nil {
		return err
	}
	if err := client.DeleteRepoVariable(ctx, ref.Owner, ref.Name, name); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Deleted variable", name)
	return nil
}
