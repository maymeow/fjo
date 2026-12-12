// Package org implements `fjo org` (IMPLEMENTATION §5.8, Phase 6a).
package org

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// NewCmd returns the `org` command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "org <command>",
		Short: "Work with Forgejo organizations",
		Long: `Work with Forgejo organizations.

All commands target the host selected by --hostname (default: FJO_HOST,
defaults.host). A private organization answers 404 to "org view" from
accounts that cannot see it; fjo reports that as exit 12 with "not found or
not visible to this account". "org edit" and "org delete" on it answer 403
(exit 11).`,
	}
	cmd.AddCommand(
		newListCmd(f),
		newViewCmd(f),
		newCreateCmd(f),
		newEditCmd(f),
		newDeleteCmd(f),
		newMembersCmd(f),
		newTeamsCmd(f),
	)
	return cmd
}

// orgClient resolves the host and its API client for commands that do not
// take a repository.
func orgClient(ctx context.Context, f *app.Factory, hostname string) (*api.Client, string, error) {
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

// notFoundErr reports an invisible or missing organization as exit 12. Only
// GET /orgs/{org} answers 404 for a private org; PATCH and DELETE answer 403
// (PHASE6 "Overené správanie", B-72).
func notFoundErr(org string) error {
	return fjoerr.New(fjoerr.KindNotFound, "organization %q not found or not visible to this account", org)
}

// wrapOrgNotFound maps a 404 from the server to the org-specific message.
func wrapOrgNotFound(err error, org string) error {
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		return notFoundErr(org)
	}
	return err
}

// validVisibilities are the values Forgejo accepts for organization visibility.
var validVisibilities = []string{"public", "limited", "private"}

// checkVisibility validates a --visibility value.
func checkVisibility(v string) error {
	for _, ok := range validVisibilities {
		if v == ok {
			return nil
		}
	}
	return fjoerr.Usage("invalid --visibility %q: use \"public\", \"limited\" or \"private\"", v)
}

// orgURL builds the browser URL of an organization on the instance.
func orgURL(f *app.Factory, host, name string) string {
	scheme := "https"
	if cfg, err := f.Config(); err == nil {
		if h := cfg.Host(host); h != nil && h.InsecureHTTP {
			scheme = "http"
		}
	}
	return scheme + "://" + host + "/" + name
}
