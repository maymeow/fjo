package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// SSHKey is the normalized user SSH key model used by `ssh-key ... --json`.
// Forgejo 17-only fields (updated_at, verified) are omitted to keep the JSON
// schema identical on Forgejo 15 and 17.
type SSHKey struct {
	DatabaseID  int64      `json:"databaseId"`
	Title       string     `json:"title"`
	Key         string     `json:"key"`
	KeyType     string     `json:"keyType"`
	Fingerprint string     `json:"fingerprint"`
	URL         string     `json:"url"`
	CreatedAt   *time.Time `json:"createdAt"`
}

// SSHKeyFields lists the selectable fields for `ssh-key list --json`.
var SSHKeyFields = []string{
	"createdAt", "databaseId", "fingerprint", "key", "keyType", "title", "url",
}

// NewSSHKey converts a Forgejo public key into its stable JSON schema.
func NewSSHKey(k api.PublicKey) SSHKey {
	return SSHKey{
		DatabaseID:  k.ID,
		Title:       k.Title,
		Key:         k.Key,
		KeyType:     k.KeyType,
		Fingerprint: k.Fingerprint,
		URL:         k.URL,
		CreatedAt:   k.CreatedAt,
	}
}

// DeployKey is the normalized deploy key model used by
// `repo deploy-key ... --json`.
type DeployKey struct {
	DatabaseID  int64      `json:"databaseId"`
	Title       string     `json:"title"`
	Key         string     `json:"key"`
	Fingerprint string     `json:"fingerprint"`
	ReadOnly    bool       `json:"readOnly"`
	URL         string     `json:"url"`
	CreatedAt   *time.Time `json:"createdAt"`
}

// DeployKeyFields lists the selectable fields for `repo deploy-key list --json`.
var DeployKeyFields = []string{
	"createdAt", "databaseId", "fingerprint", "key", "readOnly", "title", "url",
}

// NewDeployKey converts a Forgejo deploy key into its stable JSON schema.
func NewDeployKey(k api.DeployKey) DeployKey {
	return DeployKey{
		DatabaseID:  k.ID,
		Title:       k.Title,
		Key:         k.Key,
		Fingerprint: k.Fingerprint,
		ReadOnly:    k.ReadOnly,
		URL:         k.URL,
		CreatedAt:   k.CreatedAt,
	}
}
