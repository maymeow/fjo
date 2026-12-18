package webhook

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/output"
)

type viewOptions struct {
	repo    string
	noPager bool
	json    *output.JSONFlags
}

func newViewCmd(f *app.Factory) *cobra.Command {
	var o viewOptions
	cmd := &cobra.Command{
		Use:   "view <id>",
		Short: "View a webhook of a repository",
		Example: `  fjo webhook view 7
  fjo webhook view 7 -R my-org/website --json id,url,hasAuthorizationHeader`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runView(cmd.Context(), f, o, args[0])
		},
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	fl := cmd.Flags()
	fl.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	o.json = output.AddJSONFlags(cmd, HookFields)
	return cmd
}

func runView(ctx context.Context, f *app.Factory, o viewOptions, arg string) error {
	id, err := cmdutil.ParsePositiveID(arg, "webhook")
	if err != nil {
		return err
	}
	client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
	if err != nil {
		return err
	}
	hook, err := client.GetRepoHook(ctx, ref.Owner, ref.Name, id)
	if err != nil {
		return err
	}
	v := newHookView(f, *hook)
	if o.json.Changed() {
		return o.json.Write(ctx, f.IO.Out, v, cmdutil.JSONOptions(f))
	}
	write := func(w io.Writer) error {
		if f.IO.IsStdoutTTY() {
			printHookTTY(w, v)
		} else {
			printHookRaw(w, v)
		}
		return nil
	}
	return cmdutil.Page(ctx, f, o.noPager, write)
}

// printHookTTY renders the detail view on a terminal. Every string comes from
// the masked HookView projection, so no credential can reach the output.
func printHookTTY(w io.Writer, v HookView) {
	active := "no"
	if v.Active {
		active = "yes"
	}
	authHeader := "not set"
	if v.HasAuthorizationHeader {
		authHeader = "set"
	}
	fmt.Fprintf(w, "Webhook %d\n", v.ID)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Type: %s\n", v.Type)
	fmt.Fprintf(w, "  URL: %s\n", v.URL)
	fmt.Fprintf(w, "  Content-Type: %s\n", v.ContentType)
	fmt.Fprintf(w, "  Active: %s\n", active)
	if len(v.Events) > 0 {
		fmt.Fprintf(w, "  Events: %s\n", strings.Join(v.Events, ", "))
	}
	if v.BranchFilter != "" {
		fmt.Fprintf(w, "  Branch filter: %s\n", v.BranchFilter)
	}
	fmt.Fprintf(w, "  Authorization header: %s\n", authHeader)
	if len(v.Config) > 0 {
		fmt.Fprintln(w, "  Config:")
		for _, k := range slices.Sorted(maps.Keys(v.Config)) {
			fmt.Fprintf(w, "    %s: %s\n", k, v.Config[k])
		}
	}
	if created := cmdutil.TableTime(v.CreatedAt, true); created != "" {
		fmt.Fprintf(w, "  Created: %s\n", created)
	}
	if updated := cmdutil.TableTime(v.UpdatedAt, true); updated != "" {
		fmt.Fprintf(w, "  Updated: %s\n", updated)
	}
}

// printHookRaw prints stable "key:\tvalue" lines for scripts (gh style).
func printHookRaw(w io.Writer, v HookView) {
	for _, kv := range [][2]string{
		{"id", strconv.FormatInt(v.ID, 10)},
		{"type", v.Type},
		{"url", v.URL},
		{"content_type", v.ContentType},
		{"active", strconv.FormatBool(v.Active)},
		{"events", strings.Join(v.Events, ",")},
		{"branch_filter", v.BranchFilter},
		{"has_authorization_header", strconv.FormatBool(v.HasAuthorizationHeader)},
		{"created_at", cmdutil.TableTime(v.CreatedAt, false)},
		{"updated_at", cmdutil.TableTime(v.UpdatedAt, false)},
	} {
		fmt.Fprintf(w, "%s:\t%s\n", kv[0], kv[1])
	}
	for _, k := range slices.Sorted(maps.Keys(v.Config)) {
		fmt.Fprintf(w, "config.%s:\t%s\n", k, v.Config[k])
	}
}
