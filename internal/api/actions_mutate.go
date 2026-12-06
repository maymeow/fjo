package api

import (
	"context"
	"strconv"
)

// RerunRun asks Forgejo to run a workflow run again (POST .../rerun, 204).
// Rerunning a run that is still running is rejected by the server with 400.
func (c *Client) RerunRun(ctx context.Context, owner, repo string, runID int64) error {
	return c.JSON(ctx, epRerunRun.Method, epRerunRun.Expand(owner, repo, strconv.FormatInt(runID, 10)), nil, nil)
}

// RerunJob asks Forgejo to run a single job of a workflow run again
// (POST .../jobs/{job_id}/rerun, 204).
func (c *Client) RerunJob(ctx context.Context, owner, repo string, jobID int64) error {
	return c.JSON(ctx, epRerunJob.Method, epRerunJob.Expand(owner, repo, strconv.FormatInt(jobID, 10)), nil, nil)
}

// CancelRun asks Forgejo to cancel a workflow run (POST .../cancel, 204).
// Cancelling a run that has already finished is accepted by the server.
func (c *Client) CancelRun(ctx context.Context, owner, repo string, runID int64) error {
	return c.JSON(ctx, epCancelRun.Method, epCancelRun.Expand(owner, repo, strconv.FormatInt(runID, 10)), nil, nil)
}

// DeleteRun deletes a workflow run with its jobs and logs
// (DELETE .../runs/{run_id}, 204).
func (c *Client) DeleteRun(ctx context.Context, owner, repo string, runID int64) error {
	return c.JSON(ctx, epDeleteRun.Method, epDeleteRun.Expand(owner, repo, strconv.FormatInt(runID, 10)), nil, nil)
}
