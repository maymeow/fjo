//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/config"
)

// createAccount creates a Forgejo user through POST /admin/users with the
// admin token and returns an access token for the new account. The token is
// generated with `forgejo admin user generate-access-token` inside the test
// container (scripts/test-forgejo.sh): the API token endpoints do not return
// the raw token on Forgejo 15 (/admin/users/{u}/tokens is 404 there and
// /users/{u}/tokens answers with the sha1 hash only). The account is deleted
// when the test finishes.
func createAccount(t *testing.T, inst instance, client *api.Client, username, password string) string {
	t.Helper()
	ctx := context.Background()
	err := client.JSON(ctx, http.MethodPost, "admin/users", map[string]any{
		"username":             username,
		"email":                username + "@example.com",
		"password":             password,
		"must_change_password": false,
		"send_notify":          false,
		"visibility":           "public",
	}, nil)
	if err != nil {
		t.Fatalf("create account %s: %v", username, err)
	}
	t.Cleanup(func() {
		_ = client.JSON(context.Background(), http.MethodDelete, "admin/users/"+username, nil, nil)
	})
	return generateTokenViaContainer(t, inst, username)
}

// generateTokenViaContainer finds the test container by the published port of
// inst.url and generates a token for username inside it.
func generateTokenViaContainer(t *testing.T, inst instance, username string) string {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not installed; cannot generate an access token for a test account")
	}
	u, err := url.Parse(inst.url)
	if err != nil || u.Port() == "" {
		t.Fatalf("cannot determine the published port of %q", inst.url)
	}
	out, err := exec.Command("docker", "ps", "--filter", "publish="+u.Port(), "--format", "{{.Names}}").Output()
	if err != nil {
		t.Fatalf("docker ps: %v", err)
	}
	names := strings.Fields(string(out))
	if len(names) == 0 {
		t.Skipf("no container publishes port %s; run scripts/test-forgejo.sh", u.Port())
	}
	tok, err := exec.Command("docker", "exec", "-u", "git", names[0],
		"forgejo", "admin", "user", "generate-access-token",
		"--username", username, "--token-name", "fjo-integration", "--scopes", "all", "--raw").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("generate-access-token for %s: %v: %s", username, err, ee.Stderr)
		}
		t.Fatalf("generate-access-token for %s: %v", username, err)
	}
	token := strings.TrimSpace(string(tok))
	if token == "" {
		t.Fatalf("generate-access-token for %s returned an empty token", username)
	}
	return token
}

// envRunnerToken is envRunner with a different account's token, for tests
// that need a second or third identity (owner, member, outsider).
func envRunnerToken(t *testing.T, inst instance, token string) (*runner, map[string]string) {
	t.Helper()
	r := newRunner(t)
	hostID, err := config.NormalizeHost(inst.url)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.New()
	cfg.Hosts[hostID] = &config.Host{InsecureHTTP: strings.HasPrefix(inst.url, "http://")}
	cfg.Defaults.Host = hostID
	if err := config.Save(filepath.Join(r.dir, config.FileName), cfg); err != nil {
		t.Fatal(err)
	}
	return r, map[string]string{"FJO_HOST": inst.url, "FJO_TOKEN": token}
}
