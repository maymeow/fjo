package api

import (
	"context"
	"net/http"
	"time"
)

var (
	epListMyOrgs     = endpoint(http.MethodGet, "/user/orgs")
	epListUserOrgs   = endpoint(http.MethodGet, "/users/{username}/orgs")
	epCreateOrg      = endpoint(http.MethodPost, "/orgs")
	epGetOrg         = endpoint(http.MethodGet, "/orgs/{org}")
	epEditOrg        = endpoint(http.MethodPatch, "/orgs/{org}")
	epDeleteOrg      = endpoint(http.MethodDelete, "/orgs/{org}")
	epListOrgMembers = endpoint(http.MethodGet, "/orgs/{org}/members")
	epOrgPermissions = endpoint(http.MethodGet, "/users/{username}/orgs/{org}/permissions")
)

// Org is the subset of Forgejo's Organization model fjo uses. Created is nil
// on Forgejo 15, whose Organization has no created field.
type Org struct {
	ID                        int64      `json:"id"`
	Username                  string     `json:"username"`
	FullName                  string     `json:"full_name"`
	Description               string     `json:"description"`
	Email                     string     `json:"email"`
	Website                   string     `json:"website"`
	Location                  string     `json:"location"`
	Visibility                string     `json:"visibility"`
	AvatarURL                 string     `json:"avatar_url"`
	RepoAdminChangeTeamAccess bool       `json:"repo_admin_change_team_access"`
	Created                   *time.Time `json:"created"`
}

// CreateOrgOptions holds the request payload for CreateOrg.
type CreateOrgOptions struct {
	Username                  string `json:"username"`
	FullName                  string `json:"full_name,omitempty"`
	Description               string `json:"description,omitempty"`
	Website                   string `json:"website,omitempty"`
	Location                  string `json:"location,omitempty"`
	Email                     string `json:"email,omitempty"`
	Visibility                string `json:"visibility,omitempty"`
	RepoAdminChangeTeamAccess bool   `json:"repo_admin_change_team_access,omitempty"`
}

// EditOrgOptions holds the partial update payload for EditOrg. Only fields
// set to a non-nil pointer are sent.
type EditOrgOptions struct {
	FullName                  *string `json:"full_name,omitempty"`
	Description               *string `json:"description,omitempty"`
	Website                   *string `json:"website,omitempty"`
	Location                  *string `json:"location,omitempty"`
	Email                     *string `json:"email,omitempty"`
	Visibility                *string `json:"visibility,omitempty"`
	RepoAdminChangeTeamAccess *bool   `json:"repo_admin_change_team_access,omitempty"`
}

// ListOrgs returns the organizations of username, or of the authenticated
// user when username is empty, up to limit (0 means all).
func (c *Client) ListOrgs(ctx context.Context, username string, limit int) ([]Org, error) {
	if username == "" {
		return List[Org](ctx, c, epListMyOrgs.Expand(), nil, limit)
	}
	return List[Org](ctx, c, epListUserOrgs.Expand(username), nil, limit)
}

// GetOrg fetches a single organization by name.
func (c *Client) GetOrg(ctx context.Context, org string) (*Org, error) {
	var v Org
	err := c.JSON(ctx, epGetOrg.Method, epGetOrg.Expand(org), nil, &v)
	return &v, err
}

// CreateOrg creates a new organization.
func (c *Client) CreateOrg(ctx context.Context, opt CreateOrgOptions) (*Org, error) {
	var v Org
	err := c.JSON(ctx, epCreateOrg.Method, epCreateOrg.Expand(), opt, &v)
	return &v, err
}

// EditOrg updates an existing organization. Only non-nil fields of opt are
// sent, so a value read back with GetOrg is never written back unchanged.
func (c *Client) EditOrg(ctx context.Context, org string, opt EditOrgOptions) (*Org, error) {
	var v Org
	err := c.JSON(ctx, epEditOrg.Method, epEditOrg.Expand(org), opt, &v)
	return &v, err
}

// DeleteOrg permanently removes an organization.
func (c *Client) DeleteOrg(ctx context.Context, org string) error {
	return c.JSON(ctx, epDeleteOrg.Method, epDeleteOrg.Expand(org), nil, nil)
}

// ListOrgMembers returns the members of an organization, up to limit (0 means
// all).
func (c *Client) ListOrgMembers(ctx context.Context, org string, limit int) ([]User, error) {
	return List[User](ctx, c, epListOrgMembers.Expand(org), nil, limit)
}

// OrgPermissions is what one user may do in an organization.
type OrgPermissions struct {
	IsOwner bool `json:"is_owner"`
}

// GetOrgPermissions returns the permissions of username in org.
func (c *Client) GetOrgPermissions(ctx context.Context, username, org string) (*OrgPermissions, error) {
	var v OrgPermissions
	err := c.JSON(ctx, epOrgPermissions.Method, epOrgPermissions.Expand(username, org), nil, &v)
	return &v, err
}
