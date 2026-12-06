package run_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
)

// scripted answers GET .../runs/7 with the given statuses in turn and then
// repeats the last one. It counts the requests it served.
func scripted(t *testing.T, calls *atomic.Int32, statuses ...string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runsPath+"/7" {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		n := int(calls.Add(1)) - 1
		fmt.Fprint(w, runJSON(7, statuses[min(n, len(statuses)-1)]))
	}
}

func TestWatchPrintsEachChangeOfStatusOnce(t *testing.T) {
	var calls atomic.Int32
	got := run(t, scripted(t, &calls, "waiting", "waiting", "running", "running", "success"), false, "watch", "7")
	want := "waiting  Fix the build  (run 7)\nrunning  Fix the build  (run 7)\nsuccess  Fix the build  (run 7)\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Fatalf("%+v", got)
	}
	if calls.Load() != 5 {
		t.Errorf("polled %d times, want 5", calls.Load())
	}
}

func TestWatchEndsOnEveryFinishedStatus(t *testing.T) {
	cases := []struct {
		status     string
		exitStatus bool
		want       fjoerr.ExitCode
	}{
		{"success", true, 0},
		{"failure", false, 0},
		{"failure", true, fjoerr.ExitError},
		{"cancelled", true, fjoerr.ExitError},
		{"skipped", true, fjoerr.ExitError},
		{"cancelled", false, 0},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%v", tc.status, tc.exitStatus), func(t *testing.T) {
			var calls atomic.Int32
			args := []string{"watch", "7"}
			if tc.exitStatus {
				args = append(args, "--exit-status")
			}
			got := run(t, scripted(t, &calls, "running", tc.status), false, args...)
			if got.code != tc.want || !strings.HasSuffix(got.stdout, tc.status+"  Fix the build  (run 7)\n") {
				t.Fatalf("%+v", got)
			}
			if calls.Load() != 2 {
				t.Errorf("polled %d times, want 2", calls.Load())
			}
		})
	}
}

func TestWatchKeepsPollingABlockedRun(t *testing.T) {
	var calls atomic.Int32
	got := run(t, scripted(t, &calls, "blocked", "blocked", "waiting", "running", "success"), false, "watch", "7", "--exit-status")
	if got.code != 0 || calls.Load() != 5 || !strings.HasPrefix(got.stdout, "blocked  ") {
		t.Fatalf("%+v after %d polls", got, calls.Load())
	}
}

func TestWatchKeepsPollingAnUnknownStatus(t *testing.T) {
	var calls atomic.Int32
	got := run(t, scripted(t, &calls, "exploded", "success"), false, "watch", "7")
	if got.code != 0 || calls.Load() != 2 || !strings.Contains(got.stdout, "exploded  Fix the build") {
		t.Fatalf("%+v", got)
	}
}

func TestWatchStopsAtOnceForARunThatNeedsApproval(t *testing.T) {
	var calls atomic.Int32
	handler := func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, strings.Replace(runJSON(7, "waiting"), `"need_approval":false`, `"need_approval":true`, 1))
	}
	got := run(t, handler, false, "watch", "7")
	if got.code != fjoerr.ExitError || calls.Load() != 1 {
		t.Fatalf("%+v after %d polls", got, calls.Load())
	}
	if !strings.Contains(got.stderr, "waiting for approval") || !strings.Contains(got.stderr, runURL) {
		t.Errorf("the explanation is missing: %q", got.stderr)
	}
}

func TestWatchTimeoutExitsWithTheTimeoutCode(t *testing.T) {
	var calls atomic.Int32
	untilDeadline := func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return ctx.Err()
	}
	got := runWithWait(t.Context(), t, scripted(t, &calls, "waiting"), false, "", untilDeadline, "watch", "7", "--timeout", "100ms")
	if got.code != fjoerr.ExitTimeout || !strings.Contains(got.stderr, "run 7 is still waiting") {
		t.Fatalf("%+v", got)
	}
	if calls.Load() != 1 {
		t.Errorf("polled %d times, want 1", calls.Load())
	}
}

func TestWatchTimeoutBeforeTheFirstStatusNamesTheRequestedRun(t *testing.T) {
	untilDeadline := func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return ctx.Err()
	}
	handler := func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}
	got := runWithWait(t.Context(), t, handler, false, "", untilDeadline, "watch", "7", "--timeout", "100ms")
	if got.code != fjoerr.ExitTimeout || !strings.Contains(got.stderr, "no status of run 7 before the timeout") {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(got.stderr, "run 0") {
		t.Errorf("stderr names a run that was never requested: %q", got.stderr)
	}
}

func TestWatchInterruptExitsWith130(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls atomic.Int32
	handler := func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 3 {
			cancel()
		}
		fmt.Fprint(w, runJSON(7, "running"))
	}
	got := runContext(ctx, t, handler, false, "", "watch", "7")
	if got.code != fjoerr.ExitInterrupted || calls.Load() != 3 {
		t.Fatalf("%+v after %d polls", got, calls.Load())
	}
}

func TestWatchSurvivesTransientServerErrors(t *testing.T) {
	var calls atomic.Int32
	handler := func(w http.ResponseWriter, _ *http.Request) {
		if n := calls.Add(1); n == 2 || n == 3 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, runJSON(7, map[bool]string{false: "running", true: "success"}[calls.Load() >= 4]))
	}
	got := run(t, handler, false, "watch", "7")
	if got.code != 0 || !strings.HasSuffix(got.stdout, "success  Fix the build  (run 7)\n") {
		t.Fatalf("%+v", got)
	}
}

func TestWatchGivesUpAfterRepeatedServerErrors(t *testing.T) {
	var calls atomic.Int32
	handler := func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "boom", http.StatusInternalServerError)
	}
	got := run(t, handler, false, "watch", "7")
	if got.code != fjoerr.ExitUnavailable || calls.Load() != 5 {
		t.Fatalf("%+v after %d polls", got, calls.Load())
	}
}

func TestWatchFailsAtOnceOnClientErrors(t *testing.T) {
	for status, want := range map[int]fjoerr.ExitCode{
		http.StatusUnauthorized: fjoerr.ExitAuth,
		http.StatusForbidden:    fjoerr.ExitForbidden,
		http.StatusNotFound:     fjoerr.ExitNotFound,
	} {
		var calls atomic.Int32
		handler := func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			http.Error(w, `{"message":"no"}`, status)
		}
		got := run(t, handler, false, "watch", "7")
		if got.code != want || calls.Load() != 1 {
			t.Errorf("status %d: %+v after %d polls, want exit %d", status, got, calls.Load(), want)
		}
	}
}

func TestWatchRedrawsOneLineOnATerminal(t *testing.T) {
	var calls atomic.Int32
	got := run(t, scripted(t, &calls, "running", "running", "success"), true, "watch", "7")
	if got.code != 0 || strings.Count(got.stdout, "\r\x1b[2K") != 3 || strings.Count(got.stdout, "\n") != 1 || !strings.HasSuffix(got.stdout, "\n") {
		t.Fatalf("%q", got.stdout)
	}
	if !strings.Contains(got.stdout, "success  Fix the build  (run 7)") {
		t.Errorf("final status missing: %q", got.stdout)
	}
}

func TestWatchRejectsBadFlags(t *testing.T) {
	for _, args := range [][]string{{"watch", "7", "--interval", "500ms"}, {"watch", "7", "--timeout", "-1s"}, {"watch"}, {"watch", "abc"}} {
		got := run(t, func(http.ResponseWriter, *http.Request) {}, false, args...)
		if got.code != fjoerr.ExitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}
