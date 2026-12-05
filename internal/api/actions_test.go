package api

import (
	"io"
	"net/http"
	"net/http/httptest"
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
		HeadSHA: "abc", WorkflowID: "ci.yml",
	}.query()
	want := "event=push&event=schedule&head_sha=abc&ref=refs%2Fheads%2Fmain&status=failure&workflow_id=ci.yml"
	if got := q.Encode(); got != want {
		t.Errorf("query = %s, want %s", got, want)
	}
	if got := (ListRunsOptions{}).query().Encode(); got != "" {
		t.Errorf("empty options query = %q", got)
	}
}

func TestDispatchWorkflow(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		reply   string
		wantRun int64
	}{
		{"run info", http.StatusCreated, `{"id":42,"run_number":3,"jobs":["build"]}`, 42},
		{"no content", http.StatusNoContent, ``, 0},
		{"created without run", http.StatusCreated, `{}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var path, body string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				path, body = r.URL.EscapedPath(), string(b)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.reply)
			}))
			t.Cleanup(srv.Close)
			c, err := New(Options{BaseURL: srv.URL + "/api/v1", MaxRetries: -1})
			if err != nil {
				t.Fatal(err)
			}
			run, err := c.DispatchWorkflow(t.Context(), "org", "project", "dir/ci.yml", "main", map[string]string{"env": "dev"})
			if err != nil {
				t.Fatal(err)
			}
			if path != "/api/v1/repos/org/project/actions/workflows/dir%2Fci.yml/dispatches" {
				t.Errorf("path %q", path)
			}
			if body != `{"ref":"main","inputs":{"env":"dev"},"return_run_info":true}` {
				t.Errorf("body %q", body)
			}
			if (run == nil) != (tc.wantRun == 0) || (run != nil && run.ID != tc.wantRun) {
				t.Errorf("run %+v, want ID %d", run, tc.wantRun)
			}
		})
	}
}

func TestDispatchWorkflowRejectsABrokenReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":`)
	}))
	t.Cleanup(srv.Close)
	c, err := New(Options{BaseURL: srv.URL + "/api/v1", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DispatchWorkflow(t.Context(), "org", "project", "ci.yml", "main", nil); err == nil {
		t.Fatal("a truncated reply must be an error")
	}
}

func TestRunEventNameFallsBackToTheTriggerEvent(t *testing.T) {
	cases := []struct {
		run  ActionRun
		want string
	}{
		{ActionRun{Event: "push", TriggerEvent: "push"}, "push"},
		{ActionRun{TriggerEvent: "workflow_dispatch"}, "workflow_dispatch"},
		{ActionRun{Event: "pull_request", TriggerEvent: "pull_request_target"}, "pull_request"},
		{ActionRun{}, ""},
	}
	for _, tc := range cases {
		if got := tc.run.EventName(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.run, got, tc.want)
		}
	}
}
