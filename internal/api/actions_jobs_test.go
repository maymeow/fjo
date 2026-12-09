package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func jobsClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(Options{BaseURL: srv.URL + "/api/v1", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestListRunJobsAndGetJob(t *testing.T) {
	var paths []string
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		if strings.HasSuffix(r.URL.Path, "/jobs") {
			_, _ = io.WriteString(w, `[{"id":7,"run_id":3,"name":"build","status":"running","attempt":2,"needs":["lint"],"runs_on":["docker"]}]`)
			return
		}
		_, _ = io.WriteString(w, `{"id":7,"name":"build","status":"success","steps":[{"name":"Set up job","number":0,"status":"success"},{"name":"Complete job","number":1,"status":"success"}]}`)
	})
	jobs, err := c.ListRunJobs(t.Context(), "org", "project", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].ID != 7 || jobs[0].Attempt != 2 || jobs[0].Needs[0] != "lint" || jobs[0].RunsOn[0] != "docker" {
		t.Errorf("jobs = %+v", jobs)
	}
	job, err := c.GetJob(t.Context(), "org", "project", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(job.Steps) != 2 || job.Steps[1].Number != 1 {
		t.Errorf("job = %+v", job)
	}
	want := []string{"/api/v1/repos/org/project/actions/runs/3/jobs", "/api/v1/repos/org/project/actions/jobs/7"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestJobLogOptionsQuery(t *testing.T) {
	step := 0
	cases := []struct {
		name    string
		options JobLogOptions
		want    string
	}{
		{"none", JobLogOptions{}, ""},
		{"attempt", JobLogOptions{Attempt: 2}, "attempt=2"},
		{"step zero is sent", JobLogOptions{Step: &step}, "step=0"},
		{"filter", JobLogOptions{Contains: "error: x"}, "q=error%3A+x"},
		{"case-insensitive filter", JobLogOptions{Contains: "Err", IgnoreCase: true}, "q=Err&qi=true"},
		{"ignore case without a filter is dropped", JobLogOptions{IgnoreCase: true}, ""},
	}
	for _, tc := range cases {
		if got := tc.options.query().Encode(); got != tc.want {
			t.Errorf("%s: query = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestJobLogStreamsPlainText(t *testing.T) {
	var uri, accept string
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		uri, accept = r.URL.RequestURI(), r.Header.Get("Accept")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "line one\nline two\n")
	})
	step := 3
	body, err := c.JobLog(t.Context(), "org", "project", 9, JobLogOptions{Step: &step, Attempt: 2})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}
	if string(data) != "line one\nline two\n" {
		t.Errorf("log = %q", data)
	}
	if uri != "/api/v1/repos/org/project/actions/jobs/9/logs?attempt=2&step=3" {
		t.Errorf("request URI %q", uri)
	}
	if strings.Contains(accept, "json") {
		t.Errorf("Accept = %q, a log is not JSON", accept)
	}
}

func TestJobLogMapsAnUnexecutedJobToNotFound(t *testing.T) {
	c := jobsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"job has not been executed yet"}`)
	})
	_, err := c.JobLog(t.Context(), "org", "project", 9, JobLogOptions{})
	if fjoerr.KindOf(err) != fjoerr.KindNotFound {
		t.Fatalf("kind = %v, err = %v", fjoerr.KindOf(err), err)
	}
	if !strings.Contains(err.Error(), "job has not been executed yet") {
		t.Errorf("error %q lost the server's reason", err)
	}
}

func TestRunLogsOpensTheArchive(t *testing.T) {
	var path string
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		_, _ = io.WriteString(w, "PK")
	})
	body, err := c.RunLogs(t.Context(), "org", "project", 12)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if path != "/api/v1/repos/org/project/actions/runs/12/logs" {
		t.Errorf("path %q", path)
	}
}

func TestLoadJobStepsReadsEachJob(t *testing.T) {
	var requested atomic.Int32
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		requested.Add(1)
		if strings.HasSuffix(r.URL.Path, "/jobs/8") {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"id":7,"steps":[{"name":"Set up job","number":0,"status":"success"}]}`)
	})
	if err := c.LoadJobSteps(t.Context(), "org", "project", nil); err != nil {
		t.Fatal(err)
	}
	if got := requested.Load(); got != 0 {
		t.Fatalf("empty jobs made %d requests", got)
	}
	jobs := []ActionRunJob{{ID: 7, Name: "build"}}
	if err := c.LoadJobSteps(t.Context(), "org", "project", jobs); err != nil {
		t.Fatal(err)
	}
	if len(jobs[0].Steps) != 1 || jobs[0].Name != "build" {
		t.Errorf("jobs = %+v", jobs)
	}
	before := requested.Load()
	err := c.LoadJobSteps(t.Context(), "org", "project", []ActionRunJob{{ID: 7}, {ID: 8}})
	if fjoerr.KindOf(err) != fjoerr.KindNotFound {
		t.Errorf("a job that vanished: %v", err)
	}
	if got := requested.Load() - before; got < 1 || got > 2 {
		t.Errorf("failing call made %d requests, want 1 or 2", got)
	}
}

func TestLoadJobStepsBoundsConcurrency(t *testing.T) {
	const totalJobs = jobStepsConcurrency * 3
	var (
		inFlight    atomic.Int32
		maxInFlight atomic.Int32
		reachedCap  = make(chan struct{})
		closeOnce   sync.Once
	)
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		if cur == jobStepsConcurrency {
			closeOnce.Do(func() { close(reachedCap) })
		}
		select {
		case <-reachedCap:
		case <-time.After(5 * time.Second):
			t.Errorf("only %d requests in flight, never reached %d", inFlight.Load(), jobStepsConcurrency)
		case <-r.Context().Done():
			inFlight.Add(-1)
			return
		}
		inFlight.Add(-1)
		idStr := strings.TrimPrefix(r.URL.Path, "/api/v1/repos/org/project/actions/jobs/")
		_, _ = fmt.Fprintf(w, `{"id":%s,"steps":[{"name":"step-%s","number":0,"status":"success"}]}`, idStr, idStr)
	})

	jobs := make([]ActionRunJob, totalJobs)
	for i := range jobs {
		jobs[i] = ActionRunJob{ID: int64(100 + i), Name: "job-" + strconv.Itoa(i)}
	}
	if err := c.LoadJobSteps(t.Context(), "org", "project", jobs); err != nil {
		t.Fatal(err)
	}
	if got := maxInFlight.Load(); got != jobStepsConcurrency {
		t.Errorf("max in-flight requests = %d, want %d", got, jobStepsConcurrency)
	}
	for i, job := range jobs {
		wantStep := fmt.Sprintf("step-%d", 100+i)
		if len(job.Steps) != 1 || job.Steps[0].Name != wantStep {
			t.Errorf("jobs[%d].Steps = %+v, want [%s]", i, job.Steps, wantStep)
		}
	}
}

func TestLoadJobStepsCancelsRemainingOnError(t *testing.T) {
	var started atomic.Int32
	c := jobsClient(t, func(w http.ResponseWriter, r *http.Request) {
		started.Add(1)
		if strings.HasSuffix(r.URL.Path, "/jobs/1") {
			http.NotFound(w, r)
			return
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("request not cancelled after the first error")
		}
	})
	jobs := make([]ActionRunJob, jobStepsConcurrency*3)
	for i := range jobs {
		jobs[i] = ActionRunJob{ID: int64(i + 1)}
	}
	err := c.LoadJobSteps(t.Context(), "org", "project", jobs)
	if fjoerr.KindOf(err) != fjoerr.KindNotFound {
		t.Fatalf("err = %v, want KindNotFound", err)
	}
	if got := started.Load(); got > jobStepsConcurrency {
		t.Errorf("started %d requests after an immediate error, want at most %d", got, jobStepsConcurrency)
	}
}

func TestLoadJobStepsRespectsCancelledContext(t *testing.T) {
	var calls atomic.Int32
	c := jobsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"id":1,"steps":[]}`)
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := c.LoadJobSteps(ctx, "org", "project", []ActionRunJob{{ID: 1}, {ID: 2}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := calls.Load(); got != 0 {
		t.Errorf("made %d requests with a cancelled context", got)
	}
}
