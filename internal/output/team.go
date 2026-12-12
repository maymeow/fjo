package output

import "github.com/maymeow/fjo/internal/api"

// Team is the normalized team model used by `org teams ... --json`.
type Team struct {
	DatabaseID              int64    `json:"databaseId"`
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	Permission              string   `json:"permission"`
	IncludesAllRepositories bool     `json:"includesAllRepositories"`
	CanCreateOrgRepo        bool     `json:"canCreateOrgRepo"`
	Units                   []string `json:"units"`
}

// TeamFields lists the selectable fields for `org teams list|view --json`.
var TeamFields = []string{
	"canCreateOrgRepo", "databaseId", "description", "includesAllRepositories",
	"name", "permission", "units",
}

// NewTeam converts a Forgejo team into its stable JSON schema.
func NewTeam(t api.Team) Team {
	units := t.Units
	if units == nil {
		units = []string{}
	}
	return Team{
		DatabaseID:              t.ID,
		Name:                    t.Name,
		Description:             t.Description,
		Permission:              t.Permission,
		IncludesAllRepositories: t.IncludesAllRepositories,
		CanCreateOrgRepo:        t.CanCreateOrgRepo,
		Units:                   units,
	}
}

// CollaboratorPermission is the JSON schema of
// `repo collaborator permission --json`.
type CollaboratorPermission struct {
	Login      string `json:"login"`
	Permission string `json:"permission"`
	RoleName   string `json:"roleName"`
}

// CollaboratorPermissionFields lists the selectable fields for
// `repo collaborator permission --json`.
var CollaboratorPermissionFields = []string{"login", "permission", "roleName"}

// NewCollaboratorPermission converts a Forgejo permission response.
func NewCollaboratorPermission(p api.CollaboratorPermission) CollaboratorPermission {
	return CollaboratorPermission{Login: p.User.Login, Permission: p.Permission, RoleName: p.RoleName}
}
