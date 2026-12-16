package sshkey

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type addOptions struct {
	hostname string
	title    string
	keyFile  string
}

func newAddCmd(f *app.Factory) *cobra.Command {
	var o addOptions
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add an SSH key to your account",
		Long: `Add an SSH public key to your account.

The key is read from --key-file, or from standard input when the flag is
omitted or "-".`,
		Example: `  fjo ssh-key add --title laptop --key-file ~/.ssh/id_ed25519.pub
  fjo ssh-key add --title laptop < ~/.ssh/id_ed25519.pub`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAdd(cmd.Context(), f, o)
		},
	}
	cmdutil.AddHostnameFlag(cmd, &o.hostname, false)
	fl := cmd.Flags()
	fl.StringVar(&o.title, "title", "", "Title of the key (required)")
	fl.StringVar(&o.keyFile, "key-file", "", "Read the public key from a file (default: standard input)")
	return cmd
}

func runAdd(ctx context.Context, f *app.Factory, o addOptions) error {
	if strings.TrimSpace(o.title) == "" {
		return fjoerr.Usage("--title is required")
	}
	key, err := cmdutil.ReadKeyInput(f, o.keyFile)
	if err != nil {
		return err
	}
	client, _, err := cmdutil.ResolveHostClient(f, o.hostname)
	if err != nil {
		return err
	}
	added, err := client.CreateUserKey(ctx, api.CreateUserKeyOptions{Title: o.title, Key: key})
	if err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Added SSH key", added.Title)
	return nil
}
