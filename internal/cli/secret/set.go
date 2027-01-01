package secret

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type setOptions struct {
	repo     string
	bodyFile string
}

func newSetCmd(f *app.Factory) *cobra.Command {
	var o setOptions
	cmd := &cobra.Command{
		Use:   "set <name>",
		Short: "Create or update a repository Actions secret",
		Long: `Create or update a repository Actions secret.

The value is read from --body-file, or from standard input when the flag is
omitted or "-". On an interactive terminal an omitted flag opens a hidden
prompt. The value never travels through a command-line flag.`,
		Example: `  fjo secret set TOKEN --body-file ./token.txt
  fjo secret set TOKEN --body-file - < ./token.txt
  fjo secret set TOKEN < ./token.txt`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd.Context(), f, cmd, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Read the secret from a file (\"-\" reads standard input)")
	return cmd
}

func runSet(ctx context.Context, f *app.Factory, cmd *cobra.Command, o setOptions, name string) error {
	if err := cmdutil.RequireNames("secret", name); err != nil {
		return err
	}
	if cmd.Flags().Changed("body-file") && o.bodyFile == "" {
		return fjoerr.Usage("--body-file cannot be empty: pass a file path or \"-\" for standard input")
	}
	value, err := cmdutil.ReadSecret(f, cmdutil.SecretSource{File: o.bodyFile}, "repository secret")
	if err != nil {
		return err
	}
	if len(value) < 4 {
		return fjoerr.Usage("repository secret must be at least 4 bytes")
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	created, err := client.SetRepoSecret(ctx, ref.Owner, ref.Name, name, value)
	if err != nil {
		return err
	}
	action := "Updated secret"
	if created {
		action = "Created secret"
	}
	cmdutil.ReportAction(f, action, name)
	return nil
}
