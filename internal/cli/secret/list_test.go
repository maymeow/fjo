package secret_test

import (
	"context"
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

const secretsPath = "/api/v1/repos/acme/site/actions/secrets"

type recordedRequest struct {
	method string
	path   string
	query  string
	body   string
}

type harness struct {
	t         *testing.T
	srv       *httptest.Server
	reqs      []recordedRequest
	configure func(*app.Factory)
}

func newHarness(t *testing.T, handler http.HandlerFunc) *harness {
	t.Helper()
	h := &harness{t: t}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		h.reqs = append(h.reqs, recordedRequest{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, string(body)})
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

type runResult struct {
	code           fjoerr.ExitCode
	stdout, stderr string
}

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
	if h.configure != nil {
		h.configure(f)
	}
	code := cli.Run(context.Background(), f, args)
	return runResult{code, out.String(), errOut.String()}
}

func (h *harness) count(method, path string) int {
	n := 0
	for _, r := range h.reqs {
		if r.method == method && r.path == path {
			n++
		}
	}
	return n
}

func normalListHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.EscapedPath() != secretsPath {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"unexpected request"}`)
		return
	}
	fmt.Fprint(w, `[{"name":"TOKEN","created_at":"2026-01-02T15:04:05Z"}]`)
}

func TestSecretListTableAndEmpty(t *testing.T) {
	t.Run("TTY table", func(t *testing.T) {
		h := newHarness(t, normalListHandler)
		r := h.run(true, "", "secret", "list", "-R", "acme/site", "--no-pager")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		for _, want := range []string{"NAME", "CREATED", "TOKEN"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("stdout missing %q:\n%s", want, r.stdout)
			}
		}
	})

	t.Run("TSV", func(t *testing.T) {
		h := newHarness(t, normalListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "TOKEN\t2026-01-02T15:04:05Z\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("empty", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) })
		r := h.run(false, "", "secret", "list", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "" || !strings.Contains(r.stderr, "repository acme/site has no secrets") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("invalid limit", func(t *testing.T) {
		h := newHarness(t, normalListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--limit", "0")
		if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "invalid --limit") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if h.count(http.MethodGet, secretsPath) != 0 {
			t.Error("invalid limit sent a request")
		}
	})
}

func TestSecretListLimit(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		h := newHarness(t, normalListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if len(h.reqs) != 1 || h.reqs[0].query != "limit=30" {
			t.Errorf("requests = %+v, want one with limit=30", h.reqs)
		}
	})

	t.Run("limited stops before next page", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `[{"name":"SECOND"}]`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<https://%s%s?page=2&limit=1>; rel="next"`, r.Host, secretsPath))
			normalListHandler(w, r)
		})
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--limit", "1")
		if r.code != fjoerr.ExitOK || r.stdout != "TOKEN\t2026-01-02T15:04:05Z\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if len(h.reqs) != 1 || h.reqs[0].query != "limit=1" {
			t.Errorf("requests = %+v, want one with limit=1", h.reqs)
		}
	})
}

const (
	listDataMarker  = "list-data-LEAK-MARKER"
	listValueMarker = "list-value-LEAK-MARKER"
)

func leakyListHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.EscapedPath() != secretsPath {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"unexpected request"}`)
		return
	}
	fmt.Fprintf(w, `[{"name":"TOKEN","created_at":"2026-01-02T15:04:05Z","data":%q,"value":%q}]`, listDataMarker, listValueMarker)
}

func assertListNoLeak(t *testing.T, r runResult) {
	t.Helper()
	for _, marker := range []string{listDataMarker, listValueMarker, "LEAK-MARKER"} {
		if strings.Contains(r.stdout, marker) || strings.Contains(r.stderr, marker) {
			t.Errorf("output leaked %q:\nstdout:\n%s\nstderr:\n%s", marker, r.stdout, r.stderr)
		}
	}
}

func TestSecretListStructuredOutput(t *testing.T) {
	t.Run("TTY table", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(true, "", "secret", "list", "-R", "acme/site", "--no-pager")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stdout, "NAME") || !strings.Contains(r.stdout, "TOKEN") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertListNoLeak(t, r)
	})

	t.Run("JSON golden", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "createdAt,name")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "list.json.golden"))
		if err != nil {
			t.Fatal(err)
		}
		if r.stdout != string(want) {
			t.Errorf("JSON = %q, want %q", r.stdout, want)
		}
		assertListNoLeak(t, r)
	})

	t.Run("JSON TTY", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(true, "", "secret", "list", "-R", "acme/site", "--json", "createdAt,name")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stdout, `"createdAt": "2026-01-02T15:04:05Z"`) || !strings.Contains(r.stdout, `"name": "TOKEN"`) {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertListNoLeak(t, r)
	})

	t.Run("jq", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "name", "--jq", ".[0].name")
		if r.code != fjoerr.ExitOK || r.stdout != "TOKEN\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertListNoLeak(t, r)
	})

	t.Run("template", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "name", "--template", `{{range .}}{{.name}}{{"\n"}}{{end}}`)
		if r.code != fjoerr.ExitOK || r.stdout != "TOKEN\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertListNoLeak(t, r)
	})

	t.Run("debug", func(t *testing.T) {
		h := newHarness(t, leakyListHandler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--debug")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "http request") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertListNoLeak(t, r)
	})
}

func TestSecretListEmptyJSON(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) })
	r := h.run(false, "", "secret", "ls", "-R", "acme/site", "--json", "createdAt,name")
	if r.code != fjoerr.ExitOK || r.stdout != "[]\n" || r.stderr != "" {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
}

func TestSecretListRejectsValueField(t *testing.T) {
	h := newHarness(t, normalListHandler)
	r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "value")
	if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "Unknown JSON field") {
		t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
	}
	if h.count(http.MethodGet, secretsPath) != 0 {
		t.Error("invalid JSON field sent a request")
	}
}

func TestSecretListSanitizesName(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"name":"BAD\n\u001b[2J"}]`)
	}
	t.Run("TTY", func(t *testing.T) {
		h := newHarness(t, handler)
		r := h.run(true, "", "secret", "list", "-R", "acme/site", "--no-pager")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stdout, "NAME") || !strings.Contains(r.stdout, "CREATED") || !strings.Contains(r.stdout, "BAD ^[[2J") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stdout, "\x1b") || strings.Contains(r.stdout, "BAD\n") {
			t.Errorf("unsanitized name in %q", r.stdout)
		}
	})

	t.Run("TSV missing timestamp", func(t *testing.T) {
		h := newHarness(t, handler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "BAD ^[[2J\t\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		h := newHarness(t, handler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "name")
		if r.code != fjoerr.ExitOK || r.stdout != "[{\"name\":\"BAD ^[[2J\"}]\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("jq", func(t *testing.T) {
		h := newHarness(t, handler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "name", "--jq", ".[0].name")
		if r.code != fjoerr.ExitOK || r.stdout != "BAD ^[[2J\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("template", func(t *testing.T) {
		h := newHarness(t, handler)
		r := h.run(false, "", "secret", "list", "-R", "acme/site", "--json", "name", "--template", `{{range .}}{{.name}}{{"\n"}}{{end}}`)
		if r.code != fjoerr.ExitOK || r.stdout != "BAD ^[[2J\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})
}

func TestSecretListErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   fjoerr.ExitCode
	}{
		{"bad request", http.StatusBadRequest, fjoerr.ExitError},
		{"public forbidden", http.StatusForbidden, fjoerr.ExitForbidden},
		{"private missing", http.StatusNotFound, fjoerr.ExitNotFound},
		{"conflict", http.StatusConflict, fjoerr.ExitConflict},
		{"invalid", http.StatusUnprocessableEntity, fjoerr.ExitConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"list server text"}`)
			})
			r := h.run(false, "", "secret", "list", "-R", "acme/site")
			if r.code != tc.want || !strings.Contains(r.stderr, "list server text") {
				t.Errorf("exit = %d, want %d; stderr = %q", r.code, tc.want, r.stderr)
			}
			if h.count(http.MethodGet, secretsPath) != 1 {
				t.Errorf("requests = %d, want 1", h.count(http.MethodGet, secretsPath))
			}
		})
	}
}

func TestSecretListSanitizesError(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"bad\u001b[2J"}`)
	})
	r := h.run(false, "", "secret", "list", "-R", "acme/site")
	if r.code != fjoerr.ExitError || !strings.Contains(r.stderr, "bad^[[2J") {
		t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "\x1b") {
		t.Errorf("unsanitized server error in %q", r.stderr)
	}
}
