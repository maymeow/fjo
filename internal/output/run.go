package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// Run is the normalized schema for run list and view JSON. Field names follow
// gh where Forgejo has the same data. Conclusion is derived from Status
// (BACKLOG B-59); Forgejo does not send one.
type Run struct {
	DatabaseID   int64      `json:"databaseId"`
	Number       int64      `json:"number"`
	DisplayTitle string     `json:"displayTitle"`
	Name         string     `json:"name"`
	Event        string     `json:"event"`
	Status       string     `json:"status"`
	Conclusion   string     `json:"conclusion"`
	HeadSha      string     `json:"headSha"`
	HeadBranch   string     `json:"headBranch"`
	URL          string     `json:"url"`
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	Actor        User       `json:"actor"`
	NeedApproval bool       `json:"needApproval"`
	Jobs         []Job      `json:"jobs"`
}

// RunFields lists the selectable fields for run JSON output.
var RunFields = []string{
	"actor", "conclusion", "createdAt", "databaseId", "displayTitle", "event", "headBranch", "headSha",
	"name", "needApproval", "number", "startedAt", "status", "updatedAt", "url",
}

// RunViewFields adds the jobs of a run, which only run view can fetch.
var RunViewFields = append(append([]string(nil), RunFields...), "jobs")

// NewRun converts a Forgejo workflow run into its stable JSON schema.
func NewRun(r api.ActionRun) Run {
	return Run{
		DatabaseID: r.ID, Number: r.IndexInRepo, DisplayTitle: r.Title, Name: r.WorkflowID,
		Event: r.EventName(), Status: r.Status, Conclusion: api.RunConclusion(r.Status),
		HeadSha: r.CommitSHA, HeadBranch: r.PrettyRef, URL: r.HTMLURL,
		CreatedAt: r.Created, StartedAt: setTime(r.Started), UpdatedAt: r.Updated,
		Actor: User{Login: r.TriggerUser.Login}, NeedApproval: r.NeedApproval,
	}
}

func setTime(t time.Time) *time.Time {
	if t.IsZero() || t.Unix() <= 0 {
		return nil
	}
	return &t
}
