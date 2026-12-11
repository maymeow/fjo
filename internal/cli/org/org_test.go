package org_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/app"
	"github.com/maymeow/fjo/internal/build"
	"github.com/maymeow/fjo/internal/cli"
	"github.com/maymeow/fjo/internal/fjoerr"
	"github.com/maymeow/fjo/internal/iostreams"
)

type harness struct {
	t       *testing.T
	srv     *httptest.Server
	reqs    []*url.URL
	methods []string
	bodies  []string
	gitDir  string
}

func newHarness(t *testing.T, handler http.HandlerFunc) *harness {
	t.Helper()
	h := &harness{t: t, gitDir: t.TempDir()}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := *r.URL
		h.reqs = append(h.reqs, &u)
		h.methods = append(h.methods, r.Method)
		body, _ := io.ReadAll(r.Body)
		h.bodies = append(h.bodies, string(body))
		if r.Header.Get("Authorization") != "token secret-token-value" {
			t.Errorf("%s without token", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) host() string { return strings.TrimPrefix(h.srv.URL, "https://") }

type result struct {
	code           fjoerr.ExitCode
	stdout, stderr string
}

func (h *harness) run(env map[string]string, tty bool, stdin string, args ...string) result {
	h.t.Helper()
	e := map[string]string{
		"FJO_CONFIG_DIR": h.t.TempDir(),
		"FJO_HOST":       h.host(),
		"FJO_TOKEN":      "secret-token-value",
	}
	for k, v := range env {
		e[k] = v
	}
	ios, in, out, errOut := iostreams.Test()
	in.WriteString(stdin)
	ios.SetTTY(tty, tty, tty)
	getenv := func(k string) string { return e[k] }
	ios.SetGetenv(getenv)
	f := app.New(ios, getenv, build.Info{Version: "1.0.0", Platform: "test/test"})
	f.HTTPTransport = h.srv.Client().Transport
	f.GitDir = h.gitDir
	code := cli.Run(context.Background(), f, args)
	return result{code, out.String(), errOut.String()}
}

func (h *harness) countRequests(method, path string) int {
	n := 0
	for i, u := range h.reqs {
		if h.methods[i] == method && u.Path == path {
			n++
		}
	}
	return n
}

const orgsJSON = `[{"id":1,"username":"my-org","full_name":"My Org","description":"Team projects","email":"","website":"https://example.com","location":"Brno","visibility":"public","avatar_url":"","repo_admin_change_team_access":false,"created":"2026-11-01T10:00:00Z"},` +
	`{"id":2,"username":"other-org","full_name":"","description":"","email":"","website":"","location":"","visibility":"private","avatar_url":"","repo_admin_change_team_access":true,"created":"2026-11-02T10:00:00Z"}]`

const orgJSON = `{"id":1,"username":"my-org","full_name":"My Org","description":"Team projects","email":"org@example.com","website":"https://example.com","location":"Brno","visibility":"public","avatar_url":"https://forge/avatars/1","repo_admin_change_team_access":false,"created":"2026-11-01T10:00:00Z"}`

const membersJSON = `[{"id":7,"login":"alice","full_name":"Alice A","avatar_url":""},{"id":8,"login":"bob","full_name":"","avatar_url":""}]`

func orgHandler(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/user/orgs" && r.Method == http.MethodGet:
		io.WriteString(w, orgsJSON)
	case r.URL.Path == "/api/v1/users/someone/orgs" && r.Method == http.MethodGet:
		io.WriteString(w, orgsJSON)
	case r.URL.Path == "/api/v1/orgs/my-org" && r.Method == http.MethodGet:
		io.WriteString(w, orgJSON)
	case r.URL.Path == "/api/v1/orgs/my-org/members" && r.Method == http.MethodGet:
		io.WriteString(w, membersJSON)
	case r.URL.Path == "/api/v1/orgs" && r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, orgJSON)
	case r.URL.Path == "/api/v1/orgs/my-org" && r.Method == http.MethodPatch:
		io.WriteString(w, orgJSON)
	case r.URL.Path == "/api/v1/orgs/my-org" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"message":"not found"}`)
	}
}

func TestOrgListJSON(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "list", "--json", "databaseId,name,displayName,visibility")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	want := `[{"databaseId":1,"displayName":"My Org","name":"my-org","visibility":"public"},` +
		`{"databaseId":2,"displayName":"","name":"other-org","visibility":"private"}]` + "\n"
	if r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
	if h.countRequests(http.MethodGet, "/api/v1/user/orgs") != 1 {
		t.Errorf("expected GET /user/orgs, requests: %v %v", h.methods, h.reqs)
	}
}

func TestOrgListUser(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "list", "--user", "someone", "--json", "name")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if h.countRequests(http.MethodGet, "/api/v1/users/someone/orgs") != 1 {
		t.Errorf("expected GET /users/someone/orgs, requests: %v %v", h.methods, h.reqs)
	}
}

func TestOrgListTable(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "list")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "my-org\tTeam projects\tpublic\t2026-11-01T10:00:00Z") {
		t.Errorf("table missing row:\n%s", r.stdout)
	}
}

func TestOrgViewJSON(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "view", "my-org", "--json", "name,displayName,visibility,website")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	want := `{"displayName":"My Org","name":"my-org","visibility":"public","website":"https://example.com"}` + "\n"
	if r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
}

func TestOrgViewRaw(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "view", "my-org")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	for _, want := range []string{"name:\tmy-org\n", "visibility:\tpublic\n", "website:\thttps://example.com\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("raw output missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestOrgViewNotFound(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "view", "no-such-org")
	if r.code != fjoerr.ExitNotFound {
		t.Fatalf("exit %d, want 12, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "not found or not visible to this account") {
		t.Errorf("stderr missing visibility hint: %q", r.stderr)
	}
}

func TestOrgMembersJSON(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "members", "my-org", "--json", "login,fullName,databaseId")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	want := `[{"databaseId":7,"fullName":"Alice A","login":"alice"},{"databaseId":8,"fullName":"","login":"bob"}]` + "\n"
	if r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
}

func TestOrgCreate(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "create", "my-org",
		"--full-name", "My Org", "--visibility", "public", "--website", "https://example.com")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if h.countRequests(http.MethodPost, "/api/v1/orgs") != 1 {
		t.Fatalf("expected one POST /orgs, requests: %v %v", h.methods, h.reqs)
	}
	body := h.bodies[len(h.bodies)-1]
	for _, want := range []string{`"username":"my-org"`, `"full_name":"My Org"`, `"visibility":"public"`, `"website":"https://example.com"`} {
		if !strings.Contains(body, want) {
			t.Errorf("POST body missing %s: %s", want, body)
		}
	}
}

func TestOrgCreateInvalidVisibility(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "create", "my-org", "--visibility", "secret")
	if r.code != fjoerr.ExitUsage {
		t.Fatalf("exit %d, want 10, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 0 {
		t.Errorf("no request must be sent, got %v", h.reqs)
	}
}

func TestOrgEditSendsOnlyChangedFields(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "edit", "my-org", "--description", "New description")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if h.countRequests(http.MethodPatch, "/api/v1/orgs/my-org") != 1 {
		t.Fatalf("expected one PATCH, requests: %v %v", h.methods, h.reqs)
	}
	body := h.bodies[len(h.bodies)-1]
	if !strings.Contains(body, `"description":"New description"`) {
		t.Errorf("PATCH body missing description: %s", body)
	}
	for _, unwanted := range []string{"full_name", "website", "visibility", "email", "location", "repo_admin_change_team_access"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("PATCH body must not contain unchanged field %q: %s", unwanted, body)
		}
	}
}

func TestOrgEditNothingToChange(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "edit", "my-org")
	if r.code != fjoerr.ExitUsage {
		t.Fatalf("exit %d, want 10, stderr %q", r.code, r.stderr)
	}
	if len(h.reqs) != 0 {
		t.Errorf("no request must be sent, got %v", h.reqs)
	}
}

func TestOrgEditForbidden(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"message":"Must be an organization owner"}`)
	})
	r := h.run(nil, false, "", "org", "edit", "my-org", "--description", "x")
	if r.code != fjoerr.ExitForbidden {
		t.Fatalf("exit %d, want 11, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "Must be an organization owner") {
		t.Errorf("server text missing from stderr: %q", r.stderr)
	}
}

func TestOrgDeleteWithoutYesNonTTY(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "delete", "my-org")
	if r.code != fjoerr.ExitUsage {
		t.Fatalf("exit %d, want 10, stderr %q", r.code, r.stderr)
	}
	if h.countRequests(http.MethodDelete, "/api/v1/orgs/my-org") != 0 {
		t.Errorf("nothing must be deleted without --yes: %v %v", h.methods, h.reqs)
	}
}

func TestOrgDeleteYes(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "delete", "my-org", "--yes")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if h.countRequests(http.MethodDelete, "/api/v1/orgs/my-org") != 1 {
		t.Errorf("expected one DELETE, requests: %v %v", h.methods, h.reqs)
	}
}

func TestOrgDeleteNotFound(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "delete", "no-such-org", "--yes")
	if r.code != fjoerr.ExitNotFound {
		t.Fatalf("exit %d, want 12, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "not found or not visible to this account") {
		t.Errorf("stderr missing visibility hint: %q", r.stderr)
	}
}

const orgsWithoutCreatedJSON = `[{"id":1,"username":"my-org","full_name":"","description":"Team projects","email":"","website":"","location":"","visibility":"public","avatar_url":"","repo_admin_change_team_access":false}]`

func orgWithoutCreatedHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/user/orgs" {
		io.WriteString(w, orgsWithoutCreatedJSON)
		return
	}
	orgHandler(w, r)
}

func TestOrgListWithoutCreatedField(t *testing.T) {
	h := newHarness(t, orgWithoutCreatedHandler)
	r := h.run(nil, false, "", "org", "list")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if want := "my-org\tTeam projects\tpublic\t\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("table = %q, want a row with an empty CREATED cell %q", r.stdout, want)
	}
	r = h.run(nil, false, "", "org", "list", "--json", "name,createdAt")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if want := `[{"createdAt":null,"name":"my-org"}]` + "\n"; r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
}

func TestOrgViewJSONCreatedAt(t *testing.T) {
	h := newHarness(t, orgHandler)
	r := h.run(nil, false, "", "org", "view", "my-org", "--json", "name,createdAt")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if want := `{"createdAt":"2026-11-01T10:00:00Z","name":"my-org"}` + "\n"; r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
}

func TestOrgMembersEmptyOnInvisibleOrg(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/members") {
			io.WriteString(w, `[]`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"message":"not found"}`)
	})
	r := h.run(nil, false, "", "org", "members", "secret-org")
	if r.code != fjoerr.ExitNotFound {
		t.Fatalf("exit %d, want 12, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "not found or not visible to this account") {
		t.Errorf("stderr missing visibility hint: %q", r.stderr)
	}
}

func TestOrgMembersEmptyOnVisibleOrg(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/members") {
			io.WriteString(w, `[]`)
			return
		}
		io.WriteString(w, orgJSON)
	})
	r := h.run(nil, false, "", "org", "members", "my-org")
	if r.code != fjoerr.ExitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "has no members visible to this account") {
		t.Errorf("stderr = %q", r.stderr)
	}
	r = h.run(nil, false, "", "org", "members", "my-org", "--json", "login")
	if r.code != fjoerr.ExitOK || r.stdout != "[]\n" {
		t.Errorf("--json: exit %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
}
