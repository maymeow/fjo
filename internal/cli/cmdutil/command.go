package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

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

// TableTime renders a timestamp table cell: a relative age on a terminal,
// RFC 3339 otherwise, and nothing when the server reported no time.
func TableTime(t *time.Time, tty bool) string {
	switch {
	case t == nil || t.IsZero():
		return ""
	case tty:
		return output.TimeAgo(*t)
	}
	return t.UTC().Format(time.RFC3339)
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

// ReportAction prints a short confirmation on stderr when the output is a
// terminal; scripts get no extra output. name is passed through OneLine so
// server-provided values cannot inject control sequences.
func ReportAction(f *app.Factory, action, name string) {
	if f.IO.IsStderrTTY() {
		fmt.Fprintf(f.IO.ErrOut, "✓ %s %s\n", action, OneLine(name))
	}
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

// ResolveHostClient resolves the host selected by --hostname and returns its
// API client, for commands that do not take a repository.
func ResolveHostClient(f *app.Factory, hostname string) (*api.Client, string, error) {
	host, err := f.ResolveHost(hostname)
	if err != nil {
		return nil, "", err
	}
	client, _, err := f.ClientFor(host)
	if err != nil {
		return nil, host, err
	}
	return client, host, nil
}

// CheckLimit rejects a --limit value below 1.
func CheckLimit(limit int) error {
	if limit < 1 {
		return fjoerr.Usage("invalid --limit %d: must be at least 1", limit)
	}
	return nil
}

// RequireNames rejects empty positional arguments given as kind/value pairs
// (for example "user", login or "organization", org, "team", name).
func RequireNames(pairs ...string) error {
	if len(pairs)%2 != 0 {
		panic("cmdutil.RequireNames: kind/value pairs required")
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		if strings.TrimSpace(pairs[i+1]) == "" {
			return fjoerr.Usage("%s name must not be empty", pairs[i])
		}
	}
	return nil
}

// ParsePositiveID parses a numeric server ID given as an argument. noun names
// the object in the usage error, for example "SSH key".
func ParsePositiveID(raw, noun string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, fjoerr.Usage("invalid %s ID %q: it must be a positive number", noun, raw)
	}
	return id, nil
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

// ReadBody reads --body, --body-file or --editor input using the configured
// editor and terminal state from f.
func ReadBody(ctx context.Context, f *app.Factory, opts *output.BodyOptions) (string, error) {
	cfg, err := f.Config()
	if err != nil {
		return "", err
	}
	return opts.Read(ctx, output.BodyContext{
		Stdin: f.IO.In, Getenv: f.Getenv, ConfigEditor: cfg.Defaults.Editor, CanPrompt: f.IO.CanPrompt(),
	})
}

// ResolveMilestoneID resolves a milestone by title first and then numeric ID.
func ResolveMilestoneID(ctx context.Context, c *api.Client, ref reporef.Ref, value string) (int64, error) {
	items, err := c.ListMilestones(ctx, ref.Owner, ref.Name)
	if err != nil {
		return 0, err
	}
	// Match names first, as the issue-list API does, then fall back to IDs.
	for _, m := range items {
		if m.Title == value {
			return m.ID, nil
		}
	}
	for _, m := range items {
		if strconv.FormatInt(m.ID, 10) == value {
			return m.ID, nil
		}
	}
	return 0, fjoerr.New(fjoerr.KindNotFound, "milestone %q not found in %s", value, ref.FullName())
}

// ResolveUserLogins trims logins, rejects empty entries, and expands "@me"
// to the authenticated user's login. noun is the flag name used in the empty
// error (for example "assignee" or "reviewer").
func ResolveUserLogins(ctx context.Context, c *api.Client, noun string, names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fjoerr.Usage("%s cannot be empty", noun)
		}
		if name == "@me" {
			u, err := c.CurrentUser(ctx)
			if err != nil {
				return nil, err
			}
			name = u.Login
		}
		out = append(out, name)
	}
	return out, nil
}
