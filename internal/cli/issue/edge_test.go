package issue_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/config"
	"github.com/maymeow/fjo/internal/fjoerr"
)

type fakePrompt struct {
	answers []string
	calls   int
}

func (p *fakePrompt) Input(string) (string, error) {
	p.calls++
	if len(p.answers) == 0 {
		return "", fmt.Errorf("unexpected prompt")
	}
	v := p.answers[0]
	p.answers = p.answers[1:]
	return v, nil
}
func (*fakePrompt) Password(string) (string, error) {
	return "", fmt.Errorf("unexpected password prompt")
}
func (*fakePrompt) Select(string, []string) (int, error) {
	return 0, fmt.Errorf("unexpected selection prompt")
}

func TestPrompts(t *testing.T) {
	for _, tc := range []struct {
		args, answers []string
		code          fjoerr.ExitCode
		calls         int
	}{
		{[]string{"create"}, []string{"New title", "New body"}, 0, 2},
		{[]string{"comment", "42"}, []string{"Hello"}, 0, 1},
		{[]string{"delete", "42"}, []string{"42"}, 0, 1},
		{[]string{"delete", "42"}, []string{"no"}, fjoerr.ExitCancel, 1},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			h := newHarness(t, issueHandler)
			p := &fakePrompt{answers: tc.answers}
			h.prompter = p
			args := append([]string{"issue"}, tc.args...)
			args = append(args, "-R", "org/project")
			r := h.run(nil, true, "", args...)
			if r.code != tc.code || p.calls != tc.calls {
				t.Fatalf("exit %d calls %d stderr %q", r.code, p.calls, r.stderr)
			}
		})
	}
	h := newHarness(t, issueHandler)
	p := &fakePrompt{}
	h.prompter = p
	r := h.run(nil, false, "", "issue", "create", "-R", "org/project")
	if r.code != fjoerr.ExitUsage || p.calls != 0 {
		t.Fatalf("noninteractive: %d calls %d", r.code, p.calls)
	}
}

func TestUnknownMetadataDoesNotMutate(t *testing.T) {
	for _, args := range [][]string{
		{"create", "--title", "x", "--label", "missing"},
		{"edit", "42", "--title", "x", "--milestone", "missing"},
		{"list", "--label", "missing"},
		{"list", "--milestone", "missing"},
	} {
		h := newHarness(t, issueHandler)
		r := h.run(nil, false, "", append(append([]string{"issue"}, args...), "-R", "org/project")...)
		if r.code != fjoerr.ExitNotFound {
			t.Fatalf("%v: %d %s", args, r.code, r.stderr)
		}
		for _, m := range h.methods {
			if m != "GET" {
				t.Fatal("mutated on invalid metadata")
			}
		}
	}
}

func TestFailures(t *testing.T) {
	for _, action := range []string{"view", "close", "reopen", "comment", "edit", "delete", "pin", "unpin"} {
		t.Run(action, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, `{"message":"forbidden"}`)
			})
			args := []string{"issue", action, "42", "-R", "org/project"}
			switch action {
			case "comment":
				args = append(args, "--body", "Hi")
			case "edit":
				args = append(args, "--title", "Hi")
			case "delete":
				args = append(args, "--yes")
			}
			r := h.run(nil, false, "", args...)
			if r.code != fjoerr.ExitForbidden {
				t.Fatalf("%d %s", r.code, r.stderr)
			}
		})
	}
}

func TestRejectPullRequest(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"number":42,"pull_request":{}}`) })
	r := h.run(nil, false, "", "issue", "close", "42", "-R", "org/project")
	if r.code != fjoerr.ExitUsage || len(h.reqs) != 1 {
		t.Fatalf("%d %s requests %d", r.code, r.stderr, len(h.reqs))
	}
}

func TestEmptyList(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `[]`) })
	r := h.run(nil, false, "", "issue", "list", "-R", "org/project")
	if r.stdout != "" || r.stderr != "no open issues in org/project\n" {
		t.Fatalf("out %q err %q", r.stdout, r.stderr)
	}
	r = h.run(nil, false, "", "issue", "list", "-R", "org/project", "--json", "number")
	if r.stdout != "[]\n" || r.stderr != "" {
		t.Fatalf("out %q err %q", r.stdout, r.stderr)
	}
}

func TestOutputGolden(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tty   bool
		flags []string
	}{
		{"list.tsv", false, nil}, {"list.txt", true, nil}, {"list.json", false, []string{"--json", "number,title,state,author,labels,assignees,milestone,comments"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "["+strings.ReplaceAll(issueJSON, "2026-11-01T10:00:00Z", "2020-01-02T10:00:00Z")+"]")
			})
			r := h.run(nil, tc.tty, "", append([]string{"issue", "list", "-R", "org/project"}, tc.flags...)...)
			if r.code != 0 {
				t.Fatal(r.stderr)
			}
			want, err := os.ReadFile("testdata/" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			if r.stdout != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("got:\n%s\nwant:\n%s", r.stdout, want)
			}
		})
	}
}

func TestSubpathURL(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/forgejo/api/v1/repos/org/project/issues/42" {
			t.Errorf("path %s", r.URL.Path)
		}
		io.WriteString(w, issueJSON)
	})
	r := h.run(map[string]string{"FJO_HOST": h.host() + "/forgejo"}, false, "", "issue", "view", h.srv.URL+"/forgejo/org/project/issues/42", "--json", "number")
	if r.code != 0 || r.stdout != "{\"number\":42}\n" {
		t.Fatalf("%d %q %s", r.code, r.stdout, r.stderr)
	}
}

func TestPartialFailure(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"message":"forbidden"}`)
			return
		}
		issueHandler(w, r)
	})
	r := h.run(nil, false, "", "issue", "close", "42", "--comment", "Closing", "-R", "org/project")
	if r.code != fjoerr.ExitForbidden || !strings.Contains(r.stderr, "comment was added") {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
}

// A missing issue must fail before the body is read: the body source here is a
// file that does not exist, so reading it first would fail with a different error.
func TestEditMissingIssueSkipsBodyRead(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"message":"not found"}`)
	})
	r := h.run(nil, false, "", "issue", "edit", "99", "-R", "org/project", "--body-file", filepath.Join(t.TempDir(), "missing.txt"))
	if r.code != fjoerr.ExitNotFound {
		t.Fatalf("exit %d, want not found; stderr: %s", r.code, r.stderr)
	}
	if len(h.reqs) != 1 || h.methods[0] != "GET" {
		t.Fatalf("want a single GET before failing, got %v %v", h.methods, h.reqs)
	}
}

func TestHTTPIssueURLRequiresInsecureHost(t *testing.T) {
	h := newHarness(t, issueHandler)
	r := h.run(nil, false, "", "issue", "view", "http://"+h.host()+"/org/project/issues/42", "--json", "number")
	if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "--insecure-http") {
		t.Fatalf("exit %d, want usage with insecure HTTP hint; stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if len(h.reqs) != 0 {
		t.Fatalf("plain HTTP URL without opt-in caused requests: %v", h.reqs)
	}
}

func TestHTTPIssueURLAllowsConfiguredInsecureHost(t *testing.T) {
	h := newHarness(t, issueHandler)
	cfg := config.New()
	cfg.Hosts[h.host()] = &config.Host{APIURL: h.srv.URL + "/api/v1", InsecureHTTP: true}
	dir := t.TempDir()
	if err := config.Save(filepath.Join(dir, config.FileName), cfg); err != nil {
		t.Fatal(err)
	}
	r := h.run(map[string]string{"FJO_CONFIG_DIR": dir}, false, "", "issue", "view", "http://"+h.host()+"/org/project/issues/42", "--json", "number")
	if r.code != 0 || r.stdout != "{\"number\":42}\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestHTTPIssueURLDefaultPortUsesConfiguredHost(t *testing.T) {
	h := newHarness(t, issueHandler)
	cfg := config.New()
	cfg.Hosts["127.0.0.1"] = &config.Host{APIURL: h.srv.URL + "/api/v1", InsecureHTTP: true}
	dir := t.TempDir()
	if err := config.Save(filepath.Join(dir, config.FileName), cfg); err != nil {
		t.Fatal(err)
	}
	r := h.run(map[string]string{"FJO_CONFIG_DIR": dir}, false, "", "issue", "view", "http://127.0.0.1:80/org/project/issues/42", "--json", "number")
	if r.code != 0 || r.stdout != "{\"number\":42}\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestEditAssigneeValidationUsesRepoAssignees(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/users/") {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"message":"forbidden"}`)
			return
		}
		issueHandler(w, r)
	})
	r := h.run(nil, false, "", "issue", "edit", "42", "-R", "org/project", "--body", "Updated", "--add-assignee", "bob", "--remove-assignee", "alice")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	for _, u := range h.reqs {
		if strings.HasPrefix(u.Path, "/api/v1/users/") {
			t.Fatalf("used global user lookup: %s", u.Path)
		}
	}
}

func TestEditAssigneeValidationPermissionFallback(t *testing.T) {
	for _, tc := range []struct {
		name           string
		args           []string
		wantRepoLookup bool
	}{
		{"new assignee", []string{"--add-assignee", "bob"}, true},
		{"current assignee", []string{"--remove-assignee", "alice"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/repos/org/project/assignees" || strings.HasPrefix(r.URL.Path, "/api/v1/users/") {
					w.WriteHeader(http.StatusForbidden)
					io.WriteString(w, `{"message":"forbidden"}`)
					return
				}
				issueHandler(w, r)
			})
			args := []string{"issue", "edit", "42", "-R", "org/project", "--body", "Updated"}
			args = append(args, tc.args...)
			r := h.run(nil, false, "", args...)
			if r.code != 0 {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
			repoLookup, patch := false, false
			for i, u := range h.reqs {
				repoLookup = repoLookup || u.Path == "/api/v1/repos/org/project/assignees"
				patch = patch || h.methods[i] == http.MethodPatch
			}
			if repoLookup != tc.wantRepoLookup || !patch {
				t.Fatalf("repo lookup %v, want %v; patch %v; requests %v", repoLookup, tc.wantRepoLookup, patch, h.reqs)
			}
		})
	}
}

func TestEditAssigneeLoginCaseInsensitive(t *testing.T) {
	patchAssignees := func(t *testing.T, h *harness) []string {
		t.Helper()
		for i, method := range h.methods {
			if method != http.MethodPatch {
				continue
			}
			var payload struct {
				Assignees []string `json:"assignees"`
			}
			if err := json.Unmarshal([]byte(h.bodies[i]), &payload); err != nil {
				t.Fatal(err)
			}
			return payload.Assignees
		}
		t.Fatal("missing issue PATCH")
		return nil
	}

	t.Run("remove", func(t *testing.T) {
		h := newHarness(t, issueHandler)
		r := h.run(nil, false, "", "issue", "edit", "42", "-R", "org/project", "--body", "Updated", "--remove-assignee", "Alice")
		if r.code != 0 {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if assignees := patchAssignees(t, h); len(assignees) != 0 {
			t.Fatalf("assignees after removing Alice: %v", assignees)
		}
	})

	t.Run("add remove conflict", func(t *testing.T) {
		h := newHarness(t, issueHandler)
		r := h.run(nil, false, "", "issue", "edit", "42", "-R", "org/project", "--body", "Updated", "--add-assignee", "Alice", "--remove-assignee", "alice")
		if r.code != fjoerr.ExitUsage || !strings.Contains(r.stderr, "cannot add and remove the same assignee") {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
	})

	t.Run("duplicate add", func(t *testing.T) {
		h := newHarness(t, issueHandler)
		r := h.run(nil, false, "", "issue", "edit", "42", "-R", "org/project", "--body", "Updated", "--add-assignee", "Bob", "--add-assignee", "bob")
		if r.code != 0 {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		assignees := patchAssignees(t, h)
		if len(assignees) != 2 || !strings.EqualFold(assignees[1], "bob") {
			t.Fatalf("assignees after duplicate add: %v", assignees)
		}
	})
}

func TestEditInvalidMetadataSkipsBodyRead(t *testing.T) {
	for _, args := range [][]string{
		{"--add-label", "missing"},
		{"--remove-label", "missing"},
		{"--milestone", "missing"},
		{"--add-assignee", "missing"},
		{"--remove-assignee", "missing"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			h := newHarness(t, issueHandler)
			cmdArgs := []string{"issue", "edit", "42", "-R", "org/project", "--body-file", filepath.Join(t.TempDir(), "missing.txt")}
			cmdArgs = append(cmdArgs, args...)
			r := h.run(nil, false, "", cmdArgs...)
			if r.code != fjoerr.ExitNotFound {
				t.Fatalf("exit %d, want metadata not found; stderr %q", r.code, r.stderr)
			}
			for _, method := range h.methods {
				if method != http.MethodGet {
					t.Fatalf("mutated on invalid metadata: %v", h.methods)
				}
			}
		})
	}
}
