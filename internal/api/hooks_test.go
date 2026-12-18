package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestHookEndpoints(t *testing.T) {
	var requests []string
	var listLimits []string
	var payloads []map[string]any
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		switch {
		case r.Method == http.MethodGet && path == "/api/v1/repos/alice/repo/hooks":
			listLimits = append(listLimits, r.URL.Query().Get("limit"))
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `[{"id":3,"type":"forgejo","url":"https://ci.example.com/hook/3"}]`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=2&limit=%s>; rel="next"`, server.URL, path, r.URL.Query().Get("limit")))
			fmt.Fprint(w, `[{"id":1,"type":"forgejo","url":"https://ci.example.com/hook/1"},{"id":2,"type":"slack","url":"https://ci.example.com/hook/2"}]`)
		case r.Method == http.MethodGet && path == "/api/v1/repos/alice/repo/hooks/7":
			fmt.Fprint(w, `{"id":7,"type":"forgejo","url":"https://ci.example.com/hook/7","content_type":"json","active":true,"events":["push","pull_request"],"branch_filter":"main","config":{"url":"https://ci.example.com/hook/7","content_type":"json","secret":"s3cr3t"},"authorization_header":"Bearer secret-token","created_at":"2026-01-02T15:04:05Z","updated_at":"2026-02-03T16:05:06Z"}`)
		case r.Method == http.MethodPost && path == "/api/v1/repos/alice/repo/hooks":
			var opt map[string]any
			if err := json.NewDecoder(r.Body).Decode(&opt); err != nil {
				t.Error(err)
			}
			payloads = append(payloads, opt)
			fmt.Fprint(w, `{"id":8,"type":"forgejo","url":"https://ci.example.com/hook/8","active":true}`)
		case r.Method == http.MethodPatch && path == "/api/v1/repos/alice/repo/hooks/7":
			var opt map[string]any
			if err := json.NewDecoder(r.Body).Decode(&opt); err != nil {
				t.Error(err)
			}
			payloads = append(payloads, opt)
			fmt.Fprint(w, `{"id":7,"type":"forgejo","url":"https://ci.example.com/hook/7","active":false}`)
		case r.Method == http.MethodDelete && path == "/api/v1/repos/alice/repo/hooks/7":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && path == "/api/v1/repos/alice/repo/hooks/7/tests":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c := newTestClient(t, server, "/api/v1")
	ctx := context.Background()

	hooks, err := c.ListRepoHooks(ctx, "alice", "repo", 0)
	if err != nil || len(hooks) != 3 || hooks[0].ID != 1 || hooks[1].Type != "slack" || hooks[2].ID != 3 {
		t.Fatalf("list: %+v, %v", hooks, err)
	}
	limited, err := c.ListRepoHooks(ctx, "alice", "repo", 2)
	if err != nil || len(limited) != 2 || limited[1].ID != 2 {
		t.Fatalf("limited list: %+v, %v", limited, err)
	}
	if !reflect.DeepEqual(listLimits, []string{"50", "50", "2"}) {
		t.Errorf("list limit query params = %v, want [50 50 2]", listLimits)
	}

	h, err := c.GetRepoHook(ctx, "alice", "repo", 7)
	if err != nil {
		t.Fatal(err)
	}
	if h.ID != 7 || h.Type != "forgejo" || h.URL != "https://ci.example.com/hook/7" || h.ContentType != "json" ||
		!h.Active || len(h.Events) != 2 || h.Events[1] != "pull_request" || h.BranchFilter != "main" ||
		h.Config["secret"] != "s3cr3t" || h.AuthorizationHeader != "Bearer secret-token" ||
		h.CreatedAt == nil || h.CreatedAt.Year() != 2026 || h.UpdatedAt == nil || h.UpdatedAt.Month() != 2 {
		t.Errorf("get: %+v", h)
	}

	created, err := c.CreateRepoHook(ctx, "alice", "repo", CreateHookOptions{
		Type:                "forgejo",
		Config:              map[string]string{"url": "https://ci.example.com/hook/8", "content_type": "json", "secret": "s3cr3t"},
		Events:              []string{"push", "pull_request"},
		Active:              true,
		BranchFilter:        "main",
		AuthorizationHeader: "Bearer secret-token",
	})
	if err != nil || created.ID != 8 || !created.Active {
		t.Fatalf("create: %+v, %v", created, err)
	}

	active := false
	branch := "dev"
	events := []string{"push"}
	auth := "Bearer new-token"
	edited, err := c.EditRepoHook(ctx, "alice", "repo", 7, EditHookOptions{
		Active:              &active,
		BranchFilter:        &branch,
		Events:              &events,
		Config:              map[string]string{"url": "https://ci.example.com/hook/7"},
		AuthorizationHeader: &auth,
	})
	if err != nil || edited.ID != 7 || edited.Active {
		t.Fatalf("edit: %+v, %v", edited, err)
	}

	wantPayloads := []map[string]any{
		{
			"type":   "forgejo",
			"config": map[string]any{"url": "https://ci.example.com/hook/8", "content_type": "json", "secret": "s3cr3t"},
			"events": []any{"push", "pull_request"},
			"active": true, "branch_filter": "main", "authorization_header": "Bearer secret-token",
		},
		{
			"active": false, "branch_filter": "dev", "events": []any{"push"},
			"config":               map[string]any{"url": "https://ci.example.com/hook/7"},
			"authorization_header": "Bearer new-token",
		},
	}
	if !reflect.DeepEqual(payloads, wantPayloads) {
		t.Errorf("payloads = %+v, want %+v", payloads, wantPayloads)
	}

	if err := c.DeleteRepoHook(ctx, "alice", "repo", 7); err != nil {
		t.Fatal(err)
	}
	if err := c.TestRepoHook(ctx, "alice", "repo", 7); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/repos/alice/repo/hooks",
		"GET /api/v1/repos/alice/repo/hooks",
		"GET /api/v1/repos/alice/repo/hooks",
		"GET /api/v1/repos/alice/repo/hooks/7",
		"POST /api/v1/repos/alice/repo/hooks",
		"PATCH /api/v1/repos/alice/repo/hooks/7",
		"DELETE /api/v1/repos/alice/repo/hooks/7",
		"POST /api/v1/repos/alice/repo/hooks/7/tests",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests = %v, want %v", requests, want)
	}
}

func TestEditRepoHookOmitsUnsetFields(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/repos/alice/repo/hooks/7" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies = append(bodies, string(b))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":7}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "/api/v1")
	ctx := context.Background()

	inactive := false
	if _, err := c.EditRepoHook(ctx, "alice", "repo", 7, EditHookOptions{Active: &inactive}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EditRepoHook(ctx, "alice", "repo", 7, EditHookOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EditRepoHook(ctx, "alice", "repo", 7, EditHookOptions{Config: map[string]string{"url": "https://ci.example.com/hook/7"}}); err != nil {
		t.Fatal(err)
	}

	want := []string{
		`{"active":false}`,
		`{}`,
		`{"config":{"url":"https://ci.example.com/hook/7"}}`,
	}
	if !reflect.DeepEqual(bodies, want) {
		t.Errorf("PATCH bodies = %q, want %q", bodies, want)
	}
}

func TestHookErrorStatusMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/alice/repo/hooks/41":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"forbidden"}`)
		case "/api/v1/repos/alice/repo/hooks/42":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"missing"}`)
		case "/api/v1/repos/alice/repo/hooks":
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, `{"message":"invalid","errors":["config.url is required"]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "/api/v1")
	ctx := context.Background()

	_, getErr := c.GetRepoHook(ctx, "alice", "repo", 41)
	requireHookError(t, getErr, fjoerr.KindForbidden, 11)
	requireHookError(t, c.DeleteRepoHook(ctx, "alice", "repo", 42), fjoerr.KindNotFound, 12)
	_, createErr := c.CreateRepoHook(ctx, "alice", "repo", CreateHookOptions{Type: "forgejo", Config: map[string]string{}})
	requireHookError(t, createErr, fjoerr.KindConflict, 13)
}

// requireHookError asserts err carries the given kind and process exit code.
func requireHookError(t *testing.T, err error, kind fjoerr.Kind, exitCode int) {
	t.Helper()
	if fjoerr.KindOf(err) != kind || int(fjoerr.ExitCodeOf(err)) != exitCode {
		t.Errorf("error %v: kind %q exit %d, want kind %q exit %d",
			err, fjoerr.KindOf(err), fjoerr.ExitCodeOf(err), kind, exitCode)
	}
}
