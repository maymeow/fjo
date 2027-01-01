package api

import (
	"net/http"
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
	epCurrentUser   = endpoint(http.MethodGet, "/user")
	epServerVersion = endpoint(http.MethodGet, "/version")
)

var (
	epListIssues         = endpoint(http.MethodGet, "/repos/{owner}/{repo}/issues")
	epCreateIssue        = endpoint(http.MethodPost, "/repos/{owner}/{repo}/issues")
	epGetIssue           = endpoint(http.MethodGet, "/repos/{owner}/{repo}/issues/{index}")
	epEditIssue          = endpoint(http.MethodPatch, "/repos/{owner}/{repo}/issues/{index}")
	epDeleteIssue        = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/issues/{index}")
	epListIssueComments  = endpoint(http.MethodGet, "/repos/{owner}/{repo}/issues/{index}/comments")
	epCreateIssueComment = endpoint(http.MethodPost, "/repos/{owner}/{repo}/issues/{index}/comments")
	epListLabels         = endpoint(http.MethodGet, "/repos/{owner}/{repo}/labels")
	epListMilestones     = endpoint(http.MethodGet, "/repos/{owner}/{repo}/milestones")
	epAddIssueLabels     = endpoint(http.MethodPost, "/repos/{owner}/{repo}/issues/{index}/labels")
	epRemoveIssueLabel   = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/issues/{index}/labels/{identifier}")
	epPinIssue           = endpoint(http.MethodPost, "/repos/{owner}/{repo}/issues/{index}/pin")
	epUnpinIssue         = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/issues/{index}/pin")
)

var (
	epListPulls      = endpoint(http.MethodGet, "/repos/{owner}/{repo}/pulls")
	epGetPull        = endpoint(http.MethodGet, "/repos/{owner}/{repo}/pulls/{index}")
	epPullDiff       = endpoint(http.MethodGet, "/repos/{owner}/{repo}/pulls/{index}.{diffType}")
	epPullFiles      = endpoint(http.MethodGet, "/repos/{owner}/{repo}/pulls/{index}/files")
	epCommitStatuses = endpoint(http.MethodGet, "/repos/{owner}/{repo}/statuses/{sha}")
)

var (
	epListReleases  = endpoint(http.MethodGet, "/repos/{owner}/{repo}/releases")
	epLatestRelease = endpoint(http.MethodGet, "/repos/{owner}/{repo}/releases/latest")
	epReleaseByTag  = endpoint(http.MethodGet, "/repos/{owner}/{repo}/releases/tags/{tag}")
)

var (
	epCreateRelease = endpoint(http.MethodPost, "/repos/{owner}/{repo}/releases")
	epEditRelease   = endpoint(http.MethodPatch, "/repos/{owner}/{repo}/releases/{id}")
	epDeleteRelease = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/releases/{id}")
	epGetTag        = endpoint(http.MethodGet, "/repos/{owner}/{repo}/tags/{tag}")
	epDeleteTag     = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/tags/{tag}")
)

var (
	epAttachmentSettings = endpoint(http.MethodGet, "/settings/attachment")
	epUploadReleaseAsset = endpoint(http.MethodPost, "/repos/{owner}/{repo}/releases/{id}/assets")
	epEditReleaseAsset   = endpoint(http.MethodPatch, "/repos/{owner}/{repo}/releases/{id}/assets/{attachment_id}")
	epDeleteReleaseAsset = endpoint(http.MethodDelete, "/repos/{owner}/{repo}/releases/{id}/assets/{attachment_id}")
)

const actionsRepoPath = "/repos/{owner}/{repo}/actions"

var (
	epListRuns    = endpoint(http.MethodGet, actionsRepoPath+"/runs")
	epGetRun      = endpoint(http.MethodGet, actionsRepoPath+"/runs/{run_id}")
	epDispatchRun = endpoint(http.MethodPost, actionsRepoPath+"/workflows/{workflowfilename}/dispatches")
)

var (
	epListRepoSecrets  = endpoint(http.MethodGet, actionsRepoPath+"/secrets")
	epSetRepoSecret    = endpoint(http.MethodPut, actionsRepoPath+"/secrets/{secretname}")
	epDeleteRepoSecret = endpoint(http.MethodDelete, actionsRepoPath+"/secrets/{secretname}")
)

var (
	epListRepoVariables  = endpoint(http.MethodGet, actionsRepoPath+"/variables")
	epGetRepoVariable    = endpoint(http.MethodGet, actionsRepoPath+"/variables/{variablename}")
	epCreateRepoVariable = endpoint(http.MethodPost, actionsRepoPath+"/variables/{variablename}")
	epUpdateRepoVariable = endpoint(http.MethodPut, actionsRepoPath+"/variables/{variablename}")
	epDeleteRepoVariable = endpoint(http.MethodDelete, actionsRepoPath+"/variables/{variablename}")
)

var (
	epListRunJobs     = endpointSince(17, http.MethodGet, actionsRepoPath+"/runs/{run_id}/jobs")
	epGetJob          = endpointSince(17, http.MethodGet, actionsRepoPath+"/jobs/{job_id}")
	epJobLogs         = endpointSince(17, http.MethodGet, actionsRepoPath+"/jobs/{job_id}/logs")
	epRunLogs         = endpointSince(17, http.MethodGet, actionsRepoPath+"/runs/{run_id}/logs")
	epRerunRun        = endpointSince(17, http.MethodPost, actionsRepoPath+"/runs/{run_id}/rerun")
	epRerunJob        = endpointSince(17, http.MethodPost, actionsRepoPath+"/jobs/{job_id}/rerun")
	epCancelRun       = endpointSince(17, http.MethodPost, actionsRepoPath+"/runs/{run_id}/cancel")
	epDeleteRun       = endpointSince(17, http.MethodDelete, actionsRepoPath+"/runs/{run_id}")
	epListRunArtifact = endpointSince(17, http.MethodGet, actionsRepoPath+"/runs/{run_id}/artifacts")
	epListArtifacts   = endpointSince(17, http.MethodGet, actionsRepoPath+"/artifacts")
	epGetArtifact     = endpointSince(17, http.MethodGet, actionsRepoPath+"/artifacts/{artifact_id}")
	epArtifactZip     = endpointSince(17, http.MethodGet, actionsRepoPath+"/artifacts/{artifact_id}/zip")
)

const hooksRepoPath = "/repos/{owner}/{repo}/hooks"

var (
	epListRepoHooks  = endpoint(http.MethodGet, hooksRepoPath)
	epCreateRepoHook = endpoint(http.MethodPost, hooksRepoPath)
	epGetRepoHook    = endpoint(http.MethodGet, hooksRepoPath+"/{id}")
	epEditRepoHook   = endpoint(http.MethodPatch, hooksRepoPath+"/{id}")
	epDeleteRepoHook = endpoint(http.MethodDelete, hooksRepoPath+"/{id}")
	epTestRepoHook   = endpoint(http.MethodPost, hooksRepoPath+"/{id}/tests")
)
