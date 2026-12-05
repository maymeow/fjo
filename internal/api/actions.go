package api

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strconv"
	"time"
)

// Run statuses reported by Forgejo (the status enum of GET /actions/runs).
const (
	RunStatusUnknown   = "unknown"
	RunStatusWaiting   = "waiting"
	RunStatusRunning   = "running"
	RunStatusSuccess   = "success"
	RunStatusFailure   = "failure"
	RunStatusCancelled = "cancelled"
	RunStatusSkipped   = "skipped"
	RunStatusBlocked   = "blocked"
)

// RunStatuses lists every status Forgejo documents for a workflow run.
var RunStatuses = []string{
	RunStatusUnknown, RunStatusWaiting, RunStatusRunning, RunStatusSuccess,
	RunStatusFailure, RunStatusCancelled, RunStatusSkipped, RunStatusBlocked,
}

// RunFinished reports whether a run with this status will not change any
// more. Statuses fjo does not know are not finished.
func RunFinished(status string) bool {
	switch status {
	case RunStatusSuccess, RunStatusFailure, RunStatusCancelled, RunStatusSkipped:
		return true
	}
	return false
}

// RunConclusion derives the gh-style conclusion from a Forgejo run status
// (BACKLOG B-59). It is empty while the run is not finished.
func RunConclusion(status string) string {
	if RunFinished(status) {
		return status
	}
	return ""
}

// ActionRun is a Forgejo Actions workflow run.
type ActionRun struct {
	ID                int64         `json:"id"`
	IndexInRepo       int64         `json:"index_in_repo"`
	Title             string        `json:"title"`
	WorkflowID        string        `json:"workflow_id"`
	Event             string        `json:"event"`
	TriggerEvent      string        `json:"trigger_event"`
	Status            string        `json:"status"`
	PrettyRef         string        `json:"prettyref"`
	CommitSHA         string        `json:"commit_sha"`
	HTMLURL           string        `json:"html_url"`
	NeedApproval      bool          `json:"need_approval"`
	IsForkPullRequest bool          `json:"is_fork_pull_request"`
	Created           time.Time     `json:"created"`
	Started           time.Time     `json:"started"`
	Stopped           time.Time     `json:"stopped"`
	Updated           time.Time     `json:"updated"`
	Duration          time.Duration `json:"duration"`
	TriggerUser       User          `json:"trigger_user"`
}

// ListRunsOptions filters GET /actions/runs. Empty fields are not sent.
type ListRunsOptions struct {
	Events     []string
	Statuses   []string
	Ref        string
	HeadSHA    string
	RunNumber  int64
	WorkflowID string
}

func (o ListRunsOptions) query() url.Values {
	q := url.Values{}
	for _, event := range o.Events {
		q.Add("event", event)
	}
	for _, status := range o.Statuses {
		q.Add("status", status)
	}
	if o.Ref != "" {
		q.Set("ref", o.Ref)
	}
	if o.HeadSHA != "" {
		q.Set("head_sha", o.HeadSHA)
	}
	if o.RunNumber > 0 {
		q.Set("run_number", strconv.FormatInt(o.RunNumber, 10))
	}
	if o.WorkflowID != "" {
		q.Set("workflow_id", o.WorkflowID)
	}
	return q
}

// ListRuns returns up to limit workflow runs (all when limit <= 0), newest
// first as the server orders them.
func (c *Client) ListRuns(ctx context.Context, owner, repo string, options ListRunsOptions, limit int) ([]ActionRun, error) {
	return listPages(ctx, c, epListRuns.Expand(owner, repo), options.query(), limit, nil, decodeRunList)
}

func decodeRunList(r io.Reader) ([]ActionRun, error) {
	var page struct {
		WorkflowRuns []ActionRun `json:"workflow_runs"`
	}
	err := json.NewDecoder(r).Decode(&page)
	return page.WorkflowRuns, err
}

// GetRun returns one workflow run by its ID.
func (c *Client) GetRun(ctx context.Context, owner, repo string, runID int64) (*ActionRun, error) {
	var run ActionRun
	path := epGetRun.Expand(owner, repo, strconv.FormatInt(runID, 10))
	if err := c.JSON(ctx, epGetRun.Method, path, nil, &run); err != nil {
		return nil, err
	}
	return &run, nil
}
