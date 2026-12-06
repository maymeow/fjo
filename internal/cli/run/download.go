package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
	"github.com/maymeow/fjo/internal/reporef"
)

type downloadFlags struct {
	repo                  string
	names                 []string
	dir                   string
	clobber, skipExisting bool
}

func newDownloadCmd(f *app.Factory) *cobra.Command {
	var o downloadFlags
	cmd := &cobra.Command{
		Use:   "download [<run-id>]",
		Short: "Download the artifacts of a workflow run as ZIP archives (Forgejo 17)",
		Long: "Downloads every artifact of the run as <name>.zip into --dir (the current directory by default).\n" +
			"Use -n/--name to pick artifacts by name and 'fjo run artifacts' to list them.",
		Args: cobra.MaximumNArgs(1),
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	flags := cmd.Flags()
	flags.StringArrayVarP(&o.names, "name", "n", nil, "Download only the artifact with this name (repeatable)")
	flags.StringVarP(&o.dir, "dir", "D", ".", "Directory to download into")
	flags.BoolVar(&o.clobber, "clobber", false, "Overwrite existing files")
	flags.BoolVar(&o.skipExisting, "skip-existing", false, "Skip files that already exist")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if o.clobber && o.skipExisting {
			return fjoerr.Usage("--clobber and --skip-existing cannot be combined")
		}
		if flags.Changed("dir") && o.dir == "" {
			return fjoerr.Usage("--dir requires a directory")
		}
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run download", func(c api.Capabilities) api.Support { return c.ActionsArtifacts }); err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		artifacts, err := client.ListRunArtifacts(ctx, ref.Owner, ref.Name, id, "", 0)
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.Wrap(fjoerr.KindNotFound, err, "run %d not found in %s", id, ref.FullName())
		}
		if err != nil {
			return err
		}
		selected, err := selectArtifacts(artifacts, o.names, id, ref)
		if err != nil {
			return err
		}
		existing := cmdutil.ExistingFromFlags(o.clobber, o.skipExisting)
		for _, a := range selected {
			if err := downloadArtifact(ctx, f, client, ref, a, o.dir, existing); err != nil {
				return err
			}
		}
		return nil
	}
	return cmd
}

// selectArtifacts narrows the artifact list to the requested names. An
// unknown name is "not found", not a silent skip.
func selectArtifacts(artifacts []api.ActionArtifact, names []string, id int64, ref reporef.Ref) ([]api.ActionArtifact, error) {
	if len(artifacts) == 0 {
		return nil, fjoerr.New(fjoerr.KindNotFound, "run %d in %s has no artifacts", id, ref.FullName())
	}
	if len(names) == 0 {
		return artifacts, nil
	}
	byName := make(map[string]api.ActionArtifact, len(artifacts))
	for _, a := range artifacts {
		byName[a.Name] = a
	}
	selected := make([]api.ActionArtifact, 0, len(names))
	for _, name := range names {
		a, ok := byName[name]
		if !ok {
			return nil, fjoerr.New(fjoerr.KindNotFound, "run %d in %s has no artifact named %q", id, ref.FullName(), name)
		}
		selected = append(selected, a)
	}
	return selected, nil
}

// downloadArtifact streams one artifact's ZIP into dir under <name>.zip. The
// archive name comes from the server and is validated like a release asset
// name; the byte count is checked against size_in_bytes before the file gets
// its final name, so an interrupted or short transfer leaves nothing behind.
func downloadArtifact(ctx context.Context, f *app.Factory, client *api.Client, ref reporef.Ref, a api.ActionArtifact, dir string, existing cmdutil.ExistingFile) error {
	if a.Expired {
		return fjoerr.New(fjoerr.KindConflict, "artifact %q of run %d in %s has expired", a.Name, a.RunID, ref.FullName())
	}
	fileName := a.Name + ".zip"
	if err := cmdutil.SafeFileName(fileName, runtime.GOOS == "windows"); err != nil {
		return err
	}
	body, err := client.ArtifactZip(ctx, ref.Owner, ref.Name, a.ID)
	if err != nil {
		return artifactDownloadError(err, a, ref)
	}
	defer func() { err = fjoerr.JoinCleanup(err, body.Close()) }()
	saved, err := cmdutil.SaveFile(dir, fileName, existing, func(w io.Writer) error {
		return copyArtifact(ctx, w, body, a)
	})
	if err != nil {
		return artifactDownloadError(err, a, ref)
	}
	if f.IO.IsStderrTTY() {
		verb := "Saved"
		if !saved {
			verb = "Skipped"
		}
		_, err = fmt.Fprintf(f.IO.ErrOut, "%s %s\n", verb, output.Sanitize(fileName))
	}
	return err
}

func copyArtifact(ctx context.Context, w io.Writer, body io.Reader, a api.ActionArtifact) error {
	out := cmdutil.NewErrWriter(w)
	written, err := io.Copy(out, body)
	switch {
	case out.Err() != nil:
		return cmdutil.WriteError(out.Err(), a.Name+".zip")
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return fjoerr.Wrap(fjoerr.KindUnavailable, err, "download artifact %q", output.Sanitize(a.Name))
	case a.SizeInBytes >= 0 && written != a.SizeInBytes:
		return fjoerr.New(fjoerr.KindGeneral, "download of artifact %q is incomplete: got %d of %d bytes", output.Sanitize(a.Name), written, a.SizeInBytes)
	}
	return nil
}

// artifactDownloadError maps the answers of the ZIP endpoint: an unknown
// artifact is exit 12, a server-side rejection (for example an expired
// artifact) is a conflict (exit 13).
func artifactDownloadError(err error, a api.ActionArtifact, ref reporef.Ref) error {
	var apiErr *api.APIError
	switch {
	case fjoerr.KindOf(err) == fjoerr.KindNotFound:
		return fjoerr.Wrap(fjoerr.KindNotFound, err, "artifact %d (%s) not found in %s", a.ID, output.Sanitize(a.Name), ref.FullName())
	case errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest:
		return fjoerr.Wrap(fjoerr.KindConflict, err, "Forgejo rejected the download of artifact %q", output.Sanitize(a.Name)).
			WithHint("the artifact may have expired")
	}
	return err
}
