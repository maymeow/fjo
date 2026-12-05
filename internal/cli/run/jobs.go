package run

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

func newJobsCmd(f *app.Factory) *cobra.Command {
	var repo string
	var noPager bool
	cmd := &cobra.Command{Use: "jobs [<run-id>]", Short: "List the jobs of a workflow run (Forgejo 17)", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	cmd.Flags().BoolVar(&noPager, "no-pager", false, "Disable the pager")
	jsonFlags := output.AddJSONFlags(cmd, output.JobFields)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run jobs", func(c api.Capabilities) api.Support { return c.ActionsJobs }); err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		jobs, err := client.ListRunJobs(ctx, ref.Owner, ref.Name, id)
		if fjoerr.KindOf(err) == fjoerr.KindNotFound {
			return fjoerr.Wrap(fjoerr.KindNotFound, err, "run %d not found in %s", id, ref.FullName())
		}
		if err != nil {
			return err
		}
		if jsonFlags.Changed() {
			if slices.ContainsFunc(jsonFlags.Fields(), isStepsField) {
				if err := client.LoadJobSteps(ctx, ref.Owner, ref.Name, jobs); err != nil {
					return err
				}
			}
			return jsonFlags.Write(ctx, f.IO.Out, output.NewJobs(jobs), cmdutil.JSONOptions(f))
		}
		if len(jobs) == 0 {
			_, err := fmt.Fprintf(f.IO.ErrOut, "run %d has no jobs\n", id)
			return err
		}
		table := jobTable(jobs)
		return cmdutil.Page(ctx, f, noPager, func(w io.Writer) error {
			return table.Print(w, cmdutil.TableOptions(f))
		})
	}
	return cmd
}

func jobTable(jobs []api.ActionRunJob) output.Table {
	table := output.Table{Headers: []string{"STATUS", "JOB", "ID", "ATTEMPT", "NEEDS"}}
	for _, j := range jobs {
		needs := make([]string, 0, len(j.Needs))
		for _, need := range j.Needs {
			needs = append(needs, cmdutil.OneLine(need))
		}
		table.Rows = append(table.Rows, []output.Cell{
			statusCell(j.Status), output.Text(cmdutil.OneLine(j.Name)), output.Text(strconv.FormatInt(j.ID, 10)),
			output.Text(strconv.FormatInt(j.Attempt, 10)), output.Text(strings.Join(needs, ", ")),
		})
	}
	return table
}

func isStepsField(field string) bool { return strings.EqualFold(field, "steps") }
