package run_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/browser"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
)

const runsPath = "/api/v1/repos/org/project/actions/runs"
const runURL = "https://forge.example/org/project/actions/runs/7"

func runJSON(id int, status string) string {
	return fmt.Sprintf(`{
	"id":%d,"index_in_repo":7,"title":"Fix the build","workflow_id":"ci.yml","event":"push","trigger_event":"push",
	"status":%q,"prettyref":"main","commit_sha":"0123456789abcdef","html_url":%q,"need_approval":false,
	"created":"2026-12-05T10:00:00Z","started":"2026-12-05T10:00:05Z","stopped":"2026-12-05T10:01:10Z",
	"updated":"2026-12-05T10:01:10Z","duration":65000000000,"trigger_user":{"login":"alice"}
}`, id, status, runURL)
}

type result struct {
	code           fjoerr.ExitCode
	stdout, stderr string
}

func run(t *testing.T, handler http.HandlerFunc, tty bool, args ...string) result {
	t.Helper()
	return runWithInput(t, handler, tty, "", args...)
}

func runWithInput(t *testing.T, handler http.HandlerFunc, tty bool, input string, args ...string) result {
	t.Helper()
	return runContext(t.Context(), t, handler, tty, input, args...)
}

func runContext(ctx context.Context, t *testing.T, handler http.HandlerFunc, tty bool, input string, args ...string) result {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	env := map[string]string{
		"FJO_CONFIG_DIR": t.TempDir(), "FJO_HOST": strings.TrimPrefix(server.URL, "https://"), "FJO_TOKEN": "test-token",
	}
	getenv := func(key string) string { return env[key] }
	streams, stdin, stdout, stderr := iostreams.Test()
	stdin.WriteString(input)
	streams.SetGetenv(getenv)
	streams.SetTTY(tty, tty, tty)
	f := app.New(streams, getenv, build.Info{Version: "test"})
	f.HTTPTransport = server.Client().Transport
	f.Browser = func(string) error { return browser.ErrNoBrowser }
	command := append(append([]string{"run"}, args...), "-R", "org/project")
	code := cli.Run(ctx, f, command)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func listHandler(t *testing.T, runs ...string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runsPath {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"total_count":%d,"workflow_runs":[%s]}`, len(runs), strings.Join(runs, ","))
	}
}

func TestListJSONMatchesGolden(t *testing.T) {
	golden, err := os.ReadFile("testdata/list.json")
	if err != nil {
		t.Fatal(err)
	}
	fields := "actor,conclusion,createdAt,databaseId,displayTitle,event,headBranch,headSha,name,needApproval,number,startedAt,status,updatedAt,url"
	got := run(t, listHandler(t, runJSON(11, "success"), runJSON(12, "running")), false, "list", "--json", fields)
	if got.code != 0 || got.stdout != string(golden) {
		t.Fatalf("%+v", got)
	}
}

func TestListSendsFiltersAsForgejoQuery(t *testing.T) {
	var query map[string][]string
	handler := func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		io.WriteString(w, `{"total_count":0,"workflow_runs":[]}`)
	}
	got := run(t, handler, false, "list", "-e", "push", "-e", "workflow_dispatch", "-s", "FAILURE", "-b", "main", "-w", "ci.yml", "-c", "abc123", "-L", "5")
	if got.code != 0 || !strings.Contains(got.stderr, "no runs found in") {
		t.Fatalf("%+v", got)
	}
	want := map[string][]string{
		"event": {"push", "workflow_dispatch"}, "status": {"failure"}, "ref": {"refs/heads/main"},
		"workflow_id": {"ci.yml"}, "head_sha": {"abc123"}, "limit": {"5"},
	}
	for key, values := range want {
		if strings.Join(query[key], ",") != strings.Join(values, ",") {
			t.Errorf("query %s = %v, want %v", key, query[key], values)
		}
	}
}

func TestListKeepsFullRefAndFollowsPagination(t *testing.T) {
	var refs []string
	handler := func(w http.ResponseWriter, r *http.Request) {
		refs = append(refs, r.URL.Query().Get("ref"))
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", "<"+runsPath+`?ref=refs%2Ftags%2Fv1&limit=50&page=2>; rel="next"`)
			fmt.Fprintf(w, `{"workflow_runs":[%s]}`, runJSON(1, "success"))
			return
		}
		fmt.Fprintf(w, `{"workflow_runs":[%s]}`, runJSON(2, "failure"))
	}
	got := run(t, handler, false, "list", "-b", "refs/tags/v1", "-L", "100", "--json", "databaseId")
	if got.code != 0 || got.stdout != `[{"databaseId":1},{"databaseId":2}]`+"\n" {
		t.Fatalf("%+v", got)
	}
	if len(refs) != 2 || refs[0] != "refs/tags/v1" {
		t.Errorf("refs = %v", refs)
	}
}

func TestListTableShowsConclusionAndUnknownStatusAsIs(t *testing.T) {
	handler := listHandler(t, runJSON(11, "success"), runJSON(12, "running"), runJSON(13, "exploded"))
	got := run(t, handler, false, "list")
	if got.code != 0 {
		t.Fatalf("%+v", got)
	}
	lines := strings.Split(strings.TrimSpace(got.stdout), "\n")
	if len(lines) != 3 {
		t.Fatalf("stdout = %q", got.stdout)
	}
	for i, want := range []string{"success\tFix the build\tci.yml\tmain\tpush\t11\t", "running\t", "exploded\t"} {
		if !strings.HasPrefix(lines[i], want) {
			t.Errorf("line %d = %q, want prefix %q", i, lines[i], want)
		}
	}
}

func TestListRejectsBadFlags(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
	}
	for _, args := range [][]string{{"list", "-s", "queued"}, {"list", "-L", "0"}} {
		got := run(t, handler, false, args...)
		if got.code != fjoerr.ExitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func viewHandler(t *testing.T, status string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case runsPath + "/7":
			io.WriteString(w, runJSON(7, status))
		case runsPath + "/404":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestViewJSONAndSummary(t *testing.T) {
	got := run(t, viewHandler(t, "failure"), false, "view", "7", "--json", "databaseId,number,status,conclusion,headBranch,actor,startedAt")
	want := `{"actor":{"login":"alice"},"conclusion":"failure","databaseId":7,"headBranch":"main","number":7,"startedAt":"2026-12-05T10:00:05Z","status":"failure"}` + "\n"
	if got.code != 0 || got.stdout != want {
		t.Fatalf("%+v", got)
	}
	got = run(t, viewHandler(t, "failure"), false, "view", "7")
	for _, want := range []string{"failure  Fix the build", "Workflow: ci.yml", "Commit: 0123456789abcdef", "Triggered by: alice", "Run ID: 7", "Elapsed: 1m5s", runURL} {
		if got.code != 0 || !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q: %+v", want, got)
		}
	}
}

func TestViewWebOpensServerURL(t *testing.T) {
	got := run(t, viewHandler(t, "success"), false, "view", "7", "--web")
	if got.code != 0 || got.stdout != runURL+"\n" {
		t.Fatalf("%+v", got)
	}
	got = run(t, viewHandler(t, "success"), false, "view", "7", "--web", "--json", "status")
	if got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func TestViewExitStatus(t *testing.T) {
	cases := map[string]fjoerr.ExitCode{
		"success": 0, "failure": 1, "cancelled": 1, "skipped": 1, "running": 0, "waiting": 0, "blocked": 0,
	}
	for status, want := range cases {
		got := run(t, viewHandler(t, status), false, "view", "7", "--exit-status", "--json", "status")
		if got.code != want {
			t.Errorf("%s: exit %d, want %d (%+v)", status, got.code, want, got)
		}
		if want == 1 && got.stderr != "" {
			t.Errorf("%s: silent exit wrote to stderr: %q", status, got.stderr)
		}
	}
}

func TestViewNeedsIDWithoutTerminal(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %s", r.URL) }
	got := run(t, handler, false, "view")
	if got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
	got = run(t, handler, false, "view", "abc")
	if got.code != fjoerr.ExitUsage {
		t.Fatalf("%+v", got)
	}
}

func TestViewSelectsRecentRunOnTerminal(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == runsPath && r.URL.Query().Get("limit") == "10":
			fmt.Fprintf(w, `{"workflow_runs":[%s,%s]}`, runJSON(5, "success"), runJSON(7, "failure"))
		case r.URL.Path == runsPath+"/7":
			io.WriteString(w, runJSON(7, "failure"))
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
	got := runWithInput(t, handler, true, "2\n", "view", "--json", "databaseId")
	if got.code != 0 || !strings.Contains(got.stdout, `"databaseId": 7`) || !strings.Contains(got.stderr, "2) failure") {
		t.Fatalf("%+v", got)
	}
}

func TestViewMissingRunIsNotFound(t *testing.T) {
	got := run(t, viewHandler(t, "success"), false, "view", "404")
	if got.code != fjoerr.ExitNotFound || !strings.Contains(got.stderr, "run 404 not found in") {
		t.Fatalf("%+v", got)
	}
}
