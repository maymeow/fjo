package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestKeyEndpoints(t *testing.T) {
	var requests []string
	var payloads []map[string]any
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `[{"id":2,"title":"second","fingerprint":"fp2"}]`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=2>; rel="next"`, server.URL, r.URL.Path))
			fmt.Fprint(w, `[{"id":1,"title":"first","fingerprint":"fp1"}]`)
		case http.MethodPost:
			var opt map[string]any
			if err := json.NewDecoder(r.Body).Decode(&opt); err != nil {
				t.Error(err)
			}
			payloads = append(payloads, opt)
			if opt["title"] == "duplicate" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				fmt.Fprint(w, `{"message":"duplicate key"}`)
				return
			}
			fmt.Fprint(w, `{"id":42,"title":"created","fingerprint":"fp","read_only":true}`)
		case http.MethodDelete:
			if r.URL.Path == "/api/v1/user/keys/999" {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"message":"missing"}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	c, err := New(Options{BaseURL: server.URL + "/api/v1", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	user, err := c.ListUserKeys(ctx, 0)
	if err != nil || len(user) != 2 || user[1].Fingerprint != "fp2" {
		t.Fatalf("user keys: %+v, %v", user, err)
	}
	deploy, err := c.ListDeployKeys(ctx, "alice", "repo", 0)
	if err != nil || len(deploy) != 2 || deploy[1].Title != "second" {
		t.Fatalf("deploy keys: %+v, %v", deploy, err)
	}
	created, err := c.CreateUserKey(ctx, CreateUserKeyOptions{Title: "user", Key: "key"})
	if err != nil || created.ID != 42 || created.Fingerprint != "fp" {
		t.Fatalf("created: %+v, %v", created, err)
	}
	for _, readOnly := range []bool{true, false} {
		key, err := c.CreateDeployKey(ctx, "alice", "repo", CreateDeployKeyOptions{Title: "deploy", Key: "key", ReadOnly: readOnly})
		if err != nil || key.ID != 42 || !key.ReadOnly {
			t.Fatalf("created deploy: %+v, %v", key, err)
		}
	}
	wantPayloads := []map[string]any{
		{"title": "user", "key": "key"},
		{"title": "deploy", "key": "key", "read_only": true},
		{"title": "deploy", "key": "key", "read_only": false},
	}
	if len(payloads) != len(wantPayloads) {
		t.Fatalf("payloads: %+v", payloads)
	}
	for i, want := range wantPayloads {
		for k, v := range want {
			if payloads[i][k] != v {
				t.Errorf("payload %d[%q] = %v, want %v", i, k, payloads[i][k], v)
			}
		}
		if _, ok := payloads[i]["read_only"]; i == 0 && ok {
			t.Errorf("user key payload must not carry read_only: %+v", payloads[i])
		}
	}
	if err := c.DeleteUserKey(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteDeployKey(ctx, "alice", "repo", 42); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateUserKey(ctx, CreateUserKeyOptions{Title: "duplicate"}); fjoerr.KindOf(err) != fjoerr.KindConflict || fjoerr.ExitCodeOf(err) != fjoerr.ExitConflict {
		t.Errorf("duplicate: %v", err)
	}
	if err := c.DeleteUserKey(ctx, 999); fjoerr.KindOf(err) != fjoerr.KindNotFound || fjoerr.ExitCodeOf(err) != fjoerr.ExitNotFound {
		t.Errorf("missing: %v", err)
	}
	want := []string{"GET /api/v1/user/keys", "GET /api/v1/user/keys", "GET /api/v1/repos/alice/repo/keys", "GET /api/v1/repos/alice/repo/keys", "POST /api/v1/user/keys", "POST /api/v1/repos/alice/repo/keys", "POST /api/v1/repos/alice/repo/keys", "DELETE /api/v1/user/keys/42", "DELETE /api/v1/repos/alice/repo/keys/42", "POST /api/v1/user/keys", "DELETE /api/v1/user/keys/999"}
	if len(requests) != len(want) {
		t.Fatalf("requests: %v", requests)
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d = %q, want %q", i, requests[i], want[i])
		}
	}
}
