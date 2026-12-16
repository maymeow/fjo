package repo_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestKeyCommands(t *testing.T) {
	empty := false
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if empty {
				fmt.Fprint(w, `[]`)
				return
			}
			fmt.Fprint(w, `[{"id":7,"title":"laptop","key":"ssh-ed25519 SECRETKEY","fingerprint":"SHA256:abc","read_only":true}]`)
		case http.MethodPost:
			if strings.Contains(r.URL.RawQuery, "unused") {
				t.Error("unexpected query")
			}
			if strings.Contains(readTestKeyBody(r), "duplicate") {
				w.WriteHeader(http.StatusUnprocessableEntity)
				fmt.Fprint(w, `{"message":"duplicate key"}`)
				return
			}
			fmt.Fprint(w, `{"id":7,"title":"laptop"}`)
		case http.MethodDelete:
			if strings.HasSuffix(r.URL.Path, "/999") {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"message":"missing"}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	})
	for _, group := range [][]string{{"ssh-key"}, {"repo", "deploy-key", "-R", "acme/site"}} {
		args := func(rest ...string) []string { return append(append([]string{}, group...), rest...) }
		res := h.run(nil, false, "", args("list")...)
		if res.code != fjoerr.ExitOK || !strings.Contains(res.stdout, "SHA256:abc") || strings.Contains(res.stdout, "SECRETKEY") {
			t.Errorf("table %v: %+v", group, res)
		}
		if len(group) > 1 {
			header := h.run(nil, true, "", args("list")...)
			for _, column := range []string{"ID", "TITLE", "FINGERPRINT", "READ-ONLY", "CREATED"} {
				if !strings.Contains(header.stdout, column) {
					t.Errorf("missing column %s: %q", column, header.stdout)
				}
			}
		}
		res = h.run(nil, false, "", args("list", "--json", "databaseId,title,fingerprint")...)
		if res.code != fjoerr.ExitOK || strings.TrimSpace(res.stdout) != `[{"databaseId":7,"fingerprint":"SHA256:abc","title":"laptop"}]` {
			t.Errorf("json %v: %+v", group, res)
		}
		empty = true
		res = h.run(nil, false, "", args("list")...)
		if res.code != fjoerr.ExitOK || !strings.Contains(res.stderr, "no ") {
			t.Errorf("empty %v: %+v", group, res)
		}
		empty = false
		for _, tc := range []struct {
			id   string
			yes  bool
			code fjoerr.ExitCode
		}{{"7", false, fjoerr.ExitUsage}, {"bad", true, fjoerr.ExitUsage}, {"999", true, fjoerr.ExitNotFound}, {"7", true, fjoerr.ExitOK}} {
			a := args("delete", tc.id)
			if tc.yes {
				a = append(a, "--yes")
			}
			before := len(h.methods)
			if res := h.run(nil, false, "", a...); res.code != tc.code {
				t.Errorf("delete %v %s: %+v", group, tc.id, res)
			}
			if len(group) > 1 && tc.id == "999" {
				for _, method := range h.methods[before:] {
					if method == http.MethodDelete {
						t.Error("unknown deploy key sent a DELETE")
					}
				}
			}
		}
		res = h.run(nil, false, "ssh-ed25519 AAAA", args("add")...)
		if res.code != fjoerr.ExitUsage {
			t.Errorf("missing title: %+v", res)
		}
		res = h.run(nil, false, "ssh-ed25519 AAAA", args("add", "--title", "duplicate")...)
		if res.code != fjoerr.ExitConflict || !strings.Contains(res.stderr, "duplicate") {
			t.Errorf("duplicate: %+v", res)
		}
		before := len(h.bodies)
		res = h.run(nil, false, "ssh-ed25519 AAAA", args("add", "--title", "laptop")...)
		if res.code != fjoerr.ExitOK || len(h.bodies) != before+1 || !strings.Contains(h.bodies[len(h.bodies)-1], `"key":"ssh-ed25519 AAAA"`) || !strings.Contains(h.bodies[len(h.bodies)-1], `"title":"laptop"`) {
			t.Errorf("stdin: %+v body %q", res, h.bodies[len(h.bodies)-1])
		}
	}
	path := filepath.Join(t.TempDir(), "key.pub")
	if err := os.WriteFile(path, []byte("ssh-ed25519 AAAA"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(h.bodies)
	if res := h.run(nil, false, "", "ssh-key", "add", "--title", "laptop", "--key-file", path); res.code != fjoerr.ExitOK || len(h.bodies) != before+1 || !strings.Contains(h.bodies[len(h.bodies)-1], `"key":"ssh-ed25519 AAAA"`) || !strings.Contains(h.bodies[len(h.bodies)-1], `"title":"laptop"`) {
		t.Errorf("file: %+v body %q", res, h.bodies[len(h.bodies)-1])
	}
	for _, tc := range []struct {
		flag  string
		value string
	}{{"", "true"}, {"--allow-write", "false"}} {
		args := []string{"repo", "deploy-key", "add", "-R", "acme/site", "--title", "laptop"}
		if tc.flag != "" {
			args = append(args, tc.flag)
		}
		res := h.run(nil, false, "ssh-ed25519 AAAA", args...)
		if res.code != fjoerr.ExitOK || !strings.Contains(h.bodies[len(h.bodies)-1], `"read_only":`+tc.value) {
			t.Errorf("allow write %q: %+v body %q", tc.flag, res, h.bodies[len(h.bodies)-1])
		}
	}
}

func readTestKeyBody(r *http.Request) string { b, _ := io.ReadAll(r.Body); return string(b) }
