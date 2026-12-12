package api

import (
	"context"
	"net/http"
)

var (
	epListCollaborators       = endpoint(http.MethodGet, "/repos/{owner}/{repo}/collaborators")
	epGetCollaborator         = endpoint(http.MethodGet, "/repos/{owner}/{repo}/collaborators/{collaborator}")
	epAddCollaborator         = endpoint(http.MethodPut, "/repos/{owner}/{repo}/collaborators/{collaborator}")
	epRemoveCollaborator      = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/collaborators/{collaborator}")
	epCollaboratorPermissions = endpoint(http.MethodGet, "/repos/{owner}/{repo}/collaborators/{collaborator}/permission")
)

// CollaboratorPermission is the effective access of one user to a repository.
type CollaboratorPermission struct {
	Permission string `json:"permission"`
	RoleName   string `json:"role_name"`
	User       User   `json:"user"`
}

// ListCollaborators returns the collaborators of a repository, up to limit (0
// means all).
func (c *Client) ListCollaborators(ctx context.Context, owner, repo string, limit int) ([]User, error) {
	return List[User](ctx, c, epListCollaborators.Expand(owner, repo), nil, limit)
}

// IsCollaborator reports whether user is a collaborator of the repository.
func (c *Client) IsCollaborator(ctx context.Context, owner, repo, user string) (bool, error) {
	return c.exists(ctx, epGetCollaborator.Method, epGetCollaborator.Expand(owner, repo, user))
}

// AddCollaborator adds user with permission ("read", "write" or "admin"), or
// changes the permission of an existing collaborator.
func (c *Client) AddCollaborator(ctx context.Context, owner, repo, user, permission string) error {
	body := struct {
		Permission string `json:"permission"`
	}{permission}
	return c.JSON(ctx, epAddCollaborator.Method, epAddCollaborator.Expand(owner, repo, user), body, nil)
}

// RemoveCollaborator removes user from the repository. The server answers 204
// even when user was not a collaborator.
func (c *Client) RemoveCollaborator(ctx context.Context, owner, repo, user string) error {
	return c.JSON(ctx, epRemoveCollaborator.Method, epRemoveCollaborator.Expand(owner, repo, user), nil, nil)
}

// GetCollaboratorPermission returns the effective permission of user.
func (c *Client) GetCollaboratorPermission(ctx context.Context, owner, repo, user string) (*CollaboratorPermission, error) {
	var v CollaboratorPermission
	err := c.JSON(ctx, epCollaboratorPermissions.Method, epCollaboratorPermissions.Expand(owner, repo, user), nil, &v)
	return &v, err
}
