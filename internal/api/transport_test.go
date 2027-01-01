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
	calls    atomic.Int32
	method   atomic.Value
	body     atomic.Value
	auth     atomic.Value
	status   int
	response string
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
		status := r.status
		if status == 0 {
			status = http.StatusNoContent
		}
		w.WriteHeader(status)
		if r.response != "" {
			fmt.Fprint(w, r.response)
		}
	}
}

func (r *redirectTargetRecorder) record() (string, string, string) {
	return fmt.Sprint(r.method.Load()), fmt.Sprint(r.body.Load()), fmt.Sprint(r.auth.Load())
}

func assertRedirectTargetRequest(t *testing.T, target *redirectTargetRecorder, wantCalls int32, wantMethod, wantBody, wantAuth string) {
	t.Helper()
	if calls := target.calls.Load(); calls != wantCalls {
		t.Errorf("target calls = %d, want %d", calls, wantCalls)
		return
	}
	if wantCalls == 0 {
		return
	}
	method, body, auth := target.record()
	if method != wantMethod || body != wantBody || auth != wantAuth {
		t.Errorf("target request = %s body %q auth %q, want %s body %q auth %q", method, body, auth, wantMethod, wantBody, wantAuth)
	}
}

func readRedirectBody(t *testing.T, body io.Reader) string {
	t.Helper()
	content, err := io.ReadAll(body)
	if err != nil {
		t.Errorf("read response body: %v", err)
	}
	return string(content)
}

func readAndCloseRedirectBody(t *testing.T, body io.ReadCloser) string {
	t.Helper()
	content := readRedirectBody(t, body)
	if err := body.Close(); err != nil {
		t.Errorf("close response body: %v", err)
	}
	return content
}

type redirectReaderOnly struct{ io.Reader }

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
	if err != nil && strings.Contains(err.Error(), marker) {
		t.Errorf("error contains marker %q: %v", marker, err)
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

func TestRedirectBodyReplaySameScope(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			const marker = "same-scope-marker"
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
				http.Redirect(w, r, "/forgejo/api/v1/hop", status)
			})
			mux.HandleFunc("/forgejo/api/v1/hop", target.handler(t))
			origin := httptest.NewTLSServer(mux)
			t.Cleanup(origin.Close)

			c := newScopeRedirectClient(t, origin)
			err := c.JSON(t.Context(), http.MethodPost, "repos/acme/site/actions/variables/TOKEN", map[string]string{"value": marker}, nil)
			if err != nil {
				t.Errorf("same-scope redirect failed: %v", err)
			}
			if calls := originCalls.Load(); calls != 1 {
				t.Errorf("origin calls = %d, want 1", calls)
			}
			if body := fmt.Sprint(originBody.Load()); !strings.Contains(body, marker) {
				t.Errorf("origin body = %q, want marker %q", body, marker)
			}
			assertRedirectTargetRequest(t, target, 1, http.MethodPost, `{"value":"same-scope-marker"}`, "token "+testToken)
		})
	}
}

func TestRedirectBodyReplayMultiHop(t *testing.T) {
	const marker = "multi-hop-marker"
	target := &redirectTargetRecorder{}
	targetServer := httptest.NewTLSServer(target.handler(t))
	t.Cleanup(targetServer.Close)

	var originCalls atomic.Int32
	var hopCalls atomic.Int32
	var hopBody atomic.Value
	var hopAuth atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("/forgejo/api/v1/repos/acme/site/actions/variables/TOKEN", func(w http.ResponseWriter, r *http.Request) {
		originCalls.Add(1)
		http.Redirect(w, r, "/forgejo/api/v1/hop", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/forgejo/api/v1/hop", func(w http.ResponseWriter, r *http.Request) {
		hopCalls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read hop body: %v", err)
		}
		hopBody.Store(string(body))
		hopAuth.Store(r.Header.Get("Authorization"))
		http.Redirect(w, r, targetServer.URL+"/collect", http.StatusTemporaryRedirect)
	})
	origin := httptest.NewTLSServer(mux)
	t.Cleanup(origin.Close)

	c := newScopeRedirectClient(t, origin)
	var logs strings.Builder
	c.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	err := c.JSON(t.Context(), http.MethodPost, "repos/acme/site/actions/variables/TOKEN", map[string]string{"value": marker}, nil)
	assertRedirectBodyRefused(t, err, originCalls.Load(), target, &logs, marker)
	if calls := hopCalls.Load(); calls != 1 {
		t.Errorf("in-scope hop calls = %d, want 1", calls)
	}
	if body := fmt.Sprint(hopBody.Load()); !strings.Contains(body, marker) {
		t.Errorf("in-scope hop body = %q, want marker %q", body, marker)
	}
	if auth := fmt.Sprint(hopAuth.Load()); auth != "token "+testToken {
		t.Errorf("in-scope hop Authorization = %q", auth)
	}
}

func TestRedirectBodyDroppingAllowed(t *testing.T) {
	methods := []struct {
		method     string
		wantMethod string
	}{
		{method: http.MethodPost, wantMethod: http.MethodGet},
		{method: http.MethodHead, wantMethod: http.MethodHead},
	}
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther} {
		for _, tc := range methods {
			t.Run(fmt.Sprintf("%d/%s", status, tc.method), func(t *testing.T) {
				const marker = "body-dropping-marker"
				target := &redirectTargetRecorder{}
				targetServer := httptest.NewTLSServer(target.handler(t))
				t.Cleanup(targetServer.Close)

				var originCalls atomic.Int32
				var originBody atomic.Value
				origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != tc.method {
						t.Errorf("origin method = %s, want %s", r.Method, tc.method)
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
				req, err := c.NewRequest(t.Context(), tc.method, "repos/acme/site/actions/variables/TOKEN", strings.NewReader(marker))
				if err != nil {
					t.Fatal(err)
				}
				resp, err := c.Do(req)
				if err != nil {
					if resp != nil {
						if closeErr := resp.Body.Close(); closeErr != nil {
							t.Errorf("close response body: %v", closeErr)
						}
					}
					t.Fatalf("body-dropping redirect failed: %v", err)
				}
				if resp == nil {
					t.Fatal("body-dropping redirect returned a nil response")
				}
				_ = readRedirectBody(t, resp.Body)
				if closeErr := resp.Body.Close(); closeErr != nil {
					t.Errorf("close response body: %v", closeErr)
				}
				if calls := originCalls.Load(); calls != 1 {
					t.Errorf("origin calls = %d, want 1", calls)
				}
				if tc.method == http.MethodPost {
					if body := fmt.Sprint(originBody.Load()); !strings.Contains(body, marker) {
						t.Errorf("origin body = %q, want marker %q", body, marker)
					}
				}
				assertRedirectTargetRequest(t, target, 1, tc.wantMethod, "", "")
			})
		}
	}
}

func TestRedirectBodylessAllowed(t *testing.T) {
	bodies := []struct {
		name string
		body io.Reader
	}{
		{name: "nil", body: nil},
		{name: "NoBody", body: http.NoBody},
		{name: "empty-reader", body: strings.NewReader("")},
	}
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, tc := range bodies {
			t.Run(fmt.Sprintf("%d/%s", status, tc.name), func(t *testing.T) {
				target := &redirectTargetRecorder{}
				targetServer := httptest.NewTLSServer(target.handler(t))
				t.Cleanup(targetServer.Close)

				var originCalls atomic.Int32
				origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					originCalls.Add(1)
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("read origin body: %v", err)
					}
					if len(body) != 0 {
						t.Errorf("origin body = %q, want empty", body)
					}
					if got := r.Header.Get("Authorization"); got != "token "+testToken {
						t.Errorf("origin Authorization = %q", got)
					}
					http.Redirect(w, r, targetServer.URL+"/collect", status)
				}))
				t.Cleanup(origin.Close)

				c := newScopeRedirectClient(t, origin)
				req, err := c.NewRequest(t.Context(), http.MethodGet, "repos/acme/site/actions/artifacts/7/zip", tc.body)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := c.Do(req)
				if err != nil {
					if resp != nil {
						if closeErr := resp.Body.Close(); closeErr != nil {
							t.Errorf("close response body: %v", closeErr)
						}
					}
					t.Fatalf("body-less redirect failed: %v", err)
				}
				if resp == nil {
					t.Fatal("body-less redirect returned a nil response")
				}
				_ = readRedirectBody(t, resp.Body)
				if closeErr := resp.Body.Close(); closeErr != nil {
					t.Errorf("close response body: %v", closeErr)
				}
				if calls := originCalls.Load(); calls != 1 {
					t.Errorf("origin calls = %d, want 1", calls)
				}
				assertRedirectTargetRequest(t, target, 1, http.MethodGet, "", "")
			})
		}
	}
}

func TestRedirectBodyWithoutGetBodyNotFollowed(t *testing.T) {
	const marker = "no-get-body-marker"
	target := &redirectTargetRecorder{}
	targetServer := httptest.NewTLSServer(target.handler(t))
	t.Cleanup(targetServer.Close)

	var originCalls atomic.Int32
	var originBody atomic.Value
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originCalls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read origin body: %v", err)
		}
		originBody.Store(string(body))
		http.Redirect(w, r, targetServer.URL+"/collect", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(origin.Close)

	c := newScopeRedirectClient(t, origin)
	body := redirectReaderOnly{Reader: strings.NewReader(marker)}
	req, err := c.NewRequest(t.Context(), http.MethodPost, "repos/acme/site/actions/variables/TOKEN", body)
	if err != nil {
		t.Fatal(err)
	}
	if req.GetBody != nil {
		t.Fatal("custom reader unexpectedly has GetBody")
	}
	resp, err := c.Do(req)
	if err != nil {
		if resp != nil {
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Errorf("close response body: %v", closeErr)
			}
		}
		t.Fatalf("request without GetBody returned an error: %v", err)
	}
	if resp == nil {
		t.Fatal("request without GetBody returned a nil response")
	}
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("response status = %d, want %d", resp.StatusCode, http.StatusTemporaryRedirect)
	}
	_ = readRedirectBody(t, resp.Body)
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Errorf("close response body: %v", closeErr)
	}
	if calls := originCalls.Load(); calls != 1 {
		t.Errorf("origin calls = %d, want 1", calls)
	}
	if body := fmt.Sprint(originBody.Load()); body != marker {
		t.Errorf("origin body = %q, want %q", body, marker)
	}
	assertRedirectTargetRequest(t, target, 0, "", "", "")
}
