package output

import (
	"time"

	"github.com/maymeow/fjo/internal/api"
)

// Artifact is the normalized schema of a workflow run artifact for
// run artifacts JSON output. Field names follow gh where the data matches.
type Artifact struct {
	DatabaseID  int64      `json:"databaseId"`
	RunID       int64      `json:"runId"`
	Name        string     `json:"name"`
	SizeInBytes int64      `json:"sizeInBytes"`
	Expired     bool       `json:"expired"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	ArchiveURL  string     `json:"archiveUrl"`
}

// ArtifactFields lists the selectable fields for artifact JSON output.
var ArtifactFields = []string{
	"archiveUrl", "createdAt", "databaseId", "expired", "expiresAt", "name", "runId", "sizeInBytes", "updatedAt",
}

// NewArtifact converts a Forgejo artifact into its stable JSON schema.
func NewArtifact(a api.ActionArtifact) Artifact {
	return Artifact{
		DatabaseID: a.ID, RunID: a.RunID, Name: a.Name, SizeInBytes: a.SizeInBytes, Expired: a.Expired,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, ExpiresAt: setTime(a.ExpiresAt), ArchiveURL: a.ArchiveDownloadURL,
	}
}

// NewArtifacts converts every artifact of a run.
func NewArtifacts(artifacts []api.ActionArtifact) []Artifact {
	out := make([]Artifact, 0, len(artifacts))
	for _, a := range artifacts {
		out = append(out, NewArtifact(a))
	}
	return out
}
