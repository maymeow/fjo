package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJSONFieldsDocumented fails when a selectable JSON field in output.*Fields
// is missing from docs/commands.md. Repo and issue catalogs were listed in
// full; pull request, checks, release and run fields were only discoverable
// via bare `--json`, so scripting docs drifted as new schemas landed.
func TestJSONFieldsDocumented(t *testing.T) {
	docs, err := os.ReadFile(filepath.Join("..", "..", "docs", "commands.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(docs)
	catalogs := []struct {
		name   string
		fields []string
	}{
		{"RepositoryFields", RepositoryFields},
		{"IssueFields", IssueFields},
		{"PullRequestFields", PullRequestFields},
		{"CheckFields", CheckFields},
		{"ReleaseFields", ReleaseFields},
		{"RunFields", RunFields},
	}
	var missing []string
	for _, c := range catalogs {
		for _, field := range c.fields {
			if !strings.Contains(text, "`"+field+"`") {
				missing = append(missing, c.name+"."+field)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("JSON fields missing from docs/commands.md (wrap each name in backticks):\n%s", strings.Join(missing, "\n"))
	}
}

func TestJSONFieldsDocumentedDetectorFlagsGap(t *testing.T) {
	text := "JSON fields: `number`, `title`.\n"
	fields := []string{"number", "title", "state"}
	var missing []string
	for _, field := range fields {
		if !strings.Contains(text, "`"+field+"`") {
			missing = append(missing, field)
		}
	}
	if len(missing) != 1 || missing[0] != "state" {
		t.Fatalf("want [state], got %v", missing)
	}
}
