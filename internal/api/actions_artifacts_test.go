package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestArtifactRedirectBodylessAllowed(t *testing.T) {
	const path = "/forgejo/api/v1/repos/acme/site/actions/artifacts/7/zip"
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			target := &redirectTargetRecorder{status: http.StatusOK, response: "artifact-zip"}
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
			stream, err := c.ArtifactZip(t.Context(), "acme", "site", 7)
			if err != nil {
				t.Fatalf("ArtifactZip redirect failed: %v", err)
			}
			if stream == nil {
				t.Fatal("ArtifactZip returned a nil stream")
			}
			if content := readAndCloseRedirectBody(t, stream); content != "artifact-zip" {
				t.Errorf("artifact content = %q, want %q", content, "artifact-zip")
			}
			if calls := originCalls.Load(); calls != 1 {
				t.Errorf("origin calls = %d, want 1", calls)
			}
			assertRedirectTargetRequest(t, target, 1, http.MethodGet, "", "")
		})
	}
}
