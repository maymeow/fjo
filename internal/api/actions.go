package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strconv"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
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

// EventName is the event that started the run. Forgejo leaves `event` empty
// for a dispatched workflow and reports it only in `trigger_event`.
func (r ActionRun) EventName() string {
	if r.Event != "" {
		return r.Event
	}
	return r.TriggerEvent
}

// ListRunsOptions filters GET /actions/runs. Empty fields are not sent.
type ListRunsOptions struct {
	Events     []string
	Statuses   []string
	Ref        string
	HeadSHA    string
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
	if o.WorkflowID != "" {
		q.Set("workflow_id", o.WorkflowID)
	}
	return q
}

// runsPageSize is the page size requested from GET /actions/runs; Forgejo
// may lower it to its MAX_RESPONSE_ITEMS.
const runsPageSize = 50

type runListPage struct {
	TotalCount   int64       `json:"total_count"`
	WorkflowRuns []ActionRun `json:"workflow_runs"`
}

// ListRuns returns up to limit workflow runs (all when limit <= 0), newest
// first as the server orders them. Forgejo sends no Link header for this
// endpoint, so pages are requested by number until the limit, the reported
// total or an empty page ends the listing; a missing total is not trusted.
func (c *Client) ListRuns(ctx context.Context, owner, repo string, options ListRunsOptions, limit int) ([]ActionRun, error) {
	size := runsPageSize
	if limit > 0 && limit < size {
		size = limit
	}
	path := epListRuns.Expand(owner, repo)
	var runs []ActionRun
	seen := map[int64]bool{}
	for page := 1; page <= DefaultMaxPages; page++ {
		query := options.query()
		query.Set("limit", strconv.Itoa(size))
		query.Set("page", strconv.Itoa(page))
		var body runListPage
		if err := c.JSON(ctx, epListRuns.Method, path+"?"+query.Encode(), nil, &body); err != nil {
			return nil, err
		}
		added := 0
		for _, run := range body.WorkflowRuns {
			if seen[run.ID] {
				continue // a run created mid-listing shifts later pages by one
			}
			seen[run.ID] = true
			runs = append(runs, run)
			added++
		}
		if added == 0 && len(body.WorkflowRuns) > 0 {
			return nil, fjoerr.New(fjoerr.KindGeneral, "server returned run %d twice while listing %s/%s runs", body.WorkflowRuns[0].ID, owner, repo)
		}
		switch {
		case limit > 0 && len(runs) >= limit:
			return runs[:limit], nil
		case len(body.WorkflowRuns) == 0, body.TotalCount > 0 && int64(len(runs)) >= body.TotalCount:
			return runs, nil
		}
	}
	return runs, nil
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

// DispatchedRun is the run Forgejo reports when it honours return_run_info.
type DispatchedRun struct {
	ID        int64    `json:"id"`
	RunNumber int64    `json:"run_number"`
	Jobs      []string `json:"jobs"`
}

type dispatchBody struct {
	Ref           string            `json:"ref"`
	Inputs        map[string]string `json:"inputs,omitempty"`
	ReturnRunInfo bool              `json:"return_run_info"`
}

// DispatchWorkflow triggers the workflow file on ref. It asks for the new run
// and returns it, or nil when the server answers 204 without run info.
func (c *Client) DispatchWorkflow(ctx context.Context, owner, repo, workflow, ref string, inputs map[string]string) (_ *DispatchedRun, err error) {
	payload, err := json.Marshal(dispatchBody{Ref: ref, Inputs: inputs, ReturnRunInfo: true})
	if err != nil {
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, err, "encode workflow dispatch request")
	}
	req, err := c.NewRequest(ctx, epDispatchRun.Method, epDispatchRun.Expand(owner, repo, workflow), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, resp.Body.Close()) }()
	var run DispatchedRun
	switch decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&run); {
	case errors.Is(decodeErr, io.EOF):
		return nil, nil
	case decodeErr != nil:
		return nil, fjoerr.Wrap(fjoerr.KindGeneral, decodeErr, "invalid response from %s %s", req.Method, SanitizeURL(req.URL))
	case run.ID < 1:
		return nil, nil
	}
	return &run, nil
}
