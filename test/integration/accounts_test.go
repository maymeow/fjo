//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/config"
)

// createAccount creates a Forgejo user through POST /admin/users with the
// admin token and returns an access token for the new account created via
// POST /admin/users/{username}/tokens (Phase 6a helper; the main test token
// belongs to an admin because scripts/test-forgejo.sh creates it with
// --admin). The account is deleted when the test finishes.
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
	// POST /admin/users/{username}/tokens is 404 on Forgejo 15, so the token
	// is created with the new account's own basic auth instead; that endpoint
	// exists on both pinned versions.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		apiURL(inst.url)+"/users/"+username+"/tokens",
		strings.NewReader(`{"name":"fjo-integration"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(username, password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create token for %s: %v", username, err)
	}
	defer resp.Body.Close()
	var tok struct {
		Sha   string `json:"sha"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		t.Fatalf("decode token response for %s (HTTP %d): %v", username, resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create token for %s: HTTP %d", username, resp.StatusCode)
	}
	if tok.Token != "" {
		return tok.Token
	}
	if tok.Sha == "" {
		t.Fatalf("token response for %s has neither token nor sha", username)
	}
	return tok.Sha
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
