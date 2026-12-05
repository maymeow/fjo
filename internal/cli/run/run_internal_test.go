package run

import (
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
)

func TestFormatElapsed(t *testing.T) {
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	now := start.Add(2 * time.Hour)
	cases := []struct {
		name string
		run  api.ActionRun
		want string
	}{
		{"not started", api.ActionRun{Status: api.RunStatusWaiting}, ""},
		{"epoch start", api.ActionRun{Status: api.RunStatusWaiting, Started: time.Unix(0, 0)}, ""},
		{"running counts to now", api.ActionRun{Status: api.RunStatusRunning, Started: start}, "2h0m0s"},
		{"finished uses stop time", api.ActionRun{Status: api.RunStatusSuccess, Started: start, Stopped: start.Add(65 * time.Second)}, "1m5s"},
		{"seconds", api.ActionRun{Status: api.RunStatusFailure, Started: start, Stopped: start.Add(9 * time.Second)}, "9s"},
		{"stop before start", api.ActionRun{Status: api.RunStatusFailure, Started: start, Stopped: start.Add(-time.Minute)}, "0s"},
	}
	for _, tc := range cases {
		if got := formatElapsed(tc.run, now); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBranchRef(t *testing.T) {
	for in, want := range map[string]string{"": "", "main": "refs/heads/main", "refs/tags/v1": "refs/tags/v1", "feature/x": "refs/heads/feature/x"} {
		if got := branchRef(in); got != want {
			t.Errorf("branchRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusLabel(t *testing.T) {
	for in, want := range map[string]string{"success": "success", "running": "running", "blocked": "blocked", "": "unknown", "exploded": "exploded"} {
		if got := statusLabel(in); got != want {
			t.Errorf("statusLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
