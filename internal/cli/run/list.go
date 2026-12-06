package run

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
)

const branchRefPrefix = "refs/heads/"

type listFlags struct {
	repo, branch, workflow, commit string
	events, statuses               []string
	limit                          int
	noPager                        bool
}

func newListCmd(f *app.Factory) *cobra.Command {
	var o listFlags
	cmd := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "List recent workflow runs", Args: cobra.NoArgs}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	flags := cmd.Flags()
	flags.IntVarP(&o.limit, "limit", "L", 20, "Maximum number of runs to list")
	flags.StringSliceVarP(&o.events, "event", "e", nil, "Only runs triggered by this event, such as push or workflow_dispatch (repeatable)")
	flags.StringSliceVarP(&o.statuses, "status", "s", nil, "Only runs with this status: "+strings.Join(api.RunStatuses, ", ")+" (repeatable)")
	flags.StringVarP(&o.branch, "branch", "b", "", "Only runs for this branch or full ref")
	flags.StringVarP(&o.workflow, "workflow", "w", "", "Only runs of this workflow file name")
	flags.StringVarP(&o.commit, "commit", "c", "", "Only runs for this commit SHA")
	flags.BoolVar(&o.noPager, "no-pager", false, "Disable the pager")
	jsonFlags := output.AddJSONFlags(cmd, output.RunFields)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		options, err := o.options()
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
		if err != nil {
			return err
		}
		items, err := client.ListRuns(ctx, ref.Owner, ref.Name, options, o.limit)
		if err != nil {
			return err
		}
		if jsonFlags.Changed() {
			runs := make([]output.Run, 0, len(items))
			for _, item := range items {
				runs = append(runs, output.NewRun(item))
			}
			return jsonFlags.Write(ctx, f.IO.Out, runs, cmdutil.JSONOptions(f))
		}
		if len(items) == 0 {
			_, err := fmt.Fprintf(f.IO.ErrOut, "no runs found in %s\n", ref.FullName())
			return err
		}
		table := runTable(items, time.Now())
		return cmdutil.Page(ctx, f, o.noPager, func(w io.Writer) error {
			return table.Print(w, cmdutil.TableOptions(f))
		})
	}
	return cmd
}

func (o listFlags) options() (api.ListRunsOptions, error) {
	if o.limit < 1 {
		return api.ListRunsOptions{}, fjoerr.Usage("--limit must be at least 1")
	}
	statuses := make([]string, 0, len(o.statuses))
	for _, status := range o.statuses {
		status = strings.ToLower(strings.TrimSpace(status))
		if !slices.Contains(api.RunStatuses, status) {
			return api.ListRunsOptions{}, fjoerr.Usage("invalid --status %q", status).
				WithHint("valid statuses: " + strings.Join(api.RunStatuses, ", "))
		}
		statuses = append(statuses, status)
	}
	return api.ListRunsOptions{
		Events: o.events, Statuses: statuses, Ref: branchRef(o.branch), HeadSHA: o.commit, WorkflowID: o.workflow,
	}, nil
}

// branchRef turns a branch name into the full ref Forgejo filters on and
// leaves anything that already is a full ref alone.
func branchRef(branch string) string {
	if branch == "" || strings.HasPrefix(branch, "refs/") {
		return branch
	}
	return branchRefPrefix + branch
}

func runTable(runs []api.ActionRun, now time.Time) output.Table {
	table := output.Table{Headers: []string{"STATUS", "TITLE", "WORKFLOW", "BRANCH", "EVENT", "ID", "ELAPSED"}}
	for _, r := range runs {
		table.Rows = append(table.Rows, []output.Cell{
			statusCell(r.Status), output.Text(cmdutil.OneLine(r.Title)), output.Text(cmdutil.OneLine(r.WorkflowID)),
			output.Text(cmdutil.OneLine(r.PrettyRef)), output.Text(cmdutil.OneLine(r.EventName())),
			output.Text(strconv.FormatInt(r.ID, 10)), output.Text(formatElapsed(r, now)),
		})
	}
	return table
}
