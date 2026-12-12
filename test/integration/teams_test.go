//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// cliUser runs fjo as one account and checks the exit code.
type cliUser struct {
	name string
	r    *runner
	env  map[string]string
}

func (u cliUser) expect(t *testing.T, want fjoerr.ExitCode, args ...string) string {
	t.Helper()
	res := u.r.run(u.env, "", args...)
	if res.code != want {
		t.Errorf("%s: fjo %s: exit %d, want %d, stdout %q stderr %q", u.name, strings.Join(args, " "), res.code, want, res.stdout, res.stderr)
	}
	return res.stdout
}

// TestTeamsAndCollaboratorsAgainstForgejo covers Phase 6b with an owner, a
// read-only member and an outsider.
func TestTeamsAndCollaboratorsAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	admin, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano() % 1e10)
	pubOrg, privOrg := "fjo6b-pub-"+suffix, "fjo6b-priv-"+suffix
	member, outsider := "fjo6b-member-"+suffix, "fjo6b-out-"+suffix
	memberToken := createAccount(t, inst, admin, member, "member-pass-"+suffix)
	outsiderToken := createAccount(t, inst, admin, outsider, "outsider-pass-"+suffix)

	ownerRunner, ownerEnv := envRunner(t, inst)
	memberRunner, memberEnv := envRunnerToken(t, inst, memberToken)
	outsiderRunner, outsiderEnv := envRunnerToken(t, inst, outsiderToken)
	owner := cliUser{"owner", ownerRunner, ownerEnv}
	reader := cliUser{"reader", memberRunner, memberEnv}
	stranger := cliUser{"outsider", outsiderRunner, outsiderEnv}

	t.Cleanup(func() {
		bg := context.Background()
		for _, path := range []string{"repos/" + pubOrg + "/site", "repos/" + privOrg + "/site", "orgs/" + pubOrg, "orgs/" + privOrg} {
			if err := admin.JSON(bg, http.MethodDelete, path, nil, nil); err != nil {
				t.Logf("cleanup %s: %v", path, err)
			}
		}
	})

	owner.expect(t, fjoerr.ExitOK, "org", "create", pubOrg, "--visibility", "public")
	owner.expect(t, fjoerr.ExitOK, "org", "create", privOrg, "--visibility", "private")
	for _, org := range []string{pubOrg, privOrg} {
		body := map[string]any{"name": "site", "private": org == privOrg, "auto_init": true}
		if err := admin.JSON(ctx, http.MethodPost, "orgs/"+org+"/repos", body, nil); err != nil {
			t.Fatalf("create repo in %s: %v", org, err)
		}
	}

	owner.expect(t, fjoerr.ExitOK, "org", "teams", "create", pubOrg, "readers")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "create", pubOrg, "dev", "--permission", "write", "--description", "developers")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "create", pubOrg, "devops", "--permission", "admin")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "members", "add", pubOrg, "readers", member)

	out := owner.expect(t, fjoerr.ExitOK, "org", "teams", "list", pubOrg)
	for _, name := range []string{"readers", "dev", "devops"} {
		if !strings.Contains(out, name+"\t") {
			t.Errorf("teams list misses %s: %q", name, out)
		}
	}
	out = owner.expect(t, fjoerr.ExitOK, "org", "teams", "view", pubOrg, "DEV", "--json", "name,permission,units")
	if !strings.Contains(out, `"name":"dev"`) || !strings.Contains(out, `"permission":"write"`) {
		t.Errorf("view dev: %q", out)
	}
	for _, unit := range []string{"repo.code", "repo.issues", "repo.pulls", "repo.releases", "repo.wiki", "repo.projects", "repo.packages", "repo.actions"} {
		if !strings.Contains(out, `"`+unit+`"`) {
			t.Errorf("new write team misses unit %s: %q", unit, out)
		}
	}
	owner.expect(t, fjoerr.ExitNotFound, "org", "teams", "view", pubOrg, "de")

	owner.expect(t, fjoerr.ExitOK, "org", "teams", "members", "add", pubOrg, "dev", member)
	out = owner.expect(t, fjoerr.ExitOK, "org", "teams", "members", "list", pubOrg, "dev")
	if !strings.Contains(out, member) {
		t.Errorf("members list: %q", out)
	}
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "members", "remove", pubOrg, "dev", member, "--yes")
	owner.expect(t, fjoerr.ExitNotFound, "org", "teams", "members", "remove", pubOrg, "dev", member, "--yes")

	owner.expect(t, fjoerr.ExitOK, "org", "teams", "repos", "add", pubOrg, "dev", "site")
	out = owner.expect(t, fjoerr.ExitOK, "org", "teams", "repos", "list", pubOrg, "dev")
	if !strings.Contains(out, pubOrg+"/site") {
		t.Errorf("repos list: %q", out)
	}

	owner.expect(t, fjoerr.ExitOK, "org", "teams", "edit", pubOrg, "dev", "--permission", "read")
	out = owner.expect(t, fjoerr.ExitOK, "org", "teams", "view", pubOrg, "dev", "--json", "permission,description,units")
	if !strings.Contains(out, `"permission":"read"`) || !strings.Contains(out, `"description":"developers"`) || !strings.Contains(out, `"repo.code"`) {
		t.Errorf("after permission edit: %q", out)
	}
	var mixed api.Team
	if err := admin.JSON(ctx, http.MethodPost, "orgs/"+pubOrg+"/teams", map[string]any{
		"name": "mixed", "permission": "read", "units_map": map[string]string{"repo.code": "write", "repo.issues": "read"},
	}, &mixed); err != nil {
		t.Fatalf("create mixed team: %v", err)
	}
	for _, want := range []string{"true", "false"} {
		owner.expect(t, fjoerr.ExitOK, "org", "teams", "edit", pubOrg, "mixed", "--includes-all-repositories="+want)
		out = owner.expect(t, fjoerr.ExitOK, "org", "teams", "view", pubOrg, "mixed", "--json", "includesAllRepositories")
		if !strings.Contains(out, `"includesAllRepositories":`+want) {
			t.Errorf("after --includes-all-repositories=%s: %q", want, out)
		}
	}
	var kept struct {
		UnitsMap map[string]string `json:"units_map"`
	}
	if err := admin.JSON(ctx, http.MethodGet, fmt.Sprintf("teams/%d", mixed.ID), nil, &kept); err != nil {
		t.Fatalf("get mixed team: %v", err)
	}
	if kept.UnitsMap["repo.code"] != "write" || kept.UnitsMap["repo.issues"] != "read" {
		t.Errorf("per-unit access changed: %v", kept.UnitsMap)
	}
	owner.expect(t, fjoerr.ExitUsage, "org", "teams", "edit", pubOrg, "Owners", "--includes-all-repositories=false")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "edit", pubOrg, "devops", "--name", "ops")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "view", pubOrg, "ops")

	teamWrites := [][]string{
		{"org", "teams", "create", pubOrg, "intruders"},
		{"org", "teams", "edit", pubOrg, "dev", "--description", "x"},
		{"org", "teams", "delete", pubOrg, "dev", "--yes"},
		{"org", "teams", "members", "add", pubOrg, "dev", outsider},
		{"org", "teams", "members", "remove", pubOrg, "readers", member, "--yes"},
		{"org", "teams", "repos", "add", pubOrg, "dev", "site"},
		{"org", "teams", "repos", "remove", pubOrg, "dev", "site", "--yes"},
	}
	for _, args := range teamWrites {
		stranger.expect(t, fjoerr.ExitForbidden, args...)
		reader.expect(t, fjoerr.ExitForbidden, args...)
	}
	for _, args := range [][]string{
		{"org", "teams", "list", privOrg},
		{"org", "teams", "view", privOrg, "owners"},
		{"org", "teams", "create", privOrg, "intruders"},
		{"org", "teams", "delete", privOrg, "owners", "--yes"},
	} {
		stranger.expect(t, fjoerr.ExitNotFound, args...)
	}

	collaborator := func(org string, args ...string) []string {
		return slices.Concat([]string{"repo", "collaborator"}, args, []string{"-R", org + "/site"})
	}
	owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "add", member, "--permission", "read")...)
	out = owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "list")...)
	if !strings.Contains(out, member) {
		t.Errorf("collaborator list: %q", out)
	}
	out = owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "permission", member)...)
	if strings.TrimSpace(out) != "read" {
		t.Errorf("permission after add: %q", out)
	}
	for _, args := range [][]string{
		{"add", outsider},
		{"remove", member, "--yes"},
	} {
		stranger.expect(t, fjoerr.ExitForbidden, collaborator(pubOrg, args...)...)
		reader.expect(t, fjoerr.ExitForbidden, collaborator(pubOrg, args...)...)
		stranger.expect(t, fjoerr.ExitNotFound, collaborator(privOrg, args...)...)
	}
	owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "add", member)...)
	out = owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "permission", member)...)
	if strings.TrimSpace(out) != "write" {
		t.Errorf("permission after change: %q", out)
	}
	owner.expect(t, fjoerr.ExitNotFound, collaborator(pubOrg, "remove", outsider, "--yes")...)
	owner.expect(t, fjoerr.ExitConflict, collaborator(pubOrg, "add", "fjo6b-nobody-"+suffix)...)
	owner.expect(t, fjoerr.ExitOK, collaborator(pubOrg, "remove", member, "--yes")...)
	owner.expect(t, fjoerr.ExitNotFound, collaborator(pubOrg, "remove", member, "--yes")...)

	owner.expect(t, fjoerr.ExitOK, "org", "teams", "repos", "remove", pubOrg, "dev", "site", "--yes")
	owner.expect(t, fjoerr.ExitNotFound, "org", "teams", "repos", "remove", pubOrg, "dev", "site", "--yes")
	owner.expect(t, fjoerr.ExitOK, "org", "teams", "delete", pubOrg, "dev", "--yes")
	owner.expect(t, fjoerr.ExitNotFound, "org", "teams", "view", pubOrg, "dev")
}
