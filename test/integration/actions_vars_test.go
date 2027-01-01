//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

func newActionsUserRepo(t *testing.T, c *api.Client, owner, name string, private bool) string {
	t.Helper()
	if _, err := c.CreateRepository(t.Context(), "", api.CreateRepoOptions{Name: name, Private: &private, AutoInit: true}); err != nil {
		t.Fatalf("create repository %s: %v", name, err)
	}
	t.Cleanup(func() {
		if err := c.DeleteRepository(context.Background(), owner, name); err != nil {
			t.Logf("cleanup repository %s: %v", name, err)
		}
	})
	return owner + "/" + name
}

func writeActionsValue(t *testing.T, dir, name, value string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// runActionsCLI checks an exit code and marker absence without printing arguments or output that could contain a secret.
func runActionsCLI(t *testing.T, r *runner, env map[string]string, stdin string, markers []string, want fjoerr.ExitCode, stage string, args ...string) result {
	t.Helper()
	res := r.run(env, stdin, args...)
	if res.code != want {
		t.Fatalf("%s: exit %d, want %d", stage, res.code, want)
	}
	for _, marker := range markers {
		if strings.Contains(res.stdout, marker) || strings.Contains(res.stderr, marker) {
			t.Errorf("%s: secret marker appeared in output", stage)
		}
	}
	return res
}

func decodeActionsJSON(t *testing.T, stage, output string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(output), target); err != nil {
		t.Fatalf("%s: invalid JSON: %v", stage, err)
	}
}

func assertSecretCount(t *testing.T, c *api.Client, ctx context.Context, owner, repo string, want int) []api.Secret {
	t.Helper()
	secrets, err := c.ListRepoSecrets(ctx, owner, repo, 0)
	if err != nil {
		t.Fatalf("list secrets as admin: %v", err)
	}
	if len(secrets) != want {
		t.Fatalf("admin secret count = %d, want %d", len(secrets), want)
	}
	return secrets
}

func TestSecretsAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	c, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}
	me, err := c.CurrentUser(ctx)
	if err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano() % 1e10)
	repo := "fjo-secrets-" + suffix
	full := newActionsUserRepo(t, c, me.Login, repo, true)
	r, env := envRunner(t, inst)
	dir := t.TempDir()
	const name = "MY_SECRET"
	first := "s3cr3t-one-" + suffix
	second := "s3cr3t-two-" + suffix
	markers := []string{first, second}
	firstFile := writeActionsValue(t, dir, "first.secret", first+"\n")
	secondFile := writeActionsValue(t, dir, "second.secret", second+"\n")
	run := func(want fjoerr.ExitCode, stage string, args ...string) result {
		return runActionsCLI(t, r, env, "", markers, want, stage, args...)
	}

	run(fjoerr.ExitUsage, "secret value flag", "secret", "set", "FLAGGED", "-R", full, "--body", first)
	assertSecretCount(t, c, ctx, me.Login, repo, 0)

	res := run(fjoerr.ExitError, "invalid secret name", "secret", "set", "bad-name", "-R", full, "--body-file", firstFile)
	if !strings.Contains(strings.ToLower(res.stderr), "name") {
		t.Error("invalid secret name: stderr lacks the server name error")
	}
	assertSecretCount(t, c, ctx, me.Login, repo, 0)

	res = run(fjoerr.ExitOK, "create secret", "secret", "set", name, "-R", full, "--body-file", firstFile, "--debug")
	if !strings.Contains(res.stderr, "http request") {
		t.Error("create secret: debug output has no HTTP trace")
	}
	assertSecretCount(t, c, ctx, me.Login, repo, 1)

	run(fjoerr.ExitOK, "update secret", "secret", "set", name, "-R", full, "--body-file", secondFile, "--debug")
	res = run(fjoerr.ExitOK, "list secret", "secret", "list", "-R", full, "--json", "createdAt,name", "--debug")
	var listed []struct {
		Name      string     `json:"name"`
		CreatedAt *time.Time `json:"createdAt"`
	}
	decodeActionsJSON(t, "list secret", res.stdout, &listed)
	if len(listed) != 1 || listed[0].Name != name || listed[0].CreatedAt == nil {
		t.Errorf("list secret: got %d entries with incorrect metadata, want one %s with createdAt", len(listed), name)
	}

	err = c.JSON(ctx, http.MethodGet, fmt.Sprintf("repos/%s/%s/actions/secrets/%s", me.Login, repo, name), nil, nil)
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusMethodNotAllowed {
		t.Error("secret readback: want HTTP 405")
	}

	run(fjoerr.ExitUsage, "delete secret without confirmation", "secret", "delete", name, "-R", full)
	assertSecretCount(t, c, ctx, me.Login, repo, 1)
	run(fjoerr.ExitOK, "delete secret", "secret", "delete", name, "-R", full, "--yes", "--debug")
	assertSecretCount(t, c, ctx, me.Login, repo, 0)
	run(fjoerr.ExitNotFound, "delete missing secret", "secret", "delete", name, "-R", full, "--yes")
}

func assertVariableValue(t *testing.T, c *api.Client, ctx context.Context, owner, repo, name, want string) {
	t.Helper()
	variable, err := c.GetRepoVariable(ctx, owner, repo, name)
	if err != nil {
		t.Fatalf("get variable %s as admin: %v", name, err)
	}
	if variable.Data != want {
		t.Errorf("admin variable %s: value mismatch", name)
	}
}

func assertVariableMissing(t *testing.T, c *api.Client, ctx context.Context, owner, repo, name string) {
	t.Helper()
	_, err := c.GetRepoVariable(ctx, owner, repo, name)
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("admin variable %s: want HTTP 404", name)
	}
}

func TestVariablesAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	c, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}
	me, err := c.CurrentUser(ctx)
	if err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano() % 1e10)
	repo := "fjo-variables-" + suffix
	full := newActionsUserRepo(t, c, me.Login, repo, true)
	r, env := envRunner(t, inst)
	const name = "MY_VAR"
	first := "variable-one-" + suffix
	second := "variable-two-" + suffix
	run := func(want fjoerr.ExitCode, stage string, args ...string) result {
		return runActionsCLI(t, r, env, "", nil, want, stage, args...)
	}

	res := run(fjoerr.ExitError, "invalid variable name", "variable", "set", "bad-name", "-R", full, "--body", first)
	if !strings.Contains(strings.ToLower(res.stderr), "name") {
		t.Error("invalid variable name: stderr lacks the server name error")
	}
	assertVariableMissing(t, c, ctx, me.Login, repo, "bad-name")

	run(fjoerr.ExitOK, "create variable", "variable", "set", name, "-R", full, "--body", first)
	assertVariableValue(t, c, ctx, me.Login, repo, name, first)
	res = run(fjoerr.ExitOK, "list variables", "variable", "list", "-R", full, "--json", "name,value")
	var listed []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	decodeActionsJSON(t, "list variables", res.stdout, &listed)
	if len(listed) != 1 || listed[0].Name != name || listed[0].Value != first {
		t.Errorf("list variables: got %d entries with incorrect name/value mapping", len(listed))
	}
	res = run(fjoerr.ExitOK, "get variable", "variable", "get", name, "-R", full)
	if res.stdout != first+"\n" {
		t.Error("get variable: raw value mismatch after create")
	}

	run(fjoerr.ExitOK, "update variable", "variable", "set", name, "-R", full, "--body", second)
	assertVariableValue(t, c, ctx, me.Login, repo, name, second)
	res = run(fjoerr.ExitOK, "get updated variable", "variable", "get", name, "-R", full)
	if res.stdout != second+"\n" {
		t.Error("get variable: raw value mismatch after update")
	}
	res = run(fjoerr.ExitOK, "list updated variable", "variable", "list", "-R", full, "--json", "name,value")
	decodeActionsJSON(t, "list updated variable", res.stdout, &listed)
	if len(listed) != 1 || listed[0].Name != name || listed[0].Value != second {
		t.Errorf("list updated variable: got %d entries with incorrect name/value mapping", len(listed))
	}

	run(fjoerr.ExitNotFound, "get missing variable", "variable", "get", "MISSING", "-R", full)
	run(fjoerr.ExitUsage, "delete variable without confirmation", "variable", "delete", name, "-R", full)
	assertVariableValue(t, c, ctx, me.Login, repo, name, second)
	run(fjoerr.ExitOK, "delete variable", "variable", "delete", name, "-R", full, "--yes")
	assertVariableMissing(t, c, ctx, me.Login, repo, name)
	run(fjoerr.ExitNotFound, "delete missing variable", "variable", "delete", name, "-R", full, "--yes")
}

func TestActionsVarsPermissionsAgainstForgejo(t *testing.T) {
	inst := configured(t)
	ctx := t.Context()
	c, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}
	me, err := c.CurrentUser(ctx)
	if err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano() % 1e10)
	publicRepo := "fjo-actions-pub-" + suffix
	publicFull := newActionsUserRepo(t, c, me.Login, publicRepo, false)
	privateOrg := "fjo-actions-priv-" + suffix
	if err := c.JSON(ctx, http.MethodPost, "orgs", map[string]any{"username": privateOrg, "visibility": "private"}, nil); err != nil {
		t.Fatalf("create private org: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, path := range []string{"repos/" + privateOrg + "/site", "orgs/" + privateOrg} {
			if err := c.JSON(bg, http.MethodDelete, path, nil, nil); err != nil {
				t.Logf("cleanup %s: %v", path, err)
			}
		}
	})
	if err := c.JSON(ctx, http.MethodPost, "orgs/"+privateOrg+"/repos", map[string]any{"name": "site", "private": true, "auto_init": true}, nil); err != nil {
		t.Fatalf("create private org repo: %v", err)
	}
	privateFull := privateOrg + "/site"

	nonAdmin := "fjo-actions-nonadmin-" + suffix
	outsider := "fjo-actions-outsider-" + suffix
	nonAdminToken := createAccount(t, inst, c, nonAdmin, "Password-"+suffix)
	outsiderToken := createAccount(t, inst, c, outsider, "Password-"+suffix)
	nonAdminRunner, nonAdminEnv := envRunnerToken(t, inst, nonAdminToken)
	outsiderRunner, outsiderEnv := envRunnerToken(t, inst, outsiderToken)
	targets := []struct {
		name  string
		full  string
		owner string
		repo  string
		want  fjoerr.ExitCode
		r     *runner
		env   map[string]string
	}{
		{name: "public non-admin", full: publicFull, owner: me.Login, repo: publicRepo, want: fjoerr.ExitForbidden, r: nonAdminRunner, env: nonAdminEnv},
		{name: "private org outsider", full: privateFull, owner: privateOrg, repo: "site", want: fjoerr.ExitNotFound, r: outsiderRunner, env: outsiderEnv},
	}

	seedMarker := "s3cr3t-seeded-" + suffix
	intruderMarker := "s3cr3t-intruder-" + suffix
	seedValue := "variable-seeded-" + suffix
	intruderValue := "variable-intruder-" + suffix
	markers := []string{seedMarker, intruderMarker}
	for _, tc := range targets {
		created, err := c.SetRepoSecret(ctx, tc.owner, tc.repo, "SEEDED", seedMarker)
		if err != nil {
			t.Fatalf("seed secret on %s: %v", tc.full, err)
		}
		if !created {
			t.Errorf("seed secret on %s: already existed", tc.full)
		}
		if err := c.CreateRepoVariable(ctx, tc.owner, tc.repo, "SEEDED_VAR", seedValue); err != nil {
			t.Fatalf("seed variable on %s: %v", tc.full, err)
		}

		commands := []struct {
			stage string
			stdin string
			args  []string
		}{
			{stage: "secret list", args: []string{"secret", "list", "-R", tc.full}},
			{stage: "secret update", stdin: intruderMarker + "\n", args: []string{"secret", "set", "SEEDED", "-R", tc.full}},
			{stage: "secret create", stdin: intruderMarker + "\n", args: []string{"secret", "set", "INTRUDER", "-R", tc.full}},
			{stage: "secret delete", args: []string{"secret", "delete", "SEEDED", "-R", tc.full, "--yes"}},
			{stage: "variable list", args: []string{"variable", "list", "-R", tc.full}},
			{stage: "variable get", args: []string{"variable", "get", "SEEDED_VAR", "-R", tc.full}},
			{stage: "variable update", args: []string{"variable", "set", "SEEDED_VAR", "-R", tc.full, "--body", intruderValue}},
			{stage: "variable create", args: []string{"variable", "set", "INTRUDER_VAR", "-R", tc.full, "--body", intruderValue}},
			{stage: "variable delete", args: []string{"variable", "delete", "SEEDED_VAR", "-R", tc.full, "--yes"}},
		}
		for _, command := range commands {
			runActionsCLI(t, tc.r, tc.env, command.stdin, markers, tc.want, tc.name+" "+command.stage, command.args...)
		}

		secrets := assertSecretCount(t, c, ctx, tc.owner, tc.repo, 1)
		if secrets[0].Name != "SEEDED" {
			t.Errorf("%s: seeded secret metadata changed", tc.name)
		}
		assertVariableValue(t, c, ctx, tc.owner, tc.repo, "SEEDED_VAR", seedValue)
		assertVariableMissing(t, c, ctx, tc.owner, tc.repo, "INTRUDER_VAR")
	}
}
