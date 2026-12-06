package run_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const (
	apiPath  = "/api/v1/repos/org/project/actions"
	jobsPath = runsPath + "/7/jobs"
	// jobsJSON is what Forgejo 17 lists: the jobs without their steps.
	jobsJSON = `[
	{"id":71,"run_id":7,"task_id":5,"attempt":1,"name":"build","status":"success","needs":null,"runs_on":["docker"],
	 "html_url":"https://forge.example/org/project/actions/runs/7/jobs/0"},
	{"id":72,"run_id":7,"attempt":2,"name":"deploy","status":"blocked","needs":["build"],"runs_on":["docker"]}
]`
	job71JSON = `{"id":71,"run_id":7,"task_id":5,"attempt":1,"name":"build","status":"success","needs":null,"runs_on":["docker"],
	 "html_url":"https://forge.example/org/project/actions/runs/7/jobs/0",
	 "steps":[
	  {"name":"Set up job","number":0,"status":"success","started":"2026-12-05T10:00:05Z","stopped":"2026-12-05T10:00:06Z"},
	  {"name":"Run tests","number":1,"status":"failure","started":"2026-12-05T10:00:06Z","stopped":"2026-12-05T10:00:50Z"},
	  {"name":"Complete job","number":2,"status":"skipped","started":"0001-01-01T00:00:00Z","stopped":"0001-01-01T00:00:00Z"}]}`
	job72JSON = `{"id":72,"run_id":7,"attempt":2,"name":"deploy","status":"blocked","needs":["build"],"runs_on":["docker"]}`
)

// swaggerDir is absolute because some tests change the working directory.
var swaggerDir = func() string {
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "test", "fixtures", "swagger"))
	if err != nil {
		panic(err)
	}
	return dir
}()

// forgejo answers like an instance of the given release: its version and,
// when swagger names a pinned fixture, its own swagger spec. Everything else
// goes to routes.
func forgejo(t *testing.T, version, swagger string, routes http.HandlerFunc) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/version":
			fmt.Fprintf(w, `{"version":%q}`, version)
		case "/swagger.v1.json":
			if swagger == "" {
				http.NotFound(w, r)
				return
			}
			data, err := os.ReadFile(filepath.Join(swaggerDir, swagger))
			if err != nil {
				t.Error(err)
			}
			if _, err := w.Write(data); err != nil {
				t.Error(err)
			}
		default:
			routes(w, r)
		}
	}
}

func forgejo17(t *testing.T, routes http.HandlerFunc) http.HandlerFunc {
	return forgejo(t, "17.0.1+gitea-1.22.0", "forgejo-v17.0.1.json", routes)
}

func forgejo15(t *testing.T, routes http.HandlerFunc) http.HandlerFunc {
	return forgejo(t, "15.0.11+gitea-1.22.0", "forgejo-v15.0.11.json", routes)
}

func noRequests(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
		http.NotFound(w, r)
	}
}

func jobsRoutes(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case jobsPath:
			io.WriteString(w, jobsJSON)
		case apiPath + "/jobs/71":
			io.WriteString(w, job71JSON)
		case apiPath + "/jobs/72":
			io.WriteString(w, job72JSON)
		case runsPath + "/7":
			io.WriteString(w, runJSON(7, "failure"))
		case runsPath + "/404/jobs", runsPath + "/404":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestJobsTable(t *testing.T) {
	got := run(t, forgejo17(t, jobsRoutes(t)), false, "jobs", "7")
	want := "success\tbuild\t71\t1\t\nblocked\tdeploy\t72\t2\tbuild\n"
	if got.code != 0 || got.stdout != want {
		t.Fatalf("%+v\nwant stdout %q", got, want)
	}
}

func TestJobsJSON(t *testing.T) {
	got := run(t, forgejo17(t, jobsRoutes(t)), false, "jobs", "7", "--json", "databaseId,name,status,conclusion,attempt,needs,runsOn,steps")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{
		`"databaseId":71`, `"conclusion":"success"`, `"needs":[]`, `"needs":["build"]`, `"runsOn":["docker"]`,
		`{"number":1,"name":"Run tests","status":"failure","conclusion":"failure","startedAt":"2026-12-05T10:00:06Z","completedAt":"2026-12-05T10:00:50Z"}`,
		`"startedAt":null,"completedAt":null`, `"steps":[]`, `"attempt":2`,
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %s:\n%s", want, got.stdout)
		}
	}
}

func TestJobsFetchesStepsOnlyWhenAsked(t *testing.T) {
	var jobRequests int
	handler := func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, apiPath+"/jobs/") {
			jobRequests++
		}
		jobsRoutes(t)(w, r)
	}
	for _, args := range [][]string{{"jobs", "7"}, {"jobs", "7", "--json", "name,status"}} {
		if got := run(t, forgejo17(t, handler), false, args...); got.code != 0 || jobRequests != 0 {
			t.Fatalf("%v fetched steps: %+v (%d job requests)", args, got, jobRequests)
		}
	}
	if got := run(t, forgejo17(t, handler), false, "jobs", "7", "--json", "name,steps"); got.code != 0 || jobRequests != 2 {
		t.Fatalf("%+v (%d job requests)", got, jobRequests)
	}
}

func TestJobsOfARunWithoutJobs(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[]`)
	}
	got := run(t, forgejo17(t, handler), false, "jobs", "7")
	if got.code != 0 || got.stdout != "" || !strings.Contains(got.stderr, "run 7 has no jobs") {
		t.Fatalf("%+v", got)
	}
}

// B-9: a bad ID on Forgejo 17 is "not found" (12), not "unsupported" (15).
func TestJobsOfAnUnknownRunOnForgejo17IsNotFound(t *testing.T) {
	got := run(t, forgejo17(t, jobsRoutes(t)), false, "jobs", "404")
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, "run 404 not found in org/project") {
		t.Fatalf("%+v", got)
	}
}

// B-9: a missing endpoint on Forgejo 15 is "unsupported" (15), decided from
// the server and without sending the request.
func TestJobsOnForgejo15AreUnsupported(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"swagger":       forgejo15(t, noRequests(t)),
		"version table": forgejo(t, "15.0.11+gitea-1.22.0", "", noRequests(t)),
	} {
		got := run(t, handler, false, "jobs", "7")
		if got.code != fjoerr.ExitUnsupported {
			t.Errorf("%s: %+v", name, got)
		}
		for _, want := range []string{"run jobs needs Forgejo 17", "15.0.11", "run list, run view, run watch"} {
			if !strings.Contains(got.stderr, want) {
				t.Errorf("%s: stderr lacks %q: %q", name, want, got.stderr)
			}
		}
	}
}

func TestJobsOnAnUnclassifiedServerTriesTheRequest(t *testing.T) {
	got := run(t, forgejo(t, "16.1.0", "", jobsRoutes(t)), false, "jobs", "7")
	if got.code != 0 || !strings.Contains(got.stdout, "build") {
		t.Fatalf("%+v", got)
	}
}

func TestJobsNeedARunIDOutsideATerminal(t *testing.T) {
	got := run(t, forgejo17(t, noRequests(t)), false, "jobs")
	if got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func TestJobsRejectsAnInvalidRunID(t *testing.T) {
	got := run(t, forgejo17(t, noRequests(t)), false, "jobs", "abc")
	if got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func viewWithJobsRoutes(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case runsPath + "/7":
			io.WriteString(w, runJSON(7, "failure"))
		case jobsPath:
			io.WriteString(w, jobsJSON)
		case apiPath + "/jobs/71":
			io.WriteString(w, job71JSON)
		case apiPath + "/jobs/72":
			io.WriteString(w, job72JSON)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestViewListsJobsAndStepsOnForgejo17(t *testing.T) {
	got := run(t, viewWithJobsRoutes(t), false, "view", "7")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{
		"\nJobs:\n", "  success  build  (job 71)\n", "    0  success  Set up job\n", "    1  failure  Run tests\n",
		"    2  skipped  Complete job\n", "  blocked  deploy  (job 72, attempt 2)\n",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
	if strings.Index(got.stdout, "Jobs:") > strings.Index(got.stdout, runURL) {
		t.Errorf("the URL must stay last:\n%s", got.stdout)
	}
}

func jobRemovedRoutes(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == apiPath+"/jobs/72" {
			http.NotFound(w, r)
			return
		}
		viewWithJobsRoutes(t)(w, r)
	}
}

func TestViewShowsJobsWithoutStepsWhenAStepRequestFails(t *testing.T) {
	got := run(t, jobRemovedRoutes(t), false, "view", "7")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{"  success  build  (job 71)\n", "  blocked  deploy  (job 72, attempt 2)\n", "The steps could not be read from the server."} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
	if strings.Contains(got.stdout, "Run tests") {
		t.Errorf("steps of a half-loaded view were shown:\n%s", got.stdout)
	}
}

func TestViewJSONFailsWhenAStepRequestFails(t *testing.T) {
	got := run(t, jobRemovedRoutes(t), false, "view", "7", "--json", "status,jobs")
	if got.code == 0 || got.stdout != "" {
		t.Fatalf("a JSON view with missing steps succeeded: %+v", got)
	}
}

func TestViewOnForgejo15SaysThatJobsAreNotAvailable(t *testing.T) {
	got := run(t, viewHandler(t, "failure"), false, "view", "7")
	if got.code != 0 || !strings.Contains(got.stdout, "Jobs and steps are not available: they need Forgejo 17 or later.") {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(got.stdout, "failure  Fix the build") {
		t.Errorf("the run summary is missing:\n%s", got.stdout)
	}
}

func TestViewJSONFetchesJobsOnlyWhenAsked(t *testing.T) {
	var jobRequests int
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == jobsPath {
			jobRequests++
		}
		viewWithJobsRoutes(t)(w, r)
	}
	if got := run(t, handler, false, "view", "7", "--json", "status"); got.code != 0 || jobRequests != 0 {
		t.Fatalf("jobs fetched for a JSON view without them: %+v (%d requests)", got, jobRequests)
	}
	got := run(t, handler, false, "view", "7", "--json", "status,jobs")
	if got.code != 0 || jobRequests != 1 {
		t.Fatalf("%+v (%d requests)", got, jobRequests)
	}
	for _, want := range []string{`"jobs":[{`, `"name":"build"`, `"name":"Run tests"`, `"status":"failure"`} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %s:\n%s", want, got.stdout)
		}
	}
}

func TestViewJSONJobsOnForgejo15AreUnsupported(t *testing.T) {
	got := run(t, viewHandler(t, "failure"), false, "view", "7", "--json", "status,jobs")
	if got.code != fjoerr.ExitUnsupported || !strings.Contains(got.stderr, "run view --json jobs needs Forgejo 17") {
		t.Fatalf("%+v", got)
	}
}
