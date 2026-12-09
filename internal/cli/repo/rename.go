package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/git"
	"github.com/maymeow/fjo/internal/reporef"
)

type renameOptions struct {
	repo string
	yes  bool
}

func newRenameCmd(f *app.Factory) *cobra.Command {
	var o renameOptions
	cmd := &cobra.Command{
		Use:   "rename <new-name>",
		Short: "Rename a repository",
		Long: `Rename a repository.

With one argument, the repository is resolved from --repo, FJO_REPO, the
default set with 'fjo repo set-default', or the git remotes. The two-argument
form 'rename <repository> <new-name>' selects it explicitly.

Inside a clone, git remotes that point to the renamed repository are updated
to the new name.`,
		Example: `  fjo repo rename new-name
  fjo repo rename my-org/project project-archive --yes`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRename(cmd.Context(), f, o, args)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	cmd.Flags().BoolVar(&o.yes, "yes", false, "Confirm the rename without prompting")
	return cmd
}

func runRename(ctx context.Context, f *app.Factory, o renameOptions, args []string) error {
	var targetArgs []string
	newName := args[0]
	if len(args) == 2 {
		targetArgs = args[:1]
		newName = args[1]
	}
	if strings.TrimSpace(newName) == "" || strings.Contains(newName, "/") {
		return fjoerr.Usage("invalid repository name %q: use a single name without a slash", newName)
	}
	ref, err := repoArgWithFlag(ctx, f, o.repo, targetArgs)
	if err != nil {
		return err
	}
	if err := cmdutil.ConfirmAction(f, o.yes, "Rename", ref.String()+" to "+newName); err != nil {
		return err
	}
	client, _, err := f.ClientFor(ref.Host)
	if err != nil {
		return err
	}
	repo, err := client.EditRepository(ctx, ref.Owner, ref.Name, api.EditRepoOptions{Name: &newName})
	if err != nil {
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.New(fjoerr.KindNotFound, "repository %s not found", ref).
				WithHint("check the name and that your account can rename it")
		}
		return err
	}
	reportRepo(f, "Renamed repository", repo)
	updateLocalRemotes(ctx, f, ref, newName)
	return nil
}

// updateLocalRemotes points the git remotes that resolve to the renamed
// repository at its new name. The server rename has already succeeded, so
// problems are reported as warnings and never change the exit code.
func updateLocalRemotes(ctx context.Context, f *app.Factory, old reporef.Ref, newName string) {
	g := f.Git()
	remotes, err := g.Remotes(ctx)
	if errors.Is(err, git.ErrNotRepository) || errors.Is(err, git.ErrNotInstalled) {
		return
	}
	if err != nil {
		warnRemote(f, "", err)
		return
	}
	candidates, err := f.RemoteRepos(ctx, remotes)
	if err != nil {
		warnRemote(f, "", err)
		return
	}
	for _, c := range candidates {
		if !c.Repo.Equal(old) {
			continue
		}
		if err := renameRemoteURLs(ctx, g, c.Remote, old.Name, newName); err != nil {
			warnRemote(f, c.Remote.Name, err)
			continue
		}
		if f.IO.IsStderrTTY() {
			fmt.Fprintf(f.IO.ErrOut, "✓ Updated the %q remote\n", c.Remote.Name)
		}
	}
}

func renameRemoteURLs(ctx context.Context, g *git.Client, r git.Remote, oldName, newName string) error {
	if u, ok := git.RenameRepoURL(r.FetchURL, oldName, newName); ok {
		if err := g.SetRemoteURL(ctx, r.Name, u, false); err != nil {
			return err
		}
	}
	if r.PushURL == "" || r.PushURL == r.FetchURL {
		return nil
	}
	if u, ok := git.RenameRepoURL(r.PushURL, oldName, newName); ok {
		return g.SetRemoteURL(ctx, r.Name, u, true)
	}
	return nil
}

func warnRemote(f *app.Factory, name string, err error) {
	if name == "" {
		fmt.Fprintf(f.IO.ErrOut, "warning: could not update the local git remotes: %v\n", err)
		return
	}
	fmt.Fprintf(f.IO.ErrOut, "warning: could not update the %q remote: %v\n", name, err)
}
