//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
      - name: Say hello
        run: echo "hello from first"
      - name: Print the target
        run: echo "target is ${{ inputs.environment }}"
  second:
    needs: first
    runs-on: docker
    steps:
      - name: Say hello again
        run: echo "hello from second"
  slashed:
    name: checks/format
    runs-on: docker
    steps:
      - run: echo "hello from slashed"
`

// stuckWorkflow asks for a runner label nobody has, so its run stays waiting
// even when the test instance has a runner.
const stuckWorkflow = `name: stuck
on:
  workflow_dispatch:
jobs:
  only:
    runs-on: nobody-has-this-label
    steps:
      - run: echo never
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

// workflowRepo is a repository with the chained and stuck workflows.
type workflowRepo struct {
	inst   instance
	client *api.Client
	full   string
	branch string
	invoke func(args ...string) result
}

func newWorkflowRepo(t *testing.T) workflowRepo {
	t.Helper()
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
	seedFile(ctx, t, client, full, repo.DefaultBranch, ".forgejo/workflows/stuck.yml", stuckWorkflow)

	r, env := envRunner(t, inst)
	return workflowRepo{inst: inst, client: client, full: full, branch: repo.DefaultBranch, invoke: func(args ...string) result {
		t.Helper()
		return r.run(env, "", append(args, "-R", full)...)
	}}
}

// hasRunner reports whether scripts/test-forgejo.sh started a runner next to
// the instance, so that runs of the chained workflow finish.
func hasRunner() bool { return os.Getenv("FJO_TEST_RUNNER") == "1" }

func majorVersion(t *testing.T, inst instance) int {
	t.Helper()
	major, _, _ := strings.Cut(inst.version, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		t.Fatalf("cannot read the major version of %q", inst.version)
	}
	return n
}

func (w workflowRepo) dispatch(t *testing.T, workflow string, args ...string) int64 {
	t.Helper()
	res := w.invoke(append([]string{"workflow", "run", workflow}, args...)...)
	if res.code != 0 {
		t.Fatalf("workflow run %s: exit %d, stderr %q", workflow, res.code, res.stderr)
	}
	return dispatchedRunID(t.Context(), t, w.invoke, workflow, res.stdout)
}

func TestWorkflowRunAndWatchAgainstForgejo(t *testing.T) {
	w := newWorkflowRepo(t)
	invoke := w.invoke

	res := invoke("workflow", "run", "chained.yml", "-f", "environment=staging")
	if res.code != 0 {
		t.Fatalf("workflow run: exit %d, stderr %q", res.code, res.stderr)
	}
	t.Logf("Forgejo %s: workflow run stdout %q, stderr %q", w.inst.version, res.stdout, res.stderr)
	chainedID := dispatchedRunID(t.Context(), t, invoke, "chained.yml", res.stdout)

	if res := invoke("workflow", "run", "chained.yml", "--ref", "no-such-branch"); res.code != fjoerr.ExitConflict {
		t.Errorf("a missing ref: exit %d, stderr %q", res.code, res.stderr)
	}
	if res := invoke("workflow", "run", "missing.yml"); res.code != fjoerr.ExitNotFound {
		t.Errorf("a missing workflow file: exit %d, stderr %q", res.code, res.stderr)
	}

	stuckID := w.dispatch(t, "stuck.yml")
	started := time.Now()
	res = invoke("run", "watch", strconv.FormatInt(stuckID, 10), "--interval", "1s", "--timeout", "4s", "--exit-status")
	if res.code != fjoerr.ExitTimeout {
		t.Fatalf("run watch on a run no runner takes should time out: exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	if elapsed := time.Since(started); elapsed < 3*time.Second {
		t.Errorf("run watch ended after %s, before its timeout", elapsed)
	}
	if !strings.Contains(res.stdout, "(run "+strconv.FormatInt(stuckID, 10)+")") || !strings.Contains(res.stderr, "is still") {
		t.Errorf("run watch output: stdout %q, stderr %q", res.stdout, res.stderr)
	}
	if res := invoke("run", "watch", "999999999", "--timeout", "4s"); res.code != fjoerr.ExitNotFound {
		t.Errorf("run watch of a missing run: exit %d, stderr %q", res.code, res.stderr)
	}

	if !hasRunner() {
		t.Log("no runner: the chained run cannot finish, so run watch is not followed to success")
		return
	}
	res = invoke("run", "watch", strconv.FormatInt(chainedID, 10), "--interval", "1s", "--timeout", "180s", "--exit-status")
	if res.code != 0 || !strings.Contains(res.stdout, "success") {
		t.Fatalf("run watch of the chained run: exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	if res := invoke("run", "view", strconv.FormatInt(chainedID, 10), "--exit-status", "--json", "conclusion", "--jq", ".conclusion"); res.code != 0 || res.stdout != "success\n" {
		t.Errorf("run view of the finished run: %+v", res)
	}
}

func TestRunJobsAndLogsAgainstForgejo(t *testing.T) {
	w := newWorkflowRepo(t)
	if majorVersion(t, w.inst) < 17 {
		w.checkJobsAndLogsAreUnsupported(t)
		return
	}
	w.checkJobsAndLogsOfARunNobodyTook(t)
	if !hasRunner() {
		t.Skip("set FJO_TEST_RUNNER=1 (scripts/test-forgejo.sh does) to read the logs of a finished run")
	}
	w.checkJobsAndLogsOfAFinishedRun(t)
}

func (w workflowRepo) checkJobsAndLogsAreUnsupported(t *testing.T) {
	t.Helper()
	id := strconv.FormatInt(w.dispatch(t, "stuck.yml"), 10)
	for _, args := range [][]string{{"run", "jobs", id}, {"run", "logs", id}, {"run", "logs", "--job", "1"}, {"run", "view", id, "--json", "jobs"}} {
		res := w.invoke(args...)
		if res.code != fjoerr.ExitUnsupported || !strings.Contains(res.stderr, "needs Forgejo 17") {
			t.Errorf("%v on Forgejo %s: exit %d, stderr %q", args, w.inst.version, res.code, res.stderr)
		}
	}
	res := w.invoke("run", "view", id)
	if res.code != 0 || !strings.Contains(res.stdout, "Jobs are not available") {
		t.Errorf("run view on Forgejo %s: %+v", w.inst.version, res)
	}
}

func (w workflowRepo) checkJobsAndLogsOfARunNobodyTook(t *testing.T) {
	t.Helper()
	id := strconv.FormatInt(w.dispatch(t, "stuck.yml"), 10)
	res := w.invoke("run", "jobs", id)
	if res.code != 0 || !strings.HasPrefix(res.stdout, "waiting\tonly\t") {
		t.Fatalf("run jobs: %+v", res)
	}
	res = w.invoke("run", "jobs", id, "--json", "databaseId", "--jq", ".[0].databaseId")
	jobID := strings.TrimSpace(res.stdout)
	if res.code != 0 || jobID == "" {
		t.Fatalf("run jobs --json: %+v", res)
	}
	if res := w.invoke("run", "view", id); res.code != 0 || !strings.Contains(res.stdout, "waiting  only  (job "+jobID+")") {
		t.Errorf("run view: %+v", res)
	}
	if res := w.invoke("run", "logs", "--job", jobID); res.code != fjoerr.ExitNotFound || !strings.Contains(res.stderr, "has not been executed yet") {
		t.Errorf("the log of a job that has not run: exit %d, stderr %q", res.code, res.stderr)
	}
	dir := t.TempDir()
	if res := w.invoke("run", "logs", id, "-D", dir); res.code != 0 {
		t.Errorf("run logs -D: %+v", res)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".MISSING") {
		t.Errorf("a run nobody took unpacks to a placeholder: %v (err %v)", entries, err)
	}
	for _, args := range [][]string{{"run", "jobs", "999999999"}, {"run", "logs", "999999999"}, {"run", "logs", "--job", "999999999"}} {
		if res := w.invoke(args...); res.code != fjoerr.ExitNotFound {
			t.Errorf("%v: a bad ID on Forgejo 17 is not found, got exit %d, stderr %q", args, res.code, res.stderr)
		}
	}
}

func (w workflowRepo) checkJobsAndLogsOfAFinishedRun(t *testing.T) {
	t.Helper()
	id := strconv.FormatInt(w.dispatch(t, "chained.yml", "-f", "environment=staging"), 10)
	if res := w.invoke("run", "watch", id, "--interval", "1s", "--timeout", "180s", "--exit-status"); res.code != 0 {
		t.Fatalf("run watch: %+v", res)
	}
	res := w.invoke("run", "jobs", id, "--json", "databaseId,name,conclusion,needs,steps", "--jq", `.[] | [.databaseId, .name, .conclusion, (.needs|join(",")), (.steps|map(.name)|join("|"))] | @tsv`)
	jobs := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(res.stdout), "\n") {
		fields := strings.Split(line, "\t")
		jobs[fields[1]] = fields
	}
	first, second, slashed := jobs["first"], jobs["second"], jobs["checks/format"]
	if res.code != 0 || len(jobs) != 3 || first == nil || second == nil || slashed == nil {
		t.Fatalf("run jobs --json: %+v", res)
	}
	if first[2] != "success" || second[3] != "first" {
		t.Errorf("jobs: %v", jobs)
	}
	if want := "Set up job|Say hello|Print the target|Complete job"; first[4] != want {
		t.Errorf("steps of the first job: %q, want %q", first[4], want)
	}
	if res := w.invoke("run", "view", id); !strings.Contains(res.stdout, "success  first  (job "+first[0]+")") || strings.Contains(res.stdout, "Say hello") {
		t.Errorf("run view: %+v", res)
	}

	log := w.invoke("run", "logs", "--job", first[0])
	if log.code != 0 || !strings.Contains(log.stdout, "hello from first") || !strings.Contains(log.stdout, "target is staging") {
		t.Fatalf("job log: %+v", log)
	}
	step := w.invoke("run", "logs", "--job", first[0], "--step", "1")
	if step.code != 0 || !strings.Contains(step.stdout, "hello from first") || strings.Contains(step.stdout, "target is staging") {
		t.Errorf("job log of step 1: %+v", step)
	}
	grep := w.invoke("run", "logs", "--job", first[0], "--grep", "TARGET IS", "--ignore-case")
	if grep.code != 0 || strings.Count(grep.stdout, "\n") != 1 || !strings.Contains(grep.stdout, "target is staging") {
		t.Errorf("job log filtered by text: %+v", grep)
	}
	if res := w.invoke("run", "logs", "--job", first[0], "--attempt", "1"); res.code != 0 || res.stdout != log.stdout {
		t.Errorf("job log of attempt 1: %+v", res)
	}

	dir := t.TempDir()
	if res := w.invoke("run", "logs", id, "-D", dir); res.code != 0 {
		t.Fatalf("run logs -D: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, "second-"+second[0]+"-attempt-1.log"))
	if err != nil || !strings.Contains(string(data), "hello from second") {
		t.Errorf("unpacked log of the second job: %q (err %v)", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Errorf("unpacked logs: %v (err %v), want one file per job, including the job whose name has a slash", entries, err)
	}
	if res := w.invoke("run", "logs", id, "-D", dir); res.code != fjoerr.ExitConflict {
		t.Errorf("unpacking over existing logs: %+v", res)
	}
}

// dispatchedRunID returns the ID of the run a dispatch created. When the
// server answered with run info, stdout holds that ID and it must name the
// dispatched run; otherwise the newest workflow_dispatch run is it.
func dispatchedRunID(ctx context.Context, t *testing.T, invoke func(args ...string) result, workflow, stdout string) int64 {
	t.Helper()
	if id, err := strconv.ParseInt(strings.TrimSpace(stdout), 10, 64); err == nil {
		res := invoke("run", "view", strconv.FormatInt(id, 10), "--json", "event,name", "--jq", `.event + "/" + .name`)
		if res.code != 0 || res.stdout != "workflow_dispatch/"+workflow+"\n" {
			t.Fatalf("run %d from the dispatch response: %+v", id, res)
		}
		return id
	}
	deadline := time.Now().Add(30 * time.Second)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		res := invoke("run", "list", "-e", "workflow_dispatch", "-w", workflow, "--json", "databaseId")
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

// waitForRunStatus polls a run until it reaches the wanted status.
func waitForRunStatus(t *testing.T, w workflowRepo, id int64, want string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		res := w.invoke("run", "view", strconv.FormatInt(id, 10), "--json", "status", "--jq", ".status")
		if res.code == 0 && strings.TrimSpace(res.stdout) == want {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("run %d did not reach status %s within 30 s", id, want)
}

func TestRunMutationsAgainstForgejo(t *testing.T) {
	w := newWorkflowRepo(t)
	stuckID := w.dispatch(t, "stuck.yml")
	id := strconv.FormatInt(stuckID, 10)

	if majorVersion(t, w.inst) < 17 {
		for _, args := range [][]string{{"run", "rerun", id}, {"run", "cancel", id, "--yes"}, {"run", "delete", id, "--yes"}} {
			res := w.invoke(args...)
			if res.code != fjoerr.ExitUnsupported || !strings.Contains(res.stderr, "needs Forgejo 17") {
				t.Errorf("%v on Forgejo %s: exit %d, stderr %q", args, w.inst.version, res.code, res.stderr)
			}
		}
		return
	}

	// cancel a run no runner takes, then delete it
	if res := w.invoke("run", "cancel", id, "--yes"); res.code != 0 {
		t.Fatalf("run cancel: %+v", res)
	}
	waitForRunStatus(t, w, stuckID, api.RunStatusCancelled)
	if res := w.invoke("run", "delete", id); res.code != fjoerr.ExitUsage {
		t.Errorf("run delete without --yes: exit %d, stderr %q", res.code, res.stderr)
	}
	if res := w.invoke("run", "delete", id, "--yes"); res.code != 0 {
		t.Fatalf("run delete: %+v", res)
	}
	if res := w.invoke("run", "view", id); res.code != fjoerr.ExitNotFound {
		t.Errorf("run view of a deleted run: exit %d, stderr %q", res.code, res.stderr)
	}
	for _, args := range [][]string{{"run", "rerun", "999999999"}, {"run", "cancel", "999999999", "--yes"}, {"run", "delete", "999999999", "--yes"}} {
		if res := w.invoke(args...); res.code != fjoerr.ExitNotFound {
			t.Errorf("%v: a bad ID on Forgejo 17 is not found, got exit %d, stderr %q", args, res.code, res.stderr)
		}
	}

	if !hasRunner() {
		t.Skip("set FJO_TEST_RUNNER=1 (scripts/test-forgejo.sh does) to rerun a finished run")
	}
	// two finished runs: rerunning one resets its jobs to running, so the
	// job rerun needs a run of its own
	watchToSuccess := func() int64 {
		t.Helper()
		id := w.dispatch(t, "chained.yml")
		if res := w.invoke("run", "watch", strconv.FormatInt(id, 10), "--interval", "1s", "--timeout", "180s", "--exit-status"); res.code != 0 {
			t.Fatalf("run watch: %+v", res)
		}
		return id
	}
	jobRun, wholeRun := watchToSuccess(), watchToSuccess()
	res := w.invoke("run", "jobs", strconv.FormatInt(jobRun, 10), "--json", "databaseId", "--jq", ".[0].databaseId")
	if res.code != 0 || strings.TrimSpace(res.stdout) == "" {
		t.Fatalf("run jobs --json: %+v", res)
	}
	if res := w.invoke("run", "rerun", "--job", strings.TrimSpace(res.stdout)); res.code != 0 {
		t.Errorf("run rerun --job of a finished job: %+v", res)
	}
	if res := w.invoke("run", "rerun", strconv.FormatInt(wholeRun, 10)); res.code != 0 {
		t.Errorf("run rerun of a finished run: %+v", res)
	}
}

// TestRunArtifactsAgainstForgejo covers the error paths on 17 and exit 15 on
// 15. A real artifact cannot be produced here: the test runner executes in
// host mode and the host has no node, so actions/upload-artifact@v4 fails
// before it uploads anything (BACKLOG B-66).
func TestRunArtifactsAgainstForgejo(t *testing.T) {
	w := newWorkflowRepo(t)
	id := strconv.FormatInt(w.dispatch(t, "stuck.yml"), 10)

	if majorVersion(t, w.inst) < 17 {
		for _, args := range [][]string{{"run", "artifacts", id}, {"run", "download", id}} {
			res := w.invoke(args...)
			if res.code != fjoerr.ExitUnsupported || !strings.Contains(res.stderr, "needs Forgejo 17") {
				t.Errorf("%v on Forgejo %s: exit %d, stderr %q", args, w.inst.version, res.code, res.stderr)
			}
		}
		return
	}

	// a run without artifacts
	res := w.invoke("run", "artifacts", id)
	if res.code != 0 || res.stdout != "" || !strings.Contains(res.stderr, "has no artifacts") {
		t.Errorf("run artifacts of an empty run: %+v", res)
	}
	if res := w.invoke("run", "download", id, "-D", t.TempDir()); res.code != fjoerr.ExitNotFound {
		t.Errorf("run download of an empty run: exit %d, stderr %q", res.code, res.stderr)
	}
	for _, args := range [][]string{{"run", "artifacts", "999999999"}, {"run", "download", "999999999", "-D", t.TempDir()}} {
		if res := w.invoke(args...); res.code != fjoerr.ExitNotFound {
			t.Errorf("%v: a bad ID on Forgejo 17 is not found, got exit %d, stderr %q", args, res.code, res.stderr)
		}
	}
}
