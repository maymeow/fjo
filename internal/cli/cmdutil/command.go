package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/browser"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
	"github.com/maymeow/fjo/internal/reporef"
)

// AddRepoFlag registers -R/--repo with the gh wording.
func AddRepoFlag(cmd *cobra.Command, repo *string) {
	cmd.Flags().StringVarP(repo, "repo", "R", "", "Select a repository: [HOST/]OWNER/REPO")
}

// JSONOptions returns the --json/--jq/--template write options for the
// current terminal.
func JSONOptions(f *app.Factory) output.WriteOptions {
	return output.WriteOptions{TTY: f.IO.IsStdoutTTY(), Color: f.IO.ColorEnabled(), Width: f.IO.TerminalWidth()}
}

// TableOptions returns table printer options for the current terminal.
func TableOptions(f *app.Factory) output.TableOptions {
	return output.TableOptions{TTY: f.IO.IsStdoutTTY(), Color: f.IO.ColorEnabled(), Width: f.IO.TerminalWidth()}
}

// Page runs write through the configured pager unless disabled is set or
// stdout is not a terminal.
func Page(ctx context.Context, f *app.Factory, disabled bool, write func(io.Writer) error) error {
	cfg, err := f.Config()
	if err != nil {
		return err
	}
	pager := output.ResolvePager(f.Getenv, cfg.Defaults.Pager)
	return pager.Run(ctx, f.IO.Out, f.IO.ErrOut, output.PagerOptions{Disabled: disabled}, write)
}

// OpenBrowser opens u for --web. It announces the URL on a terminal, prints
// it to stdout when no browser is available, and otherwise fails with a hint.
func OpenBrowser(f *app.Factory, u string) error {
	if f.IO.IsStderrTTY() {
		if _, err := fmt.Fprintf(f.IO.ErrOut, "Opening %s in your browser.\n", u); err != nil {
			return err
		}
	}
	err := f.Browser(u)
	if errors.Is(err, browser.ErrNoBrowser) {
		_, err = fmt.Fprintln(f.IO.Out, u)
		return err
	}
	if err != nil {
		return fjoerr.Wrap(fjoerr.KindGeneral, err, "cannot open the browser").
			WithHint("open " + u + " manually or set FJO_BROWSER")
	}
	return nil
}

// OneLine collapses whitespace and strips terminal control sequences so
// server text fits in one table cell or header line.
func OneLine(s string) string {
	return output.Sanitize(strings.Join(strings.Fields(s), " "))
}

// ResolveClient resolves the repository selected by -R or the current git
// remotes and returns the API client for its host.
func ResolveClient(ctx context.Context, f *app.Factory, repo string) (*api.Client, reporef.Ref, error) {
	ref, err := f.ResolveRepo(ctx, repo)
	if err != nil {
		return nil, ref, err
	}
	client, _, err := f.ClientFor(ref.Host)
	return client, ref, err
}

// ConfirmAction asks for confirmation unless yes was given. Destructive
// commands refuse to run without --yes when prompts are unavailable.
func ConfirmAction(f *app.Factory, yes bool, action, subject string) error {
	if yes {
		return nil
	}
	if !f.IO.CanPrompt() {
		return fjoerr.Usage("%s requires --yes when not running interactively", action)
	}
	answer, err := f.Prompter.Input(fmt.Sprintf("%s %s? (y/N)", action, subject))
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return fjoerr.New(fjoerr.KindCancelled, "not confirmed")
}

// OpenServerURL opens a URL Forgejo returned (such as html_url), refusing
// anything that is not a plain http(s) URL because the value comes from the
// server. what names the object in the error message.
func OpenServerURL(f *app.Factory, link, what string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fjoerr.New(fjoerr.KindGeneral, "Forgejo did not return a valid browser URL for the %s", what)
	}
	return OpenBrowser(f, u.String())
}
