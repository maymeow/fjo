package webhook

import (
	"context"
	"strconv"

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
		Use:   "delete <id>",
		Short: "Delete a webhook from a repository",
		Example: `  fjo webhook delete 7
  fjo webhook delete 7 --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "Confirm the deletion without prompting")
	return cmd
}

func runDelete(ctx context.Context, f *app.Factory, o deleteOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "webhook")
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	shown := strconv.FormatInt(id, 10)
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete webhook", shown+" from "+ref.String()); err != nil {
		return err
	}
	if err := client.DeleteRepoHook(ctx, ref.Owner, ref.Name, id); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Deleted webhook", shown)
	return nil
}
