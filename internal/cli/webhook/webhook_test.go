package webhook_test

import (
	"context"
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
)

// secretMarker and authMarker are the credential values the fake server
// echoes in cleartext. They deliberately survive the redactor's pattern
// rules, so their absence from the output proves the masked projection
// (newHookView), not pattern redaction, keeps them out (B-68).
const (
	secretMarker = "s3cr3t-LEAK-MARKER"
	authMarker   = "Bearer LEAK-MARKER-AUTH"
	hooksPath    = "/api/v1/repos/acme/site/hooks"
	hookPath     = hooksPath + "/7"
	testsPath    = hookPath + "/tests"
)

// hookJSON is the fake Forgejo answer for every hook read. Like the real API
// it returns the HMAC secret inside config and the authorization header in
// cleartext, so every output form runs against values that must be masked.
const hookJSON = `{"id":7,"type":"forgejo","url":"https://ci.example.com/hook","content_type":"json",` +
	`"active":true,"events":["push","pull_request"],"branch_filter":"main",` +
	`"config":{"content_type":"json","url":"https://ci.example.com/hook","secret":"` + secretMarker + `"},` +
	`"authorization_header":"` + authMarker + `",` +
	`"created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-02T10:00:00Z"}`

// allHookFields selects every field of the masked HookView projection.
const allHookFields = "active,branchFilter,config,contentType,createdAt,events,hasAuthorizationHeader,id,type,updatedAt,url"

type recordedRequest struct {
	method string
	path   string
	body   string
}

type harness struct {
	t    *testing.T
	srv  *httptest.Server
	reqs []recordedRequest
}

func newHarness(t *testing.T, handler http.HandlerFunc) *harness {
	t.Helper()
	h := &harness{t: t}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		h.reqs = append(h.reqs, recordedRequest{r.Method, r.URL.Path, string(body)})
		if r.Header.Get("Authorization") != "token secret-token-value" {
			t.Errorf("%s %s without token", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) host() string { return strings.TrimPrefix(h.srv.URL, "https://") }

func (h *harness) count(method, path string) int {
	n := 0
	for _, r := range h.reqs {
		if r.method == method && r.path == path {
			n++
		}
	}
	return n
}

type runResult struct {
	code           fjoerr.ExitCode
	stdout, stderr string
}

// run executes the command tree against the fake server. TERM=dumb keeps
// terminal color codes out of the captured output so a raw escape byte in the
// output can only come from an unsanitized server string.
func (h *harness) run(tty bool, stdin string, args ...string) runResult {
	h.t.Helper()
	env := map[string]string{
		"FJO_CONFIG_DIR": h.t.TempDir(),
		"FJO_HOST":       h.host(),
		"FJO_TOKEN":      "secret-token-value",
		"TERM":           "dumb",
	}
	ios, in, out, errOut := iostreams.Test()
	in.WriteString(stdin)
	ios.SetTTY(tty, tty, tty)
	getenv := func(k string) string { return env[k] }
	ios.SetGetenv(getenv)
	f := app.New(ios, getenv, build.Info{Version: "1.0.0", Platform: "test/test"})
	f.HTTPTransport = h.srv.Client().Transport
	f.GitDir = h.t.TempDir()
	code := cli.Run(context.Background(), f, args)
	return runResult{code, out.String(), errOut.String()}
}

func hookHandler(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == hooksPath:
		fmt.Fprint(w, "["+hookJSON+"]")
	case r.Method == http.MethodPost && r.URL.Path == hooksPath:
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, hookJSON)
	case r.Method == http.MethodGet && r.URL.Path == hookPath:
		fmt.Fprint(w, hookJSON)
	case r.Method == http.MethodPatch && r.URL.Path == hookPath:
		fmt.Fprint(w, hookJSON)
	case r.Method == http.MethodDelete && r.URL.Path == hookPath:
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Path == testsPath:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"not found"}`)
	}
}

// golden compares got with the stored testdata file byte for byte.
func golden(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	if got != string(want) {
		t.Errorf("golden %s mismatch:\ngot:\n%q\nwant:\n%q", name, got, string(want))
	}
}

func writeSecretFiles(t *testing.T) (secretFile, authFile string) {
	t.Helper()
	dir := t.TempDir()
	secretFile = filepath.Join(dir, "hook.secret")
	authFile = filepath.Join(dir, "hook.auth")
	if err := os.WriteFile(secretFile, []byte(secretMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authFile, []byte(authMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return secretFile, authFile
}

func debugCheck(t *testing.T, r runResult) {
	t.Helper()
	if !strings.Contains(r.stderr, "http request") {
		t.Errorf("expected --debug request diagnostics on stderr, got %q", r.stderr)
	}
}

type leakScenario struct {
	name   string
	tty    bool
	args   []string
	golden string
	check  func(t *testing.T, r runResult)
}

// leakScenarios covers list, view, create and edit in every output form:
// TTY table/detail, non-TTY TSV/raw, --json (pipe and TTY), --jq, --template
// and --debug stderr.
func leakScenarios(t *testing.T) []leakScenario {
	t.Helper()
	secretFile, authFile := writeSecretFiles(t)
	list := []string{"webhook", "list", "-R", "acme/site"}
	view := []string{"webhook", "view", "7", "-R", "acme/site"}
	create := []string{"webhook", "create", "-R", "acme/site",
		"--url", "https://ci.example.com/hook",
		"--event", "push", "--event", "pull_request", "--branch-filter", "main",
		"--secret-file", secretFile, "--auth-header-file", authFile}
	edit := []string{"webhook", "edit", "7", "-R", "acme/site",
		"--url", "https://ci.example.com/hook2",
		"--secret-file", secretFile, "--auth-header-file", authFile}
	with := func(base []string, extra ...string) []string {
		return append(append([]string{}, base...), extra...)
	}
	jsonMasked := func(t *testing.T, r runResult) {
		t.Helper()
		if !strings.Contains(r.stdout, `"hasAuthorizationHeader":true`) {
			t.Errorf("JSON output misses the set/unset indicator: %s", r.stdout)
		}
		if strings.Contains(r.stdout, `"secret"`) {
			t.Errorf("JSON output contains a config secret key: %s", r.stdout)
		}
	}
	return []leakScenario{
		{name: "list TTY table", tty: true, args: list,
			check: func(t *testing.T, r runResult) {
				for _, col := range []string{"ID", "TYPE", "URL", "EVENTS", "ACTIVE", "CREATED"} {
					if !strings.Contains(r.stdout, col) {
						t.Errorf("list table misses column %s:\n%s", col, r.stdout)
					}
				}
				if !strings.Contains(r.stdout, "forgejo") {
					t.Errorf("list table misses the hook type:\n%s", r.stdout)
				}
			}},
		{name: "list TSV", args: list, golden: "list.tsv.golden"},
		{name: "list JSON", args: with(list, "--json", allHookFields), golden: "list.json.golden", check: jsonMasked},
		{name: "list JSON TTY", tty: true, args: with(list, "--json", allHookFields),
			check: func(t *testing.T, r runResult) {
				if !strings.Contains(r.stdout, `"hasAuthorizationHeader": true`) {
					t.Errorf("TTY JSON output misses the set/unset indicator: %s", r.stdout)
				}
			}},
		{name: "list jq", args: with(list, "--json", "id,url,hasAuthorizationHeader", "--jq", ".[0].hasAuthorizationHeader"),
			golden: "list.jq.golden",
			check: func(t *testing.T, r runResult) {
				if r.stdout != "true\n" {
					t.Errorf("jq output = %q, want %q", r.stdout, "true\n")
				}
			}},
		{name: "list template", args: with(list, "--json", "id,url", "--template", "{{range .}}{{.url}}{{\"\\n\"}}{{end}}"),
			golden: "list.template.golden"},
		{name: "list debug", args: with(list, "--debug"), check: debugCheck},
		{name: "view TTY detail", tty: true, args: view,
			check: func(t *testing.T, r runResult) {
				for _, want := range []string{"Webhook 7", "Authorization header: set"} {
					if !strings.Contains(r.stdout, want) {
						t.Errorf("view detail misses %q:\n%s", want, r.stdout)
					}
				}
			}},
		{name: "view raw", args: view, golden: "view.raw.golden",
			check: func(t *testing.T, r runResult) {
				if !strings.Contains(r.stdout, "has_authorization_header:\ttrue") {
					t.Errorf("raw view misses the set/unset indicator:\n%s", r.stdout)
				}
			}},
		{name: "view JSON", args: with(view, "--json", allHookFields), golden: "view.json.golden", check: jsonMasked},
		{name: "view jq", args: with(view, "--json", "id,hasAuthorizationHeader", "--jq", ".hasAuthorizationHeader"),
			golden: "view.jq.golden",
			check: func(t *testing.T, r runResult) {
				if r.stdout != "true\n" {
					t.Errorf("jq output = %q, want %q", r.stdout, "true\n")
				}
			}},
		{name: "view template", args: with(view, "--json", "id,url,hasAuthorizationHeader", "--template", "{{.url}}"),
			golden: "view.template.golden",
			check: func(t *testing.T, r runResult) {
				if r.stdout != "https://ci.example.com/hook" {
					t.Errorf("template output = %q", r.stdout)
				}
			}},
		{name: "view debug", args: with(view, "--debug"), check: debugCheck},
		{name: "create TTY detail", tty: true, args: create,
			check: func(t *testing.T, r runResult) {
				if !strings.Contains(r.stdout, "Authorization header: set") {
					t.Errorf("create detail misses the set indicator:\n%s", r.stdout)
				}
				if !strings.Contains(r.stderr, "✓ Created webhook 7") {
					t.Errorf("create report = %q", r.stderr)
				}
			}},
		{name: "create raw", args: create, golden: "create.raw.golden"},
		{name: "create JSON", args: with(create, "--json", allHookFields), golden: "create.json.golden", check: jsonMasked},
		{name: "create jq", args: with(create, "--json", "id,hasAuthorizationHeader", "--jq", ".hasAuthorizationHeader"),
			check: func(t *testing.T, r runResult) {
				if r.stdout != "true\n" {
					t.Errorf("jq output = %q, want %q", r.stdout, "true\n")
				}
			}},
		{name: "create template", args: with(create, "--json", "id,url", "--template", "{{.url}}"),
			check: func(t *testing.T, r runResult) {
				if r.stdout != "https://ci.example.com/hook" {
					t.Errorf("template output = %q", r.stdout)
				}
			}},
		{name: "create debug", args: with(create, "--debug"), check: debugCheck},
		{name: "edit TTY detail", tty: true, args: edit,
			check: func(t *testing.T, r runResult) {
				if !strings.Contains(r.stderr, "✓ Updated webhook 7") {
					t.Errorf("edit report = %q", r.stderr)
				}
			}},
		{name: "edit raw", args: edit, golden: "edit.raw.golden"},
		{name: "edit JSON", args: with(edit, "--json", allHookFields), golden: "edit.json.golden", check: jsonMasked},
		{name: "edit jq", args: with(edit, "--json", "id,hasAuthorizationHeader", "--jq", ".hasAuthorizationHeader"),
			check: func(t *testing.T, r runResult) {
				if r.stdout != "true\n" {
					t.Errorf("jq output = %q, want %q", r.stdout, "true\n")
				}
			}},
		{name: "edit template", args: with(edit, "--json", "id,url", "--template", "{{.url}}"),
			check: func(t *testing.T, r runResult) {
				if r.stdout != "https://ci.example.com/hook" {
					t.Errorf("template output = %q", r.stdout)
				}
			}},
		{name: "edit debug", args: with(edit, "--debug"), check: debugCheck},
	}
}

// TestWebhookOutputNeverLeaksSecrets is the golden leak-prevention test: the
// server echoes the HMAC secret and the authorization header in cleartext,
// and no output form of list, view, create or edit may contain either value.
func TestWebhookOutputNeverLeaksSecrets(t *testing.T) {
	for _, sc := range leakScenarios(t) {
		t.Run(sc.name, func(t *testing.T) {
			h := newHarness(t, hookHandler)
			r := h.run(sc.tty, "", sc.args...)
			if r.code != fjoerr.ExitOK {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
			for _, marker := range []string{secretMarker, authMarker, "LEAK-MARKER"} {
				if strings.Contains(r.stdout, marker) || strings.Contains(r.stderr, marker) {
					t.Errorf("output leaked %q:\nstdout:\n%s\nstderr:\n%s", marker, r.stdout, r.stderr)
				}
			}
			if sc.golden != "" {
				golden(t, sc.golden, r.stdout)
			}
			if sc.check != nil {
				sc.check(t, r)
			}
		})
	}
}

// TestMutationsSendSecretsToServer proves the marker values really travel
// through the request and response cycle, so their absence from the output
// above is a guarantee and not an artifact of the test setup.
func TestMutationsSendSecretsToServer(t *testing.T) {
	secretFile, authFile := writeSecretFiles(t)
	h := newHarness(t, hookHandler)
	r := h.run(false, "", "webhook", "create", "-R", "acme/site",
		"--url", "https://ci.example.com/hook",
		"--secret-file", secretFile, "--auth-header-file", authFile)
	if r.code != fjoerr.ExitOK {
		t.Fatalf("create: exit %d, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 1 || h.reqs[0].method != http.MethodPost || h.reqs[0].path != hooksPath {
		t.Fatalf("create requests: %+v", h.reqs)
	}
	for _, want := range []string{`"secret":"` + secretMarker + `"`, `"authorization_header":"` + authMarker + `"`} {
		if !strings.Contains(h.reqs[0].body, want) {
			t.Errorf("create body misses %s: %s", want, h.reqs[0].body)
		}
	}

	r = h.run(false, "", "webhook", "edit", "7", "-R", "acme/site",
		"--url", "https://ci.example.com/hook2",
		"--secret-file", secretFile, "--auth-header-file", authFile)
	if r.code != fjoerr.ExitOK {
		t.Fatalf("edit: exit %d, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 3 || h.reqs[2].method != http.MethodPatch || h.reqs[2].path != hookPath {
		t.Fatalf("edit requests: %+v", h.reqs)
	}
	for _, want := range []string{`"secret":"` + secretMarker + `"`, `"authorization_header":"` + authMarker + `"`} {
		if !strings.Contains(h.reqs[2].body, want) {
			t.Errorf("edit body misses %s: %s", want, h.reqs[2].body)
		}
	}
}

// TestTwoStdinSourcesAreRejectedBeforeAnyRequest covers B-67: two values may
// not both come from standard input, and the rejection happens before any
// HTTP request is issued.
func TestTwoStdinSourcesAreRejectedBeforeAnyRequest(t *testing.T) {
	create := []string{"webhook", "create", "-R", "acme/site", "--url", "https://ci.example.com/hook",
		"--secret-file", "-", "--auth-header-file", "-"}
	edit := []string{"webhook", "edit", "7", "-R", "acme/site",
		"--secret-file", "-", "--auth-header-file", "-"}
	for _, tc := range []struct {
		name string
		tty  bool
		args []string
	}{
		{"create piped stdin", false, create},
		{"create TTY", true, create},
		{"edit piped stdin", false, edit},
		{"edit TTY", true, edit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, hookHandler)
			r := h.run(tc.tty, "piped-value\n", tc.args...)
			if r.code != fjoerr.ExitUsage {
				t.Errorf("exit %d, want %d (stderr %q)", r.code, fjoerr.ExitUsage, r.stderr)
			}
			if !strings.Contains(r.stderr, "at most one value may be read from standard input") {
				t.Errorf("stderr = %q", r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("rejected invocation sent requests: %+v", h.reqs)
			}
		})
	}

	// A single stdin source stays accepted, and the piped value still never
	// reaches the output.
	t.Run("create single stdin source", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(false, secretMarker+"\n", "webhook", "create", "-R", "acme/site",
			"--url", "https://ci.example.com/hook", "--secret-file", "-")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if len(h.reqs) != 1 || !strings.Contains(h.reqs[0].body, `"secret":"`+secretMarker+`"`) {
			t.Errorf("requests: %+v", h.reqs)
		}
		if strings.Contains(r.stdout+r.stderr, secretMarker) {
			t.Errorf("piped secret leaked into the output:\n%s\n%s", r.stdout, r.stderr)
		}
	})
}

// TestEditKeepsStoredEventsAndBranchFilter pins B-68 and the Forgejo PATCH
// reset: an edit sends only the flags that changed plus the stored events and
// branch filter (Forgejo resets both when a PATCH omits them), and never sends
// the authorization header or the config secret.
func TestEditKeepsStoredEventsAndBranchFilter(t *testing.T) {
	h := newHarness(t, hookHandler)
	r := h.run(false, "", "webhook", "edit", "7", "-R", "acme/site", "--active=false")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 2 {
		t.Fatalf("want one GET then one PATCH: %+v", h.reqs)
	}
	if get := h.reqs[0]; get.method != http.MethodGet || get.path != hookPath {
		t.Fatalf("first request = %s %s, want GET %s", get.method, get.path, hookPath)
	}
	patch := h.reqs[1]
	if patch.method != http.MethodPatch || patch.path != hookPath {
		t.Fatalf("second request = %s %s", patch.method, patch.path)
	}
	want := `{"active":false,"branch_filter":"main","events":["push","pull_request"]}`
	if patch.body != want {
		t.Errorf("body = %s, want exactly %s", patch.body, want)
	}
	if strings.Contains(patch.body, "authorization_header") || strings.Contains(patch.body, "secret") {
		t.Errorf("body must not carry credentials: %s", patch.body)
	}
	for _, marker := range []string{secretMarker, authMarker} {
		if strings.Contains(r.stdout+r.stderr, marker) {
			t.Errorf("output leaked %q", marker)
		}
	}
}

// TestEditSkipsReadBackWhenEventsAndBranchFilterAreGiven checks that the hook
// is read only when Forgejo would otherwise reset a field.
func TestEditSkipsReadBackWhenEventsAndBranchFilterAreGiven(t *testing.T) {
	h := newHarness(t, hookHandler)
	r := h.run(false, "", "webhook", "edit", "7", "-R", "acme/site",
		"--event", "push", "--branch-filter", "release/*")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 1 || h.reqs[0].method != http.MethodPatch {
		t.Fatalf("want a single PATCH: %+v", h.reqs)
	}
	want := `{"branch_filter":"release/*","events":["push"]}`
	if h.reqs[0].body != want {
		t.Errorf("body = %s, want exactly %s", h.reqs[0].body, want)
	}
}

// TestEditChangesOneOfEventsAndBranchFilter checks that the field the user
// did not change still comes from the stored hook.
func TestEditChangesOneOfEventsAndBranchFilter(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"event only", []string{"--event", "issues"}, `{"branch_filter":"main","events":["issues"]}`},
		{"branch filter only", []string{"--branch-filter", "dev"}, `{"branch_filter":"dev","events":["push","pull_request"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, hookHandler)
			args := append([]string{"webhook", "edit", "7", "-R", "acme/site"}, tc.args...)
			r := h.run(false, "", args...)
			if r.code != fjoerr.ExitOK {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
			if len(h.reqs) != 2 || h.reqs[1].body != tc.want {
				t.Errorf("requests: %+v, want PATCH body %s", h.reqs, tc.want)
			}
		})
	}
}

// TestEditResendsReviewEventsUnderTheNameForgejoAccepts covers a hook that
// listens only to pull request reviews: Forgejo reports it as
// pull_request_review_approved/_rejected but accepts just pull_request_review.
func TestEditResendsReviewEventsUnderTheNameForgejoAccepts(t *testing.T) {
	reviewHook := `{"id":7,"type":"forgejo","url":"https://ci.example.com/hook","content_type":"json",` +
		`"active":true,"events":["push","pull_request_review_approved","pull_request_review_rejected"],` +
		`"branch_filter":"","config":{"content_type":"json","url":"https://ci.example.com/hook"}}`
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodPatch {
			fmt.Fprint(w, reviewHook)
			return
		}
		hookHandler(w, r)
	})
	r := h.run(false, "", "webhook", "edit", "7", "-R", "acme/site", "--active=false")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	want := `{"active":false,"branch_filter":"","events":["push","pull_request_review"]}`
	if len(h.reqs) != 2 || h.reqs[1].body != want {
		t.Errorf("requests: %+v, want PATCH body %s", h.reqs, want)
	}
}

func TestDeleteConfirmation(t *testing.T) {
	t.Run("off-TTY requires --yes", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(false, "", "webhook", "delete", "7", "-R", "acme/site")
		if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "requires --yes") {
			t.Errorf("exit %d, stderr %q", r.code, r.stderr)
		}
		if len(h.reqs) != 0 {
			t.Errorf("unconfirmed delete sent requests: %+v", h.reqs)
		}
	})
	t.Run("off-TTY with --yes deletes", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(false, "", "webhook", "delete", "7", "-R", "acme/site", "--yes")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if h.count(http.MethodDelete, hookPath) != 1 {
			t.Errorf("requests: %+v", h.reqs)
		}
	})
	t.Run("TTY prompts and deletes on yes", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(true, "y\n", "webhook", "delete", "7", "-R", "acme/site")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		prompt := "? Delete webhook 7 from " + h.host() + "/acme/site? (y/N)"
		if !strings.Contains(r.stderr, prompt) {
			t.Errorf("stderr %q misses the prompt %q", r.stderr, prompt)
		}
		if !strings.Contains(r.stderr, "✓ Deleted webhook 7") {
			t.Errorf("stderr %q misses the report", r.stderr)
		}
		if h.count(http.MethodDelete, hookPath) != 1 {
			t.Errorf("requests: %+v", h.reqs)
		}
	})
	t.Run("TTY declines", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(true, "n\n", "webhook", "delete", "7", "-R", "acme/site")
		if r.code != fjoerr.ExitCancel {
			t.Errorf("exit %d, want %d (stderr %q)", r.code, fjoerr.ExitCancel, r.stderr)
		}
		if h.count(http.MethodDelete, hookPath) != 0 {
			t.Errorf("declined delete sent a DELETE: %+v", h.reqs)
		}
	})
}

// TestTestCommandReportsQueuedDelivery pins that a 204 answer is reported as
// a queued delivery, never as a succeeded one.
func TestTestCommandReportsQueuedDelivery(t *testing.T) {
	t.Run("TTY", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(true, "", "webhook", "test", "7", "-R", "acme/site")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if !strings.Contains(r.stderr, "Queued test delivery for webhook 7 in acme/site") {
			t.Errorf("stderr = %q", r.stderr)
		}
		if strings.Contains(r.stderr, "succeed") || strings.Contains(r.stderr, "delivered") {
			t.Errorf("a 204 means queued, not succeeded: %q", r.stderr)
		}
		if h.count(http.MethodPost, testsPath) != 1 {
			t.Errorf("requests: %+v", h.reqs)
		}
	})
	t.Run("pipe is silent", func(t *testing.T) {
		h := newHarness(t, hookHandler)
		r := h.run(false, "", "webhook", "test", "7", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "" || r.stderr != "" {
			t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		if h.count(http.MethodPost, testsPath) != 1 {
			t.Errorf("requests: %+v", h.reqs)
		}
	})
}

// evilHook returns the hook JSON the sanitization test serves: every
// server-provided string carries terminal control sequences as real control
// bytes, which encoding/json escapes on the wire. The values stay short so
// the TTY table needs no truncation.
func evilHook(t *testing.T) string {
	t.Helper()
	esc := string(rune(0x1b))
	b, err := json.Marshal(map[string]any{
		"id":                   7,
		"type":                 "forgejo" + esc + "[2J",
		"url":                  "https://x.io/" + esc + "[31mhook",
		"content_type":         "json",
		"active":               true,
		"events":               []string{"push" + esc + "[31m"},
		"branch_filter":        "main\r\n" + esc + "[8m",
		"config":               map[string]string{"content_type": "json", "note": "a" + string(rune(0x07)) + "b"},
		"authorization_header": "",
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func evilHandler(t *testing.T) http.HandlerFunc {
	body := evilHook(t)
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == hooksPath:
			fmt.Fprint(w, "["+body+"]")
		case r.Method == http.MethodGet && r.URL.Path == hookPath:
			fmt.Fprint(w, body)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"not found"}`)
		}
	}
}

// TestServerControlSequencesAreSanitized proves that control sequences in
// server strings never reach the terminal as raw bytes: they are collapsed to
// one line and rendered in caret notation instead.
func TestServerControlSequencesAreSanitized(t *testing.T) {
	for _, tc := range []struct {
		name string
		tty  bool
		args []string
	}{
		{"view raw", false, []string{"webhook", "view", "7", "-R", "acme/site"}},
		{"view TTY detail", true, []string{"webhook", "view", "7", "-R", "acme/site"}},
		{"view JSON", false, []string{"webhook", "view", "7", "-R", "acme/site", "--json", allHookFields}},
		{"list TSV", false, []string{"webhook", "list", "-R", "acme/site"}},
		{"list TTY table", true, []string{"webhook", "list", "-R", "acme/site"}},
		{"list JSON", false, []string{"webhook", "list", "-R", "acme/site", "--json", allHookFields}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, evilHandler(t))
			r := h.run(tc.tty, "", tc.args...)
			if r.code != fjoerr.ExitOK {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
			out := r.stdout + r.stderr
			for _, raw := range []string{"\x1b", "\r", "\x07", `\u001b`, `\u0007`, `\r`} {
				if strings.Contains(out, raw) {
					t.Errorf("output contains the raw control sequence %q:\n%q", raw, out)
				}
			}
			if !strings.Contains(r.stdout, "^[") {
				t.Errorf("expected caret notation for the escape byte:\n%q", r.stdout)
			}
		})
	}
}

// TestEmptyFlagValuesAreRejected pins the usage errors for --event "",
// --secret-file "" and --auth-header-file "" on both create and edit: each
// must fail with exit 10 before any API request is sent.
func TestEmptyFlagValuesAreRejected(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"create --event empty", []string{"webhook", "create", "-R", "acme/site", "--url", "https://ci.example.com/hook", "--event", ""}, "--event cannot be empty"},
		{"create --secret-file empty", []string{"webhook", "create", "-R", "acme/site", "--url", "https://ci.example.com/hook", "--secret-file", ""}, "--secret-file cannot be empty"},
		{"create --auth-header-file empty", []string{"webhook", "create", "-R", "acme/site", "--url", "https://ci.example.com/hook", "--auth-header-file", ""}, "--auth-header-file cannot be empty"},
		{"edit --event empty", []string{"webhook", "edit", "7", "-R", "acme/site", "--event", ""}, "--event cannot be empty"},
		{"edit --secret-file empty", []string{"webhook", "edit", "7", "-R", "acme/site", "--secret-file", ""}, "--secret-file cannot be empty"},
		{"edit --auth-header-file empty", []string{"webhook", "edit", "7", "-R", "acme/site", "--auth-header-file", ""}, "--auth-header-file cannot be empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, hookHandler)
			r := h.run(false, "", tc.args...)
			if r.code != fjoerr.ExitUsage {
				t.Errorf("exit %d, want %d (stderr %q)", r.code, fjoerr.ExitUsage, r.stderr)
			}
			if !strings.Contains(r.stderr, tc.wantErr) {
				t.Errorf("stderr = %q, want substring %q", r.stderr, tc.wantErr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("rejected invocation sent requests: %+v", h.reqs)
			}
		})
	}
}
