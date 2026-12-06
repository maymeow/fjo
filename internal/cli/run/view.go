package run

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
	"github.com/maymeow/fjo/internal/reporef"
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
	jsonFlags := output.AddJSONFlags(cmd, output.RunViewFields)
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
		details := runDetails{run: *item}
		if !jsonFlags.Changed() || slices.ContainsFunc(jsonFlags.Fields(), isJobsField) {
			if err := details.loadJobs(ctx, client, ref, id, jsonFlags.Changed()); err != nil {
				return err
			}
		}
		if err := writeRun(cmd, f, jsonFlags, noPager, details); err != nil {
			return err
		}
		return exitStatusError(exitStatus, item.Status)
	}
	return cmd
}

func isJobsField(field string) bool { return strings.EqualFold(field, "jobs") }

// runDetails is what run view shows: the run and, on Forgejo 17, its jobs.
type runDetails struct {
	run           api.ActionRun
	jobs          []api.ActionRunJob
	jobsAvailable bool
	stepsMissing  bool
}

// loadJobs fetches the jobs of a run that was just read. The run exists, so a
// 404 can only mean that the server has no jobs endpoint (Forgejo 15); that is
// why run view needs no capability check, unlike run jobs. The summary
// survives a failed step request (the jobs are shown without steps); JSON
// output would otherwise hand out empty steps as if they were real, so there
// the failure is an error.
func (d *runDetails) loadJobs(ctx context.Context, client *api.Client, ref reporef.Ref, id int64, asJSON bool) error {
	jobs, err := client.ListRunJobs(ctx, ref.Owner, ref.Name, id)
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		if asJSON {
			return unsupportedError("run view --json jobs", "")
		}
		return nil
	}
	if err != nil {
		return err
	}
	d.jobs, d.jobsAvailable = jobs, true
	if err := client.LoadJobSteps(ctx, ref.Owner, ref.Name, jobs); err != nil {
		if asJSON || ctx.Err() != nil {
			return err
		}
		d.stepsMissing = true
	}
	return nil
}

func writeRun(cmd *cobra.Command, f *app.Factory, jsonFlags *output.JSONFlags, noPager bool, details runDetails) error {
	ctx := cmd.Context()
	if jsonFlags.Changed() {
		item := output.NewRun(details.run)
		item.Jobs = output.NewJobs(details.jobs)
		return jsonFlags.Write(ctx, f.IO.Out, item, cmdutil.JSONOptions(f))
	}
	return cmdutil.Page(ctx, f, noPager, func(w io.Writer) error {
		return printRun(w, details, time.Now())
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

func printRun(w io.Writer, details runDetails, now time.Time) error {
	r := details.run
	var text strings.Builder
	fmt.Fprintf(&text, "%s  %s\n", statusLabel(r.Status), cmdutil.OneLine(r.Title))
	writeField(&text, "Workflow", r.WorkflowID)
	writeField(&text, "Event", r.EventName())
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
	writeJobs(&text, details)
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

func writeJobs(b *strings.Builder, details runDetails) {
	if !details.jobsAvailable {
		b.WriteString("\nJobs and steps are not available: they need Forgejo 17 or later.\n")
		return
	}
	if len(details.jobs) == 0 {
		return
	}
	b.WriteString("\nJobs:\n")
	for _, job := range details.jobs {
		attempt := ""
		if job.Attempt > 1 {
			attempt = fmt.Sprintf(", attempt %d", job.Attempt)
		}
		fmt.Fprintf(b, "  %s  %s  (job %d%s)\n", statusLabel(job.Status), cmdutil.OneLine(job.Name), job.ID, attempt)
		if details.stepsMissing {
			continue
		}
		for _, step := range job.Steps {
			fmt.Fprintf(b, "    %d  %s  %s\n", step.Number, statusLabel(step.Status), cmdutil.OneLine(step.Name))
		}
	}
	if details.stepsMissing {
		b.WriteString("\nThe steps could not be read from the server.\n")
	}
}
