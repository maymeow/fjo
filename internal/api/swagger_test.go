package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEndpointsExistInPinnedSpecs verifies every endpoint the client calls
// against each pinned Forgejo swagger spec (IMPLEMENTATION §9.1, B-8).
func TestEndpointsExistInPinnedSpecs(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "test", "fixtures", "swagger", "forgejo-*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no pinned swagger specs found: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var spec struct {
			Paths map[string]map[string]json.RawMessage `json:"paths"`
		}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		major, ok := majorVersion(strings.TrimPrefix(filepath.Base(f), "forgejo-v"))
		if !ok {
			t.Fatalf("%s: cannot read the major version from the file name", f)
		}
		for _, e := range Endpoints() {
			_, present := spec.Paths[e.Path][strings.ToLower(e.Method)]
			switch {
			case e.ExistsIn(major) && !present:
				t.Errorf("%s: %s %s not in spec", filepath.Base(f), e.Method, e.Path)
			case !e.ExistsIn(major) && present:
				t.Errorf("%s: %s %s is in the spec but declared since Forgejo %d", filepath.Base(f), e.Method, e.Path, e.Since)
			}
		}
	}
}
