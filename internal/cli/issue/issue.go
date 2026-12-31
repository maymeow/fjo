// Package issue implements Forgejo issue commands.
package issue

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/config"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/reporef"
	"github.com/spf13/cobra"
)

// NewCmd returns the `fjo issue` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{Use: "issue <command>", Short: "Work with Forgejo issues"}
	cmd.AddCommand(newListCmd(f), newViewCmd(f), newCreateCmd(f), newEditCmd(f))
	for _, action := range []string{"close", "reopen", "comment", "delete", "pin", "unpin"} {
		cmd.AddCommand(newActionCmd(f, action))
	}
	return cmd
}

// An issue URL selects both the instance and repository, including subpaths.
func resolve(ctx context.Context, f *app.Factory, repo, arg string) (reporef.Ref, int, error) {
	if strings.Contains(arg, "://") {
		u, err := url.Parse(arg)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" {
			return reporef.Ref{}, 0, fjoerr.Usage("invalid issue URL %q", arg)
		}
		parts := strings.Split(strings.TrimSuffix(u.Path, "/"), "/")
		if len(parts) < 5 || parts[len(parts)-2] != "issues" {
			return reporef.Ref{}, 0, fjoerr.Usage("expected an issue URL")
		}
		number, err := parseNumber(parts[len(parts)-1])
		if err != nil {
			return reporef.Ref{}, 0, err
		}
		u.Path = strings.Join(parts[:len(parts)-2], "/")
		u.RawPath = ""
		u.Fragment = ""
		// Unlike a clone URL, an issue URL identifies owner/repo unambiguously
		// by the two segments before /issues/N. The preceding path is the
		// instance base path, including for a host not yet in config.yaml.
		host, err := config.NormalizeHost(u.Scheme + "://" + u.Host + u.Path)
		if err != nil {
			return reporef.Ref{}, 0, fjoerr.Usage("invalid issue URL %q: %v", arg, err)
		}
		ref, err := f.ParseRepo(host)
		if err != nil {
			return reporef.Ref{}, 0, err
		}
		if u.Scheme == "http" {
			cfg, err := f.Config()
			if err != nil {
				return reporef.Ref{}, 0, err
			}
			if h := cfg.Host(ref.Host); h == nil || !h.InsecureHTTP {
				return reporef.Ref{}, 0, fjoerr.Usage("refusing to use plain HTTP for %s", ref.Host).
					WithHint("use https, or run 'fjo auth login --hostname " + ref.Host + " --insecure-http' for a trusted development host")
			}
		}
		return ref, number, nil
	}
	number, err := parseNumber(arg)
	if err != nil {
		return reporef.Ref{}, 0, err
	}
	ref, err := f.ResolveRepo(ctx, repo)
	return ref, number, err
}
func parseNumber(s string) (int, error) {
	s = strings.TrimPrefix(s, "#")
	if s == "" || strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return 0, fjoerr.Usage("invalid issue number %q", s)
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fjoerr.Usage("invalid issue number %q", s)
	}
	return n, nil
}
func getIssue(ctx context.Context, c *api.Client, ref reporef.Ref, n int) (*api.Issue, error) {
	v, err := c.GetIssue(ctx, ref.Owner, ref.Name, n)
	if err != nil {
		return nil, err
	}
	if v.PullRequest != nil {
		return nil, fjoerr.Usage("#%d is a pull request; use 'fjo pr'", n)
	}
	return v, nil
}
func webURL(f *app.Factory, ref reporef.Ref, path string) string {
	base := "https://" + ref.Host
	if cfg, err := f.Config(); err == nil {
		if h := cfg.Host(ref.Host); h != nil {
			if h.InsecureHTTP {
				base = "http://" + ref.Host
			}
			if v, ok := strings.CutSuffix(strings.TrimRight(h.APIURL, "/"), "/api/v1"); ok {
				base = v
			}
		}
	}
	return base + "/" + url.PathEscape(ref.Owner) + "/" + url.PathEscape(ref.Name) + "/" + path
}
