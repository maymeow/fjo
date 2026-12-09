package run

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/output"
	"github.com/maymeow/fjo/internal/reporef"
)

type logsFlags struct {
	repo                  string
	job                   int64
	step, attempt         int
	grep                  string
	ignoreCase            bool
	dir                   string
	clobber, skipExisting bool
}

func newLogsCmd(f *app.Factory) *cobra.Command {
	var o logsFlags
	cmd := &cobra.Command{
		Use:   "logs [<run-id>]",
		Short: "Download the logs of a workflow run (Forgejo 17)",
		Long: "Without --job, saves the ZIP archive that holds one log file per job as run-<id>-logs.zip in the\n" +
			"current directory, or unpacks it into --dir. With --job, prints the log of that one job.\n" +
			"Use 'fjo run jobs' to find job IDs.",
		Args: cobra.MaximumNArgs(1),
	}
	cmdutil.AddRepoFlag(cmd, &o.repo)
	flags := cmd.Flags()
	flags.Int64Var(&o.job, "job", 0, "Print the log of this job ID instead of downloading the whole run")
	flags.IntVar(&o.step, "step", 0, "With --job: only this step (the number shown by 'fjo run view')")
	flags.IntVar(&o.attempt, "attempt", 0, "With --job: this attempt instead of the latest")
	flags.StringVarP(&o.grep, "grep", "q", "", "With --job: only the lines that contain this text")
	flags.BoolVarP(&o.ignoreCase, "ignore-case", "i", false, "With --grep: ignore case")
	flags.StringVarP(&o.dir, "dir", "D", "", "Unpack the per-job log files into this directory instead of saving the ZIP archive")
	flags.BoolVar(&o.clobber, "clobber", false, "Overwrite existing files")
	flags.BoolVar(&o.skipExisting, "skip-existing", false, "Skip files that already exist")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := o.validate(flags.Changed, len(args)); err != nil {
			return err
		}
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, o.repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run logs", func(c api.Capabilities) api.Support { return c.ActionsLogs }); err != nil {
			return err
		}
		if flags.Changed("job") {
			return o.printJobLog(ctx, f, client, ref, flags.Changed("step"))
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		return o.saveRunLogs(ctx, f, client, ref, id)
	}
	return cmd
}

func (o logsFlags) validate(changed func(string) bool, args int) error {
	if changed("job") {
		switch {
		case o.job < 1:
			return fjoerr.Usage("--job must be a job ID of 1 or more").WithHint("use the ID column of 'fjo run jobs'")
		case args > 0:
			return fjoerr.Usage("--job takes no run ID: the job ID is enough")
		case changed("dir") || o.clobber || o.skipExisting:
			return fjoerr.Usage("--dir, --clobber and --skip-existing apply to the archive of a whole run, not to --job")
		case changed("step") && o.step < 0:
			return fjoerr.Usage("--step must be 0 or more")
		case changed("attempt") && o.attempt < 1:
			return fjoerr.Usage("--attempt must be 1 or more")
		case o.ignoreCase && o.grep == "":
			return fjoerr.Usage("--ignore-case needs --grep")
		}
		return nil
	}
	if changed("step") || changed("attempt") || changed("grep") || changed("ignore-case") {
		return fjoerr.Usage("--step, --attempt, --grep and --ignore-case need --job")
	}
	switch {
	case o.clobber && o.skipExisting:
		return fjoerr.Usage("--clobber and --skip-existing cannot be combined")
	case changed("dir") && o.dir == "":
		return fjoerr.Usage("--dir requires a directory")
	}
	return nil
}

func (o logsFlags) printJobLog(ctx context.Context, f *app.Factory, client *api.Client, ref reporef.Ref, stepGiven bool) (err error) {
	options := api.JobLogOptions{Attempt: o.attempt, Contains: o.grep, IgnoreCase: o.ignoreCase}
	if stepGiven {
		options.Step = &o.step
	}
	body, err := client.JobLog(ctx, ref.Owner, ref.Name, o.job, options)
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		return fjoerr.Wrap(fjoerr.KindNotFound, err, "no log for job %d in %s", o.job, ref.FullName()).
			WithHint("the job may not have run yet, or the ID is wrong: see 'fjo run jobs'")
	}
	if err != nil {
		return err
	}
	defer func() { err = fjoerr.JoinCleanup(err, body.Close()) }()
	return streamLog(ctx, f, body)
}

// streamLog copies the log to stdout as it arrives. On a terminal it goes
// through a filter, because anyone who can push a workflow controls the text.
func streamLog(ctx context.Context, f *app.Factory, body io.Reader) (err error) {
	dst := f.IO.Out
	if f.IO.IsStdoutTTY() {
		filter := output.NewLogWriter(f.IO.Out, f.IO.ColorEnabled())
		defer func() { err = fjoerr.JoinCleanup(err, filter.Close()) }()
		dst = filter
	}
	out := cmdutil.NewErrWriter(dst)
	_, err = io.Copy(out, body)
	switch {
	case out.Err() != nil:
		return cmdutil.WriteError(out.Err(), "the log")
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return fjoerr.Wrap(fjoerr.KindUnavailable, err, "read the log")
	}
	return nil
}

func (o logsFlags) saveRunLogs(ctx context.Context, f *app.Factory, client *api.Client, ref reporef.Ref, id int64) (err error) {
	body, err := client.RunLogs(ctx, ref.Owner, ref.Name, id)
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		return fjoerr.Wrap(fjoerr.KindNotFound, err, "no logs for run %d in %s", id, ref.FullName()).
			WithHint("the run may not exist or none of its jobs has run yet")
	}
	if err != nil {
		return err
	}
	defer func() { err = fjoerr.JoinCleanup(err, body.Close()) }()
	existing := cmdutil.ExistingFromFlags(o.clobber, o.skipExisting)
	if o.dir == "" {
		return o.saveArchive(f, body, id, existing)
	}
	written, err := unpackLogArchive(body, o.dir, existing, defaultArchiveLimits)
	if err == nil && f.IO.IsStderrTTY() {
		_, err = fmt.Fprintf(f.IO.ErrOut, "Unpacked %d log files into %s\n", written, output.Sanitize(o.dir))
	}
	return err
}

func (o logsFlags) saveArchive(f *app.Factory, body io.Reader, id int64, existing cmdutil.ExistingFile) error {
	name := logArchiveName(id)
	saved, err := saveLogArchive(body, ".", name, existing, defaultArchiveLimits)
	if err == nil && f.IO.IsStderrTTY() {
		verb := "Saved"
		if !saved {
			verb = "Skipped"
		}
		_, err = fmt.Fprintf(f.IO.ErrOut, "%s %s\n", verb, name)
	}
	return err
}
