// Package run implements Forgejo Actions run commands.
package run

import (
	"context"
	"fmt"
	"strconv"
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

const recentRunsInPrompt = 10

// NewCmd returns the run command group.
func NewCmd(f *app.Factory) *cobra.Command {
	cmd := &cobra.Command{Use: "run <command>", Short: "Work with Forgejo Actions runs"}
	cmd.AddCommand(newListCmd(f), newViewCmd(f), newWatchCmd(f), newJobsCmd(f), newLogsCmd(f),
		newRerunCmd(f), newCancelCmd(f), newDeleteCmd(f), newArtifactsCmd(f), newDownloadCmd(f))
	return cmd
}

func parseRunID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return 0, fjoerr.Usage("invalid run ID %q", s).WithHint("use the ID column of 'fjo run list'")
	}
	return id, nil
}

// runIDFromArgs returns the run ID given as the only argument, or lets the
// user pick one of the most recent runs on a terminal.
func runIDFromArgs(ctx context.Context, f *app.Factory, client *api.Client, ref reporef.Ref, args []string) (int64, error) {
	if len(args) > 0 {
		return parseRunID(args[0])
	}
	if !f.IO.CanPrompt() {
		return 0, fjoerr.Usage("a run ID is required when not running in a terminal")
	}
	runs, err := client.ListRuns(ctx, ref.Owner, ref.Name, api.ListRunsOptions{}, recentRunsInPrompt)
	if err != nil {
		return 0, err
	}
	if len(runs) == 0 {
		return 0, fjoerr.New(fjoerr.KindNotFound, "no runs found in %s", ref.FullName())
	}
	choices := make([]string, 0, len(runs))
	for _, r := range runs {
		choices = append(choices, runChoice(r))
	}
	i, err := f.Prompter.Select("Select a workflow run", choices)
	if err != nil {
		return 0, err
	}
	return runs[i].ID, nil
}

func runChoice(r api.ActionRun) string {
	return fmt.Sprintf("%s  %s  (%s, %s)  %d", statusLabel(r.Status), cmdutil.OneLine(r.Title),
		cmdutil.OneLine(r.PrettyRef), cmdutil.OneLine(r.EventName()), r.ID)
}

// statusLabel is the single word shown for a run: its conclusion once it has
// finished, otherwise its status. Unknown server values are sanitized here
// so callers do not each have to wrap the result.
func statusLabel(status string) string {
	if conclusion := api.RunConclusion(status); conclusion != "" {
		return conclusion
	}
	if status == "" {
		return api.RunStatusUnknown
	}
	return cmdutil.OneLine(status)
}

func statusCell(status string) output.Cell {
	label := statusLabel(status)
	switch status {
	case api.RunStatusSuccess:
		return output.Styled(output.ColorGreen, label)
	case api.RunStatusFailure:
		return output.Styled(output.ColorRed, label)
	case api.RunStatusRunning, api.RunStatusWaiting, api.RunStatusBlocked:
		return output.Styled(output.ColorYellow, label)
	case api.RunStatusCancelled, api.RunStatusSkipped:
		return output.Styled(output.ColorGray, label)
	}
	return output.Text(label)
}

// elapsed is the time a run has taken so far, or the total once it stopped.
func elapsed(r api.ActionRun, now time.Time) (time.Duration, bool) {
	if r.Started.IsZero() || r.Started.Unix() <= 0 {
		return 0, false
	}
	end := now
	if api.RunFinished(r.Status) && !r.Stopped.IsZero() && r.Stopped.Unix() > 0 {
		end = r.Stopped
	}
	return max(end.Sub(r.Started), 0), true
}

func formatElapsed(r api.ActionRun, now time.Time) string {
	d, ok := elapsed(r, now)
	if !ok {
		return ""
	}
	d = d.Round(time.Second)
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh%dm%ds", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return strings.TrimSpace(fmt.Sprintf("%ds", int(d.Seconds())))
}
