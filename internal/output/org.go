package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// Org is the normalized organization model used by `org ... --json`.
type Org struct {
	DatabaseID                int64      `json:"databaseId"`
	Name                      string     `json:"name"`
	DisplayName               string     `json:"displayName"`
	Description               string     `json:"description"`
	Email                     string     `json:"email"`
	Website                   string     `json:"website"`
	Location                  string     `json:"location"`
	Visibility                string     `json:"visibility"`
	AvatarURL                 string     `json:"avatarUrl"`
	RepoAdminChangeTeamAccess bool       `json:"repoAdminChangeTeamAccess"`
	CreatedAt                 *time.Time `json:"createdAt"`
}

// OrgFields lists the selectable fields for org JSON output.
var OrgFields = []string{
	"avatarUrl", "createdAt", "databaseId", "description", "displayName", "email",
	"location", "name", "repoAdminChangeTeamAccess", "visibility", "website",
}

// NewOrg converts a Forgejo organization into its stable JSON schema.
func NewOrg(o api.Org) Org {
	return Org{
		DatabaseID:                o.ID,
		Name:                      o.Username,
		DisplayName:               o.FullName,
		Description:               o.Description,
		Email:                     o.Email,
		Website:                   o.Website,
		Location:                  o.Location,
		Visibility:                o.Visibility,
		AvatarURL:                 o.AvatarURL,
		RepoAdminChangeTeamAccess: o.RepoAdminChangeTeamAccess,
		CreatedAt:                 o.Created,
	}
}

// OrgMember is one member of an organization in `org members --json`.
type OrgMember struct {
	DatabaseID int64  `json:"databaseId"`
	Login      string `json:"login"`
	FullName   string `json:"fullName"`
	AvatarURL  string `json:"avatarUrl"`
}

// OrgMemberFields lists the selectable fields for `org members --json`.
var OrgMemberFields = []string{"avatarUrl", "databaseId", "fullName", "login"}

// NewOrgMember converts a Forgejo user into the organization member schema.
func NewOrgMember(u api.User) OrgMember {
	return OrgMember{
		DatabaseID: u.ID,
		Login:      u.Login,
		FullName:   u.FullName,
		AvatarURL:  u.AvatarURL,
	}
}
