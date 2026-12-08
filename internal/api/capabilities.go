package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const (
	swaggerPath     = "swagger.v1.json"
	swaggerTimeout  = 15 * time.Second
	maxSwaggerBytes = 8 << 20
)

var (
	errSwaggerTooLarge = errors.New("swagger.v1.json exceeds the 8 MiB limit")
	errSwaggerInvalid  = errors.New("swagger.v1.json is not a Swagger document with paths")

	versionPattern = regexp.MustCompile(`^v?(\d+)\.\d+`)

	// verifiedMajors are the Forgejo majors whose pinned swagger specs in
	// test/fixtures/swagger contain every endpoint behind a capability.
	verifiedMajors = map[int]bool{15: true, 17: true}
)

// Support is a tri-state answer. Unknown means the client has no evidence
// either way and the caller must probe the real request.
type Support uint8

// Support values.
const (
	SupportUnknown Support = iota
	SupportYes
	SupportNo
)

// String returns "yes", "no" or "unknown".
func (s Support) String() string {
	switch s {
	case SupportYes:
		return "yes"
	case SupportNo:
		return "no"
	}
	return "unknown"
}

// CapabilitySource says where the answers of a Capabilities value come from.
type CapabilitySource string

// Capability sources.
const (
	// SourceSwagger means the server version was not in the verified table and
	// the instance's own /swagger.v1.json was read.
	SourceSwagger CapabilitySource = "swagger"
	// SourceVersionTable means the server version is one fjo has verified
	// against a pinned spec.
	SourceVersionTable CapabilitySource = "version-table"
	// SourceNone means neither source gave an answer; all fields are Unknown.
	SourceNone CapabilitySource = "none"
)

// Capabilities describes which optional API areas an instance offers
// (IMPLEMENTATION §9.5). The Actions groups follow the B-10 spike
// (IMPLEMENTATION §5.7): runs and dispatch exist on Forgejo 15 and 17, the
// rest only on 17.
type Capabilities struct {
	Version           string
	Source            CapabilitySource
	PullRequestReview Support
	ReleaseAssets     Support
	ActionsRuns       Support
	ActionsDispatch   Support
	ActionsJobs       Support
	ActionsLogs       Support
	ActionsRerun      Support
	ActionsCancel     Support
	ActionsArtifacts  Support
	ActionsDelete     Support
}

var capabilityEndpoints = []struct {
	set       func(*Capabilities, Support)
	endpoints []Endpoint
}{
	{func(c *Capabilities, s Support) { c.PullRequestReview = s }, []Endpoint{epListPullReviews, epCreatePullReview}},
	{func(c *Capabilities, s Support) { c.ReleaseAssets = s }, []Endpoint{epUploadReleaseAsset, epEditReleaseAsset, epDeleteReleaseAsset}},
	{func(c *Capabilities, s Support) { c.ActionsRuns = s }, []Endpoint{epListRuns, epGetRun}},
	{func(c *Capabilities, s Support) { c.ActionsDispatch = s }, []Endpoint{epDispatchRun}},
	{func(c *Capabilities, s Support) { c.ActionsJobs = s }, []Endpoint{epListRunJobs, epGetJob}},
	{func(c *Capabilities, s Support) { c.ActionsLogs = s }, []Endpoint{epJobLogs, epRunLogs}},
	{func(c *Capabilities, s Support) { c.ActionsRerun = s }, []Endpoint{epRerunRun, epRerunJob}},
	{func(c *Capabilities, s Support) { c.ActionsCancel = s }, []Endpoint{epCancelRun}},
	{func(c *Capabilities, s Support) { c.ActionsArtifacts = s }, []Endpoint{epListRunArtifact, epListArtifacts, epGetArtifact, epArtifactZip}},
	{func(c *Capabilities, s Support) { c.ActionsDelete = s }, []Endpoint{epDeleteRun}},
}

// Capabilities reports what the instance supports. It asks GET /version and
// uses the table of verified Forgejo majors first for release versions
// (BACKLOG B-63). For pre-release builds or any other version it reads the
// instance's own /swagger.v1.json; if the spec cannot be used every field is
// Unknown, never No. There is no cache (BACKLOG B-9). Only a failing
// GET /version or a cancelled context returns an error.
func (c *Client) Capabilities(ctx context.Context) (Capabilities, error) {
	version, err := c.ServerVersion(ctx)
	if err != nil {
		return Capabilities{}, err
	}
	return c.detectCapabilities(ctx, version)
}

// CapabilitiesFromSwagger reads the instance's /swagger.v1.json directly,
// bypassing the verified version table. If the spec cannot be used every field
// is Unknown, never No.
func (c *Client) CapabilitiesFromSwagger(ctx context.Context) (Capabilities, error) {
	version, err := c.ServerVersion(ctx)
	if err != nil {
		return Capabilities{}, err
	}
	return c.capabilitiesFromSwagger(ctx, version)
}

func (c *Client) detectCapabilities(ctx context.Context, version string) (Capabilities, error) {
	if caps := capabilitiesFromVersion(version); caps.Source == SourceVersionTable {
		return caps, nil
	}
	return c.capabilitiesFromSwagger(ctx, version)
}

func (c *Client) capabilitiesFromSwagger(ctx context.Context, version string) (Capabilities, error) {
	paths, err := c.fetchSwaggerPaths(ctx)
	switch {
	case err == nil:
		return capabilitiesFromPaths(version, paths), nil
	case ctx.Err() != nil:
		return Capabilities{}, ctx.Err()
	}
	c.log.Debug("swagger spec unavailable, capabilities unknown", "version", version, "err", err.Error())
	return Capabilities{Version: version, Source: SourceNone}, nil
}

func capabilitiesFromPaths(version string, paths map[string]map[string]json.RawMessage) Capabilities {
	caps := Capabilities{Version: version, Source: SourceSwagger}
	for _, group := range capabilityEndpoints {
		group.set(&caps, supportFromPaths(paths, group.endpoints))
	}
	return caps
}

func supportFromPaths(paths map[string]map[string]json.RawMessage, endpoints []Endpoint) Support {
	for _, e := range endpoints {
		if _, ok := paths[e.Path][strings.ToLower(e.Method)]; !ok {
			return SupportNo
		}
	}
	return SupportYes
}

func capabilitiesFromVersion(version string) Capabilities {
	if isPrerelease(version) {
		return Capabilities{Version: version, Source: SourceNone}
	}
	major, ok := majorVersion(version)
	if !ok || !verifiedMajors[major] {
		return Capabilities{Version: version, Source: SourceNone}
	}
	caps := Capabilities{Version: version, Source: SourceVersionTable}
	for _, group := range capabilityEndpoints {
		group.set(&caps, supportFromMajor(major, group.endpoints))
	}
	return caps
}

func isPrerelease(version string) bool {
	core, _, _ := strings.Cut(version, "+")
	return strings.Contains(core, "-")
}

func supportFromMajor(major int, endpoints []Endpoint) Support {
	for _, e := range endpoints {
		if !e.ExistsIn(major) {
			return SupportNo
		}
	}
	return SupportYes
}

func majorVersion(version string) (int, bool) {
	m := versionPattern.FindStringSubmatch(version)
	if m == nil {
		return 0, false
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return major, true
}

// fetchSwaggerPaths downloads the instance's swagger spec without any
// Authorization header (the document is public and must not receive the
// token), within swaggerTimeout and at most maxSwaggerBytes, and returns its
// paths.
func (c *Client) fetchSwaggerPaths(ctx context.Context) (paths map[string]map[string]json.RawMessage, err error) {
	ctx, cancel := context.WithTimeout(withoutAuth(ctx), swaggerTimeout)
	defer cancel()
	req, err := c.NewRequest(ctx, http.MethodGet, c.scope.String()+swaggerPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	defer func() { err = fjoerr.JoinCleanup(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned HTTP %d", swaggerPath, resp.StatusCode)
	}
	if resp.ContentLength > maxSwaggerBytes {
		return nil, errSwaggerTooLarge
	}
	return decodeSwaggerPaths(resp.Body)
}

func decodeSwaggerPaths(r io.Reader) (map[string]map[string]json.RawMessage, error) {
	limited := &io.LimitedReader{R: r, N: maxSwaggerBytes + 1}
	var doc struct {
		Swagger string                                `json:"swagger"`
		OpenAPI string                                `json:"openapi"`
		Paths   map[string]map[string]json.RawMessage `json:"paths"`
	}
	err := json.NewDecoder(limited).Decode(&doc)
	switch {
	case limited.N <= 0:
		return nil, errSwaggerTooLarge
	case err != nil:
		return nil, errors.Join(errSwaggerInvalid, err)
	case (doc.Swagger == "" && doc.OpenAPI == "") || len(doc.Paths) == 0:
		return nil, errSwaggerInvalid
	}
	return doc.Paths, nil
}
