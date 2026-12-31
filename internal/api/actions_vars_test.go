package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestListRepoSecretsPaginatesAndDecodesMetadata(t *testing.T) {
	var limits []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/api/v1/repos/alice/repo/actions/secrets" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
		}
		limits = append(limits, r.URL.Query().Get("limit"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("limit") == "1" {
			fmt.Fprint(w, `[{"name":"ONE","created_at":"2026-01-02T15:04:05Z"}]`)
			return
		}
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `[{"name":"TWO"}]`)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/api/v1/repos/alice/repo/actions/secrets?page=2&limit=50>; rel="next"`, srv.URL))
		fmt.Fprint(w, `[{"name":"ONE","created_at":"2026-01-02T15:04:05Z","data":"do-not-retain"}]`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "/api/v1")

	secrets, err := c.ListRepoSecrets(context.Background(), "alice", "repo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 2 || secrets[0].Name != "ONE" || secrets[1].Name != "TWO" {
		t.Fatalf("secrets = %+v", secrets)
	}
	if secrets[0].CreatedAt == nil || secrets[0].CreatedAt.Year() != 2026 {
		t.Errorf("created_at = %v", secrets[0].CreatedAt)
	}
	encoded, err := json.Marshal(secrets[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "data") || strings.Contains(string(encoded), "do-not-retain") {
		t.Errorf("secret metadata contains a value: %s", encoded)
	}

	limited, err := c.ListRepoSecrets(context.Background(), "alice", "repo", 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limited secrets = %+v, %v", limited, err)
	}
	if strings.Join(limits, ",") != "50,50,1" {
		t.Errorf("limits = %v, want [50 50 1]", limits)
	}
}

func TestDeleteRepoSecretEscapesName(t *testing.T) {
	const wantPath = "/api/v1/repos/alice/repo/actions/secrets/space%20slash%2Fname"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.EscapedPath() != wantPath {
			t.Errorf("request = %s %s, want DELETE %s", r.Method, r.URL.EscapedPath(), wantPath)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := newTestClient(t, srv, "/api/v1").DeleteRepoSecret(context.Background(), "alice", "repo", "space slash/name")
	if err != nil {
		t.Fatal(err)
	}
}

func TestRepoSecretErrorClassification(t *testing.T) {
	cases := []struct {
		name   string
		status int
		kind   fjoerr.Kind
		exit   fjoerr.ExitCode
	}{
		{"bad name", http.StatusBadRequest, fjoerr.KindGeneral, fjoerr.ExitError},
		{"forbidden", http.StatusForbidden, fjoerr.KindForbidden, fjoerr.ExitForbidden},
		{"missing", http.StatusNotFound, fjoerr.KindNotFound, fjoerr.ExitNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"server text"}`)
			}))
			defer srv.Close()

			err := newTestClient(t, srv, "/api/v1").DeleteRepoSecret(context.Background(), "alice", "repo", "BAD")
			if err == nil {
				t.Fatal("expected an error")
			}
			if fjoerr.KindOf(err) != tc.kind || fjoerr.ExitCodeOf(err) != tc.exit {
				t.Errorf("error = %v, kind %q exit %d", err, fjoerr.KindOf(err), fjoerr.ExitCodeOf(err))
			}
			if !strings.Contains(err.Error(), "server text") {
				t.Errorf("error %q does not preserve the server text", err)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
				t.Errorf("APIError = %+v, want status %d", apiErr, tc.status)
			}
		})
	}
}
