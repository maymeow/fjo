package api

import (
	"slices"
	"testing"
)

func TestRunStatusModel(t *testing.T) {
	cases := map[string]struct {
		finished   bool
		conclusion string
	}{
		RunStatusSuccess:   {true, "success"},
		RunStatusFailure:   {true, "failure"},
		RunStatusCancelled: {true, "cancelled"},
		RunStatusSkipped:   {true, "skipped"},
		RunStatusWaiting:   {false, ""},
		RunStatusRunning:   {false, ""},
		RunStatusBlocked:   {false, ""},
		RunStatusUnknown:   {false, ""},
		"something-new":    {false, ""},
		"":                 {false, ""},
	}
	for status, want := range cases {
		if got := RunFinished(status); got != want.finished {
			t.Errorf("RunFinished(%q) = %v, want %v", status, got, want.finished)
		}
		if got := RunConclusion(status); got != want.conclusion {
			t.Errorf("RunConclusion(%q) = %q, want %q", status, got, want.conclusion)
		}
	}
}

func TestRunStatusesMatchPinnedEnum(t *testing.T) {
	want := []string{"unknown", "waiting", "running", "success", "failure", "cancelled", "skipped", "blocked"}
	if !slices.Equal(RunStatuses, want) {
		t.Errorf("RunStatuses = %v, want %v", RunStatuses, want)
	}
}

func TestListRunsOptionsQuery(t *testing.T) {
	q := ListRunsOptions{
		Events: []string{"push", "schedule"}, Statuses: []string{"failure"}, Ref: "refs/heads/main",
		HeadSHA: "abc", RunNumber: 4, WorkflowID: "ci.yml",
	}.query()
	want := "event=push&event=schedule&head_sha=abc&ref=refs%2Fheads%2Fmain&run_number=4&status=failure&workflow_id=ci.yml"
	if got := q.Encode(); got != want {
		t.Errorf("query = %s, want %s", got, want)
	}
	if got := (ListRunsOptions{}).query().Encode(); got != "" {
		t.Errorf("empty options query = %q", got)
	}
}
