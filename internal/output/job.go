package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// Step is the normalized schema of one job step. Conclusion is derived from
// Status like it is for runs (BACKLOG B-59).
type Step struct {
	Number      int64      `json:"number"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt"`
}

// Job is the normalized schema of a workflow job for run jobs and
// run view --json jobs. Names follow gh where Forgejo has the same data.
type Job struct {
	DatabaseID int64    `json:"databaseId"`
	RunID      int64    `json:"runId"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	Conclusion string   `json:"conclusion"`
	Attempt    int64    `json:"attempt"`
	Needs      []string `json:"needs"`
	RunsOn     []string `json:"runsOn"`
	URL        string   `json:"url"`
	Steps      []Step   `json:"steps"`
}

// JobFields lists the selectable fields for job JSON output.
var JobFields = []string{
	"attempt", "conclusion", "databaseId", "name", "needs", "runId", "runsOn", "status", "steps", "url",
}

// NewJob converts a Forgejo job into its stable JSON schema. Lists are never
// null so consumers can iterate them without a check.
func NewJob(j api.ActionRunJob) Job {
	steps := make([]Step, 0, len(j.Steps))
	for _, s := range j.Steps {
		steps = append(steps, Step{
			Number: s.Number, Name: s.Name, Status: s.Status, Conclusion: api.RunConclusion(s.Status),
			StartedAt: setTime(s.Started), CompletedAt: setTime(s.Stopped),
		})
	}
	return Job{
		DatabaseID: j.ID, RunID: j.RunID, Name: j.Name, Status: j.Status, Conclusion: api.RunConclusion(j.Status),
		Attempt: j.Attempt, Needs: nonNil(j.Needs), RunsOn: nonNil(j.RunsOn), URL: j.HTMLURL, Steps: steps,
	}
}

// NewJobs converts every job of a run.
func NewJobs(jobs []api.ActionRunJob) []Job {
	out := make([]Job, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, NewJob(j))
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
