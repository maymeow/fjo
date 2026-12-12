//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// TestOrgsAgainstForgejo covers Phase 6a: the three identities (owner, member,
// outsider) are created through POST /admin/users with the admin token, as
// PHASE6.txt requires, without changing scripts/test-forgejo.sh.
func TestOrgsAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	admin, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano())
	pubOrg := "fjo-pub-" + suffix
	privOrg := "fjo-priv-" + suffix
	member := "fjo-member-" + suffix
	outsider := "fjo-outsider-" + suffix
	memberToken := createAccount(t, inst, admin, member, "member-pass-"+suffix)
	outsiderToken := createAccount(t, inst, admin, outsider, "outsider-pass-"+suffix)

	r, env := envRunner(t, inst)
	t.Cleanup(func() {
		bg := context.Background()
		_ = admin.JSON(bg, http.MethodDelete, "orgs/"+pubOrg, nil, nil)
		_ = admin.JSON(bg, http.MethodDelete, "orgs/"+privOrg, nil, nil)
	})

	res := r.run(env, "", "org", "create", pubOrg, "--visibility", "public", "--description", "public org")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("create public org: exit %d, stderr %q", res.code, res.stderr)
	}
	res = r.run(env, "", "org", "create", privOrg, "--visibility", "private")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("create private org: exit %d, stderr %q", res.code, res.stderr)
	}
	var team struct {
		ID int64 `json:"id"`
	}
	if err := admin.JSON(ctx, http.MethodPost, "orgs/"+pubOrg+"/teams",
		map[string]any{"name": "readers", "permission": "read",
			"units": []string{"repo.code", "repo.issues", "repo.pulls"}}, &team); err != nil {
		t.Fatalf("create team: %v", err)
	}
	if err := admin.JSON(ctx, http.MethodPut, fmt.Sprintf("teams/%d/members/%s", team.ID, member), nil, nil); err != nil {
		t.Fatalf("add member: %v", err)
	}

	res = r.run(env, "", "org", "list")
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, pubOrg) || !strings.Contains(res.stdout, privOrg) {
		t.Errorf("org list: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = r.run(env, "", "org", "view", pubOrg)
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, "name:\t"+pubOrg) {
		t.Errorf("org view: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = r.run(env, "", "org", "view", pubOrg, "--json", "name,visibility")
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, `"name":"`+pubOrg+`"`) || !strings.Contains(res.stdout, `"visibility":"public"`) {
		t.Errorf("org view --json: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = r.run(env, "", "org", "members", pubOrg)
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, member) {
		t.Errorf("org members: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	version, err := admin.ServerVersion(ctx)
	if err != nil {
		t.Fatalf("ServerVersion: %v", err)
	}
	res = r.run(env, "", "org", "view", pubOrg, "--json", "createdAt")
	wantCreated := `"createdAt":"`
	if strings.HasPrefix(version, "15.") {
		wantCreated = `"createdAt":null`
	}
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, wantCreated) {
		t.Errorf("org view --json createdAt on Forgejo %s: exit %d stdout %q, want %s", version, res.code, res.stdout, wantCreated)
	}
	res = r.run(env, "", "org", "edit", pubOrg, "--description", "edited by owner")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("org edit: exit %d, stderr %q", res.code, res.stderr)
	}

	// The outsider sees the public org but every write is exit 11, and the
	// private org is invisible: exit 12 with the documented message.
	o, oenv := envRunnerToken(t, inst, outsiderToken)
	res = o.run(oenv, "", "org", "view", pubOrg)
	if res.code != fjoerr.ExitOK {
		t.Errorf("outsider view public org: exit %d, stderr %q", res.code, res.stderr)
	}
	res = o.run(oenv, "", "org", "edit", pubOrg, "--description", "hijack")
	if res.code != fjoerr.ExitForbidden {
		t.Errorf("outsider edit public org: exit %d, want 11, stderr %q", res.code, res.stderr)
	}
	res = o.run(oenv, "", "org", "delete", pubOrg, "--yes")
	if res.code != fjoerr.ExitForbidden {
		t.Errorf("outsider delete public org: exit %d, want 11, stderr %q", res.code, res.stderr)
	}
	// A non-member sees only public members, and membership is private by
	// default, so the list is empty but the command still succeeds.
	res = o.run(oenv, "", "org", "members", pubOrg)
	if res.code != fjoerr.ExitOK || strings.Contains(res.stdout, member) {
		t.Errorf("outsider members of public org: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	// A private org is 404 (exit 12) for view; the server answers 403
	// (exit 11) for edit/delete and an empty list for members, which fjo
	// turns into exit 12 by checking that the org is visible (B-72).
	res = o.run(oenv, "", "org", "view", privOrg)
	if res.code != fjoerr.ExitNotFound {
		t.Errorf("outsider view private org: exit %d, want 12, stderr %q", res.code, res.stderr)
	}
	if !strings.Contains(res.stderr, "not found or not visible to this account") {
		t.Errorf("outsider view private org: stderr missing hint: %q", res.stderr)
	}
	for _, args := range [][]string{
		{"org", "edit", privOrg, "--description", "x"},
		{"org", "delete", privOrg, "--yes"},
	} {
		res = o.run(oenv, "", args...)
		if res.code != fjoerr.ExitForbidden {
			t.Errorf("outsider %v on private org: exit %d, want 11, stderr %q", args, res.code, res.stderr)
		}
	}
	res = o.run(oenv, "", "org", "members", privOrg)
	if res.code != fjoerr.ExitNotFound {
		t.Errorf("outsider members of private org: exit %d, want 12, stderr %q", res.code, res.stderr)
	}
	if !strings.Contains(res.stderr, "not found or not visible to this account") {
		t.Errorf("outsider members of private org: stderr missing hint: %q", res.stderr)
	}

	// The member can read the public org's members but not write.
	m, menv := envRunnerToken(t, inst, memberToken)
	res = m.run(menv, "", "org", "members", pubOrg)
	if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, member) {
		t.Errorf("member lists members of public org: exit %d stdout %q stderr %q", res.code, res.stdout, res.stderr)
	}
	res = m.run(menv, "", "org", "edit", pubOrg, "--description", "member hijack")
	if res.code != fjoerr.ExitForbidden {
		t.Errorf("member edit public org: exit %d, want 11, stderr %q", res.code, res.stderr)
	}

	// Without --yes and without a TTY the delete is refused (exit 10) and
	// nothing is deleted.
	res = r.run(env, "", "org", "delete", pubOrg)
	if res.code != fjoerr.ExitUsage {
		t.Errorf("delete without --yes: exit %d, want 10, stderr %q", res.code, res.stderr)
	}
	if _, err := admin.GetOrg(ctx, pubOrg); err != nil {
		t.Errorf("org deleted despite refused confirmation: %v", err)
	}

	res = r.run(env, "", "org", "delete", pubOrg, "--yes")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("delete with --yes: exit %d, stderr %q", res.code, res.stderr)
	}
	res = r.run(env, "", "org", "view", pubOrg)
	if res.code != fjoerr.ExitNotFound {
		t.Errorf("deleted org still visible: exit %d, stderr %q", res.code, res.stderr)
	}
}
