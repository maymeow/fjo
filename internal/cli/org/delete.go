package org

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type deleteOptions struct {
	hostname string
	yes      bool
}

func newDeleteCmd(f *app.Factory) *cobra.Command {
	var o deleteOptions
	cmd := &cobra.Command{
		Use:   "delete <org>",
		Short: "Delete an organization",
		Long:  "Delete an organization and everything in it. This cannot be undone.",
		Example: `  fjo org delete my-org
  fjo org delete my-org --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd.Context(), f, o, args[0])
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&o.hostname, "hostname", "", "Forgejo host (default: FJO_HOST, defaults.host)")
	fl.BoolVarP(&o.yes, "yes", "y", false, "Confirm the deletion without prompting")
	return cmd
}

func runDelete(ctx context.Context, f *app.Factory, o deleteOptions, arg string) error {
	name := strings.TrimSpace(arg)
	if name == "" {
		return fjoerr.Usage("organization name must not be empty")
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete organization", name); err != nil {
		return err
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	if err := client.DeleteOrg(ctx, name); err != nil {
		return wrapOrgNotFound(err, name)
	}
	cmdutil.ReportAction(f, "Deleted organization", name)
	return nil
}
