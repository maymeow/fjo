//go:build integration

package integration_test

import (
	"context"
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

// rawHook GETs /repos/{owner}/{repo}/hooks/{id} with the admin token and
// returns the response object undecoded: the preservation checks must see
// exactly what the server stored, without the CLI's masked projection.
func rawHook(t *testing.T, c *api.Client, ctx context.Context, owner, repo string, id int64) map[string]any {
	t.Helper()
	var raw map[string]any
	path := fmt.Sprintf("repos/%s/%s/hooks/%d", owner, repo, id)
	if err := c.JSON(ctx, http.MethodGet, path, nil, &raw); err != nil {
		t.Fatalf("raw GET %s: %v", path, err)
	}
	return raw
}

func rawString(raw map[string]any, key string) string {
	s, _ := raw[key].(string)
	return s
}

func rawConfig(raw map[string]any) map[string]string {
	out := map[string]string{}
	cfg, _ := raw["config"].(map[string]any)
	for k, v := range cfg {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// TestWebhooksAgainstForgejo covers the Phase 6d lifecycle (create with
// secret and authorization header, list, view, edit, test, delete) and the
// B-68 preservation contract: editing --active or --url must leave the
// server-side authorization_header, config.secret and content_type intact.
// The raw GET after every edit doubles as the PLAN.md open-risk experiment:
// it records what the server returns and whether a partial config PATCH
// merges or replaces the stored config map.
func TestWebhooksAgainstForgejo(t *testing.T) {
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
	repo := "fjo-hooks-" + suffix
	private := false
	if _, err := c.CreateRepository(ctx, "", api.CreateRepoOptions{Name: repo, Private: &private, AutoInit: true}); err != nil {
		t.Fatalf("create repo: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteRepository(context.Background(), me.Login, repo); err != nil {
			t.Logf("cleanup repo: %v", err)
		}
	})
	full := me.Login + "/" + repo
	r, env := envRunner(t, inst)

	dir := t.TempDir()
	secretValue := "hook-secret-" + suffix
	authHeaderValue := "Bearer hook-auth-" + suffix
	secretFile := filepath.Join(dir, "hook.secret")
	authHeaderFile := filepath.Join(dir, "hook.auth")
	if err := os.WriteFile(secretFile, []byte(secretValue+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authHeaderFile, []byte(authHeaderValue+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	url1 := "https://ci.example.com/hook-" + suffix
	url2 := "https://ci.example.com/hook2-" + suffix

	noLeak := func(stage string, res result) {
		t.Helper()
		for _, cred := range []string{secretValue, authHeaderValue} {
			if strings.Contains(res.stdout, cred) || strings.Contains(res.stderr, cred) {
				t.Errorf("%s: credential leaked into output: stdout %q stderr %q", stage, res.stdout, res.stderr)
			}
		}
	}
	run := func(want fjoerr.ExitCode, args ...string) result {
		t.Helper()
		res := r.run(env, "", args...)
		if res.code != want {
			t.Fatalf("fjo %s: exit %d want %d, stdout %q stderr %q", strings.Join(args, " "), res.code, want, res.stdout, res.stderr)
		}
		noLeak(strings.Join(args, " "), res)
		return res
	}

	res := run(fjoerr.ExitOK, "webhook", "create", "-R", full,
		"--url", url1, "--event", "push", "--event", "pull_request", "--event", "issues", "--branch-filter", "main",
		"--secret-file", secretFile, "--auth-header-file", authHeaderFile,
		"--json", "id,url,active,contentType,hasAuthorizationHeader")
	var created struct {
		ID                     int64  `json:"id"`
		URL                    string `json:"url"`
		Active                 bool   `json:"active"`
		ContentType            string `json:"contentType"`
		HasAuthorizationHeader bool   `json:"hasAuthorizationHeader"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &created); err != nil {
		t.Fatalf("create --json output is not JSON: %v\n%s", err, res.stdout)
	}
	if created.ID == 0 || created.URL != url1 || !created.Active || created.ContentType != "json" || !created.HasAuthorizationHeader {
		t.Errorf("create --json = %+v, want id>0 url=%q active contentType=json hasAuthorizationHeader", created, url1)
	}
	id := created.ID
	idArg := strconv.FormatInt(id, 10)

	res = run(fjoerr.ExitOK, "webhook", "list", "-R", full, "--json", "id,url,active,hasAuthorizationHeader")
	var listed []struct {
		ID                     int64  `json:"id"`
		URL                    string `json:"url"`
		HasAuthorizationHeader bool   `json:"hasAuthorizationHeader"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &listed); err != nil {
		t.Fatalf("list --json output is not JSON: %v\n%s", err, res.stdout)
	}
	found := false
	for _, h := range listed {
		if h.ID == id {
			found = true
			if h.URL != url1 || !h.HasAuthorizationHeader {
				t.Errorf("listed hook = %+v, want url=%q hasAuthorizationHeader", h, url1)
			}
		}
	}
	if !found {
		t.Errorf("created webhook %d missing from list: %s", id, res.stdout)
	}

	res = run(fjoerr.ExitOK, "webhook", "view", idArg, "-R", full)
	for _, want := range []string{
		"id:\t" + idArg + "\n",
		"type:\tforgejo\n",
		"url:\t" + url1 + "\n",
		"content_type:\tjson\n",
		"active:\ttrue\n",
		"branch_filter:\tmain\n",
		"has_authorization_header:\ttrue\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("view missing %q:\n%s", want, res.stdout)
		}
	}
	if strings.Contains(res.stdout, "config.secret") {
		t.Errorf("view shows the config secret entry:\n%s", res.stdout)
	}

	// Baseline server state, straight from the raw GET. authorization_header
	// must come back in cleartext (B-68 premise). Forgejo 15.0.11 and 17.0.1
	// do not return config.secret at all (the config map comes back with only
	// url and content_type), so the secret check below runs only when the
	// server exposes the value anywhere in the response; the observed
	// behavior per version is recorded in .agents/notes.md.
	base := rawHook(t, c, ctx, me.Login, repo, id)
	baseCfg := rawConfig(base)
	baseJSON, err := json.Marshal(base)
	if err != nil {
		t.Fatalf("marshal raw hook: %v", err)
	}
	if got := rawString(base, "authorization_header"); got != authHeaderValue {
		t.Errorf("raw GET after create: authorization_header = %q, want the created %q in cleartext (Forgejo %s)", got, authHeaderValue, inst.version)
	}
	secretVisible := strings.Contains(string(baseJSON), secretValue)
	if !secretVisible {
		t.Logf("raw GET on Forgejo %s does not expose the webhook secret anywhere in the response (top-level keys %v, config %v): secret preservation after edit is not verifiable via the API on this version", inst.version, base, baseCfg)
	}
	if got := rawString(base, "content_type"); got != "json" {
		t.Errorf("raw GET after create: content_type = %q, want json (Forgejo %s)", got, inst.version)
	}
	ctInConfig := false
	if got, ok := baseCfg["content_type"]; ok {
		ctInConfig = true
		if got != "json" {
			t.Errorf("raw GET after create: config.content_type = %q, want json (Forgejo %s)", got, inst.version)
		}
	}
	if got := rawString(base, "url"); got != url1 {
		t.Errorf("raw GET after create: url = %q, want %q (Forgejo %s)", got, url1, inst.version)
	}
	urlInConfig := false
	if got, ok := baseCfg["url"]; ok {
		urlInConfig = true
		if got != url1 {
			t.Errorf("raw GET after create: config.url = %q, want %q (Forgejo %s)", got, url1, inst.version)
		}
	}
	if active, _ := base["active"].(bool); !active {
		t.Errorf("raw GET after create: active = false, want true (Forgejo %s)", inst.version)
	}

	// checkPreserved asserts the B-68 contract on a raw GET taken after an
	// edit: the credentials, the content type, the events and the branch filter
	// must survive edits that do not touch them. Forgejo resets events and the
	// branch filter when a PATCH omits them, so a mismatch there means the CLI
	// stopped re-sending the stored values; it must stay a loud failure.
	baseEvents := fmt.Sprint(base["events"])
	checkPreserved := func(stage string, raw map[string]any) {
		t.Helper()
		if got := fmt.Sprint(raw["events"]); got != baseEvents {
			t.Errorf("%s: events = %s, want the original %s preserved (Forgejo %s)", stage, got, baseEvents, inst.version)
		}
		if got := rawString(raw, "branch_filter"); got != "main" {
			t.Errorf("%s: branch_filter = %q, want main preserved (Forgejo %s)", stage, got, inst.version)
		}
		if got := rawString(raw, "authorization_header"); got != authHeaderValue {
			t.Errorf("%s: authorization_header = %q, want the original %q preserved (Forgejo %s)", stage, got, authHeaderValue, inst.version)
		}
		if secretVisible {
			rawJSON, err := json.Marshal(raw)
			if err != nil {
				t.Errorf("%s: marshal raw hook: %v", stage, err)
			} else if !strings.Contains(string(rawJSON), secretValue) {
				t.Errorf("%s: the webhook secret is no longer present in the raw GET response; a partial config PATCH must not clear it (Forgejo %s)", stage, inst.version)
			}
		}
		if got := rawString(raw, "content_type"); got != "json" {
			t.Errorf("%s: content_type = %q, want json preserved (Forgejo %s)", stage, got, inst.version)
		}
		if ctInConfig {
			if got := rawConfig(raw)["content_type"]; got != "json" {
				t.Errorf("%s: config.content_type = %q, want json preserved (Forgejo %s)", stage, got, inst.version)
			}
		}
	}

	run(fjoerr.ExitOK, "webhook", "test", idArg, "-R", full)

	run(fjoerr.ExitOK, "webhook", "edit", idArg, "-R", full, "--active=false")
	after := rawHook(t, c, ctx, me.Login, repo, id)
	checkPreserved("after edit --active=false", after)
	if active, _ := after["active"].(bool); active {
		t.Errorf("after edit --active=false: active = true, want false (Forgejo %s)", inst.version)
	}

	// The critical case from PLAN.md's Risks: --url without --secret-file,
	// --content-type or --auth-header-file sends only {"config":{"url":...}}.
	run(fjoerr.ExitOK, "webhook", "edit", idArg, "-R", full, "--url", url2)
	after = rawHook(t, c, ctx, me.Login, repo, id)
	checkPreserved("after edit --url (no --secret-file/--content-type/--auth-header-file)", after)
	if got := rawString(after, "url"); got != url2 {
		t.Errorf("after edit --url: url = %q, want %q (Forgejo %s)", got, url2, inst.version)
	}
	if urlInConfig {
		if got := rawConfig(after)["url"]; got != url2 {
			t.Errorf("after edit --url: config.url = %q, want %q (Forgejo %s)", got, url2, inst.version)
		}
	}

	run(fjoerr.ExitOK, "webhook", "edit", idArg, "-R", full, "--active=true")
	run(fjoerr.ExitOK, "webhook", "delete", idArg, "-R", full, "--yes")
	run(fjoerr.ExitNotFound, "webhook", "view", idArg, "-R", full)
	res = run(fjoerr.ExitOK, "webhook", "list", "-R", full)
	if !strings.Contains(res.stderr, "no webhooks") {
		t.Errorf("list after delete: stderr %q, want a 'no webhooks' note", res.stderr)
	}
}

// TestWebhookEditKeepsReviewEventsAgainstForgejo checks that editing a hook
// that listens only to pull request reviews does not drop the subscription:
// Forgejo reports it under other names than it accepts.
func TestWebhookEditKeepsReviewEventsAgainstForgejo(t *testing.T) {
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
	repo := "fjo-hookrev-" + fmt.Sprint(time.Now().UnixNano()%1e10)
	private := false
	if _, err := c.CreateRepository(ctx, "", api.CreateRepoOptions{Name: repo, Private: &private, AutoInit: true}); err != nil {
		t.Fatalf("create repo: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteRepository(context.Background(), me.Login, repo); err != nil {
			t.Logf("cleanup repo: %v", err)
		}
	})
	r, env := envRunner(t, inst)
	full := me.Login + "/" + repo
	created, err := c.CreateRepoHook(ctx, me.Login, repo, api.CreateHookOptions{
		Type:   "forgejo",
		Config: map[string]string{"url": "https://ci.example.com/review", "content_type": "json"},
		Events: []string{"pull_request_review"},
		Active: true,
	})
	if err != nil {
		t.Fatalf("create hook: %v", err)
	}
	before := fmt.Sprint(rawHook(t, c, ctx, me.Login, repo, created.ID)["events"])
	res := r.run(env, "", "webhook", "edit", strconv.FormatInt(created.ID, 10), "-R", full, "--active=false")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("edit: exit %d, stderr %q", res.code, res.stderr)
	}
	if after := fmt.Sprint(rawHook(t, c, ctx, me.Login, repo, created.ID)["events"]); after != before {
		t.Errorf("events after edit = %s, want %s preserved (Forgejo %s)", after, before, inst.version)
	}
}

// TestWebhookPermissionsAgainstForgejo checks that hook management is
// admin-only: a non-admin user on a public repository gets 403 (exit 11) and
// an outsider on a private repository gets 404 (exit 12), and neither can
// mutate the existing hook.
func TestWebhookPermissionsAgainstForgejo(t *testing.T) {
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
	public, private := "fjo-hookperm-pub-"+suffix, "fjo-hookperm-priv-"+suffix
	for _, item := range []struct {
		name    string
		private bool
	}{{public, false}, {private, true}} {
		if _, err := c.CreateRepository(ctx, "", api.CreateRepoOptions{Name: item.name, Private: &item.private, AutoInit: true}); err != nil {
			t.Fatalf("create repo %s: %v", item.name, err)
		}
		name := item.name
		t.Cleanup(func() {
			if err := c.DeleteRepository(context.Background(), me.Login, name); err != nil {
				t.Logf("cleanup repo %s: %v", name, err)
			}
		})
	}
	hookIDs := map[string]int64{}
	for _, name := range []string{public, private} {
		h, err := c.CreateRepoHook(ctx, me.Login, name, api.CreateHookOptions{
			Type:   "forgejo",
			Config: map[string]string{"url": "https://ci.example.com/perm-" + suffix, "content_type": "json"},
			Events: []string{"push"},
			Active: true,
		})
		if err != nil {
			t.Fatalf("create hook on %s: %v", name, err)
		}
		hookIDs[name] = h.ID
	}

	nonAdmin := "fjo-hook-nonadmin-" + suffix
	outsider := "fjo-hook-outsider-" + suffix
	nonAdminToken := createAccount(t, inst, c, nonAdmin, "Password-"+suffix)
	outsiderToken := createAccount(t, inst, c, outsider, "Password-"+suffix)
	nonAdminRunner, nonAdminEnv := envRunnerToken(t, inst, nonAdminToken)
	outsiderRunner, outsiderEnv := envRunnerToken(t, inst, outsiderToken)

	for _, tc := range []struct {
		user string
		repo string
		r    *runner
		env  map[string]string
		want fjoerr.ExitCode
	}{
		{nonAdmin, public, nonAdminRunner, nonAdminEnv, fjoerr.ExitForbidden},
		{outsider, private, outsiderRunner, outsiderEnv, fjoerr.ExitNotFound},
	} {
		full := me.Login + "/" + tc.repo
		id := strconv.FormatInt(hookIDs[tc.repo], 10)
		for _, args := range [][]string{
			{"webhook", "list", "-R", full},
			{"webhook", "create", "-R", full, "--url", "https://ci.example.com/intruder-" + suffix, "--event", "push"},
			{"webhook", "view", id, "-R", full},
			{"webhook", "edit", id, "-R", full, "--active=false"},
			{"webhook", "test", id, "-R", full},
			{"webhook", "delete", id, "-R", full, "--yes"},
		} {
			res := tc.r.run(tc.env, "", args...)
			if res.code != tc.want {
				t.Errorf("%s on %s: fjo %s: exit %d want %d, stdout %q stderr %q",
					tc.user, tc.repo, strings.Join(args, " "), res.code, tc.want, res.stdout, res.stderr)
			}
		}
		hooks, err := c.ListRepoHooks(ctx, me.Login, tc.repo, 0)
		if err != nil {
			t.Fatalf("list hooks on %s as admin: %v", tc.repo, err)
		}
		if len(hooks) != 1 || hooks[0].ID != hookIDs[tc.repo] || !hooks[0].Active {
			t.Errorf("%s on %s mutated the webhook: %+v", tc.user, tc.repo, hooks)
		}
	}
}
