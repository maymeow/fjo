package run_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

// mutateRoutes answers the rerun, cancel and delete endpoints of run 7 and
// job 71; anything else is a test failure.
func mutateRoutes(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == runsPath+"/7/rerun":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == apiPath+"/jobs/71/rerun":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == runsPath+"/7/cancel":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == runsPath+"/7":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == runsPath+"/8/rerun":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"workflow is still running"}`)
		case r.Method == http.MethodPost && r.URL.Path == runsPath+"/10/rerun":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"workflow is disabled"}`)
		case r.Method == http.MethodPost && r.URL.Path == runsPath+"/404/rerun",
			r.Method == http.MethodPost && r.URL.Path == runsPath+"/404/cancel",
			r.Method == http.MethodDelete && r.URL.Path == runsPath+"/404",
			r.Method == http.MethodPost && r.URL.Path == apiPath+"/jobs/404/rerun":
			http.NotFound(w, r)
		case r.Method == http.MethodDelete && r.URL.Path == runsPath+"/9":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"access denied"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestRerunWholeRun(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "7")
	if got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Fatalf("non-TTY should stay quiet: %+v", got)
	}
	got = run(t, forgejo17(t, mutateRoutes(t)), true, "rerun", "7")
	if got.code != 0 || !strings.Contains(got.stderr, "✓ Rerun requested for run 7 in org/project") {
		t.Fatalf("%+v", got)
	}
}

func TestRerunSingleJob(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "--job", "71")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("non-TTY should stay quiet: %+v", got)
	}
	got = run(t, forgejo17(t, mutateRoutes(t)), true, "rerun", "--job", "71")
	if got.code != 0 || !strings.Contains(got.stderr, "✓ Rerun requested for job 71 in org/project") {
		t.Fatalf("%+v", got)
	}
}

func TestRerunOfARunningRunIsAConflict(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "8")
	if got.code != fjoerr.ExitConflict {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{"run 8 in org/project cannot be rerun", "still running"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, got.stderr)
		}
	}
}

func TestRerunOther400ShowsServerMessageWithoutStillRunningHint(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "10")
	if got.code != fjoerr.ExitConflict {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(got.stderr, "workflow is disabled") {
		t.Errorf("stderr lost server message: %q", got.stderr)
	}
	if strings.Contains(got.stderr, "still running") {
		t.Errorf("stderr wrongly claimed still running: %q", got.stderr)
	}
}

func TestRerunOfAnUnknownRunOrJobIsNotFound(t *testing.T) {
	if got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "404"); got.code != fjoerr.ExitNotFound ||
		!strings.Contains(got.stderr, "run 404 not found in org/project") {
		t.Errorf("rerun: %+v", got)
	}
	if got := run(t, forgejo17(t, mutateRoutes(t)), false, "rerun", "--job", "404"); got.code != fjoerr.ExitNotFound ||
		!strings.Contains(got.stderr, "job 404 not found in org/project") {
		t.Errorf("rerun --job: %+v", got)
	}
}

func TestCancelRun(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "cancel", "7", "--yes")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("non-TTY should stay quiet: %+v", got)
	}
	got = run(t, forgejo17(t, mutateRoutes(t)), true, "cancel", "7", "--yes")
	if got.code != 0 || !strings.Contains(got.stderr, "✓ Cancelled run 7 in org/project") {
		t.Fatalf("%+v", got)
	}
	if got := run(t, forgejo17(t, mutateRoutes(t)), false, "cancel", "404", "--yes"); got.code != fjoerr.ExitNotFound ||
		!strings.Contains(got.stderr, "run 404 not found in org/project") {
		t.Errorf("cancel of a missing run: %+v", got)
	}
}

func TestDeleteRun(t *testing.T) {
	got := run(t, forgejo17(t, mutateRoutes(t)), false, "delete", "7", "--yes")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("non-TTY should stay quiet: %+v", got)
	}
	got = run(t, forgejo17(t, mutateRoutes(t)), true, "delete", "7", "--yes")
	if got.code != 0 || !strings.Contains(got.stderr, "✓ Deleted run 7 from org/project") {
		t.Fatalf("%+v", got)
	}
	if got := run(t, forgejo17(t, mutateRoutes(t)), false, "delete", "404", "-y"); got.code != fjoerr.ExitNotFound {
		t.Errorf("delete of a missing run: %+v", got)
	}
	if got := run(t, forgejo17(t, mutateRoutes(t)), false, "delete", "9", "--yes"); got.code != fjoerr.ExitForbidden {
		t.Errorf("a forbidden delete: %+v", got)
	}
}

// Without a terminal the confirming commands refuse to run without --yes.
func TestMutationsNeedYesWithoutATerminal(t *testing.T) {
	for _, args := range [][]string{{"cancel", "7"}, {"delete", "7"}} {
		if got := run(t, forgejo17(t, noRequests(t)), false, args...); got.code != fjoerr.ExitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

// A declined confirmation cancels the command before any request is sent.
func TestDeclinedConfirmationSendsNoRequest(t *testing.T) {
	for _, args := range [][]string{{"cancel", "7"}, {"delete", "7"}} {
		got := runWithInput(t, forgejo17(t, noRequests(t)), true, "n\n", args...)
		if got.code != fjoerr.ExitCancel {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestAcceptedConfirmationSendsTheRequest(t *testing.T) {
	for _, args := range [][]string{{"cancel", "7"}, {"delete", "7"}} {
		got := runWithInput(t, forgejo17(t, mutateRoutes(t)), true, "y\n", args...)
		if got.code != 0 {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

// B-9: a missing endpoint on Forgejo 15 is "unsupported" (15), decided from
// the server and without sending the request.
func TestMutationsOnForgejo15AreUnsupported(t *testing.T) {
	cases := []struct {
		name        string
		wantVersion string
		handler     http.HandlerFunc
	}{
		{"version table", "15.0.11", forgejo(t, "15.0.11+gitea-1.22.0", "", noRequests(t))},
		{"swagger", "16.0.0", forgejo(t, "16.0.0+gitea-1.22.0", "forgejo-v15.0.11.json", noRequests(t))},
	}
	for _, tc := range cases {
		for _, args := range [][]string{{"rerun", "7"}, {"cancel", "7", "--yes"}, {"delete", "7", "--yes"}} {
			got := run(t, tc.handler, false, args...)
			if got.code != fjoerr.ExitUnsupported {
				t.Errorf("%s %v: %+v", tc.name, args, got)
				continue
			}
			for _, want := range []string{"needs Forgejo 17", tc.wantVersion, "run list, run view, run watch"} {
				if !strings.Contains(got.stderr, want) {
					t.Errorf("%s %v: stderr lacks %q: %q", tc.name, args, want, got.stderr)
				}
			}
		}
	}
}

func TestMutationsOnAnUnclassifiedServerTryTheRequest(t *testing.T) {
	got := run(t, forgejo(t, "16.1.0", "", mutateRoutes(t)), false, "rerun", "7")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRerunNeedsARunIDOutsideATerminal(t *testing.T) {
	if got := run(t, forgejo17(t, noRequests(t)), false, "rerun"); got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func TestRerunRejectsAnInvalidJobID(t *testing.T) {
	if got := run(t, forgejo17(t, noRequests(t)), false, "rerun", "--job", "0"); got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func TestRerunRejectsRunIDWithJob(t *testing.T) {
	got := run(t, forgejo17(t, noRequests(t)), false, "rerun", "7", "--job", "71")
	if got.code != fjoerr.ExitUsage || !strings.Contains(got.stderr, "not both") {
		t.Fatalf("%+v", got)
	}
}
