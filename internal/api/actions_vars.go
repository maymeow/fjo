package api

import (
	"context"
	"time"
)

// Secret is the metadata Forgejo returns for a repository Actions secret.
// Forgejo never returns the secret value.
type Secret struct {
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"created_at"`
}

// ListRepoSecrets returns the metadata of a repository's Actions secrets, up
// to limit (0 means all).
func (c *Client) ListRepoSecrets(ctx context.Context, owner, repo string, limit int) ([]Secret, error) {
	return List[Secret](ctx, c, epListRepoSecrets.Expand(owner, repo), nil, limit)
}

// DeleteRepoSecret removes the named Actions secret from a repository.
func (c *Client) DeleteRepoSecret(ctx context.Context, owner, repo, name string) error {
	return c.JSON(ctx, epDeleteRepoSecret.Method, epDeleteRepoSecret.Expand(owner, repo, name), nil, nil)
}
