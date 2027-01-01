package secret_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/prompt"
)

const setMarker = "set-LEAK-MARKER"

type fakePrompter struct {
	password      string
	input         string
	passwordAsked []string
	inputAsked    []string
}

var _ prompt.Prompter = (*fakePrompter)(nil)

func (p *fakePrompter) Input(message string) (string, error) {
	p.inputAsked = append(p.inputAsked, message)
	return p.input, nil
}

func (p *fakePrompter) Password(message string) (string, error) {
	p.passwordAsked = append(p.passwordAsked, message)
	return p.password, nil
}

func (p *fakePrompter) Select(string, []string) (int, error) { return 0, nil }

func writeSetFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertSetRequest(t *testing.T, h *harness, path, value string) {
	t.Helper()
	if len(h.reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(h.reqs))
	}
	r := h.reqs[0]
	wantBody := `{"data":` + strconv.Quote(value) + `}`
	if r.method != http.MethodPut || r.path != path || r.query != "" || r.body != wantBody {
		t.Errorf("request = %s %s?%s body %s, want PUT %s with empty query and body %s", r.method, r.path, r.query, r.body, path, wantBody)
	}
}

func assertSetNoLeak(t *testing.T, r runResult, value string) {
	t.Helper()
	for _, marker := range []string{value, "LEAK-MARKER"} {
		if strings.Contains(r.stdout, marker) || strings.Contains(r.stderr, marker) {
			t.Errorf("output leaked %q:\nstdout:\n%s\nstderr:\n%s", marker, r.stdout, r.stderr)
		}
	}
}

func TestSecretSetCreatedAndUpdated(t *testing.T) {
	cases := []struct {
		status int
		action string
	}{
		{http.StatusCreated, "Created"},
		{http.StatusNoContent, "Updated"},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status) })
			path := writeSetFile(t, setMarker+"\n")
			r := h.run(true, "", "secret", "set", "TOKEN", "-R", "acme/site", "--body-file", path)
			if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "✓ "+tc.action+" secret TOKEN") {
				t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			assertSetRequest(t, h, secretsPath+"/TOKEN", setMarker)
			assertSetNoLeak(t, r, setMarker)
		})
	}
}

func TestSecretSetStdin(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"omitted file", []string{"secret", "set", "TOKEN", "-R", "acme/site"}},
		{"dash", []string{"secret", "set", "TOKEN", "-R", "acme/site", "--body-file", "-"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			r := h.run(false, setMarker+"\r\n", tc.args...)
			if r.code != fjoerr.ExitOK || r.stdout != "" || r.stderr != "" {
				t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			assertSetRequest(t, h, secretsPath+"/TOKEN", setMarker)
			assertSetNoLeak(t, r, setMarker)
		})
	}
}

func TestSecretSetPromptAndEscapedName(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	p := &fakePrompter{password: setMarker + "\n"}
	h.configure = func(f *app.Factory) { f.Prompter = p }
	r := h.run(true, "", "secret", "set", "space slash/name", "-R", "acme/site")
	if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "✓ Created secret space slash/name") {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
	assertSetRequest(t, h, secretsPath+"/space%20slash%2Fname", setMarker)
	assertSetNoLeak(t, r, setMarker)
	if len(p.passwordAsked) != 1 || p.passwordAsked[0] != "Enter the repository secret:" {
		t.Errorf("password prompts = %q, want one hidden repository-secret prompt", p.passwordAsked)
	}
	if len(p.inputAsked) != 0 {
		t.Errorf("visible input prompts = %q, want none", p.inputAsked)
	}
}

func TestSecretSetValidation(t *testing.T) {
	emptyFile := writeSetFile(t, "")
	oversized := setMarker + strings.Repeat("x", 64<<10)
	base := func(name string, extra ...string) []string {
		return append([]string{"secret", "set", name, "-R", "acme/site"}, extra...)
	}
	cases := []struct {
		name  string
		tty   bool
		stdin string
		args  []string
		want  string
		leak  string
	}{
		{name: "empty name", stdin: setMarker, args: base(""), want: "secret name must not be empty", leak: setMarker},
		{name: "whitespace name", stdin: setMarker, args: base(" \t"), want: "secret name must not be empty", leak: setMarker},
		{name: "explicit empty file", stdin: setMarker, args: base("TOKEN", "--body-file", ""), want: "--body-file cannot be empty", leak: setMarker},
		{name: "dash on terminal", tty: true, args: base("TOKEN", "--body-file", "-"), want: "standard input is a terminal"},
		{name: "body flag", stdin: setMarker, args: base("TOKEN", "--body", "value"), want: "unknown flag: --body", leak: setMarker},
		{name: "value flag", stdin: setMarker, args: base("TOKEN", "--value", "value"), want: "unknown flag: --value", leak: setMarker},
		{name: "secret flag", stdin: setMarker, args: base("TOKEN", "--secret", "value"), want: "unknown flag: --secret", leak: setMarker},
		{name: "json flag", stdin: setMarker, args: base("TOKEN", "--json", "name"), want: "unknown flag: --json", leak: setMarker},
		{name: "empty stdin", stdin: "\r\n", args: base("TOKEN"), want: "repository secret from standard input is empty"},
		{name: "empty file", args: base("TOKEN", "--body-file", emptyFile), want: "is empty"},
		{name: "oversized stdin", stdin: oversized, args: base("TOKEN"), want: "larger than 64 KiB", leak: oversized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			r := h.run(tc.tty, tc.stdin, tc.args...)
			if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit = %d, want %d and error containing %q; stdout = %q, stderr = %q", r.code, fjoerr.ExitUsage, tc.want, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
			assertSetNoLeak(t, r, setMarker)
			if tc.leak != "" && tc.leak != setMarker {
				assertSetNoLeak(t, r, tc.leak)
			}
		})
	}
}

func TestSecretSetErrors(t *testing.T) {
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
				fmt.Fprintf(w, `{"message":%q}`, "set server text "+setMarker)
			})
			path := writeSetFile(t, setMarker)
			r := h.run(true, "", "secret", "set", "TOKEN", "-R", "acme/site", "--body-file", path, "--debug")
			if r.code != tc.want || !strings.Contains(r.stderr, "set server text") {
				t.Errorf("exit = %d, want %d; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if strings.Contains(r.stderr, "Created secret") || strings.Contains(r.stderr, "Updated secret") {
				t.Errorf("error reported a successful action: %q", r.stderr)
			}
			assertSetNoLeak(t, r, setMarker)
			if h.count(http.MethodPut, secretsPath+"/TOKEN") != 1 || len(h.reqs) != 1 {
				t.Errorf("requests = %+v, want one PUT", h.reqs)
			}
		})
	}
}

func TestSecretSetDebugDoesNotLeak(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, setMarker)
	})
	path := writeSetFile(t, setMarker)
	r := h.run(false, "", "secret", "set", "TOKEN", "-R", "acme/site", "--body-file", path, "--debug")
	if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "http request") {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
	assertSetRequest(t, h, secretsPath+"/TOKEN", setMarker)
	assertSetNoLeak(t, r, setMarker)
}

func TestSecretSetShortValues(t *testing.T) {
	values := []struct {
		name  string
		value string
	}{
		{name: "one byte", value: "~"},
		{name: "two bytes", value: "é"},
		{name: "three bytes", value: "Q7z"},
	}
	inputs := []struct {
		name string
		mode string
		tty  bool
	}{
		{name: "file", mode: "file"},
		{name: "stdin", mode: "stdin"},
		{name: "hidden prompt", mode: "prompt", tty: true},
	}
	for _, input := range inputs {
		for _, value := range values {
			t.Run(input.name+"/"+value.name, func(t *testing.T) {
				h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprintf(w, `{"message":%q}`, "server echo "+value.value)
				})
				args := []string{"secret", "set", "TOKEN", "-R", "acme/site"}
				var stdin string
				var p *fakePrompter
				switch input.mode {
				case "file":
					args = append(args, "--body-file", writeSetFile(t, value.value))
				case "stdin":
					stdin = value.value
				case "prompt":
					p = &fakePrompter{password: value.value}
					h.configure = func(f *app.Factory) { f.Prompter = p }
				}
				r := h.run(input.tty, stdin, args...)
				if r.code != fjoerr.ExitUsage || r.stderr != "error: repository secret must be at least 4 bytes\n" {
					t.Errorf("exit = %d, stdout = %q, stderr = %q; want usage exit and exact minimum-length error", r.code, r.stdout, r.stderr)
				}
				if len(h.reqs) != 0 {
					t.Errorf("requests = %+v, want none", h.reqs)
				}
				if strings.Contains(r.stdout, value.value) || strings.Contains(r.stderr, value.value) {
					t.Errorf("short value leaked: stdout = %q, stderr = %q", r.stdout, r.stderr)
				}
				if p != nil {
					if len(p.passwordAsked) != 1 || p.passwordAsked[0] != "Enter the repository secret:" {
						t.Errorf("password prompts = %q, want one hidden prompt", p.passwordAsked)
					}
					if len(p.inputAsked) != 0 {
						t.Errorf("visible input prompts = %q, want none", p.inputAsked)
					}
				}
			})
		}
	}

	for _, tc := range []struct {
		name  string
		value string
	}{
		{name: "four bytes", value: "ABCD"},
		{name: "two runes four bytes", value: "éé"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			path := writeSetFile(t, tc.value)
			r := h.run(false, "", "secret", "set", "TOKEN", "-R", "acme/site", "--body-file", path)
			if r.code != fjoerr.ExitOK {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			assertSetRequest(t, h, secretsPath+"/TOKEN", tc.value)
			assertSetNoLeak(t, r, tc.value)
		})
	}
}
