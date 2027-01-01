package output

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/maymeow/fjo/internal/api"
)

func TestVariableFields(t *testing.T) {
	if got := strings.Join(VariableFields, ","); got != "name,value" {
		t.Errorf("VariableFields = %q, want exactly name,value", got)
	}
}

func TestVariableProjection(t *testing.T) {
	got := NewVariable(api.ActionVariable{Name: "TOKEN", Data: "first\nsecond", OwnerID: 42, RepoID: 7})
	if got.Name != "TOKEN" || got.Value != "first\nsecond" {
		t.Fatalf("projection = %+v, want name and multiline value", got)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields["name"] != "TOKEN" || fields["value"] != "first\nsecond" {
		t.Errorf("JSON fields = %v, want only name and value: %s", fields, encoded)
	}
	for _, forbidden := range []string{"data", "owner_id", "repo_id", "ownerId", "repoId"} {
		if _, ok := fields[forbidden]; ok {
			t.Errorf("forbidden field %q in %s", forbidden, encoded)
		}
	}
}
