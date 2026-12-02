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
	"sync"
	"time"

	"github.com/maymeow/fjo/internal/fjoerr"
)

const (
	// CapabilityTTL is how long detected capabilities stay cached.
	CapabilityTTL = 24 * time.Hour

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
	// SourceSwagger means the instance's own /swagger.v1.json was read.
	SourceSwagger CapabilitySource = "swagger"
	// SourceVersionTable means the swagger spec was unavailable and the
	// server version is one fjo has verified against a pinned spec.
	SourceVersionTable CapabilitySource = "version-table"
	// SourceNone means neither source gave an answer; all fields are Unknown.
	SourceNone CapabilitySource = "none"
)

// Capabilities describes which optional API areas an instance offers
// (IMPLEMENTATION §9.5). Forgejo Actions capabilities are added with B-10.
type Capabilities struct {
	Version           string
	Source            CapabilitySource
	PullRequestReview Support
	ReleaseAssets     Support
}

var capabilityEndpoints = []struct {
	set       func(*Capabilities, Support)
	endpoints []Endpoint
}{
	{func(c *Capabilities, s Support) { c.PullRequestReview = s }, []Endpoint{epListPullReviews, epCreatePullReview}},
	{func(c *Capabilities, s Support) { c.ReleaseAssets = s }, []Endpoint{epUploadReleaseAsset, epEditReleaseAsset, epDeleteReleaseAsset}},
}

type capabilityKey struct {
	instance string
	version  string
}

type capabilityEntry struct {
	caps    Capabilities
	expires time.Time
}

// CapabilityCache keeps detected capabilities in memory per instance and
// server version, so an upgraded server is detected again at once.
type CapabilityCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	entries map[capabilityKey]capabilityEntry
}

// NewCapabilityCache returns an empty cache with the default TTL.
func NewCapabilityCache() *CapabilityCache {
	return &CapabilityCache{ttl: CapabilityTTL, now: time.Now, entries: map[capabilityKey]capabilityEntry{}}
}

// sharedCapabilityCache lets clients created one after another in the same
// process reuse detection results.
var sharedCapabilityCache = NewCapabilityCache()

func (cc *CapabilityCache) get(key capabilityKey) (Capabilities, bool) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	e, ok := cc.entries[key]
	if !ok || !cc.now().Before(e.expires) {
		delete(cc.entries, key)
		return Capabilities{}, false
	}
	return e.caps, true
}

func (cc *CapabilityCache) put(key capabilityKey, caps Capabilities) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	cc.entries[key] = capabilityEntry{caps: caps, expires: cc.now().Add(cc.ttl)}
}

// Capabilities reports what the instance supports. It asks GET /version,
// serves a cached answer for that instance and version while it is fresh,
// and otherwise derives the answer from the instance's own swagger spec.
// When the spec cannot be used it falls back to the table of verified
// versions; an unverified version yields Unknown, never No. Only a failing
// GET /version or a cancelled context returns an error.
func (c *Client) Capabilities(ctx context.Context) (Capabilities, error) {
	version, err := c.ServerVersion(ctx)
	if err != nil {
		return Capabilities{}, err
	}
	key := capabilityKey{instance: c.scope.String(), version: version}
	if caps, ok := c.capCache.get(key); ok {
		return caps, nil
	}
	caps, err := c.detectCapabilities(ctx, version)
	if err != nil {
		return Capabilities{}, err
	}
	c.capCache.put(key, caps)
	return caps, nil
}

func (c *Client) detectCapabilities(ctx context.Context, version string) (Capabilities, error) {
	paths, err := c.fetchSwaggerPaths(ctx)
	switch {
	case err == nil:
		return capabilitiesFromPaths(version, paths), nil
	case ctx.Err() != nil:
		return Capabilities{}, ctx.Err()
	}
	c.log.Debug("swagger spec unavailable, using version table", "version", version, "err", err.Error())
	return capabilitiesFromVersion(version), nil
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
	major, ok := majorVersion(version)
	if !ok || !verifiedMajors[major] {
		return Capabilities{Version: version, Source: SourceNone}
	}
	caps := Capabilities{Version: version, Source: SourceVersionTable}
	for _, group := range capabilityEndpoints {
		group.set(&caps, SupportYes)
	}
	return caps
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
