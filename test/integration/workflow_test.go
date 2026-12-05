//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

const chainedWorkflow = `name: chained
on:
  workflow_dispatch:
    inputs:
      environment:
        description: target
        default: dev
jobs:
  first:
    runs-on: docker
    steps:
      - run: echo first
  second:
    needs: first
    runs-on: docker
    steps:
      - run: echo second
`

func seedFile(ctx context.Context, t *testing.T, client *api.Client, full, branch, path, content string) {
	t.Helper()
	body := map[string]string{
		"content": base64.StdEncoding.EncodeToString([]byte(content)), "message": "Add " + path, "branch": branch,
	}
	if err := client.JSON(ctx, http.MethodPost, "repos/"+full+"/contents/"+path, body, nil); err != nil {
		t.Fatalf("seed %s: %v", path, err)
	}
}

func TestWorkflowRunAndWatchAgainstForgejo(t *testing.T) {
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
	name := fmt.Sprintf("fjo-workflow-%d", time.Now().UnixNano())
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
	seedFile(ctx, t, client, full, repo.DefaultBranch, ".forgejo/workflows/chained.yml", chainedWorkflow)

	r, env := envRunner(t, inst)
	invoke := func(args ...string) result {
		t.Helper()
		return r.run(env, "", append(args, "-R", full)...)
	}

	res := invoke("workflow", "run", "chained.yml", "-f", "environment=staging")
	if res.code != 0 {
		t.Fatalf("workflow run: exit %d, stderr %q", res.code, res.stderr)
	}
	t.Logf("Forgejo %s: workflow run stdout %q, stderr %q", inst.version, res.stdout, res.stderr)
	runID := dispatchedRunID(ctx, t, invoke, res.stdout)

	if res := invoke("workflow", "run", "chained.yml", "--ref", "no-such-branch"); res.code != fjoerr.ExitConflict {
		t.Errorf("a missing ref: exit %d, stderr %q", res.code, res.stderr)
	}
	if res := invoke("workflow", "run", "missing.yml"); res.code != fjoerr.ExitNotFound {
		t.Errorf("a missing workflow file: exit %d, stderr %q", res.code, res.stderr)
	}

	started := time.Now()
	res = invoke("run", "watch", strconv.FormatInt(runID, 10), "--interval", "1s", "--timeout", "4s", "--exit-status")
	if res.code != fjoerr.ExitTimeout {
		t.Fatalf("run watch on a run without a runner should time out: exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	if elapsed := time.Since(started); elapsed < 3*time.Second {
		t.Errorf("run watch ended after %s, before its timeout", elapsed)
	}
	if !strings.Contains(res.stdout, "(run "+strconv.FormatInt(runID, 10)+")") || !strings.Contains(res.stderr, "is still") {
		t.Errorf("run watch output: stdout %q, stderr %q", res.stdout, res.stderr)
	}
	if res := invoke("run", "watch", "999999999", "--timeout", "4s"); res.code != fjoerr.ExitNotFound {
		t.Errorf("run watch of a missing run: exit %d, stderr %q", res.code, res.stderr)
	}
}

// dispatchedRunID returns the ID of the run a dispatch created. When the
// server answered with run info, stdout holds that ID and it must name the
// dispatched run; otherwise the newest workflow_dispatch run is it.
func dispatchedRunID(ctx context.Context, t *testing.T, invoke func(args ...string) result, stdout string) int64 {
	t.Helper()
	if id, err := strconv.ParseInt(strings.TrimSpace(stdout), 10, 64); err == nil {
		res := invoke("run", "view", strconv.FormatInt(id, 10), "--json", "event,name", "--jq", `.event + "/" + .name`)
		if res.code != 0 || res.stdout != "workflow_dispatch/chained.yml\n" {
			t.Fatalf("run %d from the dispatch response: %+v", id, res)
		}
		return id
	}
	deadline := time.Now().Add(30 * time.Second)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		res := invoke("run", "list", "-e", "workflow_dispatch", "-w", "chained.yml", "--json", "databaseId")
		var runs []struct {
			ID int64 `json:"databaseId"`
		}
		if res.code == 0 && json.Unmarshal([]byte(res.stdout), &runs) == nil && len(runs) > 0 {
			return runs[0].ID
		}
		time.Sleep(time.Second)
	}
	t.Fatal("the dispatch did not create a run within 30 s")
	return 0
}
