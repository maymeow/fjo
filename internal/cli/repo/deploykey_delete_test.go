package repo_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestDeployKeyDeleteChecksTheKeyBeforeConfirmation(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"id":7,"title":"ci"}]`)
	})
	res := h.run(nil, false, "", "repo", "deploy-key", "delete", "999", "-R", "acme/site")
	if res.code != fjoerr.ExitNotFound {
		t.Errorf("unknown id without --yes: %+v; want exit %d", res, fjoerr.ExitNotFound)
	}
	res = h.run(nil, false, "", "repo", "deploy-key", "delete", "7", "-R", "acme/site")
	if res.code != fjoerr.ExitUsage {
		t.Errorf("known id without --yes: %+v; want exit %d", res, fjoerr.ExitUsage)
	}
	for _, method := range h.methods {
		if method != http.MethodGet {
			t.Errorf("unconfirmed delete sent %s", method)
		}
	}
}
