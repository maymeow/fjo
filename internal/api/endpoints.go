package api

import (
	"net/url"
	"strings"
)

// Endpoint is one Forgejo REST operation as named in the swagger spec
// ("GET", "/repos/{owner}/{repo}"). Every endpoint the client calls must be
// declared through endpoint() so a test can verify it against the pinned
// specs in test/fixtures/swagger (IMPLEMENTATION §9.1, BACKLOG B-8).
type Endpoint struct {
	Method string
	Path   string
	// Since is the first Forgejo major version that has the endpoint; 0 means
	// every pinned version.
	Since int
}

var registry []Endpoint

func endpoint(method, path string) Endpoint { return endpointSince(0, method, path) }

func endpointSince(major int, method, path string) Endpoint {
	e := Endpoint{Method: method, Path: path, Since: major}
	registry = append(registry, e)
	return e
}

// ExistsIn reports whether a Forgejo server of the given major version has
// the endpoint.
func (e Endpoint) ExistsIn(major int) bool { return major >= e.Since }

// Endpoints returns all endpoints the client uses.
func Endpoints() []Endpoint { return append([]Endpoint(nil), registry...) }

// Expand fills the {placeholders} of the path in order with path-escaped
// args and returns a path relative to the API root (no leading slash).
func (e Endpoint) Expand(args ...string) string {
	var b strings.Builder
	rest := e.Path
	for _, a := range args {
		i := strings.IndexByte(rest, '{')
		j := strings.IndexByte(rest, '}')
		if i < 0 || j < i {
			panic("api: too many arguments for endpoint " + e.Path)
		}
		b.WriteString(rest[:i])
		b.WriteString(url.PathEscape(a))
		rest = rest[j+1:]
	}
	if strings.IndexByte(rest, '{') >= 0 {
		panic("api: missing arguments for endpoint " + e.Path)
	}
	b.WriteString(rest)
	return strings.TrimPrefix(b.String(), "/")
}

// Endpoints used by the client.
var (
	epCurrentUser   = endpoint("GET", "/user")
	epServerVersion = endpoint("GET", "/version")
)

var (
	epListIssues         = endpoint("GET", "/repos/{owner}/{repo}/issues")
	epCreateIssue        = endpoint("POST", "/repos/{owner}/{repo}/issues")
	epGetIssue           = endpoint("GET", "/repos/{owner}/{repo}/issues/{index}")
	epEditIssue          = endpoint("PATCH", "/repos/{owner}/{repo}/issues/{index}")
	epDeleteIssue        = endpoint("DELETE", "/repos/{owner}/{repo}/issues/{index}")
	epListIssueComments  = endpoint("GET", "/repos/{owner}/{repo}/issues/{index}/comments")
	epCreateIssueComment = endpoint("POST", "/repos/{owner}/{repo}/issues/{index}/comments")
	epListLabels         = endpoint("GET", "/repos/{owner}/{repo}/labels")
	epListMilestones     = endpoint("GET", "/repos/{owner}/{repo}/milestones")
	epAddIssueLabels     = endpoint("POST", "/repos/{owner}/{repo}/issues/{index}/labels")
	epRemoveIssueLabel   = endpoint("DELETE", "/repos/{owner}/{repo}/issues/{index}/labels/{identifier}")
	epPinIssue           = endpoint("POST", "/repos/{owner}/{repo}/issues/{index}/pin")
	epUnpinIssue         = endpoint("DELETE", "/repos/{owner}/{repo}/issues/{index}/pin")
)

var (
	epListPulls      = endpoint("GET", "/repos/{owner}/{repo}/pulls")
	epGetPull        = endpoint("GET", "/repos/{owner}/{repo}/pulls/{index}")
	epPullDiff       = endpoint("GET", "/repos/{owner}/{repo}/pulls/{index}.{diffType}")
	epPullFiles      = endpoint("GET", "/repos/{owner}/{repo}/pulls/{index}/files")
	epCommitStatuses = endpoint("GET", "/repos/{owner}/{repo}/statuses/{sha}")
)

var (
	epListReleases  = endpoint("GET", "/repos/{owner}/{repo}/releases")
	epLatestRelease = endpoint("GET", "/repos/{owner}/{repo}/releases/latest")
	epReleaseByTag  = endpoint("GET", "/repos/{owner}/{repo}/releases/tags/{tag}")
)

var (
	epCreateRelease = endpoint("POST", "/repos/{owner}/{repo}/releases")
	epEditRelease   = endpoint("PATCH", "/repos/{owner}/{repo}/releases/{id}")
	epDeleteRelease = endpoint("DELETE", "/repos/{owner}/{repo}/releases/{id}")
	epGetTag        = endpoint("GET", "/repos/{owner}/{repo}/tags/{tag}")
	epDeleteTag     = endpoint("DELETE", "/repos/{owner}/{repo}/tags/{tag}")
)

var (
	epAttachmentSettings = endpoint("GET", "/settings/attachment")
	epUploadReleaseAsset = endpoint("POST", "/repos/{owner}/{repo}/releases/{id}/assets")
	epEditReleaseAsset   = endpoint("PATCH", "/repos/{owner}/{repo}/releases/{id}/assets/{attachment_id}")
	epDeleteReleaseAsset = endpoint("DELETE", "/repos/{owner}/{repo}/releases/{id}/assets/{attachment_id}")
)

const actionsRepoPath = "/repos/{owner}/{repo}/actions"

var (
	epListRuns    = endpoint("GET", actionsRepoPath+"/runs")
	epGetRun      = endpoint("GET", actionsRepoPath+"/runs/{run_id}")
	epDispatchRun = endpoint("POST", actionsRepoPath+"/workflows/{workflowfilename}/dispatches")
)

var (
	epListRunJobs     = endpointSince(17, "GET", actionsRepoPath+"/runs/{run_id}/jobs")
	epGetJob          = endpointSince(17, "GET", actionsRepoPath+"/jobs/{job_id}")
	epJobLogs         = endpointSince(17, "GET", actionsRepoPath+"/jobs/{job_id}/logs")
	epRunLogs         = endpointSince(17, "GET", actionsRepoPath+"/runs/{run_id}/logs")
	epRerunRun        = endpointSince(17, "POST", actionsRepoPath+"/runs/{run_id}/rerun")
	epRerunJob        = endpointSince(17, "POST", actionsRepoPath+"/jobs/{job_id}/rerun")
	epCancelRun       = endpointSince(17, "POST", actionsRepoPath+"/runs/{run_id}/cancel")
	epDeleteRun       = endpointSince(17, "DELETE", actionsRepoPath+"/runs/{run_id}")
	epListRunArtifact = endpointSince(17, "GET", actionsRepoPath+"/runs/{run_id}/artifacts")
	epListArtifacts   = endpointSince(17, "GET", actionsRepoPath+"/artifacts")
	epGetArtifact     = endpointSince(17, "GET", actionsRepoPath+"/artifacts/{artifact_id}")
	epArtifactZip     = endpointSince(17, "GET", actionsRepoPath+"/artifacts/{artifact_id}/zip")
)
