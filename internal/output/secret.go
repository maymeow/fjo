package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// Secret is the normalized metadata of a repository Actions secret.
type Secret struct {
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"createdAt"`
}

// SecretFields lists the selectable fields for `secret list --json`.
var SecretFields = []string{"createdAt", "name"}

// NewSecret converts Forgejo metadata into its stable JSON schema.
func NewSecret(s api.Secret) Secret {
	return Secret{Name: s.Name, CreatedAt: s.CreatedAt}
}
