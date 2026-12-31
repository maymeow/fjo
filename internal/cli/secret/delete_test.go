package secret_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/fjoerr"
)

func assertDeleteRequest(t *testing.T, h *harness, path string) {
	t.Helper()
	if len(h.reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(h.reqs))
	}
	r := h.reqs[0]
	if r.method != http.MethodDelete || r.path != path || r.query != "" || r.body != "" {
		t.Errorf("request = %s %s?%s body %q, want DELETE %s with empty query and body", r.method, r.path, r.query, r.body, path)
	}
}

func TestSecretDeleteYes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		flag       string
		tty        bool
		wantReport bool
	}{
		{name: "long flag", flag: "--yes", tty: true, wantReport: true},
		{name: "short flag", flag: "-y", tty: true, wantReport: true},
		{name: "non-TTY is silent", flag: "--yes", tty: false, wantReport: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
			r := h.run(tc.tty, "", "secret", "delete", "TOKEN", "-R", "acme/site", tc.flag)
			if r.code != fjoerr.ExitOK || r.stdout != "" {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
			}
			if tc.wantReport && !strings.Contains(r.stderr, "✓ Deleted secret TOKEN") {
				t.Errorf("stderr = %q, want deletion report", r.stderr)
			}
			if !tc.wantReport && r.stderr != "" {
				t.Errorf("stderr = %q, want silence", r.stderr)
			}
			assertDeleteRequest(t, h, secretsPath+"/TOKEN")
		})
	}
}

func TestSecretDeletePrompt(t *testing.T) {
	t.Run("accepted", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
		p := &fakePrompter{input: "y"}
		h.configure = func(f *app.Factory) { f.Prompter = p }
		r := h.run(true, "", "secret", "delete", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "✓ Deleted secret TOKEN") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		assertDeleteRequest(t, h, secretsPath+"/TOKEN")
		wantPrompt := "Delete secret TOKEN from " + h.host() + "/acme/site? (y/N)"
		if len(p.inputAsked) != 1 || p.inputAsked[0] != wantPrompt {
			t.Errorf("prompts = %q, want %q", p.inputAsked, wantPrompt)
		}
	})

	t.Run("declined", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
		p := &fakePrompter{input: "n"}
		h.configure = func(f *app.Factory) { f.Prompter = p }
		r := h.run(true, "", "secret", "delete", "TOKEN", "-R", "acme/site")
		if r.code != fjoerr.ExitCancel || !strings.Contains(r.stderr, "not confirmed") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stderr, "Deleted secret") {
			t.Errorf("declined deletion reported success: %q", r.stderr)
		}
		if len(h.reqs) != 0 {
			t.Errorf("requests = %+v, want none", h.reqs)
		}
		if len(p.inputAsked) != 1 {
			t.Errorf("prompts = %q, want one", p.inputAsked)
		}
	})
}

func TestSecretDeleteNonTTYRefusal(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	p := &fakePrompter{input: "y"}
	h.configure = func(f *app.Factory) { f.Prompter = p }
	r := h.run(false, "", "secret", "delete", "TOKEN", "-R", "acme/site")
	if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "requires --yes") {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
	if len(h.reqs) != 0 {
		t.Errorf("requests = %+v, want none", h.reqs)
	}
	if len(p.inputAsked) != 0 {
		t.Errorf("prompts = %q, want none without a terminal", p.inputAsked)
	}
}

func TestSecretDeleteEscapedName(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := h.run(false, "", "secret", "delete", "space slash/name", "-R", "acme/site", "--yes")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit = %d, stderr = %q", r.code, r.stderr)
	}
	assertDeleteRequest(t, h, secretsPath+"/space%20slash%2Fname")
}

func TestSecretDeleteValidation(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "empty name", args: []string{"secret", "delete", "", "-R", "acme/site", "--yes"}, want: "secret name must not be empty"},
		{name: "whitespace name", args: []string{"secret", "delete", " \t", "-R", "acme/site", "--yes"}, want: "secret name must not be empty"},
		{name: "missing name", args: []string{"secret", "delete", "-R", "acme/site", "--yes"}, want: "accepts 1 arg(s), received 0"},
		{name: "extra name", args: []string{"secret", "delete", "ONE", "TWO", "-R", "acme/site", "--yes"}, want: "accepts 1 arg(s), received 2"},
		{name: "json flag", args: []string{"secret", "delete", "TOKEN", "-R", "acme/site", "--yes", "--json", "name"}, want: "unknown flag: --json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
			r := h.run(false, "", tc.args...)
			if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit = %d, want %d and error containing %q; stdout = %q, stderr = %q", r.code, fjoerr.ExitUsage, tc.want, r.stdout, r.stderr)
			}
			if len(h.reqs) != 0 {
				t.Errorf("requests = %+v, want none", h.reqs)
			}
		})
	}
}

func TestSecretDeleteErrors(t *testing.T) {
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
				fmt.Fprint(w, `{"message":"delete server text"}`)
			})
			r := h.run(true, "", "secret", "delete", "TOKEN", "-R", "acme/site", "--yes")
			if r.code != tc.want || !strings.Contains(r.stderr, "delete server text") {
				t.Errorf("exit = %d, want %d; stdout = %q, stderr = %q", r.code, tc.want, r.stdout, r.stderr)
			}
			if strings.Contains(r.stderr, "Deleted secret") {
				t.Errorf("error reported a successful deletion: %q", r.stderr)
			}
			assertDeleteRequest(t, h, secretsPath+"/TOKEN")
		})
	}
}

func TestSecretDeleteSanitizesOutput(t *testing.T) {
	t.Run("server error", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"bad\u001b[2J"}`)
		})
		r := h.run(false, "", "secret", "delete", "TOKEN", "-R", "acme/site", "--yes")
		if r.code != fjoerr.ExitError || !strings.Contains(r.stderr, "bad^[[2J") {
			t.Errorf("exit = %d, stderr = %q", r.code, r.stderr)
		}
		if strings.Contains(r.stderr, "\x1b") {
			t.Errorf("unsanitized server error in %q", r.stderr)
		}
	})

	t.Run("action name", func(t *testing.T) {
		h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
		r := h.run(true, "", "secret", "delete", "BAD\n\x1b[2J", "-R", "acme/site", "--yes")
		if r.code != fjoerr.ExitOK || !strings.Contains(r.stderr, "Deleted secret BAD ^[[2J") {
			t.Errorf("exit = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
		}
		if strings.Contains(r.stderr, "\x1b") {
			t.Errorf("unsanitized action name in %q", r.stderr)
		}
		if len(h.reqs) != 1 {
			t.Errorf("requests = %+v, want one", h.reqs)
		}
	})
}
