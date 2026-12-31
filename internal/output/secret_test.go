package output

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
)

func TestSecretProjection(t *testing.T) {
	created := time.Date(2026, time.January, 2, 15, 4, 5, 0, time.UTC)
	got := NewSecret(api.Secret{Name: "TOKEN", CreatedAt: &created})
	if got.Name != "TOKEN" || got.CreatedAt == nil || !got.CreatedAt.Equal(created) {
		t.Fatalf("projection = %+v", got)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields["name"] != "TOKEN" {
		t.Errorf("JSON fields = %v, want only name and createdAt: %s", fields, encoded)
	}
	if _, ok := fields["createdAt"]; !ok {
		t.Errorf("createdAt missing from %s", encoded)
	}
	for _, forbidden := range []string{"data", "value", "secret"} {
		if _, ok := fields[forbidden]; ok {
			t.Errorf("forbidden field %q in %s", forbidden, encoded)
		}
	}
}

func TestSecretFields(t *testing.T) {
	if got := strings.Join(SecretFields, ","); got != "createdAt,name" {
		t.Errorf("SecretFields = %q, want createdAt,name", got)
	}
}
