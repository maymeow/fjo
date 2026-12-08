//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// workflowFile asks for a runner label nobody has, so its runs stay waiting
// even when the test instance has a runner.
const workflowFile = `name: ci
on:
  push:
  workflow_dispatch:
jobs:
  build:
    runs-on: nobody-has-this-label
    steps:
      - run: echo hello
`

func TestRunsAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	client, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}
	me, err := client.CurrentUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("fjo-runs-%d", time.Now().UnixNano())
	repo, err := client.CreateRepository(ctx, "", api.CreateRepoOptions{Name: name, AutoInit: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.DeleteRepository(context.Background(), me.Login, name); err != nil {
			t.Errorf("clean up test repository: %v", err)
		}
	})
	full := me.Login + "/" + name

	var created struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	body := map[string]string{
		"content": base64.StdEncoding.EncodeToString([]byte(workflowFile)),
		"message": "Add workflow", "branch": repo.DefaultBranch,
	}
	if err := client.JSON(ctx, http.MethodPost, "repos/"+full+"/contents/.forgejo/workflows/ci.yml", body, &created); err != nil {
		t.Fatalf("seed workflow: %v", err)
	}

	r, env := envRunner(t, inst)
	invoke := func(args ...string) result {
		t.Helper()
		return r.run(env, "", append(append([]string{"run"}, args...), "-R", full)...)
	}
	type listed struct {
		ID         int64  `json:"databaseId"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		Name       string `json:"name"`
		Event      string `json:"event"`
		HeadBranch string `json:"headBranch"`
		HeadSha    string `json:"headSha"`
	}
	list := func(args ...string) []listed {
		t.Helper()
		res := invoke(append([]string{"list", "--json", "databaseId,status,conclusion,name,event,headBranch,headSha"}, args...)...)
		if res.code != 0 {
			t.Fatalf("run list %v: exit %d, stderr %q", args, res.code, res.stderr)
		}
		var runs []listed
		if err := json.Unmarshal([]byte(res.stdout), &runs); err != nil {
			t.Fatalf("run list %v: %v (%q)", args, err, res.stdout)
		}
		return runs
	}

	var first listed
	deadline := time.Now().Add(60 * time.Second)
	for {
		if runs := list(); len(runs) > 0 {
			first = runs[0]
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the push did not create a workflow run within 60 s; are Forgejo Actions enabled?")
		}
		time.Sleep(time.Second)
	}
	if first.Name != "ci.yml" || first.Event != "push" || first.HeadBranch != repo.DefaultBranch || first.HeadSha != created.Commit.SHA {
		t.Fatalf("unexpected run %+v (commit %s)", first, created.Commit.SHA)
	}
	if first.Status != api.RunStatusWaiting || first.Conclusion != "" {
		t.Errorf("a run without a runner should be waiting with no conclusion, got %+v", first)
	}

	matching := [][]string{
		{"-b", repo.DefaultBranch}, {"-b", "refs/heads/" + repo.DefaultBranch}, {"-w", "ci.yml"}, {"-e", "push"},
		{"-s", "waiting"}, {"-c", created.Commit.SHA}, {"-L", "1"},
	}
	for _, args := range matching {
		if runs := list(args...); len(runs) != 1 || runs[0].ID != first.ID {
			t.Errorf("run list %v = %+v, want exactly run %d", args, runs, first.ID)
		}
	}
	for _, args := range [][]string{{"-b", "nonexistent"}, {"-w", "other.yml"}, {"-e", "schedule"}, {"-s", "success"}, {"-c", strings.Repeat("0", 40)}} {
		if runs := list(args...); len(runs) != 0 {
			t.Errorf("run list %v = %+v, want no runs", args, runs)
		}
	}

	view := invoke("view", fmt.Sprint(first.ID), "--json", "status,conclusion", "--jq", `.status + "/" + .conclusion`)
	if view.code != 0 || view.stdout != "waiting/\n" {
		t.Fatalf("run view: %+v", view)
	}
	if res := invoke("view", fmt.Sprint(first.ID), "--exit-status"); res.code != 0 {
		t.Errorf("--exit-status on an unfinished run: exit %d", res.code)
	}
	if res := invoke("view", "999999999"); res.code != fjoerr.ExitNotFound {
		t.Errorf("run view of a missing run: exit %d, stderr %q", res.code, res.stderr)
	}

	assertListPagesPastTheServerPageSize(ctx, t, client, full, repo.DefaultBranch, invoke)
	assertActionsCapabilities(ctx, t, client, inst.version)
}

// assertListPagesPastTheServerPageSize dispatches enough runs to need a
// second page. Forgejo sends no Link header for GET /actions/runs, so this
// proves that fjo pages by page number.
func assertListPagesPastTheServerPageSize(ctx context.Context, t *testing.T, client *api.Client, full, branch string, invoke func(args ...string) result) {
	t.Helper()
	const dispatched = 55
	for range dispatched {
		err := client.JSON(ctx, http.MethodPost, "repos/"+full+"/actions/workflows/ci.yml/dispatches", map[string]string{"ref": branch}, nil)
		if err != nil {
			t.Fatalf("dispatch workflow: %v", err)
		}
	}
	want := dispatched + 1
	res := invoke("list", "-L", "500", "--json", "databaseId", "--jq", "[.[].databaseId] | unique | length")
	if res.code != 0 || res.stdout != fmt.Sprintf("%d\n", want) {
		t.Fatalf("run list -L 500 should return all %d runs: exit %d, stdout %q, stderr %q", want, res.code, res.stdout, res.stderr)
	}
	res = invoke("list", "-L", "52", "--json", "databaseId", "--jq", "length")
	if res.code != 0 || res.stdout != "52\n" {
		t.Fatalf("run list -L 52: exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
}

func assertActionsCapabilities(ctx context.Context, t *testing.T, client *api.Client, wantVersion string) {
	t.Helper()
	caps, err := client.Capabilities(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if caps.Source != api.SourceVersionTable {
		t.Fatalf("capabilities source = %s, want version-table", caps.Source)
	}
	seventeenOnly := map[string]api.Support{
		"jobs": caps.ActionsJobs, "logs": caps.ActionsLogs, "rerun": caps.ActionsRerun,
		"cancel": caps.ActionsCancel, "artifacts": caps.ActionsArtifacts, "delete": caps.ActionsDelete,
	}
	want := api.SupportYes
	if strings.HasPrefix(wantVersion, "15.") {
		want = api.SupportNo
	}
	if caps.ActionsRuns != api.SupportYes || caps.ActionsDispatch != api.SupportYes {
		t.Errorf("runs and dispatch must exist on every verified version: %+v", caps)
	}
	for group, got := range seventeenOnly {
		if got != want {
			t.Errorf("Actions %s = %s on Forgejo %s, want %s", group, got, wantVersion, want)
		}
	}

	swaggerCaps, err := client.CapabilitiesFromSwagger(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if swaggerCaps.Source != api.SourceSwagger {
		t.Fatalf("swagger capabilities source = %s, want swagger", swaggerCaps.Source)
	}
	wantSwagger := caps
	wantSwagger.Source = api.SourceSwagger
	if swaggerCaps != wantSwagger {
		t.Errorf("live swagger capabilities %+v disagree with version table %+v", swaggerCaps, caps)
	}
}
