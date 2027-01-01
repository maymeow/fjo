package api

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const redirectBodyRefusalText = "refusing to resend a request body outside the instance scope"

type redirectTargetRecorder struct {
	calls  atomic.Int32
	method atomic.Value
	body   atomic.Value
	auth   atomic.Value
}

func (r *redirectTargetRecorder) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read target body: %v", err)
		}
		r.calls.Add(1)
		r.method.Store(req.Method)
		r.body.Store(string(body))
		r.auth.Store(req.Header.Get("Authorization"))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (r *redirectTargetRecorder) record() (string, string, string) {
	return fmt.Sprint(r.method.Load()), fmt.Sprint(r.body.Load()), fmt.Sprint(r.auth.Load())
}

func newScopeRedirectClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()
	c := newTestClient(t, srv, "/forgejo/api/v1/")
	c.http.Transport.(*authTransport).base = srv.Client().Transport
	return c
}

func assertRedirectBodyRefused(t *testing.T, err error, originCalls int32, target *redirectTargetRecorder, logs *strings.Builder, marker string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), redirectBodyRefusalText) {
		t.Errorf("error = %v, want text %q", err, redirectBodyRefusalText)
	}
	if !errors.Is(err, errRedirectBody) {
		t.Errorf("error = %v, want errors.Is(errRedirectBody)", err)
	}
	if kind := fjoerr.KindOf(err); kind != fjoerr.KindGeneral {
		t.Errorf("error kind = %s, want %s (error %v)", kind, fjoerr.KindGeneral, err)
	}
	if IsTransient(err) {
		t.Errorf("error is transient, want permanent: %v", err)
	}
	if originCalls != 1 {
		t.Errorf("origin calls = %d, want 1", originCalls)
	}
	if calls := target.calls.Load(); calls != 0 {
		method, body, auth := target.record()
		t.Errorf("target calls = %d, method = %s, body = %q, auth = %q; want zero", calls, method, body, auth)
	}
	if strings.Contains(logs.String(), marker) {
		t.Errorf("debug log contains marker %q: %s", marker, logs.String())
	}
}

func TestRedirectBodyReplayRefusedCrossOrigin(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			const marker = "redirect-secret-marker"
			target := &redirectTargetRecorder{}
			targetServer := httptest.NewTLSServer(target.handler(t))
			t.Cleanup(targetServer.Close)

			var originCalls atomic.Int32
			var originBody atomic.Value
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut || r.URL.Path != "/forgejo/api/v1/repos/acme/site/actions/secrets/TOKEN" {
					t.Errorf("unexpected origin request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				originCalls.Add(1)
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read origin body: %v", err)
				}
				originBody.Store(string(body))
				if got := r.Header.Get("Authorization"); got != "token "+testToken {
					t.Errorf("origin Authorization = %q", got)
				}
				http.Redirect(w, r, targetServer.URL+"/collect", status)
			}))
			t.Cleanup(origin.Close)

			c := newScopeRedirectClient(t, origin)
			var logs strings.Builder
			c.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			_, err := c.SetRepoSecret(t.Context(), "acme", "site", "TOKEN", marker)
			assertRedirectBodyRefused(t, err, originCalls.Load(), target, &logs, marker)
			if body := fmt.Sprint(originBody.Load()); !strings.Contains(body, marker) {
				t.Errorf("origin body = %q, want marker %q", body, marker)
			}
		})
	}
}

func TestRedirectBodyReplayRefusedOutsideBasePath(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			const marker = "redirect-variable-marker"
			target := &redirectTargetRecorder{}
			var originCalls atomic.Int32
			var originBody atomic.Value
			mux := http.NewServeMux()
			mux.HandleFunc("/forgejo/api/v1/repos/acme/site/actions/variables/TOKEN", func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("origin method = %s, want POST", r.Method)
				}
				originCalls.Add(1)
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read origin body: %v", err)
				}
				originBody.Store(string(body))
				if got := r.Header.Get("Authorization"); got != "token "+testToken {
					t.Errorf("origin Authorization = %q", got)
				}
				http.Redirect(w, r, "/other-app/collect", status)
			})
			mux.HandleFunc("/other-app/collect", target.handler(t))
			origin := httptest.NewTLSServer(mux)
			t.Cleanup(origin.Close)

			c := newScopeRedirectClient(t, origin)
			var logs strings.Builder
			c.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			err := c.JSON(t.Context(), http.MethodPost, "repos/acme/site/actions/variables/TOKEN", map[string]string{"value": marker}, nil)
			assertRedirectBodyRefused(t, err, originCalls.Load(), target, &logs, marker)
			if body := fmt.Sprint(originBody.Load()); !strings.Contains(body, marker) {
				t.Errorf("origin body = %q, want marker %q", body, marker)
			}
		})
	}
}

func TestRedirectBodyErrorClassification(t *testing.T) {
	err := classifyTransport(errRedirectBody, "forge.example")
	if !errors.Is(err, errRedirectBody) {
		t.Errorf("error = %v, want errors.Is(errRedirectBody)", err)
	}
	if kind := fjoerr.KindOf(err); kind != fjoerr.KindGeneral {
		t.Errorf("error kind = %s, want %s (error %v)", kind, fjoerr.KindGeneral, err)
	}
	if IsTransient(err) {
		t.Errorf("error is transient, want permanent: %v", err)
	}
}

func TestRedirectBodyPolicyErrorNotRetried(t *testing.T) {
	const marker = "redirect-retry-marker"
	target := &redirectTargetRecorder{}
	targetServer := httptest.NewTLSServer(target.handler(t))
	t.Cleanup(targetServer.Close)

	var originCalls atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/forgejo/api/v1/replay" {
			t.Errorf("unexpected origin request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		originCalls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read origin body: %v", err)
		}
		if !strings.Contains(string(body), marker) {
			t.Errorf("origin body = %q, want marker %q", body, marker)
		}
		http.Redirect(w, r, targetServer.URL+"/collect", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(origin.Close)

	c := newScopeRedirectClient(t, origin)
	c.retries = 3
	var logs strings.Builder
	c.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, origin.URL+"/forgejo/api/v1/replay", strings.NewReader(marker))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if resp != nil {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Errorf("close response body: %v", closeErr)
		}
	}
	if !errors.Is(err, errRedirectBody) {
		t.Errorf("error = %v, want errors.Is(errRedirectBody)", err)
	}
	if kind := fjoerr.KindOf(err); kind != fjoerr.KindGeneral {
		t.Errorf("error kind = %s, want %s (error %v)", kind, fjoerr.KindGeneral, err)
	}
	if IsTransient(err) {
		t.Errorf("error is transient, want permanent: %v", err)
	}
	if calls := originCalls.Load(); calls != 1 {
		t.Errorf("origin calls = %d, want exactly 1 with retries configured", calls)
	}
	if calls := target.calls.Load(); calls != 0 {
		method, body, auth := target.record()
		t.Errorf("target calls = %d, method = %s, body = %q, auth = %q; want zero", calls, method, body, auth)
	}
	if strings.Contains(logs.String(), marker) {
		t.Errorf("debug log contains marker %q: %s", marker, logs.String())
	}
}
