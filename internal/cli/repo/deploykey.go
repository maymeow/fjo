package repo

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
	"github.com/maymeow/fjo/internal/reporef"
)

func newDeployKeyCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy-key <command>",
		Short: "Work with repository deploy keys",
		Long: `Work with the deploy keys of a repository.

The repository is taken from -R/--repo or the current directory. Listing and
changing deploy keys requires admin permission on the repository.`,
	}
	cmd.AddCommand(
		newDeployKeyListCmd(f),
		newDeployKeyAddCmd(f),
		newDeployKeyDeleteCmd(f),
	)
	return cmd
}

type deployKeyListOptions struct {
	repo    string
	limit   int
	noPager bool
	json    *output.JSONFlags
}

func newDeployKeyListCmd(f *app.Factory) *cobra.Command {
	var o deployKeyListOptions
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List deploy keys of a repository",
		Aliases: []string{"ls"},
		Example: `  fjo repo deploy-key list
  fjo repo deploy-key list -R my-org/website --json databaseId,title,readOnly`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDeployKeyList(cmd.Context(), f, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.IntVarP(&o.limit, "limit", "L", 30, "Maximum number of keys to list")
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, output.DeployKeyFields)
	return cmd
}

func runDeployKeyList(ctx context.Context, f *app.Factory, o deployKeyListOptions) error {
	if o.limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", o.limit)
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	keys, err := client.ListDeployKeys(ctx, ref.Owner, ref.Name, o.limit)
	if err != nil {
		return err
	}
	if o.json.Changed() {
		items := make([]output.DeployKey, 0, len(keys))
		for _, k := range keys {
			items = append(items, output.NewDeployKey(k))
		}
		return o.json.Write(ctx, f.IO.Out, items, cmdutil.JSONOptions(f))
	}
	if len(keys) == 0 {
		_, err := fmt.Fprintf(f.IO.ErrOut, "repository %s has no deploy keys\n", cmdutil.OneLine(ref.FullName()))
		return err
	}
	table := deployKeyTable(keys, f.IO.IsStdoutTTY())
	return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
		return table.Print(w, cmdutil.TableOptions(f))
	})
}

func deployKeyTable(keys []api.DeployKey, tty bool) output.Table {
	table := output.Table{Headers: []string{"ID", "TITLE", "FINGERPRINT", "READ-ONLY", "CREATED"}}
	for _, k := range keys {
		readOnly := "no"
		if k.ReadOnly {
			readOnly = "yes"
		}
		table.Rows = append(table.Rows, []output.Cell{
			output.Text(strconv.FormatInt(k.ID, 10)),
			output.Text(cmdutil.OneLine(k.Title)),
			output.Text(cmdutil.OneLine(k.Fingerprint)),
			output.Text(readOnly),
			output.Text(cmdutil.TableTime(k.CreatedAt, tty)),
		})
	}
	return table
}

type deployKeyAddOptions struct {
	repo       string
	title      string
	keyFile    string
	allowWrite bool
}

func newDeployKeyAddCmd(f *app.Factory) *cobra.Command {
	var o deployKeyAddOptions
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a deploy key to a repository",
		Long: `Add a deploy key to a repository.

The public key is read from --key-file, or from standard input when the flag
is omitted or "-". The key can only read the repository unless --allow-write
is given.`,
		Example: `  fjo repo deploy-key add --title ci --key-file deploy.pub
  fjo repo deploy-key add --title release-bot --allow-write < deploy.pub`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDeployKeyAdd(cmd.Context(), f, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.StringVar(&o.title, "title", "", "Title of the key (required)")
	fl.StringVar(&o.keyFile, "key-file", "", "Read the public key from a file (default: standard input)")
	fl.BoolVar(&o.allowWrite, "allow-write", false, "Allow the key to push to the repository")
	return cmd
}

func runDeployKeyAdd(ctx context.Context, f *app.Factory, o deployKeyAddOptions) error {
	if strings.TrimSpace(o.title) == "" {
		return fjoerr.Usage("--title is required")
	}
	key, err := cmdutil.ReadKeyInput(f, o.keyFile)
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	added, err := client.CreateDeployKey(ctx, ref.Owner, ref.Name, api.CreateDeployKeyOptions{
		Title:    o.title,
		Key:      key,
		ReadOnly: !o.allowWrite,
	})
	if err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Added deploy key", added.Title)
	return nil
}

type deployKeyDeleteOptions struct {
	repo string
	yes  bool
}

func newDeployKeyDeleteCmd(f *app.Factory) *cobra.Command {
	var o deployKeyDeleteOptions
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a deploy key from a repository",
		Example: `  fjo repo deploy-key delete 7
  fjo repo deploy-key delete 7 --yes -R my-org/website`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDeployKeyDelete(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "Confirm the deletion without prompting")
	return cmd
}

func runDeployKeyDelete(ctx context.Context, f *app.Factory, o deployKeyDeleteOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "deploy key")
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	if err := requireDeployKey(ctx, client, ref, id); err != nil {
		return err
	}
	shown := strconv.FormatInt(id, 10)
	if err := cmdutil.ConfirmAction(f, o.yes, "Delete deploy key", shown+" from "+ref.String()); err != nil {
		return err
	}
	if err := client.DeleteDeployKey(ctx, ref.Owner, ref.Name, id); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Deleted deploy key", shown)
	return nil
}

// requireDeployKey reports an unknown id as not found, because Forgejo answers
// success to deleting a deploy key the repository does not have.
func requireDeployKey(ctx context.Context, client *api.Client, ref reporef.Ref, id int64) error {
	keys, err := client.ListDeployKeys(ctx, ref.Owner, ref.Name, 0)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(keys, func(k api.DeployKey) bool { return k.ID == id }) {
		return fjoerr.New(fjoerr.KindNotFound, "deploy key %d not found in %s", id, ref.FullName())
	}
	return nil
}
