package api

import (
	"context"
	"io"
	"net/url"
	"strconv"
	"time"
)

// ActionArtifact is one artifact of a workflow run (Forgejo 17 and later).
type ActionArtifact struct {
	ID                 int64     `json:"id"`
	RunID              int64     `json:"run_id"`
	Name               string    `json:"name"`
	SizeInBytes        int64     `json:"size_in_bytes"`
	Expired            bool      `json:"expired"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	ExpiresAt          time.Time `json:"expires_at"`
	ArchiveDownloadURL string    `json:"archive_download_url"`
}

// ListRunArtifacts returns the artifacts of a workflow run, optionally
// narrowed to one name by the server.
func (c *Client) ListRunArtifacts(ctx context.Context, owner, repo string, runID int64, name string, limit int) ([]ActionArtifact, error) {
	query := url.Values{}
	if name != "" {
		query.Set("name", name)
	}
	path := epListRunArtifact.Expand(owner, repo, strconv.FormatInt(runID, 10))
	return List[ActionArtifact](ctx, c, path, query, limit)
}

// ArtifactZip opens the ZIP archive of one artifact. The caller reads it as
// a stream and closes it. The server may redirect to the artifact storage;
// the token is only sent inside the instance (see authTransport).
func (c *Client) ArtifactZip(ctx context.Context, owner, repo string, artifactID int64) (io.ReadCloser, error) {
	return c.openStream(ctx, epArtifactZip.Expand(owner, repo, strconv.FormatInt(artifactID, 10)))
}
