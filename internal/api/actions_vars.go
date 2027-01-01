package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
)

// Secret is the metadata Forgejo returns for a repository Actions secret.
// Forgejo never returns the secret value.
type Secret struct {
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"created_at"`
}

// ActionVariable is a repository Actions variable as returned by Forgejo.
type ActionVariable struct {
	Name    string `json:"name"`
	Data    string `json:"data"`
	OwnerID int64  `json:"owner_id"`
	RepoID  int64  `json:"repo_id"`
}

type setRepoSecretBody struct {
	Data string `json:"data"`
}

type repoVariableBody struct {
	Value string `json:"value"`
}

// ListRepoSecrets returns the metadata of a repository's Actions secrets, up
// to limit (0 means all).
func (c *Client) ListRepoSecrets(ctx context.Context, owner, repo string, limit int) ([]Secret, error) {
	return List[Secret](ctx, c, epListRepoSecrets.Expand(owner, repo), nil, limit)
}

// SetRepoSecret creates or updates a repository Actions secret. Created
// reports whether Forgejo answered 201 (created) rather than 204 (updated).
// The created result is valid only when err is nil.
func (c *Client) SetRepoSecret(ctx context.Context, owner, repo, name, value string) (created bool, err error) {
	payload, err := json.Marshal(setRepoSecretBody{Data: value})
	if err != nil {
		return false, fjoerr.Wrap(fjoerr.KindGeneral, err, "encode secret request")
	}
	req, err := c.NewRequest(ctx, epSetRepoSecret.Method, epSetRepoSecret.Expand(owner, repo, name), bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return false, err
	}
	if err := CheckResponse(resp); err != nil {
		return false, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, resp.Body.Close()) }()
	if _, copyErr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody)); copyErr != nil {
		return false, fjoerr.Wrap(fjoerr.KindUnavailable, copyErr, "reading response from %s %s", req.Method, SanitizeURL(req.URL))
	}
	switch resp.StatusCode {
	case http.StatusCreated:
		return true, nil
	case http.StatusNoContent:
		return false, nil
	default:
		return false, fjoerr.New(fjoerr.KindGeneral, "unexpected response from %s %s: HTTP %d", req.Method, SanitizeURL(req.URL), resp.StatusCode)
	}
}

// DeleteRepoSecret removes the named Actions secret from a repository.
func (c *Client) DeleteRepoSecret(ctx context.Context, owner, repo, name string) error {
	return c.JSON(ctx, epDeleteRepoSecret.Method, epDeleteRepoSecret.Expand(owner, repo, name), nil, nil)
}

// ListRepoVariables returns a repository's Actions variables, up to limit
// (0 means all).
func (c *Client) ListRepoVariables(ctx context.Context, owner, repo string, limit int) ([]ActionVariable, error) {
	return List[ActionVariable](ctx, c, epListRepoVariables.Expand(owner, repo), nil, limit)
}

// GetRepoVariable returns the named repository Actions variable.
func (c *Client) GetRepoVariable(ctx context.Context, owner, repo, name string) (*ActionVariable, error) {
	var v ActionVariable
	err := c.JSON(ctx, epGetRepoVariable.Method, epGetRepoVariable.Expand(owner, repo, name), nil, &v)
	return &v, err
}

// CreateRepoVariable creates the named repository Actions variable.
func (c *Client) CreateRepoVariable(ctx context.Context, owner, repo, name, value string) error {
	return c.JSON(ctx, epCreateRepoVariable.Method, epCreateRepoVariable.Expand(owner, repo, name), repoVariableBody{Value: value}, nil)
}

// UpdateRepoVariable updates the value of the named repository Actions variable.
func (c *Client) UpdateRepoVariable(ctx context.Context, owner, repo, name, value string) error {
	return c.JSON(ctx, epUpdateRepoVariable.Method, epUpdateRepoVariable.Expand(owner, repo, name), repoVariableBody{Value: value}, nil)
}

// DeleteRepoVariable removes the named Actions variable from a repository.
func (c *Client) DeleteRepoVariable(ctx context.Context, owner, repo, name string) error {
	return c.JSON(ctx, epDeleteRepoVariable.Method, epDeleteRepoVariable.Expand(owner, repo, name), nil, nil)
}
