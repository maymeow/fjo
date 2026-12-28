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
	"github.com/maymeow/fjo/internal/reporef"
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
// sent in the PATCH, except the events and branch filter Forgejo would reset.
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
changed. The HMAC secret and the authorization header are never sent again
(B-68). Forgejo resets the events and the branch filter when
a PATCH omits them, so those two are re-sent from the stored hook unless you
pass --event or --branch-filter.

A new secret or authorization header is read from --secret-file or
--auth-header-file ("-" reads standard input); at most one of the two may
come from standard input in one invocation (B-67).

Forgejo 15 and 17 appear to ignore a new secret sent in a PATCH (B-74), so
--secret-file may have no effect; to rotate a secret, delete the webhook and
create it again.`,
		Example: `  fjo webhook edit 7 --active=false
  fjo webhook edit 7 --url https://ci.example.com/hook2
  fjo webhook edit 7 --auth-header-file new-hook.auth`,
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
	if changed.secret && o.secretFile == "" {
		return fjoerr.Usage("--secret-file cannot be empty: pass a file path or \"-\" for standard input")
	}
	if changed.authHeader && o.authHeaderFile == "" {
		return fjoerr.Usage("--auth-header-file cannot be empty: pass a file path or \"-\" for standard input")
	}
	var events *[]string
	if changed.events {
		if len(o.events) == 0 {
			return fjoerr.Usage("--event cannot be empty")
		}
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
	events, branchFilter, err = keepStoredEventsAndBranchFilter(ctx, client, ref, id, events, branchFilter)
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

// keepStoredEventsAndBranchFilter fills the events and branch filter the user
// did not change from the stored hook. Forgejo's PATCH resets both when they
// are absent (events to "push", the branch filter to empty), so omitting them
// would silently destroy them. Only these two fields are taken from the
// stored hook: the authorization header and the config secret are never
// re-sent (B-68).
func keepStoredEventsAndBranchFilter(ctx context.Context, client *api.Client, ref reporef.Ref, id int64, events *[]string, branchFilter *string) (*[]string, *string, error) {
	if events != nil && branchFilter != nil {
		return events, branchFilter, nil
	}
	stored, err := client.GetRepoHook(ctx, ref.Owner, ref.Name, id)
	if err != nil {
		return nil, nil, err
	}
	if events == nil {
		resend := resendableEvents(stored.Events)
		events = &resend
	}
	if branchFilter == nil {
		branchFilter = &stored.BranchFilter
	}
	return events, branchFilter, nil
}

var reviewEvents = map[string]bool{
	"pull_request_review_approved": true,
	"pull_request_review_rejected": true,
	"pull_request_review_comment":  true,
}

// resendableEvents turns the events Forgejo reports into events its PATCH
// accepts. Forgejo reports a hook that listens to pull request reviews as
// pull_request_review_approved/_rejected/_comment but accepts only the single
// name pull_request_review, so sending the reported names back would drop the
// subscription.
func resendableEvents(stored []string) []string {
	out := make([]string, 0, len(stored))
	hasReview := false
	for _, e := range stored {
		if reviewEvents[e] {
			hasReview = true
			continue
		}
		out = append(out, e)
	}
	if hasReview {
		out = append(out, "pull_request_review")
	}
	return out
}
