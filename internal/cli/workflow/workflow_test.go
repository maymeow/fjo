package workflow_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
	"github.com/maymeow/fjo/internal/prompt"
)

const (
	repoPath     = "/api/v1/repos/org/project"
	dispatchPath = repoPath + "/actions/workflows/ci.yml/dispatches"
)

type result struct {
	code           fjoerr.ExitCode
	stdout, stderr string
}

type fakePrompter struct {
	prompt.Prompter
	answer string
}

func (p fakePrompter) Input(string) (string, error) { return p.answer, nil }

func run(t *testing.T, handler http.HandlerFunc, tty bool, input string, args ...string) result {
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
	f.Prompter = fakePrompter{answer: "ci.yml"}
	code := cli.Run(t.Context(), f, append(append([]string{"workflow", "run"}, args...), "-R", "org/project"))
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

type dispatched struct {
	Ref           string            `json:"ref"`
	Inputs        map[string]string `json:"inputs"`
	ReturnRunInfo bool              `json:"return_run_info"`
}

// recorder serves the repository and the dispatch endpoint and keeps the
// dispatch request body.
func recorder(t *testing.T, got *dispatched, status int, reply string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case repoPath:
			fmt.Fprint(w, `{"id":1,"name":"project","full_name":"org/project","default_branch":"trunk"}`)
		case dispatchPath:
			if r.Method != http.MethodPost {
				t.Errorf("method %s", r.Method)
			}
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, got); err != nil {
				t.Errorf("request body %q: %v", body, err)
			}
			w.WriteHeader(status)
			io.WriteString(w, reply)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func TestRunDispatchesOnTheDefaultBranchAndPrintsTheRunID(t *testing.T) {
	var got dispatched
	res := run(t, recorder(t, &got, http.StatusCreated, `{"id":123,"run_number":9,"jobs":["build"]}`), false, "", "ci.yml")
	if res.code != 0 || res.stdout != "123\n" || !strings.Contains(res.stderr, "Triggered ci.yml on trunk in org/project (run number 9)") {
		t.Fatalf("%+v", res)
	}
	if got.Ref != "trunk" || !got.ReturnRunInfo || len(got.Inputs) != 0 {
		t.Errorf("request %+v", got)
	}
}

func TestRunConfirmsWhenTheServerReturnsNoRun(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusCreated} {
		var got dispatched
		res := run(t, recorder(t, &got, status, ""), false, "", "ci.yml", "--ref", "release/1.0")
		if res.code != 0 || res.stdout != "" || !strings.Contains(res.stderr, "Triggered ci.yml on release/1.0") {
			t.Errorf("status %d: %+v", status, res)
		}
		if got.Ref != "release/1.0" {
			t.Errorf("status %d: ref %q", status, got.Ref)
		}
	}
}

func TestRunSendsInputs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("from a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got dispatched
	res := run(t, recorder(t, &got, http.StatusNoContent, ""), false, "piped\n",
		"ci.yml", "-f", "env=staging", "-f", "empty=", "-f", "at=@literal", "-F", "notes=@"+file, "-F", "stdin=@-", "-F", "plain=text=more")
	if res.code != 0 {
		t.Fatalf("%+v", res)
	}
	want := map[string]string{
		"env": "staging", "empty": "", "at": "@literal", "notes": "from a file", "stdin": "piped\n", "plain": "text=more",
	}
	for key, value := range want {
		if v, ok := got.Inputs[key]; !ok || v != value {
			t.Errorf("input %s = %q (present %v), want %q", key, v, ok, value)
		}
	}
}

func TestRunReadsInputsAsJSON(t *testing.T) {
	var got dispatched
	res := run(t, recorder(t, &got, http.StatusNoContent, ""), false, `{"env":"staging","n":"3"}`, "ci.yml", "--json")
	if res.code != 0 || got.Inputs["env"] != "staging" || got.Inputs["n"] != "3" {
		t.Fatalf("%+v %+v", res, got)
	}
	res = run(t, recorder(t, &got, http.StatusNoContent, ""), false, `{"n":3}`, "ci.yml", "--json")
	if res.code != fjoerr.ExitUsage {
		t.Errorf("a non-string input must be a usage error: %+v", res)
	}
}

func TestRunRejectsBadUsage(t *testing.T) {
	cases := map[string][]string{
		"missing file name":    {},
		"field without equals": {"ci.yml", "-f", "novalue"},
		"empty key":            {"ci.yml", "-f", "=value"},
		"duplicate input":      {"ci.yml", "-f", "a=1", "-F", "a=2"},
		"json with fields":     {"ci.yml", "--json", "-f", "a=1"},
		"missing file":         {"ci.yml", "-F", "a=@/nonexistent/file"},
		"stdin twice":          {"ci.yml", "-F", "a=@-", "-F", "b=@-"},
	}
	for name, args := range cases {
		var got dispatched
		res := run(t, recorder(t, &got, http.StatusNoContent, ""), false, "x", args...)
		if res.code != fjoerr.ExitUsage {
			t.Errorf("%s: %+v", name, res)
		}
		if got.Ref != "" {
			t.Errorf("%s: nothing may be dispatched after a usage error", name)
		}
	}
}

func TestRunAsksForTheFileOnATerminal(t *testing.T) {
	var got dispatched
	res := run(t, recorder(t, &got, http.StatusNoContent, ""), true, "")
	if res.code != 0 || got.Ref != "trunk" {
		t.Fatalf("%+v %+v", res, got)
	}
}

func TestRunMapsServerErrors(t *testing.T) {
	var got dispatched
	res := run(t, recorder(t, &got, http.StatusNotFound, `{"message":"workflow not found"}`), false, "", "ci.yml")
	if res.code != fjoerr.ExitNotFound || !strings.Contains(res.stderr, ".forgejo/workflows") {
		t.Errorf("404: %+v", res)
	}
	res = run(t, recorder(t, &got, http.StatusBadRequest, `{"message":"could not expand reference 'nope'"}`), false, "", "ci.yml", "--ref", "nope")
	if res.code != fjoerr.ExitConflict || !strings.Contains(res.stderr, "could not expand reference") || !strings.Contains(res.stderr, "branch or tag must exist") {
		t.Errorf("400: %+v", res)
	}
	res = run(t, recorder(t, &got, http.StatusForbidden, `{"message":"no"}`), false, "", "ci.yml")
	if res.code != fjoerr.ExitForbidden {
		t.Errorf("403: %+v", res)
	}
}
