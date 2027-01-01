package variable_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func normalGetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.EscapedPath() != variablesPath+"/TOKEN" {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"unexpected request"}`)
		return
	}
	fmt.Fprint(w, `{"name":"TOKEN","data":"abc","owner_id":42,"repo_id":7}`)
}

func assertVariableGetRequest(t *testing.T, h *harness, path string) {
	t.Helper()
	if len(h.reqs) != 1 {
		t.Fatalf("requests = %d, want 1: %+v", len(h.reqs), h.reqs)
	}
	r := h.reqs[0]
	if r.method != http.MethodGet || r.path != path || r.query != "" || r.body != "" {
		t.Errorf("request = %s %s?%s body %q, want GET %s with empty query and body", r.method, r.path, r.query, r.body, path)
	}
}

func TestVariableGetDefault(t *testing.T) {
	for _, tty := range []bool{false, true} {
		t.Run(fmt.Sprintf("TTY=%t", tty), func(t *testing.T) {
			h := newHarness(t, normalGetHandler)
			r := h.run(tty, "", "variable", "get", "TOKEN", "-R", "acme/site")
			if r.code != fjoerr.ExitOK || r.stdout != "abc\n" || r.stderr != "" {
				t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			assertVariableGetRequest(t, h, variablesPath+"/TOKEN")
		})
	}

	t.Run("multiline", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"name":"TOKEN","data":"first\nsecond\tthird"}`)
		})
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "first\nsecond\tthird\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertVariableGetRequest(t, h, variablesPath+"/TOKEN")
	})

	t.Run("empty", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"name":"TOKEN","data":""}`)
		})
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("existing trailing newline", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"name":"TOKEN","data":"abc\n"}`)
		})
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "abc\n\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("escaped name", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"name":"space slash/name","data":"abc"}`)
		})
		r := h.run(false, "", "variable", "get", "space slash/name", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "abc\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertVariableGetRequest(t, h, variablesPath+"/space%20slash%2Fname")
	})
}

func TestVariableGetStructuredOutput(t *testing.T) {
	t.Run("JSON object", func(t *testing.T) {
		h := newHarness(t, normalGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value")
		want := `{"name":"TOKEN","value":"abc"}` + "\n"
		if r.code != fjoerr.ExitOK || r.stdout != want || r.stderr != "" {
			t.Errorf("exit = %d, stdout = %q, want %q, stderr = %q", r.code, r.stdout, want, r.stderr)
		}
		assertVariableGetRequest(t, h, variablesPath+"/TOKEN")
	})

	t.Run("JSON TTY object", func(t *testing.T) {
		h := newHarness(t, normalGetHandler)
		r := h.run(true, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value")
		want := "{\n  \"name\": \"TOKEN\",\n  \"value\": \"abc\"\n}\n"
		if r.code != fjoerr.ExitOK || r.stdout != want {
			t.Errorf("exit = %d, stdout = %q, want %q, stderr = %q", r.code, r.stdout, want, r.stderr)
		}
	})

	t.Run("jq", func(t *testing.T) {
		h := newHarness(t, normalGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value", "--jq", ".value")
		if r.code != fjoerr.ExitOK || r.stdout != "abc\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("template", func(t *testing.T) {
		h := newHarness(t, normalGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value", "--template", `{{.name}}={{.value}}{{"\n"}}`)
		if r.code != fjoerr.ExitOK || r.stdout != "TOKEN=abc\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
	})
}

func maliciousGetHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, `{"name":"BAD\n\u001b[2J","data":"first\n\u001b[2J\tsecond","owner_id":42,"repo_id":7}`)
}

func TestVariableGetSanitizesAndPreservesStructuredValues(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		h := newHarness(t, maliciousGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || r.stdout != "first\n^[[2J\tsecond\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stdout, "\x1b") {
			t.Errorf("unsanitized default output %q", r.stdout)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		h := newHarness(t, maliciousGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value")
		want := `{"name":"BAD ^[[2J","value":"first\n^[[2J\tsecond"}` + "\n"
		if r.code != fjoerr.ExitOK || r.stdout != want {
			t.Errorf("exit = %d, stdout = %q, want %q, stderr = %q", r.code, r.stdout, want, r.stderr)
		}
		if strings.Contains(r.stdout, "\x1b") {
			t.Errorf("unsanitized JSON output %q", r.stdout)
		}
	})

	t.Run("jq", func(t *testing.T) {
		h := newHarness(t, maliciousGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "value", "--jq", ".value")
		if r.code != fjoerr.ExitOK || r.stdout != "first\n^[[2J\tsecond\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stdout, "\x1b") {
			t.Errorf("unsanitized jq output %q", r.stdout)
		}
	})

	t.Run("template", func(t *testing.T) {
		h := newHarness(t, maliciousGetHandler)
		r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", "name,value", "--template", `{{.name}}={{.value}}{{"\n"}}`)
		if r.code != fjoerr.ExitOK || r.stdout != "BAD ^[[2J=first\n^[[2J\tsecond\n" {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stdout, "\x1b") {
			t.Errorf("unsanitized template output %q", r.stdout)
		}
	})
}

func TestVariableGetValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "empty name", args: []string{"variable", "get", "", "-R", "acme/site"}, want: "variable name must not be empty"},
		{name: "whitespace name", args: []string{"variable", "get", " \t", "-R", "acme/site"}, want: "variable name must not be empty"},
		{name: "missing name", args: []string{"variable", "get", "-R", "acme/site"}, want: "accepts 1 arg(s), received 0"},
		{name: "extra name", args: []string{"variable", "get", "ONE", "TWO", "-R", "acme/site"}, want: "accepts 1 arg(s), received 2"},
		{name: "pager flag", args: []string{"variable", "get", "TOKEN", "-R", "acme/site", "--no-pager"}, want: "unknown flag: --no-pager"},
		{name: "JSON without fields", args: []string{"variable", "get", "TOKEN", "-R", "acme/site", "--json"}, want: "Specify one or more comma-separated fields"},
		{name: "jq without JSON", args: []string{"variable", "get", "TOKEN", "-R", "acme/site", "--jq", ".value"}, want: "--jq cannot be used without --json"},
		{name: "template without JSON", args: []string{"variable", "get", "TOKEN", "-R", "acme/site", "--template", "{{.value}}"}, want: "--template cannot be used without --json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, normalGetHandler)
			r := h.run(false, "", tc.args...)
			if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit = %d, want usage and error containing %q; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
		})
	}
}

func TestVariableGetRejectsFields(t *testing.T) {
	for _, field := range []string{"data", "owner_id", "repo_id", "ownerId", "repoId"} {
		t.Run(field, func(t *testing.T) {
			h := newHarness(t, normalGetHandler)
			r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site", "--json", field)
			if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "Unknown JSON field") {
				t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
		})
	}
}

func TestVariableGetErrors(t *testing.T) {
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
				fmt.Fprint(w, `{"message":"get server text"}`)
			})
			r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
			if r.code != tc.want || !strings.Contains(r.stderr, "get server text") {
				t.Errorf("exit = %d, want %d; stderr = %q", r.code, tc.want, r.stderr)
			}
			assertVariableGetRequest(t, h, variablesPath+"/TOKEN")
		})
	}
}

func TestVariableGetSanitizesError(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"bad\u001b[2J"}`)
	})
	r := h.run(false, "", "variable", "get", "TOKEN", "-R", "acme/site")
	if r.code != fjoerr.ExitError || !strings.Contains(r.stderr, "bad^[[2J") {
		t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "\x1b") {
		t.Errorf("unsanitized server error in %q", r.stderr)
	}
}
