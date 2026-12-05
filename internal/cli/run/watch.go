package run

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

const (
	defaultWatchInterval = 3 * time.Second
	minWatchInterval     = time.Second
	clearLine            = "\r\x1b[2K"
)

func newWatchCmd(f *app.Factory) *cobra.Command {
	var repo string
	var interval, timeout time.Duration
	var exitStatus bool
	cmd := &cobra.Command{
		Use:   "watch [<run-id>]",
		Short: "Watch a workflow run until it finishes",
		Long: `Poll a workflow run until it finishes.

Forgejo has no log stream, so this checks the run every --interval. On a
terminal one status line is redrawn; otherwise every change of status is
printed on its own line. A run that waits for approval ends the watch with
exit status 1, --timeout ends it with exit status 16.`,
		Args: cobra.MaximumNArgs(1),
	}
	cmdutil.AddRepoFlag(cmd, &repo)
	flags := cmd.Flags()
	flags.DurationVar(&interval, "interval", defaultWatchInterval, "Time between two checks of the run")
	flags.DurationVar(&timeout, "timeout", 0, "Stop watching after this long (0 waits for ever)")
	flags.BoolVar(&exitStatus, "exit-status", false, "Exit with status 1 if the run finished without success")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if interval < minWatchInterval {
			return fjoerr.Usage("--interval must be at least %s", minWatchInterval)
		}
		if timeout < 0 {
			return fjoerr.Usage("--timeout must not be negative")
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
		line := newStatusLine(f.IO.Out, f.IO.IsStdoutTTY(), f.IO.TerminalWidth())
		var last api.ActionRun
		err = cmdutil.Poll(ctx, cmdutil.PollOptions{Interval: interval, Timeout: timeout, Wait: f.Wait}, func(ctx context.Context) (bool, error) {
			item, err := client.GetRun(ctx, ref.Owner, ref.Name, id)
			if fjoerr.KindOf(err) == fjoerr.KindNotFound {
				return false, fjoerr.Wrap(fjoerr.KindNotFound, err, "run %d not found in %s", id, ref.FullName())
			}
			if err != nil {
				return false, err
			}
			last = *item
			if err := line.show(last, time.Now()); err != nil {
				return false, err
			}
			if last.NeedApproval && !api.RunFinished(last.Status) {
				return false, approvalError(last)
			}
			return api.RunFinished(last.Status), nil
		})
		err = fjoerr.JoinCleanup(watchError(err, id, last), line.end())
		if err != nil {
			return err
		}
		return exitStatusError(exitStatus, last.Status)
	}
	return cmd
}

func approvalError(r api.ActionRun) error {
	err := fjoerr.New(fjoerr.KindGeneral, "run %d is waiting for approval and will not start by itself", r.ID)
	if r.HTMLURL != "" {
		return err.WithHint("approve it on the Forgejo web interface: " + cmdutil.OneLine(r.HTMLURL))
	}
	return err.WithHint("approve it on the Forgejo web interface")
}

// watchError names the run in a timeout. last is empty when the timeout came
// before the first status arrived, so the requested id is the one to name.
func watchError(err error, id int64, last api.ActionRun) error {
	if fjoerr.KindOf(err) != fjoerr.KindTimeout {
		return err
	}
	if last.ID == 0 {
		return fjoerr.Wrap(fjoerr.KindTimeout, err, "no status of run %d before the timeout", id)
	}
	return fjoerr.Wrap(fjoerr.KindTimeout, err, "run %d is still %s", last.ID, statusLabel(last.Status))
}

// statusLine shows the progress of a watched run: one redrawn line on a
// terminal, one line per change of status elsewhere.
type statusLine struct {
	out    io.Writer
	tty    bool
	width  int
	status string
	drawn  bool
}

func newStatusLine(out io.Writer, tty bool, width int) *statusLine {
	return &statusLine{out: out, tty: tty, width: width}
}

func (s *statusLine) show(r api.ActionRun, now time.Time) error {
	if !s.tty {
		if s.drawn && r.Status == s.status {
			return nil
		}
		s.drawn, s.status = true, r.Status
		_, err := fmt.Fprintln(s.out, plainStatus(r))
		return err
	}
	s.drawn = true
	_, err := io.WriteString(s.out, clearLine+fitWidth(ttyStatus(r, now), s.width))
	return err
}

// end finishes the redrawn line so the next output starts on a new one.
func (s *statusLine) end() error {
	if !s.tty || !s.drawn {
		return nil
	}
	_, err := io.WriteString(s.out, "\n")
	return err
}

func plainStatus(r api.ActionRun) string {
	return fmt.Sprintf("%s  %s  (run %d)", statusLabel(r.Status), cmdutil.OneLine(r.Title), r.ID)
}

func ttyStatus(r api.ActionRun, now time.Time) string {
	text := plainStatus(r)
	if d := formatElapsed(r, now); d != "" {
		text += "  " + d
	}
	return text
}

func fitWidth(s string, width int) string {
	runes := []rune(s)
	if width < 2 || len(runes) < width {
		return s
	}
	return strings.TrimRight(string(runes[:width-2]), " ") + "…"
}
