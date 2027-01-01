package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestDownloadRedirectBodylessAllowed(t *testing.T) {
	const path = "/forgejo/api/v1/repos/acme/site/releases/9/assets/3"
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			target := &redirectTargetRecorder{status: http.StatusOK, response: "release-asset"}
			targetServer := httptest.NewTLSServer(target.handler(t))
			t.Cleanup(targetServer.Close)

			var originCalls atomic.Int32
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != path {
					t.Errorf("unexpected origin request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				originCalls.Add(1)
				if got := r.Header.Get("Authorization"); got != "token "+testToken {
					t.Errorf("origin Authorization = %q", got)
				}
				http.Redirect(w, r, targetServer.URL+"/collect", status)
			}))
			t.Cleanup(origin.Close)

			c := newScopeRedirectClient(t, origin)
			resp, err := c.Download(t.Context(), origin.URL+path)
			if err != nil {
				t.Fatalf("Download redirect failed: %v", err)
			}
			if resp == nil {
				t.Fatal("Download returned a nil response")
			}
			content := readRedirectBody(t, resp.Body)
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Errorf("close response body: %v", closeErr)
			}
			if content != "release-asset" {
				t.Errorf("download content = %q, want %q", content, "release-asset")
			}
			if calls := originCalls.Load(); calls != 1 {
				t.Errorf("origin calls = %d, want 1", calls)
			}
			assertRedirectTargetRequest(t, target, 1, http.MethodGet, "", "")
		})
	}
}
