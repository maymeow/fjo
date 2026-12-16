package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

var (
	epListUserKeys    = endpoint(http.MethodGet, "/user/keys")
	epCreateUserKey   = endpoint(http.MethodPost, "/user/keys")
	epDeleteUserKey   = endpoint(http.MethodDelete, "/user/keys/{id}")
	epListDeployKeys  = endpoint(http.MethodGet, "/repos/{owner}/{repo}/keys")
	epCreateDeployKey = endpoint(http.MethodPost, "/repos/{owner}/{repo}/keys")
	epDeleteDeployKey = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/keys/{id}")
)

// PublicKey is the subset of Forgejo's user SSH key model fjo uses.
type PublicKey struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Key         string     `json:"key"`
	KeyType     string     `json:"key_type"`
	Fingerprint string     `json:"fingerprint"`
	ReadOnly    bool       `json:"read_only"`
	URL         string     `json:"url"`
	CreatedAt   *time.Time `json:"created_at"`
}

// DeployKey is the subset of Forgejo's deploy key model fjo uses.
type DeployKey struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Key         string     `json:"key"`
	Fingerprint string     `json:"fingerprint"`
	ReadOnly    bool       `json:"read_only"`
	URL         string     `json:"url"`
	CreatedAt   *time.Time `json:"created_at"`
}

// CreateKeyOptions holds the request payload for CreateUserKey and
// CreateDeployKey.
type CreateKeyOptions struct {
	Title    string `json:"title"`
	Key      string `json:"key"`
	ReadOnly bool   `json:"read_only"`
}

// ListUserKeys returns the SSH keys of the authenticated user, up to limit
// (0 means all).
func (c *Client) ListUserKeys(ctx context.Context, limit int) ([]PublicKey, error) {
	return List[PublicKey](ctx, c, epListUserKeys.Expand(), nil, limit)
}

// CreateUserKey adds an SSH public key to the authenticated user.
func (c *Client) CreateUserKey(ctx context.Context, opt CreateKeyOptions) (*PublicKey, error) {
	var v PublicKey
	err := c.JSON(ctx, epCreateUserKey.Method, epCreateUserKey.Expand(), opt, &v)
	return &v, err
}

// DeleteUserKey removes the SSH key with the given id.
func (c *Client) DeleteUserKey(ctx context.Context, id int64) error {
	return c.JSON(ctx, epDeleteUserKey.Method, epDeleteUserKey.Expand(strconv.FormatInt(id, 10)), nil, nil)
}

// ListDeployKeys returns the deploy keys of a repository, up to limit (0
// means all).
func (c *Client) ListDeployKeys(ctx context.Context, owner, repo string, limit int) ([]DeployKey, error) {
	return List[DeployKey](ctx, c, epListDeployKeys.Expand(owner, repo), nil, limit)
}

// CreateDeployKey adds a deploy key to a repository.
func (c *Client) CreateDeployKey(ctx context.Context, owner, repo string, opt CreateKeyOptions) (*DeployKey, error) {
	var v DeployKey
	err := c.JSON(ctx, epCreateDeployKey.Method, epCreateDeployKey.Expand(owner, repo), opt, &v)
	return &v, err
}

// DeleteDeployKey removes the deploy key with the given id from a repository.
func (c *Client) DeleteDeployKey(ctx context.Context, owner, repo string, id int64) error {
	return c.JSON(ctx, epDeleteDeployKey.Method, epDeleteDeployKey.Expand(owner, repo, strconv.FormatInt(id, 10)), nil, nil)
}
