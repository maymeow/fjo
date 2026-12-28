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

type createOptions struct {
	repo           string
	url            string
	hookType       string
	contentType    string
	events         []string
	branchFilter   string
	active         bool
	secretFile     string
	authHeaderFile string
	json           *output.JSONFlags
}

func newCreateCmd(f *app.Factory) *cobra.Command {
	var o createOptions
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a webhook on a repository",
		Long: `Create a webhook on a repository.

The HMAC secret and the authorization header never travel through a flag
value (B-67): --secret-file and --auth-header-file name a file to read them
from, and "-" reads standard input. At most one of the two values may come
from standard input in one invocation.`,
		Example: `  fjo webhook create --url https://ci.example.com/hook
  fjo webhook create --url https://ci.example.com/hook --event push --event pull_request
  fjo webhook create --url https://ci.example.com/hook --secret-file hook.secret`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runCreate(cmd.Context(), f, cmd, o)
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.StringVar(&o.url, "url", "", "Payload URL of the webhook (required)")
	fl.StringVar(&o.hookType, "type", "forgejo", "Hook type (forgejo, slack, discord, ...)")
	fl.StringVar(&o.contentType, "content-type", "json", "Payload content type: json or form")
	fl.StringSliceVar(&o.events, "event", nil, "Event that triggers the webhook (repeatable)")
	fl.StringVar(&o.branchFilter, "branch-filter", "", "Trigger only for branches matching this filter")
	fl.BoolVar(&o.active, "active", true, "Deliver events to the webhook")
	fl.StringVar(&o.secretFile, "secret-file", "", "Read the HMAC secret from a file (\"-\" reads standard input)")
	fl.StringVar(&o.authHeaderFile, "auth-header-file", "", "Read the authorization header from a file (\"-\" reads standard input)")
	o.json = output.AddJSONFlags(cmd, HookFields)
	return cmd
}

func runCreate(ctx context.Context, f *app.Factory, cmd *cobra.Command, o createOptions) error {
	if strings.TrimSpace(o.url) == "" {
		return fjoerr.Usage("--url is required")
	}
	if strings.TrimSpace(o.hookType) == "" {
		return fjoerr.Usage("--type cannot be empty")
	}
	if strings.TrimSpace(o.contentType) == "" {
		return fjoerr.Usage("--content-type cannot be empty")
	}
	if cmd.Flags().Changed("event") && len(o.events) == 0 {
		return fjoerr.Usage("--event cannot be empty")
	}
	events, err := cleanEvents(o.events)
	if err != nil {
		return err
	}
	fl := cmd.Flags()
	if fl.Changed("secret-file") && o.secretFile == "" {
		return fjoerr.Usage("--secret-file cannot be empty: pass a file path or \"-\" for standard input")
	}
	if fl.Changed("auth-header-file") && o.authHeaderFile == "" {
		return fjoerr.Usage("--auth-header-file cannot be empty: pass a file path or \"-\" for standard input")
	}
	secretSrc := cmdutil.SecretSource{File: o.secretFile}
	authHeaderSrc := cmdutil.SecretSource{File: o.authHeaderFile}
	var sources []cmdutil.SecretSource
	if fl.Changed("secret-file") {
		sources = append(sources, secretSrc)
	}
	if fl.Changed("auth-header-file") {
		sources = append(sources, authHeaderSrc)
	}
	if err := cmdutil.CheckSecretSources(f, sources...); err != nil {
		return err
	}
	config := map[string]string{
		"url":          o.url,
		"content_type": o.contentType,
	}
	if fl.Changed("secret-file") {
		secret, err := cmdutil.ReadSecret(f, secretSrc, "webhook secret")
		if err != nil {
			return err
		}
		config["secret"] = secret
	}
	var authHeader string
	if fl.Changed("auth-header-file") {
		authHeader, err = cmdutil.ReadSecret(f, authHeaderSrc, "authorization header")
		if err != nil {
			return err
		}
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	created, err := client.CreateRepoHook(ctx, ref.Owner, ref.Name, api.CreateHookOptions{
		Type:                o.hookType,
		Config:              config,
		Events:              events,
		Active:              o.active,
		BranchFilter:        o.branchFilter,
		AuthorizationHeader: authHeader,
	})
	if err != nil {
		return err
	}
	if err := writeHookView(ctx, f, o.json, *created); err != nil {
		return err
	}
	cmdutil.ReportAction(f, "Created webhook", strconv.FormatInt(created.ID, 10))
	return nil
}

// cleanEvents trims the --event values and rejects empty ones.
func cleanEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(events))
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" {
			return nil, fjoerr.Usage("--event cannot be empty")
		}
		out = append(out, e)
	}
	return out, nil
}

// writeHookView renders a created or edited hook through the single masked
// projection newHookView: the --json/--jq/--template selection when given,
// otherwise the same detail forms `webhook view` uses (printHookTTY on a
// terminal, printHookRaw's stable "key:\tvalue" lines in a pipe), so scripts
// see identical keys from view, create and edit. Shared by create and edit.
func writeHookView(ctx context.Context, f *app.Factory, jsonFlags *output.JSONFlags, h api.Hook) error {
	view := newHookView(f, h)
	if jsonFlags.Changed() {
		return jsonFlags.Write(ctx, f.IO.Out, view, cmdutil.JSONOptions(f))
	}
	if f.IO.IsStdoutTTY() {
		printHookTTY(f.IO.Out, view)
	} else {
		printHookRaw(f.IO.Out, view)
	}
	return nil
}
