package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	operations := []struct {
		name string
		call func(*Client) error
	}{
		{"list", func(c *Client) error {
			_, err := c.ListRepoSecrets(context.Background(), "alice", "repo", 0)
			return err
		}},
		{"delete", func(c *Client) error {
			return c.DeleteRepoSecret(context.Background(), "alice", "repo", "BAD")
		}},
		{"set", func(c *Client) error {
			_, err := c.SetRepoSecret(context.Background(), "alice", "repo", "BAD", "test-value")
			return err
		}},
	}
	cases := []struct {
		name   string
		status int
		kind   fjoerr.Kind
		exit   fjoerr.ExitCode
	}{
		{"bad name", http.StatusBadRequest, fjoerr.KindGeneral, fjoerr.ExitError},
		{"forbidden", http.StatusForbidden, fjoerr.KindForbidden, fjoerr.ExitForbidden},
		{"missing", http.StatusNotFound, fjoerr.KindNotFound, fjoerr.ExitNotFound},
		{"conflict", http.StatusConflict, fjoerr.KindConflict, fjoerr.ExitConflict},
		{"invalid", http.StatusUnprocessableEntity, fjoerr.KindConflict, fjoerr.ExitConflict},
	}
	for _, operation := range operations {
		for _, tc := range cases {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"message":"server text"}`)
				}))
				defer srv.Close()

				err := operation.call(newTestClient(t, srv, "/api/v1"))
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
}

func TestSetRepoSecretStatusAndPayload(t *testing.T) {
	cases := []struct {
		status  int
		created bool
		wantErr bool
	}{
		{http.StatusCreated, true, false},
		{http.StatusNoContent, false, false},
		{http.StatusOK, false, true},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			const value = "test-value"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantPath := "/api/v1/repos/alice/repo/actions/secrets/space%20slash%2Fname"
				if r.Method != http.MethodPut || r.URL.EscapedPath() != wantPath {
					t.Errorf("request = %s %s, want PUT %s", r.Method, r.URL.EscapedPath(), wantPath)
				}
				if r.URL.RequestURI() == "" || strings.Contains(r.URL.RequestURI(), value) {
					t.Errorf("request URI contains the value: %q", r.URL.RequestURI())
				}
				if got := r.Header.Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type = %q", got)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				if string(body) != `{"data":"test-value"}` {
					t.Errorf("body = %s", body)
				}
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			created, err := newTestClient(t, srv, "/api/v1").SetRepoSecret(context.Background(), "alice", "repo", "space slash/name", value)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if created != tc.created {
				t.Errorf("created = %v, want %v", created, tc.created)
			}
			if err != nil && strings.Contains(err.Error(), value) {
				t.Errorf("error contains the value: %v", err)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type trackedResponseBody struct {
	io.Reader
	closed    bool
	closeErr  error
	readErr   error
	bytesRead int
}

func (b *trackedResponseBody) Read(p []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}
	n, err := b.Reader.Read(p)
	b.bytesRead += n
	return n, err
}

func (b *trackedResponseBody) Close() error {
	b.closed = true
	return b.closeErr
}

func TestSetRepoSecretClosesResponseBody(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		readErr  error
		closeErr error
		wantErr  bool
	}{
		{"created", http.StatusCreated, nil, nil, false},
		{"updated", http.StatusNoContent, nil, nil, false},
		{"unexpected", http.StatusOK, nil, nil, true},
		{"api error", http.StatusBadRequest, nil, nil, true},
		{"read error", http.StatusNoContent, errors.New("read failed"), nil, true},
		{"close error", http.StatusNoContent, nil, errors.New("close failed"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedResponseBody{Reader: strings.NewReader(""), readErr: tc.readErr, closeErr: tc.closeErr}
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: body, Request: r}, nil
			})
			c, err := New(Options{BaseURL: "http://forgejo.test/api/v1", Transport: transport, MaxRetries: -1})
			if err != nil {
				t.Fatal(err)
			}

			_, err = c.SetRepoSecret(context.Background(), "alice", "repo", "NAME", "test-value")
			if (err != nil) != tc.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.readErr != nil && (err == nil || fjoerr.KindOf(err) != fjoerr.KindUnavailable || !strings.Contains(err.Error(), "read failed")) {
				t.Errorf("read error = %v", err)
			}
			if tc.closeErr != nil && (err == nil || !strings.Contains(err.Error(), "close failed")) {
				t.Errorf("close error = %v", err)
			}
			if !body.closed {
				t.Error("response body was not closed")
			}
		})
	}
}

func TestSetRepoSecretBoundsResponseDrain(t *testing.T) {
	body := &trackedResponseBody{Reader: strings.NewReader(strings.Repeat("x", maxErrorBody+1))}
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusCreated, Header: make(http.Header), Body: body, Request: r}, nil
	})
	c, err := New(Options{BaseURL: "http://forgejo.test/api/v1", Transport: transport, MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}

	created, err := c.SetRepoSecret(context.Background(), "alice", "repo", "NAME", "test-value")
	if err != nil || !created {
		t.Fatalf("created = %v, error = %v", created, err)
	}
	if body.bytesRead != maxErrorBody {
		t.Errorf("read %d bytes, want %d", body.bytesRead, maxErrorBody)
	}
	if !body.closed {
		t.Error("response body was not closed")
	}
}

func TestListRepoVariablesPaginatesAndDecodes(t *testing.T) {
	var limits []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/api/v1/repos/alice/repo/actions/variables" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
		}
		limits = append(limits, r.URL.Query().Get("limit"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("limit") == "1" {
			fmt.Fprint(w, `[{"name":"ONE","data":"first","owner_id":42,"repo_id":7}]`)
			return
		}
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `[{"name":"TWO","data":"second","owner_id":42,"repo_id":7}]`)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/api/v1/repos/alice/repo/actions/variables?page=2&limit=50>; rel="next"`, srv.URL))
		fmt.Fprint(w, `[{"name":"ONE","data":"first","owner_id":42,"repo_id":7}]`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv, "/api/v1")

	variables, err := c.ListRepoVariables(context.Background(), "alice", "repo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(variables) != 2 || variables[0].Name != "ONE" || variables[0].Data != "first" || variables[0].OwnerID != 42 || variables[0].RepoID != 7 || variables[1].Name != "TWO" {
		t.Fatalf("variables = %+v", variables)
	}
	limited, err := c.ListRepoVariables(context.Background(), "alice", "repo", 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limited variables = %+v, %v", limited, err)
	}
	if strings.Join(limits, ",") != "50,50,1" {
		t.Errorf("limits = %v, want [50 50 1]", limits)
	}
}

func TestGetRepoVariableEscapesNameAndDecodes(t *testing.T) {
	const wantPath = "/api/v1/repos/alice/repo/actions/variables/space%20slash%2Fname"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != wantPath {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.EscapedPath(), wantPath)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"name":"NAME","data":"value","owner_id":42,"repo_id":7}`)
	}))
	defer srv.Close()

	got, err := newTestClient(t, srv, "/api/v1").GetRepoVariable(context.Background(), "alice", "repo", "space slash/name")
	if err != nil {
		t.Fatal(err)
	}
	want := ActionVariable{Name: "NAME", Data: "value", OwnerID: 42, RepoID: 7}
	if got == nil || *got != want {
		t.Errorf("variable = %+v, want %+v", got, want)
	}
}

func TestRepoVariableErrorClassification(t *testing.T) {
	operations := []struct {
		name string
		call func(*Client) error
	}{
		{"list", func(c *Client) error {
			_, err := c.ListRepoVariables(context.Background(), "alice", "repo", 0)
			return err
		}},
		{"get", func(c *Client) error {
			_, err := c.GetRepoVariable(context.Background(), "alice", "repo", "BAD")
			return err
		}},
		{"create", func(c *Client) error {
			return c.CreateRepoVariable(context.Background(), "alice", "repo", "BAD", "test-value")
		}},
		{"update", func(c *Client) error {
			return c.UpdateRepoVariable(context.Background(), "alice", "repo", "BAD", "test-value")
		}},
		{"delete", func(c *Client) error {
			return c.DeleteRepoVariable(context.Background(), "alice", "repo", "BAD")
		}},
	}
	cases := []struct {
		status int
		kind   fjoerr.Kind
		exit   fjoerr.ExitCode
	}{
		{http.StatusBadRequest, fjoerr.KindGeneral, fjoerr.ExitError},
		{http.StatusForbidden, fjoerr.KindForbidden, fjoerr.ExitForbidden},
		{http.StatusNotFound, fjoerr.KindNotFound, fjoerr.ExitNotFound},
		{http.StatusConflict, fjoerr.KindConflict, fjoerr.ExitConflict},
		{http.StatusUnprocessableEntity, fjoerr.KindConflict, fjoerr.ExitConflict},
	}
	for _, operation := range operations {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%d", operation.name, tc.status), func(t *testing.T) {
				requests := 0
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests++
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"message":"server text"}`)
				}))
				defer srv.Close()
				err := operation.call(newTestClient(t, srv, "/api/v1"))
				requireActionsVarsError(t, err, tc.status, tc.kind, tc.exit)
				if requests != 1 {
					t.Errorf("requests = %d, want 1", requests)
				}
			})
		}
	}
}

func requireActionsVarsError(t *testing.T, err error, status int, kind fjoerr.Kind, exit fjoerr.ExitCode) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	if fjoerr.KindOf(err) != kind || fjoerr.ExitCodeOf(err) != exit {
		t.Errorf("error = %v, kind %q exit %d", err, fjoerr.KindOf(err), fjoerr.ExitCodeOf(err))
	}
	if !strings.Contains(err.Error(), "server text") {
		t.Errorf("error %q does not preserve the server text", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
		t.Errorf("APIError = %+v, want status %d", apiErr, status)
	}
}

func TestRepoVariableWriteStatusAndPayload(t *testing.T) {
	operations := []struct {
		name   string
		method string
		call   func(*Client, string) error
	}{
		{"create", http.MethodPost, func(c *Client, name string) error {
			return c.CreateRepoVariable(context.Background(), "alice", "repo", name, "test-value")
		}},
		{"update", http.MethodPut, func(c *Client, name string) error {
			return c.UpdateRepoVariable(context.Background(), "alice", "repo", name, "test-value")
		}},
	}
	for _, operation := range operations {
		for _, status := range []int{http.StatusCreated, http.StatusNoContent} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					wantPath := "/api/v1/repos/alice/repo/actions/variables/space%20slash%2Fname"
					if r.Method != operation.method || r.URL.EscapedPath() != wantPath {
						t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.EscapedPath(), operation.method, wantPath)
					}
					if got := r.Header.Get("Content-Type"); got != "application/json" {
						t.Errorf("Content-Type = %q", got)
					}
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					if string(body) != `{"value":"test-value"}` {
						t.Errorf("body = %s", body)
					}
					w.WriteHeader(status)
				}))
				defer srv.Close()
				if err := operation.call(newTestClient(t, srv, "/api/v1"), "space slash/name"); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestDeleteRepoVariableEscapesName(t *testing.T) {
	const wantPath = "/api/v1/repos/alice/repo/actions/variables/space%20slash%2Fname"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.EscapedPath() != wantPath {
			t.Errorf("request = %s %s, want DELETE %s", r.Method, r.URL.EscapedPath(), wantPath)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if len(body) != 0 {
			t.Errorf("delete body = %s", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := newTestClient(t, srv, "/api/v1").DeleteRepoVariable(context.Background(), "alice", "repo", "space slash/name"); err != nil {
		t.Fatal(err)
	}
}
