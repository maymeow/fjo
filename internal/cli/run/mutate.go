package run

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/reporef"
)

func newRerunCmd(f *app.Factory) *cobra.Command {
	var repo string
	var job int64
	cmd := &cobra.Command{Use: "rerun [<run-id>]", Short: "Rerun a workflow run or one job of it (Forgejo 17)", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	cmd.Flags().Int64Var(&job, "job", 0, "Rerun only this job ID instead of the whole run")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("job") {
			if job < 1 {
				return fjoerr.Usage("invalid job ID %d", job)
			}
			if len(args) > 0 {
				return fjoerr.Usage("give either a run ID or --job, not both")
			}
		}
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run rerun", func(c api.Capabilities) api.Support { return c.ActionsRerun }); err != nil {
			return err
		}
		if job > 0 {
			if err := client.RerunJob(ctx, ref.Owner, ref.Name, job); err != nil {
				return rerunError(err, "job", job, ref)
			}
			cmdutil.ReportAction(f, "Rerun requested for job", fmt.Sprintf("%d in %s", job, ref.FullName()))
			return nil
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		if err := client.RerunRun(ctx, ref.Owner, ref.Name, id); err != nil {
			return rerunError(err, "run", id, ref)
		}
		cmdutil.ReportAction(f, "Rerun requested for run", fmt.Sprintf("%d in %s", id, ref.FullName()))
		return nil
	}
	return cmd
}

func newCancelCmd(f *app.Factory) *cobra.Command {
	var repo string
	var yes bool
	cmd := &cobra.Command{Use: "cancel [<run-id>]", Short: "Cancel a workflow run (Forgejo 17)", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm cancellation without prompting")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run cancel", func(c api.Capabilities) api.Support { return c.ActionsCancel }); err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		if err := cmdutil.ConfirmAction(f, yes, "Cancel run", fmt.Sprintf("%d in %s", id, ref.FullName())); err != nil {
			return err
		}
		if err := client.CancelRun(ctx, ref.Owner, ref.Name, id); err != nil {
			return mutationError(err, "run", id, ref)
		}
		cmdutil.ReportAction(f, "Cancelled run", fmt.Sprintf("%d in %s", id, ref.FullName()))
		return nil
	}
	return cmd
}

func newDeleteCmd(f *app.Factory) *cobra.Command {
	var repo string
	var yes bool
	cmd := &cobra.Command{Use: "delete [<run-id>]", Short: "Delete a workflow run with its jobs and logs (Forgejo 17)", Args: cobra.MaximumNArgs(1)}
	cmdutil.AddRepoFlag(cmd, &repo)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm deletion without prompting")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		client, ref, err := cmdutil.ResolveClient(ctx, f, repo)
		if err != nil {
			return err
		}
		if err := requireSupport(ctx, client, "run delete", func(c api.Capabilities) api.Support { return c.ActionsDelete }); err != nil {
			return err
		}
		id, err := runIDFromArgs(ctx, f, client, ref, args)
		if err != nil {
			return err
		}
		if err := cmdutil.ConfirmAction(f, yes, "Delete run", fmt.Sprintf("%d in %s", id, ref.FullName())); err != nil {
			return err
		}
		if err := client.DeleteRun(ctx, ref.Owner, ref.Name, id); err != nil {
			return mutationError(err, "run", id, ref)
		}
		cmdutil.ReportAction(f, "Deleted run", fmt.Sprintf("%d from %s", id, ref.FullName()))
		return nil
	}
	return cmd
}

// mutationError maps the answers of a run mutation to fjo's error model: a
// bad ID on Forgejo 17 is "not found" (exit 12, B-9).
func mutationError(err error, what string, id int64, ref reporef.Ref) error {
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		return fjoerr.Wrap(fjoerr.KindNotFound, err, "%s %d not found in %s", what, id, ref.FullName())
	}
	return err
}

// rerunError additionally maps HTTP 400 responses to a conflict (exit 13),
// adding the "still running" hint only when the server message reports it.
func rerunError(err error, what string, id int64, ref reporef.Ref) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest {
		if strings.Contains(strings.ToLower(apiErr.Message), "still running") {
			return fjoerr.Wrap(fjoerr.KindConflict, err, "%s %d in %s cannot be rerun", what, id, ref.FullName()).
				WithHint(fmt.Sprintf("a %s that is still running cannot be rerun; cancel it first or wait for it to finish", what))
		}
		if msg := cmdutil.OneLine(apiErr.Message); msg != "" {
			return fjoerr.Wrap(fjoerr.KindConflict, err, "%s %d in %s cannot be rerun: %s", what, id, ref.FullName(), msg)
		}
		return fjoerr.Wrap(fjoerr.KindConflict, err, "%s %d in %s cannot be rerun", what, id, ref.FullName())
	}
	return mutationError(err, what, id, ref)
}
