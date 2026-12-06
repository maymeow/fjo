package run

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newViewCmd(f *app.Factory) *cobra.Command {
	var repo string
	var web, exitStatus, noPager bool
	cmd := &cobra.Command{Use: "view [<run-id>]", Short: "View a workflow run", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	flags := cmd.Flags()
	flags.BoolVarP(&web, "web", "w", false, "Open the run in a browser")
	flags.BoolVar(&exitStatus, "exit-status", false, "Exit with status 1 if the run finished without success")
	flags.BoolVar(&noPager, "no-pager", false, "Disable the pager")
	jsonFlags := output.AddJSONFlags(cmd, output.RunFields)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if web && jsonFlags.Changed() {
			return fjoerr.Usage("--web and --json cannot be combined")
		}
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		item, err := client.GetRun(ctx, ref.Owner, ref.Name, id)
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.Wrap(fjoerr.KindNotFound, err, "run %d not found in %s", id, ref.FullName())
		}
		if err != nil {
			return err
		}
		if web {
			return cmdutil.OpenServerURL(f, item.HTMLURL, "run")
		}
		if err := writeRun(cmd, f, jsonFlags, noPager, *item); err != nil {
			return err
		}
		return exitStatusError(exitStatus, item.Status)
	}
	return cmd
}

func writeRun(cmd *cobra.Command, f *app.Factory, jsonFlags *output.JSONFlags, noPager bool, item api.ActionRun) error {
	ctx := cmd.Context()
	if jsonFlags.Changed() {
		return jsonFlags.Write(ctx, f.IO.Out, output.NewRun(item), cmdutil.JSONOptions(f))
	}
	return cmdutil.Page(ctx, f, noPager, func(w io.Writer) error {
		return printRun(w, item, time.Now())
	})
}

// exitStatusError is the silent exit-1 error of --exit-status: it applies to
// every finished run that did not succeed (BACKLOG B-59). A run that is still
// going gives no verdict.
func exitStatusError(enabled bool, status string) error {
	if enabled && api.RunFinished(status) && status != api.RunStatusSuccess {
		return fjoerr.Silent(fjoerr.KindGeneral)
	}
	return nil
}

func printRun(w io.Writer, r api.ActionRun, now time.Time) error {
	var text strings.Builder
	status := statusLabel(r.Status)
	fmt.Fprintf(&text, "%s  %s\n", status, cmdutil.OneLine(r.Title)) //nolint:termsanitize // statusLabel sanitizes
	writeField(&text, "Workflow", r.WorkflowID)
	writeField(&text, "Event", r.Event)
	writeField(&text, "Ref", r.PrettyRef)
	writeField(&text, "Commit", r.CommitSHA)
	writeField(&text, "Triggered by", r.TriggerUser.Login)
	writeField(&text, "Run ID", fmt.Sprint(r.ID))
	writeField(&text, "Run number", fmt.Sprint(r.IndexInRepo))
	if !r.Started.IsZero() && r.Started.Unix() > 0 {
		writeField(&text, "Started", r.Started.UTC().Format(time.RFC3339))
	}
	writeField(&text, "Elapsed", formatElapsed(r, now))
	if r.NeedApproval {
		text.WriteString("\nThis run is waiting for approval on the Forgejo web interface.\n")
	}
	if r.HTMLURL != "" {
		fmt.Fprintf(&text, "\n%s\n", cmdutil.OneLine(r.HTMLURL))
	}
	_, err := io.WriteString(w, text.String())
	return err
}

func writeField(b *strings.Builder, name, value string) {
	if value != "" {
		fmt.Fprintf(b, "%s: %s\n", name, cmdutil.OneLine(value))
	}
}
