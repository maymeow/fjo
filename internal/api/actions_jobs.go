package api

import (
	"context"
	"io"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const jobStepsConcurrency = 6

// ActionRunJobStep is one step of a job. Number 0 is Forgejo's "Set up job"
// entry, the last number is "Complete job"; Number is what the step filter of
// the job log endpoint takes.
type ActionRunJobStep struct {
	Name    string    `json:"name"`
	Number  int64     `json:"number"`
	Status  string    `json:"status"`
	Started time.Time `json:"started"`
	Stopped time.Time `json:"stopped"`
}

// ActionRunJob is one job of a workflow run (Forgejo 17 and later). Steps is
// empty until a runner has picked the job up, and ListRunJobs never fills it
// (see LoadJobSteps).
type ActionRunJob struct {
	ID      int64              `json:"id"`
	RunID   int64              `json:"run_id"`
	TaskID  int64              `json:"task_id"`
	Attempt int64              `json:"attempt"`
	Handle  string             `json:"handle"`
	Name    string             `json:"name"`
	Status  string             `json:"status"`
	Needs   []string           `json:"needs"`
	RunsOn  []string           `json:"runs_on"`
	HTMLURL string             `json:"html_url"`
	Steps   []ActionRunJobStep `json:"steps"`
}

// ListRunJobs returns the jobs of a workflow run.
func (c *Client) ListRunJobs(ctx context.Context, owner, repo string, runID int64) ([]ActionRunJob, error) {
	var jobs []ActionRunJob
	path := epListRunJobs.Expand(owner, repo, strconv.FormatInt(runID, 10))
	if err := c.JSON(ctx, epListRunJobs.Method, path, nil, &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

// GetJob returns one job together with its steps.
func (c *Client) GetJob(ctx context.Context, owner, repo string, jobID int64) (*ActionRunJob, error) {
	var job ActionRunJob
	path := epGetJob.Expand(owner, repo, strconv.FormatInt(jobID, 10))
	if err := c.JSON(ctx, epGetJob.Method, path, nil, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

// LoadJobSteps fills in the steps of jobs from ListRunJobs. The list endpoint
// leaves them out and only GET /actions/jobs/{id} has them, so LoadJobSteps
// fetches up to jobStepsConcurrency jobs in parallel (BACKLOG B-65) and
// cancels remaining requests on the first error.
func (c *Client) LoadJobSteps(ctx context.Context, owner, repo string, jobs []ActionRunJob) error {
	if len(jobs) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		next     atomic.Int64
		errOnce  sync.Once
		firstErr error
		wg       sync.WaitGroup
	)
	workers := min(jobStepsConcurrency, len(jobs))
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if workCtx.Err() != nil {
					return
				}
				i := int(next.Add(1) - 1)
				if i >= len(jobs) {
					return
				}
				job, err := c.GetJob(workCtx, owner, repo, jobs[i].ID)
				if err != nil {
					errOnce.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
				jobs[i].Steps = job.Steps
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

// JobLogOptions narrows a job log. The zero value asks for the whole log of
// the latest attempt.
type JobLogOptions struct {
	// Attempt is the 1-based attempt to read; 0 means the latest.
	Attempt int
	// Step is the step number to read; nil means every step.
	Step *int
	// Contains keeps only the lines that contain this text.
	Contains string
	// IgnoreCase makes Contains case-insensitive.
	IgnoreCase bool
}

func (o JobLogOptions) query() url.Values {
	q := url.Values{}
	if o.Attempt > 0 {
		q.Set("attempt", strconv.Itoa(o.Attempt))
	}
	if o.Step != nil {
		q.Set("step", strconv.Itoa(*o.Step))
	}
	if o.Contains != "" {
		q.Set("q", o.Contains)
		if o.IgnoreCase {
			q.Set("qi", "true")
		}
	}
	return q
}

// JobLog opens the plain-text log of a job. The caller reads it as a stream
// and closes it; it is never held in memory by the client.
func (c *Client) JobLog(ctx context.Context, owner, repo string, jobID int64, options JobLogOptions) (io.ReadCloser, error) {
	path := epJobLogs.Expand(owner, repo, strconv.FormatInt(jobID, 10))
	if query := options.query(); len(query) > 0 {
		path += "?" + query.Encode()
	}
	return c.openStream(ctx, path)
}

// RunLogs opens the ZIP archive that holds the log of every job of a run. The
// caller reads it as a stream and closes it.
func (c *Client) RunLogs(ctx context.Context, owner, repo string, runID int64) (io.ReadCloser, error) {
	return c.openStream(ctx, epRunLogs.Expand(owner, repo, strconv.FormatInt(runID, 10)))
}

func (c *Client) openStream(ctx context.Context, path string) (io.ReadCloser, error) {
	u, err := c.ResolveURL(path)
	if err != nil {
		return nil, err
	}
	resp, err := c.Download(ctx, u.String())
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}
