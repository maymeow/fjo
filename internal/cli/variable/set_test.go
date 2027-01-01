package variable_test

import (
	"errors"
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

const emptyVariableValueError = `error: variable value must not be empty; pass --body "" to explicitly set an empty value` + "\n"
const variablePromptRefusedError = "error: cannot prompt for the variable value when not running interactively\n" +
	"hint: pass the value with --body or --body-file, or pipe it to standard input\n"

type fakePrompter struct {
	input         string
	inputAsked    []string
	passwordAsked []string
}

var _ prompt.Prompter = (*fakePrompter)(nil)

func (p *fakePrompter) Input(message string) (string, error) {
	p.inputAsked = append(p.inputAsked, message)
	return p.input, nil
}

func (p *fakePrompter) Password(message string) (string, error) {
	p.passwordAsked = append(p.passwordAsked, message)
	return "unexpected-password", nil
}

func (p *fakePrompter) Select(string, []string) (int, error) { return 0, nil }

func disableVariablePrompt(f *app.Factory) {
	getenv := f.Getenv
	f.Getenv = func(key string) string {
		if key == "FJO_PROMPT_DISABLED" {
			return "1"
		}
		return getenv(key)
	}
	f.IO.SetGetenv(f.Getenv)
}

func writeVariableValueFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "value.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertVariableSetRequest(t *testing.T, h *harness, method, path, value string) {
	t.Helper()
	assertVariableSetSequence(t, h, []string{method}, path, value)
}

func assertVariableSetSequence(t *testing.T, h *harness, methods []string, path, value string) {
	t.Helper()
	if len(h.reqs) != len(methods) {
		t.Fatalf("requests = %d, want %d: %+v", len(h.reqs), len(methods), h.reqs)
	}
	wantBody := `{"value":` + strconv.Quote(value) + `}`
	for i, method := range methods {
		r := h.reqs[i]
		if r.method != method || r.path != path || r.query != "" || r.body != wantBody {
			t.Errorf("request %d = %s %s?%s body %s, want %s %s with empty query and body %s", i, r.method, r.path, r.query, r.body, method, path, wantBody)
		}
	}
}

func TestVariableSetPost(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusNoContent} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
			r := h.run(true, "", "variable", "set", "space slash/name", "-R", "acme/site", "--body", "abc")
			if r.code != fjoerr.ExitOK || r.stdout != "" || !strings.Contains(r.stderr, "✓ Created variable space slash/name") {
				t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/space%20slash%2Fname", "abc")
		})
	}

	t.Run("non-TTY silent", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
		if r.code != fjoerr.ExitOK || r.stdout != "" || r.stderr != "" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "abc")
	})

	t.Run("explicit empty body", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "")
	})

	t.Run("body preserved exactly", func(t *testing.T) {
		const value = "  first\n\n"
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", value)
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", value)
	})

	t.Run("debug metadata excludes value", func(t *testing.T) {
		const value = "debug-variable-marker"
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", value, "--debug")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "http request") {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if strings.Contains(r.stdout, value) || strings.Contains(r.stderr, value) {
			t.Errorf("debug output contains value: stdout = %q, stderr = %q", r.stdout, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", value)
	})
}

func TestVariableSetInput(t *testing.T) {
	t.Run("file trims trailing newlines", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		path := writeVariableValueFile(t, "file-value\r\n")
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body-file", path)
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "file-value")
	})

	t.Run("explicit dash reads stdin", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "stdin-value\r\n", "variable", "set", "TOKEN", "-R", "acme/site", "--body-file", "-")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "stdin-value")
	})

	t.Run("explicit dash reads stdin on TTY", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(true, "tty-stdin\n", "variable", "set", "TOKEN", "-R", "acme/site", "--body-file", "-")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "tty-stdin")
	})

	t.Run("omitted flags read non-TTY stdin", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "omitted-value\n", "variable", "set", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "omitted-value")
	})

	t.Run("omitted flags use visible TTY prompt", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		p := &fakePrompter{input: "prompt-value\r\n"}
		h.configure = func(f *app.Factory) { f.Prompter = p }
		r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "prompt-value")
		if len(p.inputAsked) != 1 || p.inputAsked[0] != "Paste your variable" {
			t.Errorf("input prompts = %q, want one visible prompt", p.inputAsked)
		}
		if len(p.passwordAsked) != 0 {
			t.Errorf("password prompts = %q, want none", p.passwordAsked)
		}
	})

	t.Run("other whitespace is preserved", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		path := writeVariableValueFile(t, " \t")
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body-file", path)
		if r.code != fjoerr.ExitOK {
			t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", " \t")
	})
}

func TestVariableSetPromptRefused(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*app.Factory)
	}{
		{name: "stdout piped", configure: func(f *app.Factory) { f.IO.SetTTY(true, false, false) }},
		{name: "prompt disabled", configure: disableVariablePrompt},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			p := &fakePrompter{input: "prompt-value"}
			h.configure = func(f *app.Factory) {
				f.Prompter = p
				tc.configure(f)
			}
			r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site")
			if r.code != fjoerr.ExitUsage || r.stdout != "" || r.stderr != variablePromptRefusedError {
				t.Errorf("exit = %d, stdout = %q, stderr = %q; want exact prompt refusal", r.code, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
			if len(p.inputAsked) != 0 || len(p.passwordAsked) != 0 {
				t.Errorf("prompted despite refusal: input = %q, password = %q", p.inputAsked, p.passwordAsked)
			}
		})
	}
}

func TestVariableSetPromptDisabledDash(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	p := &fakePrompter{input: "prompt-value"}
	h.configure = func(f *app.Factory) {
		f.Prompter = p
		disableVariablePrompt(f)
	}
	r := h.run(true, "dash-value\n", "variable", "set", "TOKEN", "-R", "acme/site", "--body-file", "-")
	if r.code != fjoerr.ExitOK || r.stdout != "" {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
	assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "dash-value")
	if len(p.inputAsked) != 0 || len(p.passwordAsked) != 0 {
		t.Errorf("explicit stdin prompted: input = %q, password = %q", p.inputAsked, p.passwordAsked)
	}
}

func TestVariableSetInputRejectsEmpty(t *testing.T) {
	tests := []struct {
		name string
		mode string
		raw  string
		tty  bool
	}{
		{name: "empty file", mode: "file"},
		{name: "newline file", mode: "file", raw: "\r\n"},
		{name: "omitted stdin", mode: "omit"},
		{name: "dash stdin", mode: "dash"},
		{name: "dash stdin on TTY", mode: "dash", tty: true},
		{name: "empty prompt", mode: "prompt", raw: "\r\n", tty: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			args := []string{"variable", "set", "TOKEN", "-R", "acme/site"}
			var stdin string
			var p *fakePrompter
			switch tc.mode {
			case "file":
				args = append(args, "--body-file", writeVariableValueFile(t, tc.raw))
			case "dash":
				args = append(args, "--body-file", "-")
				stdin = tc.raw
			case "omit":
				stdin = tc.raw
			case "prompt":
				p = &fakePrompter{input: tc.raw}
				h.configure = func(f *app.Factory) { f.Prompter = p }
			}
			r := h.run(tc.tty, stdin, args...)
			if r.code != fjoerr.ExitUsage || r.stderr != emptyVariableValueError {
				t.Errorf("exit = %d, stdout = %q, stderr = %q; want exact empty-value error", r.code, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
			if p != nil {
				if len(p.inputAsked) != 1 || p.inputAsked[0] != "Paste your variable" {
					t.Errorf("input prompts = %q, want one visible prompt", p.inputAsked)
				}
				if len(p.passwordAsked) != 0 {
					t.Errorf("password prompts = %q, want none", p.passwordAsked)
				}
			}
		})
	}
}

func TestVariableSetInputValidation(t *testing.T) {
	base := func(name string, extra ...string) []string {
		return append([]string{"variable", "set", name, "-R", "acme/site"}, extra...)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "empty name", args: base("", "--body", "abc"), want: "variable name must not be empty"},
		{name: "whitespace name", args: base(" \t", "--body", "abc"), want: "variable name must not be empty"},
		{name: "missing name", args: []string{"variable", "set", "-R", "acme/site", "--body", "abc"}, want: "accepts 1 arg(s), received 0"},
		{name: "extra name", args: []string{"variable", "set", "ONE", "TWO", "-R", "acme/site", "--body", "abc"}, want: "accepts 1 arg(s), received 2"},
		{name: "source conflict", args: base("TOKEN", "--body", "abc", "--body-file", missing), want: "--body and --body-file cannot be used together"},
		{name: "empty body file", args: base("TOKEN", "--body-file", ""), want: "--body-file cannot be empty"},
		{name: "update flag", args: base("TOKEN", "--body", "abc", "--update"), want: "unknown flag: --update"},
		{name: "json flag", args: base("TOKEN", "--body", "abc", "--json", "name"), want: "unknown flag: --json"},
		{name: "editor flag", args: base("TOKEN", "--body", "abc", "--editor"), want: "unknown flag: --editor"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
			r := h.run(false, "", tc.args...)
			if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit = %d, want usage and error containing %q; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		r := h.run(false, "", base("TOKEN", "--body-file", missing)...)
		if r.code != fjoerr.ExitError || !strings.Contains(r.stderr, "read body file") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if len(h.reqs) != 0 {
			t.Errorf("requests = %+v, want none", h.reqs)
		}
	})
}

func TestVariableSetFallback(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusNoContent} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case http.MethodPost:
					w.WriteHeader(http.StatusConflict)
					fmt.Fprint(w, `{"message":"post conflict"}`)
				case http.MethodPut:
					w.WriteHeader(status)
				default:
					w.WriteHeader(http.StatusBadRequest)
				}
			})
			r := h.run(true, "", "variable", "set", "space slash/name", "-R", "acme/site", "--body", "new-value")
			if r.code != fjoerr.ExitOK || r.stdout != "" || !strings.Contains(r.stderr, "✓ Updated variable space slash/name") {
				t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			if strings.Contains(r.stderr, "Created variable") || strings.Contains(r.stderr, "post conflict") {
				t.Errorf("fallback reported the wrong action or initial error: %q", r.stderr)
			}
			assertVariableSetSequence(t, h, []string{http.MethodPost, http.MethodPut}, variablesPath+"/space%20slash%2Fname", "new-value")
		})
	}

	t.Run("non-TTY silent", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
		if r.code != fjoerr.ExitOK || r.stdout != "" || r.stderr != "" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertVariableSetSequence(t, h, []string{http.MethodPost, http.MethodPut}, variablesPath+"/TOKEN", "abc")
	})
}

func TestVariableSetErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   fjoerr.ExitCode
	}{
		{name: "bad request", status: http.StatusBadRequest, want: fjoerr.ExitError},
		{name: "unauthorized", status: http.StatusUnauthorized, want: fjoerr.ExitAuth},
		{name: "forbidden", status: http.StatusForbidden, want: fjoerr.ExitForbidden},
		{name: "missing", status: http.StatusNotFound, want: fjoerr.ExitNotFound},
		{name: "invalid", status: http.StatusUnprocessableEntity, want: fjoerr.ExitConflict},
	}
	for _, tc := range tests {
		t.Run("POST "+tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"post server text"}`)
			})
			r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
			if r.code != tc.want || !strings.Contains(r.stderr, "post server text") {
				t.Errorf("exit = %d, want %d; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if strings.Contains(r.stderr, "Created variable") || strings.Contains(r.stderr, "Updated variable") {
				t.Errorf("error reported success: %q", r.stderr)
			}
			assertVariableSetRequest(t, h, http.MethodPost, variablesPath+"/TOKEN", "abc")
		})

		t.Run("PUT "+tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					w.WriteHeader(http.StatusConflict)
					fmt.Fprint(w, `{"message":"post conflict"}`)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"put server text"}`)
			})
			r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
			if r.code != tc.want || !strings.Contains(r.stderr, "put server text") {
				t.Errorf("exit = %d, want %d; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if strings.Contains(r.stderr, "post conflict") || strings.Contains(r.stderr, "Created variable") || strings.Contains(r.stderr, "Updated variable") {
				t.Errorf("PUT error returned the wrong error or report: %q", r.stderr)
			}
			assertVariableSetSequence(t, h, []string{http.MethodPost, http.MethodPut}, variablesPath+"/TOKEN", "abc")
		})
	}

	t.Run("PUT conflict", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusConflict)
			if r.Method == http.MethodPost {
				fmt.Fprint(w, `{"message":"post conflict"}`)
				return
			}
			fmt.Fprint(w, `{"message":"put conflict"}`)
		})
		r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
		if r.code != fjoerr.ExitConflict || !strings.Contains(r.stderr, "put conflict") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if strings.Contains(r.stderr, "post conflict") || strings.Contains(r.stderr, "Updated variable") {
			t.Errorf("PUT conflict returned the wrong error or report: %q", r.stderr)
		}
		assertVariableSetSequence(t, h, []string{http.MethodPost, http.MethodPut}, variablesPath+"/TOKEN", "abc")
	})

	t.Run("network failure does not fall back", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
		requests := 0
		h.configure = func(f *app.Factory) {
			f.HTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				requests++
				return nil, errors.New("network boom")
			})
		}
		r := h.run(true, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
		if r.code != fjoerr.ExitUnavailable || requests != 1 {
			t.Errorf("exit = %d, requests = %d, stderr = %q; want one failed request", r.code, requests, r.stderr)
		}
		if strings.Contains(r.stderr, "Created variable") || strings.Contains(r.stderr, "Updated variable") {
			t.Errorf("network error reported success: %q", r.stderr)
		}
	})

	t.Run("sanitized server error", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"bad\u001b[2J"}`)
		})
		r := h.run(false, "", "variable", "set", "TOKEN", "-R", "acme/site", "--body", "abc")
		if r.code != fjoerr.ExitError || !strings.Contains(r.stderr, "bad^[[2J") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if strings.Contains(r.stderr, "\x1b") {
			t.Errorf("unsanitized server error in %q", r.stderr)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
