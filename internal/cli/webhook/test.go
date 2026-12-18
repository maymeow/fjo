package webhook

import (
	"context"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
)

type testOptions struct {
	repo string
}

func newTestCmd(f *app.Factory) *cobra.Command {
	var o testOptions
	cmd := &cobra.Command{
		Use:   "test <id>",
		Short: "Send a test delivery to a webhook",
		Long: `Send a test delivery to a webhook of a repository.

Forgejo answers 204 when the delivery was queued. That confirms the
delivery was queued, not that it succeeded; check the delivery result on
the Forgejo web interface.`,
		Example: `  fjo webhook test 7
  fjo webhook test 7 -R my-org/website`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTest(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	return cmd
}

func runTest(ctx context.Context, f *app.Factory, o testOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "webhook")
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	if err := client.TestRepoHook(ctx, ref.Owner, ref.Name, id); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Queued test delivery for webhook", strconv.FormatInt(id, 10)+" in "+ref.FullName())
	return nil
}
