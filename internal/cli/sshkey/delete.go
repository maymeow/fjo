package sshkey

import (
	"context"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
)

type deleteOptions struct {
	hostname string
	yes      bool
}

func newDeleteCmd(f *app.Factory) *cobra.Command {
	var o deleteOptions
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete an SSH key from your account",
		Example: `  fjo ssh-key delete 12
  fjo ssh-key delete 12 --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddHostnameFlag(cmd, &o.hostname, false)
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "Confirm the deletion without prompting")
	return cmd
}

func runDelete(ctx context.Context, f *app.Factory, o deleteOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "SSH key")
	if err != nil {
		return err
	}
	client, host, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	shown := strconv.FormatInt(id, 10)
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete SSH key", shown+" from "+host); err != nil {
		return err
	}
	if err := client.DeleteUserKey(ctx, id); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Deleted SSH key", shown)
	return nil
}
