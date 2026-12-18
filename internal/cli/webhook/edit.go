package webhook

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

type editOptions struct {
	repo           string
	url            string
	contentType    string
	events         []string
	branchFilter   string
	active         bool
	secretFile     string
	authHeaderFile string
	json           *output.JSONFlags
}

// hookChanges records which edit flags were passed; only those fields are
// sent in the PATCH (B-68).
type hookChanges struct {
	url          bool
	contentType  bool
	events       bool
	branchFilter bool
	active       bool
	secret       bool
	authHeader   bool
}

func newEditCmd(f *app.Factory) *cobra.Command {
	var o editOptions
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit a webhook of a repository",
		Long: `Edit a webhook of a repository. Only the flags you pass are
changed; everything else — including the HMAC secret and the authorization
header — is left untouched on the server and is never read back and sent
again (B-68).

A new secret or authorization header is read from --secret-file or
--auth-header-file ("-" reads standard input); at most one of the two may
come from standard input in one invocation (B-67).`,
		Example: `  fjo webhook edit 7 --active=false
  fjo webhook edit 7 --url https://ci.example.com/hook2
  fjo webhook edit 7 --secret-file new-hook.secret`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEdit(cmd.Context(), f, cmd, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.StringVar(&o.url, "url", "", "New payload URL")
	fl.StringVar(&o.contentType, "content-type", "", "New payload content type: json or form")
	fl.StringSliceVar(&o.events, "event", nil, "Replace the triggering events (repeatable)")
	fl.StringVar(&o.branchFilter, "branch-filter", "", "New branch filter")
	fl.BoolVar(&o.active, "active", false, "Deliver events to the webhook")
	fl.StringVar(&o.secretFile, "secret-file", "", "Read a new HMAC secret from a file (\"-\" reads standard input)")
	fl.StringVar(&o.authHeaderFile, "auth-header-file", "", "Read a new authorization header from a file (\"-\" reads standard input)")
	o.json = output.AddJSONFlags(cmd, HookFields)
	return cmd
}

func runEdit(ctx context.Context, f *app.Factory, cmd *cobra.Command, o editOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "webhook")
	if err != nil {
		return err
	}
	fl := cmd.Flags()
	changed := hookChanges{
		url:          fl.Changed("url"),
		contentType:  fl.Changed("content-type"),
		events:       fl.Changed("event"),
		branchFilter: fl.Changed("branch-filter"),
		active:       fl.Changed("active"),
		secret:       fl.Changed("secret-file"),
		authHeader:   fl.Changed("auth-header-file"),
	}
	if changed == (hookChanges{}) {
		return fjoerr.Usage("nothing to change: pass --url, --content-type, --event, --branch-filter, --active, --secret-file or --auth-header-file")
	}
	if changed.url && strings.TrimSpace(o.url) == "" {
		return fjoerr.Usage("--url cannot be empty")
	}
	if changed.contentType && strings.TrimSpace(o.contentType) == "" {
		return fjoerr.Usage("--content-type cannot be empty")
	}
	var events *[]string
	if changed.events {
		cleaned, err := cleanEvents(o.events)
		if err != nil {
			return err
		}
		events = &cleaned
	}
	secretSrc := cmdutil.SecretSource{File: o.secretFile}
	authHeaderSrc := cmdutil.SecretSource{File: o.authHeaderFile}
	var sources []cmdutil.SecretSource
	if changed.secret {
		sources = append(sources, secretSrc)
	}
	if changed.authHeader {
		sources = append(sources, authHeaderSrc)
	}
	if err := cmdutil.CheckSecretSources(f, sources...); err != nil {
		return err
	}
	var config map[string]string
	if changed.url || changed.contentType || changed.secret {
		config = map[string]string{}
		if changed.url {
			config["url"] = o.url
		}
		if changed.contentType {
			config["content_type"] = o.contentType
		}
		if changed.secret {
			secret, err := cmdutil.ReadSecret(f, secretSrc, "webhook secret")
			if err != nil {
				return err
			}
			config["secret"] = secret
		}
	}
	var authHeader *string
	if changed.authHeader {
		value, err := cmdutil.ReadSecret(f, authHeaderSrc, "authorization header")
		if err != nil {
			return err
		}
		authHeader = &value
	}
	var active *bool
	if changed.active {
		active = &o.active
	}
	var branchFilter *string
	if changed.branchFilter {
		branchFilter = &o.branchFilter
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	updated, err := client.EditRepoHook(ctx, ref.Owner, ref.Name, id, api.EditHookOptions{
		Active:              active,
		BranchFilter:        branchFilter,
		Events:              events,
		Config:              config,
		AuthorizationHeader: authHeader,
	})
	if err != nil {
		return err
	}
	if err := writeHookView(ctx, f, o.json, *updated); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Updated webhook", strconv.FormatInt(id, 10))
	return nil
}
