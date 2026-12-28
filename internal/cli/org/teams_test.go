package org_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const devTeamJSON = `{"id":7,"name":"Dev","description":"Developers","permission":"write","includes_all_repositories":false,"can_create_org_repo":true,"units":["repo.code","repo.pulls"]}`

const devopsTeamJSON = `{"id":8,"name":"devops","description":"","permission":"read","units":[]}`

// teamsServer serves an organization "acme" with the given teams; member and
// repo probes answer 404 unless named "alice" or "site".
func teamsServer(teams ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		switch {
		case r.Method == http.MethodGet && path == "/orgs/acme/teams":
			fmt.Fprint(w, "["+strings.Join(teams, ",")+"]")
		case r.Method == http.MethodPost && path == "/orgs/acme/teams":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, devTeamJSON)
		case r.Method == http.MethodPatch && path == "/teams/7":
			fmt.Fprint(w, devTeamJSON)
		case r.Method == http.MethodGet && path == "/teams/7/members":
			fmt.Fprint(w, `[{"id":3,"login":"alice","full_name":"Alice A"}]`)
		case r.Method == http.MethodGet && path == "/teams/7/repos":
			fmt.Fprint(w, `[{"id":4,"name":"site","full_name":"acme/site","description":"Web"}]`)
		case r.Method == http.MethodGet && (path == "/teams/7/members/alice" || path == "/teams/7/repos/acme/site"):
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func TestTeamList(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON, devopsTeamJSON))
	res := h.run(nil, false, "", "org", "teams", "list", "acme")
	want := "Dev\twrite\tno\tDevelopers\ndevops\tread\tno\t\n"
	if res.code != fjoerr.ExitOK || res.stdout != want {
		t.Fatalf("exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "list", "acme", "--json", "name,permission,units")
	want = `[{"name":"Dev","permission":"write","units":["repo.code","repo.pulls"]},{"name":"devops","permission":"read","units":[]}]`
	if res.code != fjoerr.ExitOK || strings.TrimSpace(res.stdout) != want {
		t.Errorf("json: exit %d stdout %q", res.code, res.stdout)
	}
}

func TestTeamViewSelectsExactName(t *testing.T) {
	h := newHarness(t, teamsServer(devopsTeamJSON, devTeamJSON))
	res := h.run(nil, false, "", "org", "teams", "view", "acme", "dev", "--json", "canCreateOrgRepo,databaseId,description,includesAllRepositories,name,permission,units")
	want := `{"canCreateOrgRepo":true,"databaseId":7,"description":"Developers","includesAllRepositories":false,"name":"Dev","permission":"write","units":["repo.code","repo.pulls"]}`
	if res.code != fjoerr.ExitOK || strings.TrimSpace(res.stdout) != want {
		t.Fatalf("exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "view", "acme", "de")
	if res.code != fjoerr.ExitNotFound || !strings.Contains(res.stderr, `team "de" not found`) {
		t.Errorf("substring only: exit %d stderr %q", res.code, res.stderr)
	}
}

func TestTeamAmbiguousName(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON, `{"id":9,"name":"dev"}`))
	res := h.run(nil, false, "", "org", "teams", "view", "acme", "dev")
	if res.code != fjoerr.ExitUsage || !strings.Contains(res.stderr, "Dev (id 7), dev (id 9)") {
		t.Errorf("exit %d stderr %q", res.code, res.stderr)
	}
}

func TestTeamCommandsOnForbiddenOrg(t *testing.T) {
	for _, tc := range []struct {
		name      string
		orgStatus int
		want      fjoerr.ExitCode
	}{
		{"visible org", http.StatusOK, fjoerr.ExitForbidden},
		{"invisible org", http.StatusNotFound, fjoerr.ExitNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/orgs/acme" {
					w.WriteHeader(tc.orgStatus)
					fmt.Fprint(w, `{}`)
					return
				}
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"message":"Must be an organization member"}`)
			})
			for _, args := range [][]string{
				{"list", "acme"},
				{"view", "acme", "dev"},
				{"create", "acme", "dev"},
				{"delete", "acme", "dev", "--yes"},
			} {
				res := h.run(nil, false, "", append([]string{"org", "teams"}, args...)...)
				if res.code != tc.want {
					t.Errorf("%v: exit %d, want %d, stderr %q", args, res.code, tc.want, res.stderr)
				}
			}
		})
	}
}

func TestTeamCreatePayload(t *testing.T) {
	h := newHarness(t, teamsServer())
	res := h.run(nil, false, "", "org", "teams", "create", "acme", "Dev", "--permission", "write")
	if res.code != fjoerr.ExitOK || !strings.HasSuffix(res.stdout, "/org/acme/teams/Dev\n") {
		t.Fatalf("exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	if body := h.bodies[len(h.bodies)-1]; !strings.Contains(body, `"permission":"write"`) || !strings.Contains(body, `"repo.code"`) {
		t.Errorf("write team body %s", body)
	}
	res = h.run(nil, false, "", "org", "teams", "create", "acme", "Dev", "--permission", "admin")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("admin team: exit %d stderr %q", res.code, res.stderr)
	}
	if body := h.bodies[len(h.bodies)-1]; strings.Contains(body, "units") {
		t.Errorf("admin team body %s must not send units", body)
	}
	res = h.run(nil, false, "", "org", "teams", "create", "acme", "Dev", "--permission", "owner")
	if res.code != fjoerr.ExitUsage {
		t.Errorf("invalid permission: exit %d", res.code)
	}
}

func TestTeamEdit(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	res := h.run(nil, false, "", "org", "teams", "edit", "acme", "dev", "--permission", "read")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("exit %d stderr %q", res.code, res.stderr)
	}
	want := `{"name":"Dev","permission":"read","units":["repo.code","repo.pulls"]}`
	if body := h.bodies[len(h.bodies)-1]; strings.TrimSpace(body) != want {
		t.Errorf("body %s, want %s", body, want)
	}
	res = h.run(nil, false, "", "org", "teams", "edit", "acme", "dev", "--name", "eng", "--description", "")
	if body := h.bodies[len(h.bodies)-1]; res.code != fjoerr.ExitOK || strings.TrimSpace(body) != `{"name":"eng","description":""}` {
		t.Errorf("rename: exit %d body %s", res.code, body)
	}
	before := len(h.reqs)
	res = h.run(nil, false, "", "org", "teams", "edit", "acme", "dev")
	if res.code != fjoerr.ExitUsage || len(h.reqs) != before {
		t.Errorf("no flags: exit %d, %d requests", res.code, len(h.reqs)-before)
	}
}

func TestTeamDestructiveCommandsNeedYes(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	for _, args := range [][]string{
		{"delete", "acme", "dev"},
		{"members", "remove", "acme", "dev", "alice"},
		{"repos", "remove", "acme", "dev", "site"},
	} {
		res := h.run(nil, false, "", append([]string{"org", "teams"}, args...)...)
		if res.code != fjoerr.ExitUsage || len(h.reqs) != 0 {
			t.Errorf("%v: exit %d, %d requests, stderr %q", args, res.code, len(h.reqs), res.stderr)
		}
	}
	res := h.run(nil, false, "", "org", "teams", "delete", "acme", "dev", "--yes")
	if res.code != fjoerr.ExitOK || h.countRequests(http.MethodDelete, "/api/v1/teams/7") != 1 {
		t.Errorf("delete: exit %d stderr %q", res.code, res.stderr)
	}
}

func TestTeamMembers(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	res := h.run(nil, false, "", "org", "teams", "members", "list", "acme", "dev")
	if res.code != fjoerr.ExitOK || res.stdout != "alice\tAlice A\n" {
		t.Fatalf("list: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "members", "add", "acme", "dev", "bob")
	if res.code != fjoerr.ExitOK || h.countRequests(http.MethodPut, "/api/v1/teams/7/members/bob") != 1 {
		t.Errorf("add: exit %d stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "members", "remove", "acme", "dev", "bob", "--yes")
	if res.code != fjoerr.ExitNotFound || h.countRequests(http.MethodDelete, "/api/v1/teams/7/members/bob") != 0 {
		t.Errorf("remove non-member: exit %d stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "members", "remove", "acme", "dev", "alice", "--yes")
	if res.code != fjoerr.ExitOK || h.countRequests(http.MethodDelete, "/api/v1/teams/7/members/alice") != 1 {
		t.Errorf("remove: exit %d stderr %q", res.code, res.stderr)
	}
}

func TestTeamRepos(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	res := h.run(nil, false, "", "org", "teams", "repos", "list", "acme", "dev")
	if res.code != fjoerr.ExitOK || res.stdout != "acme/site\tWeb\n" {
		t.Fatalf("list: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "repos", "add", "acme", "dev", "acme/docs")
	if res.code != fjoerr.ExitOK || h.countRequests(http.MethodPut, "/api/v1/teams/7/repos/acme/docs") != 1 {
		t.Errorf("add: exit %d stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "repos", "add", "acme", "dev", "other/docs")
	if res.code != fjoerr.ExitUsage {
		t.Errorf("foreign repo: exit %d stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "repos", "remove", "acme", "dev", "docs", "--yes")
	if res.code != fjoerr.ExitNotFound || h.countRequests(http.MethodDelete, "/api/v1/teams/7/repos/acme/docs") != 0 {
		t.Errorf("remove unassigned: exit %d stderr %q", res.code, res.stderr)
	}
	res = h.run(nil, false, "", "org", "teams", "repos", "remove", "acme", "dev", "site", "--yes")
	if res.code != fjoerr.ExitOK || h.countRequests(http.MethodDelete, "/api/v1/teams/7/repos/acme/site") != 1 {
		t.Errorf("remove: exit %d stderr %q", res.code, res.stderr)
	}
}

func TestTeamWriteNotFoundByPermission(t *testing.T) {
	for _, tc := range []struct {
		name        string
		permissions string
		want        fjoerr.ExitCode
	}{
		{"non-owner", `{"is_owner":false}`, fjoerr.ExitForbidden},
		{"owner", `{"is_owner":true}`, fjoerr.ExitNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/orgs/acme/teams":
					fmt.Fprint(w, "["+devTeamJSON+"]")
				case "/api/v1/user":
					fmt.Fprint(w, `{"id":1,"login":"carol"}`)
				case "/api/v1/users/carol/orgs/acme/permissions":
					fmt.Fprint(w, tc.permissions)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})
			res := h.run(nil, false, "", "org", "teams", "members", "add", "acme", "dev", "bob")
			if res.code != tc.want {
				t.Errorf("exit %d, want %d, stderr %q", res.code, tc.want, res.stderr)
			}
		})
	}
}

func TestTeamEditIncludesAllRepositoriesSendsPermission(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	for flag, want := range map[string]string{
		"--includes-all-repositories":       `{"name":"Dev","permission":"write","includes_all_repositories":true}`,
		"--includes-all-repositories=false": `{"name":"Dev","permission":"write","includes_all_repositories":false}`,
	} {
		res := h.run(nil, false, "", "org", "teams", "edit", "acme", "dev", flag)
		if body := strings.TrimSpace(h.bodies[len(h.bodies)-1]); res.code != fjoerr.ExitOK || body != want {
			t.Errorf("%s: exit %d body %s, want %s", flag, res.code, body, want)
		}
	}
}

func TestTeamEditRefusesOwnerTeam(t *testing.T) {
	h := newHarness(t, teamsServer(`{"id":7,"name":"Owners","permission":"owner"}`))
	for _, flag := range []string{"--permission=read", "--includes-all-repositories=false"} {
		res := h.run(nil, false, "", "org", "teams", "edit", "acme", "owners", flag)
		if res.code != fjoerr.ExitUsage || h.countRequests(http.MethodPatch, "/api/v1/teams/7") != 0 {
			t.Errorf("%s: exit %d stderr %q", flag, res.code, res.stderr)
		}
	}
}

func TestTeamCommandsRejectInvalidOrg(t *testing.T) {
	h := newHarness(t, teamsServer(devTeamJSON))
	for _, args := range [][]string{
		{"list", "acme/bad"},
		{"view", "acme/bad", "dev"},
		{"create", "acme/bad", "newteam"},
		{"edit", "acme/bad", "dev", "--description", "x"},
		{"delete", "acme/bad", "dev", "--yes"},
		{"members", "list", "acme/bad", "dev"},
		{"members", "add", "acme/bad", "dev", "bob"},
		{"members", "remove", "acme/bad", "dev", "alice", "--yes"},
		{"repos", "list", "acme/bad", "dev"},
		{"repos", "add", "acme/bad", "dev", "site"},
		{"repos", "remove", "acme/bad", "dev", "site", "--yes"},
	} {
		before := len(h.reqs)
		res := h.run(nil, false, "", append([]string{"org", "teams"}, args...)...)
		if res.code != fjoerr.ExitUsage || len(h.reqs) != before {
			t.Errorf("%v: exit %d, %d new requests, stderr %q (invalid org should fail before any API call)", args, res.code, len(h.reqs)-before, res.stderr)
		}
	}
}
