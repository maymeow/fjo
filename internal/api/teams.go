package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/maymeow/fjo/internal/fjoerr"
)

var (
	epListOrgTeams     = endpoint(http.MethodGet, "/orgs/{org}/teams")
	epCreateTeam       = endpoint(http.MethodPost, "/orgs/{org}/teams")
	epEditTeam         = endpoint(http.MethodPatch, "/teams/{id}")
	epDeleteTeam       = endpoint(http.MethodDelete, "/teams/{id}")
	epListTeamMembers  = endpoint(http.MethodGet, "/teams/{id}/members")
	epGetTeamMember    = endpoint(http.MethodGet, "/teams/{id}/members/{username}")
	epAddTeamMember    = endpoint(http.MethodPut, "/teams/{id}/members/{username}")
	epRemoveTeamMember = endpoint(http.MethodDelete, "/teams/{id}/members/{username}")
	epListTeamRepos    = endpoint(http.MethodGet, "/teams/{id}/repos")
	epGetTeamRepo      = endpoint(http.MethodGet, "/teams/{id}/repos/{org}/{repo}")
	epAddTeamRepo      = endpoint(http.MethodPut, "/teams/{id}/repos/{org}/{repo}")
	epRemoveTeamRepo   = endpoint(http.MethodDelete, "/teams/{id}/repos/{org}/{repo}")
)

// Team is the subset of Forgejo's Team model fjo uses.
type Team struct {
	ID                      int64    `json:"id"`
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	Permission              string   `json:"permission"`
	IncludesAllRepositories bool     `json:"includes_all_repositories"`
	CanCreateOrgRepo        bool     `json:"can_create_org_repo"`
	Units                   []string `json:"units"`
}

// CreateTeamOptions holds the request payload for CreateTeam. Forgejo requires
// Units for every permission below "admin".
type CreateTeamOptions struct {
	Name                    string   `json:"name"`
	Description             string   `json:"description,omitempty"`
	Permission              string   `json:"permission"`
	IncludesAllRepositories bool     `json:"includes_all_repositories,omitempty"`
	CanCreateOrgRepo        bool     `json:"can_create_org_repo,omitempty"`
	Units                   []string `json:"units,omitempty"`
}

// EditTeamOptions holds the partial update payload for EditTeam. Forgejo
// requires Name in every request; the other fields are sent only when set.
type EditTeamOptions struct {
	Name                    string   `json:"name"`
	Description             *string  `json:"description,omitempty"`
	Permission              string   `json:"permission,omitempty"`
	IncludesAllRepositories *bool    `json:"includes_all_repositories,omitempty"`
	CanCreateOrgRepo        *bool    `json:"can_create_org_repo,omitempty"`
	Units                   []string `json:"units,omitempty"`
}

// ListOrgTeams returns the teams of an organization, up to limit (0 means all).
func (c *Client) ListOrgTeams(ctx context.Context, org string, limit int) ([]Team, error) {
	return List[Team](ctx, c, epListOrgTeams.Expand(org), nil, limit)
}

// CreateTeam creates a team in an organization.
func (c *Client) CreateTeam(ctx context.Context, org string, opt CreateTeamOptions) (*Team, error) {
	var v Team
	err := c.JSON(ctx, epCreateTeam.Method, epCreateTeam.Expand(org), opt, &v)
	return &v, err
}

// EditTeam updates a team.
func (c *Client) EditTeam(ctx context.Context, id int64, opt EditTeamOptions) (*Team, error) {
	var v Team
	err := c.JSON(ctx, epEditTeam.Method, epEditTeam.Expand(teamID(id)), opt, &v)
	return &v, err
}

// DeleteTeam permanently removes a team.
func (c *Client) DeleteTeam(ctx context.Context, id int64) error {
	return c.JSON(ctx, epDeleteTeam.Method, epDeleteTeam.Expand(teamID(id)), nil, nil)
}

// ListTeamMembers returns the members of a team, up to limit (0 means all).
func (c *Client) ListTeamMembers(ctx context.Context, id int64, limit int) ([]User, error) {
	return List[User](ctx, c, epListTeamMembers.Expand(teamID(id)), nil, limit)
}

// IsTeamMember reports whether user belongs to the team.
func (c *Client) IsTeamMember(ctx context.Context, id int64, user string) (bool, error) {
	return c.exists(ctx, epGetTeamMember.Method, epGetTeamMember.Expand(teamID(id), user))
}

// AddTeamMember adds user to a team.
func (c *Client) AddTeamMember(ctx context.Context, id int64, user string) error {
	return c.JSON(ctx, epAddTeamMember.Method, epAddTeamMember.Expand(teamID(id), user), nil, nil)
}

// RemoveTeamMember removes user from a team.
func (c *Client) RemoveTeamMember(ctx context.Context, id int64, user string) error {
	return c.JSON(ctx, epRemoveTeamMember.Method, epRemoveTeamMember.Expand(teamID(id), user), nil, nil)
}

// ListTeamRepos returns the repositories a team can access, up to limit (0
// means all).
func (c *Client) ListTeamRepos(ctx context.Context, id int64, limit int) ([]Repository, error) {
	return List[Repository](ctx, c, epListTeamRepos.Expand(teamID(id)), nil, limit)
}

// TeamHasRepo reports whether the repository org/repo is assigned to the team.
func (c *Client) TeamHasRepo(ctx context.Context, id int64, org, repo string) (bool, error) {
	return c.exists(ctx, epGetTeamRepo.Method, epGetTeamRepo.Expand(teamID(id), org, repo))
}

// AddTeamRepo assigns the repository org/repo to a team.
func (c *Client) AddTeamRepo(ctx context.Context, id int64, org, repo string) error {
	return c.JSON(ctx, epAddTeamRepo.Method, epAddTeamRepo.Expand(teamID(id), org, repo), nil, nil)
}

// RemoveTeamRepo unassigns the repository org/repo from a team.
func (c *Client) RemoveTeamRepo(ctx context.Context, id int64, org, repo string) error {
	return c.JSON(ctx, epRemoveTeamRepo.Method, epRemoveTeamRepo.Expand(teamID(id), org, repo), nil, nil)
}

func teamID(id int64) string { return strconv.FormatInt(id, 10) }

// exists turns a probe request into a boolean: success is true, 404 is false
// and every other failure is returned as an error.
func (c *Client) exists(ctx context.Context, method, path string) (bool, error) {
	err := c.JSON(ctx, method, path, nil, nil)
	if fjoerr.KindOf(err) == fjoerr.KindNotFound {
		return false, nil
	}
	return err == nil, err
}
