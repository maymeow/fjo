package repo_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

// collaboratorServer serves acme/site with the single collaborator "alice".
func collaboratorServer(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/repos/acme/site/collaborators")
	switch {
	case r.Method == http.MethodGet && path == "":
		fmt.Fprint(w, `[{"id":3,"login":"alice","full_name":"Alice A"}]`)
	case r.Method == http.MethodGet && path == "/alice/permission":
		fmt.Fprint(w, `{"permission":"write","role_name":"write","user":{"login":"alice"}}`)
	case r.Method == http.MethodGet && path == "/alice":
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet:
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func collaboratorArgs(args ...string) []string {
	return slices.Concat([]string{"repo", "collaborator"}, args, []string{"-R", "acme/site"})
}

func TestCollaboratorList(t *testing.T) {
	h := newHarness(t, collaboratorServer)
	res := h.run(nil, false, "", collaboratorArgs("list")...)
	if res.code != fjoerr.ExitOK || res.stdout != "alice\tAlice A\n" {
		t.Fatalf("exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", collaboratorArgs("list", "--json", "login,databaseId")...)
	if res.code != fjoerr.ExitOK || strings.TrimSpace(res.stdout) != `[{"databaseId":3,"login":"alice"}]` {
		t.Errorf("json: exit %d stdout %q", res.code, res.stdout)
	}
}

func TestCollaboratorAdd(t *testing.T) {
	h := newHarness(t, collaboratorServer)
	res := h.run(nil, false, "", collaboratorArgs("add", "bob")...)
	if res.code != fjoerr.ExitOK {
		t.Fatalf("exit %d stderr %q", res.code, res.stderr)
	}
	if body := strings.TrimSpace(h.bodies[len(h.bodies)-1]); body != `{"permission":"write"}` {
		t.Errorf("body %s", body)
	}
	before := len(h.reqs)
	res = h.run(nil, false, "", collaboratorArgs("add", "bob", "--permission", "owner")...)
	if res.code != fjoerr.ExitUsage || len(h.reqs) != before {
		t.Errorf("invalid permission: exit %d, %d requests", res.code, len(h.reqs)-before)
	}
}

func TestCollaboratorRemove(t *testing.T) {
	h := newHarness(t, collaboratorServer)
	deletes := func() int {
		n := 0
		for _, m := range h.methods {
			if m == http.MethodDelete {
				n++
			}
		}
		return n
	}
	res := h.run(nil, false, "", collaboratorArgs("remove", "alice")...)
	if res.code != fjoerr.ExitUsage || deletes() != 0 {
		t.Errorf("without --yes: exit %d, stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", collaboratorArgs("remove", "stranger", "--yes")...)
	if res.code != fjoerr.ExitNotFound || deletes() != 0 || !strings.Contains(res.stderr, "is not a collaborator") {
		t.Errorf("stranger: exit %d, %d deletes, stderr %q", res.code, deletes(), res.stderr)
	}
	res = h.run(nil, false, "", collaboratorArgs("remove", "alice", "--yes")...)
	if res.code != fjoerr.ExitOK || deletes() != 1 {
		t.Errorf("remove: exit %d, %d deletes, stderr %q", res.code, deletes(), res.stderr)
	}
}

func TestCollaboratorPermission(t *testing.T) {
	h := newHarness(t, collaboratorServer)
	res := h.run(nil, false, "", collaboratorArgs("permission", "alice")...)
	if res.code != fjoerr.ExitOK || res.stdout != "write\n" {
		t.Fatalf("exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", collaboratorArgs("permission", "alice", "--json", "login,permission,roleName")...)
	if res.code != fjoerr.ExitOK || strings.TrimSpace(res.stdout) != `{"login":"alice","permission":"write","roleName":"write"}` {
		t.Errorf("json: exit %d stdout %q", res.code, res.stdout)
	}
}
