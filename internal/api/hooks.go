package api

import (
	"context"
	"strconv"
	"time"
)

// Hook is the subset of Forgejo's Hook model fjo uses (Hook in the pinned
// swagger specs, identical on Forgejo 15 and 17). AuthorizationHeader is
// kept raw on purpose (BACKLOG B-68): the api package never masks it, and
// `fjo api` returns it verbatim; masking to a set/unset indicator happens
// only in the CLI output projection.
type Hook struct {
	ID                  int64             `json:"id"`
	Type                string            `json:"type"`
	URL                 string            `json:"url"`
	ContentType         string            `json:"content_type"`
	Active              bool              `json:"active"`
	Events              []string          `json:"events"`
	BranchFilter        string            `json:"branch_filter"`
	Config              map[string]string `json:"config"`
	AuthorizationHeader string            `json:"authorization_header"`
	CreatedAt           *time.Time        `json:"created_at"`
	UpdatedAt           *time.Time        `json:"updated_at"`
}

// CreateHookOptions is the body of POST /repos/{owner}/{repo}/hooks
// (CreateHookOption in the Forgejo API). Type and Config are required by the
// server; Config must contain at least "url" and "content_type". Active is
// always sent: callers must set it explicitly (the CLI sets it from
// --active).
type CreateHookOptions struct {
	Type                string            `json:"type"`
	Config              map[string]string `json:"config"`
	Events              []string          `json:"events,omitempty"`
	Active              bool              `json:"active"`
	BranchFilter        string            `json:"branch_filter,omitempty"`
	AuthorizationHeader string            `json:"authorization_header,omitempty"`
}

// EditHookOptions is the body of PATCH /repos/{owner}/{repo}/hooks/{id}
// (EditHookOption in the Forgejo API). Pointer fields distinguish "unset"
// from "set to zero" so unchanged fields — especially authorization_header
// and config entries such as the secret — are omitted from the request and
// never overwritten (BACKLOG B-68).
type EditHookOptions struct {
	Active              *bool             `json:"active,omitempty"`
	BranchFilter        *string           `json:"branch_filter,omitempty"`
	Events              *[]string         `json:"events,omitempty"`
	Config              map[string]string `json:"config,omitempty"`
	AuthorizationHeader *string           `json:"authorization_header,omitempty"`
}

// ListRepoHooks returns the webhooks of a repository, up to limit (0 means
// all).
func (c *Client) ListRepoHooks(ctx context.Context, owner, repo string, limit int) ([]Hook, error) {
	return List[Hook](ctx, c, epListRepoHooks.Expand(owner, repo), nil, limit)
}

// GetRepoHook returns the webhook with the given id.
func (c *Client) GetRepoHook(ctx context.Context, owner, repo string, id int64) (*Hook, error) {
	var v Hook
	err := c.JSON(ctx, epGetRepoHook.Method, epGetRepoHook.Expand(owner, repo, strconv.FormatInt(id, 10)), nil, &v)
	return &v, err
}

// CreateRepoHook adds a webhook to a repository.
func (c *Client) CreateRepoHook(ctx context.Context, owner, repo string, opts CreateHookOptions) (*Hook, error) {
	var v Hook
	err := c.JSON(ctx, epCreateRepoHook.Method, epCreateRepoHook.Expand(owner, repo), opts, &v)
	return &v, err
}

// EditRepoHook applies the supplied fields to the webhook with the given id.
func (c *Client) EditRepoHook(ctx context.Context, owner, repo string, id int64, opts EditHookOptions) (*Hook, error) {
	var v Hook
	err := c.JSON(ctx, epEditRepoHook.Method, epEditRepoHook.Expand(owner, repo, strconv.FormatInt(id, 10)), opts, &v)
	return &v, err
}

// DeleteRepoHook removes the webhook with the given id from a repository.
func (c *Client) DeleteRepoHook(ctx context.Context, owner, repo string, id int64) error {
	return c.JSON(ctx, epDeleteRepoHook.Method, epDeleteRepoHook.Expand(owner, repo, strconv.FormatInt(id, 10)), nil, nil)
}

// TestRepoHook asks Forgejo to queue a test delivery for the webhook with
// the given id (POST .../tests, answered 204). A 204 confirms the delivery
// was queued, not that it succeeded.
func (c *Client) TestRepoHook(ctx context.Context, owner, repo string, id int64) error {
	return c.JSON(ctx, epTestRepoHook.Method, epTestRepoHook.Expand(owner, repo, strconv.FormatInt(id, 10)), nil, nil)
}
