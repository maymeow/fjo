# Spec: Actions API — V1

Module id: `actions-api`
Status: approved
Parent map: `spec/capability-map.md`

## Objective

Provide the thin, repository-scoped Forgejo Actions secret and variable client used by the `secrets` and `variables` CLI modules. The contract must work identically on Forgejo 15.0.11 and 17.0.1, preserve the existing error model, expose whether a secret was created or updated, and never represent a secret value as readable metadata.

Success looks like a small `internal/api` addition whose endpoints pass the pinned-swagger checks and whose HTTP methods, paths, payloads, pagination, response decoding, and status handling are pinned by `httptest` unit tests.

## Tech Stack

- Go, module `github.com/maymeow/fjo`.
- Existing `internal/api` `Client`, `Endpoint`, `List[T]`, `APIError`, and `fjoerr` classification.
- Standard-library `context`, `net/http`, and `time` only; no Forgejo SDK or new dependency.
- The pinned files `test/fixtures/swagger/forgejo-v15.0.11.json` and `forgejo-v17.0.1.json` are the API contract. Repository secret and variable paths and schemas are identical in both, so no capability branch is needed.

## Commands

```text
Build:          make build
Format:         make fmt
Unit tests:     make test
Focused tests:  go test ./internal/api -run 'Test.*(Secret|Variable)'
Race tests:     make race
Lint:           make lint
Full check:     make check
Integration:    make test-integration
```

The focused and full integration commands are verification aids; this module is complete only when the applicable unit, format, lint, and race checks pass. Live Forgejo coverage is completed by `phase-close` after both CLI consumers exist.

## Project Structure

```text
internal/api/actions_vars.go       → models, private request payloads, and client methods
internal/api/endpoints.go          → registered repository Actions endpoints
internal/api/actions_vars_test.go  → httptest contract and error-mapping tests
test/fixtures/swagger/             → read-only Forgejo 15/17 contract fixtures
spec/SPEC-secrets.md               → future secrets consumer of this contract
spec/SPEC-variables.md             → future variables consumer of this contract
```

## Provider Contract

Use these exported models and methods; request payload structs remain private so this module adds no unused exported `*Options` fields.

```go
type Secret struct {
    Name      string     `json:"name"`
    CreatedAt *time.Time `json:"created_at"`
}

type ActionVariable struct {
    Name    string `json:"name"`
    Data    string `json:"data"`
    OwnerID int64  `json:"owner_id"`
    RepoID  int64  `json:"repo_id"`
}

func (c *Client) ListRepoSecrets(ctx context.Context, owner, repo string, limit int) ([]Secret, error)
func (c *Client) SetRepoSecret(ctx context.Context, owner, repo, name, value string) (created bool, err error)
func (c *Client) DeleteRepoSecret(ctx context.Context, owner, repo, name string) error
func (c *Client) ListRepoVariables(ctx context.Context, owner, repo string, limit int) ([]ActionVariable, error)
func (c *Client) GetRepoVariable(ctx context.Context, owner, repo, name string) (*ActionVariable, error)
func (c *Client) CreateRepoVariable(ctx context.Context, owner, repo, name, value string) error
func (c *Client) UpdateRepoVariable(ctx context.Context, owner, repo, name, value string) error
func (c *Client) DeleteRepoVariable(ctx context.Context, owner, repo, name string) error
```

| Method | Registered endpoint | Request and success contract |
|---|---|---|
| `ListRepoSecrets` | `GET /repos/{owner}/{repo}/actions/secrets` | Use `List[Secret]`; decode only `name` and `created_at`. |
| `SetRepoSecret` | `PUT /repos/{owner}/{repo}/actions/secrets/{secretname}` | Private body `{"data": value}`. HTTP 201 returns `created=true`; HTTP 204 returns `created=false`. |
| `DeleteRepoSecret` | `DELETE /repos/{owner}/{repo}/actions/secrets/{secretname}` | No request body; HTTP 204 returns nil. |
| `ListRepoVariables` | `GET /repos/{owner}/{repo}/actions/variables` | Use `List[ActionVariable]`; retain the server's `data` field at this layer. |
| `GetRepoVariable` | `GET /repos/{owner}/{repo}/actions/variables/{variablename}` | Decode one `ActionVariable`. |
| `CreateRepoVariable` | `POST /repos/{owner}/{repo}/actions/variables/{variablename}` | Private body `{"value": value}`; accept the pinned success responses without decoding a body. |
| `UpdateRepoVariable` | `PUT /repos/{owner}/{repo}/actions/variables/{variablename}` | Private body `{"value": value}` only; do not send the optional rename field `name`. |
| `DeleteRepoVariable` | `DELETE /repos/{owner}/{repo}/actions/variables/{variablename}` | No request body; HTTP 204 returns nil. |

`SetRepoSecret` must inspect the response status because `Client.JSON` intentionally discards it. Use `NewRequest`, `Do`, and `CheckResponse`, check every error including `Body.Close`, and reject an unexpected success status rather than misreporting it as an update. The variables module, not this module, owns the automatic POST-to-PUT retry on HTTP 409.

All names pass through `Endpoint.Expand` for path escaping. Do not add a secret GET method: Forgejo does not expose secret values. Preserve the existing error mapping and server text: 400 → exit 1, 403 → exit 11, 404 → exit 12, and 409/422 → exit 13.

## Implemented Delta: B-76 Redirect Body Replay

`spec/SPEC-b76-redirect.md` is implemented at independently reviewed ref `c0ba056`. The shared client refuses an upcoming 307/308 hop that would resend a non-nil, non-`http.NoBody` body outside the existing instance scope (scheme, host, and base path). The static refusal is general, non-transient, and not retried. Same-scope replay, body-dropping 301/302/303, body-less cross-scope `Download`/`ArtifactZip`, custom no-`GetBody` behavior, and the existing `authTransport`, TLS, proxy, chain-limit, and token rules are unchanged. This delta does not change the provider endpoints or payloads above; real-client regression and restored-mutation evidence is recorded in `tasks/todo.md`.

## Code Style

Follow the existing `internal/api/keys.go` and `hooks.go` style: exported identifiers have GoDoc comments, endpoint variables use `ep...`, HTTP constants come from `net/http`, callers pass `ep.Method`, and function bodies remain self-explanatory without “what” comments.

```go
// GetRepoVariable returns one repository Actions variable.
func (c *Client) GetRepoVariable(ctx context.Context, owner, repo, name string) (*ActionVariable, error) {
	var v ActionVariable
	err := c.JSON(ctx, epGetRepoVariable.Method, epGetRepoVariable.Expand(owner, repo, name), nil, &v)
	return &v, err
}
```

Use private payload structs with exact JSON tags, pass a `context.Context` to every request, compare errors with `errors.Is`/`errors.As`, and never print or log request payloads. Do not add exported options fields until a CLI consumer assigns them.

## Testing Strategy

Tests live beside the client in `internal/api/actions_vars_test.go` and use `httptest.Server`, following `keys_test.go` and `hooks_test.go`.

- Pin every HTTP method and escaped path, including names containing spaces or slashes.
- Assert exact secret `data` and variable `value` request bodies; assert that update does not send a rename field.
- Cover list pagination and limits, variable detail decoding, and secret metadata decoding without any value field.
- Cover `SetRepoSecret` HTTP 201 versus 204 and an unexpected success status.
- Cover 400, 403, 404, and 409 responses, preserving classified kinds, exit codes, and server messages.
- Exercise every new method and status branch; do not lower or bypass existing registry, endpoint-method, duplicate-function, or API-options tests.
- Run the focused test, `make fmt`, `make test`, `make lint`, and `make race`. `make check` and live 15/17 integration are final `phase-close` gates.

## Boundaries

- **Always:** register every endpoint; use `ep.Method` and stdlib HTTP constants; propagate context; close response bodies; preserve existing error classification; keep payloads out of URLs and logs; run formatting, tests, lint, and race checks.
- **Ask first:** changing the shared `Client`, pagination, error mapping, capability registry, or the exported contract above; adding any dependency.
- **Never:** add organization/user endpoints or `/user/actions/secrets`; add a secret-value GET; put a secret in a URL, query, log, or error constructed by this module; edit pinned swagger fixtures; weaken or skip checks; commit real credentials.

## Success Criteria

- All eight methods and their registered endpoints implement the provider contract above.
- Pinned-swagger and endpoint-method tests pass for Forgejo 15.0.11 and 17.0.1 without capability branching.
- Unit tests prove exact methods, paths, payloads, pagination, decoding, error mapping, and secret 201/204 behavior.
- `Secret` exposes only metadata; no secret value is placed in a URL, query, log, or module-constructed error.
- No new dependency, exported unused options field, shared error-mapping change, or unrelated behavior change.
- `make fmt`, `make test`, `make lint`, and `make race` pass.

## Out of Scope (Deferred)

- CLI parsing, input, output projections, confirmation, and redaction tests — owned by `secrets` and `variables`.
- Automatic variable POST-to-PUT fallback — owned by `variables`.
- Variable rename through `UpdateVariableOption.name` — not required by Phase 6e.
- Organization/user scopes, `/user/actions/secrets`, runners, and other B-70 items — post-v0.4.0.
- Documentation, changelog, checklist, live integration, B-71, and release tagging — `phase-close` or separate human-led work.

## Open Questions

None for this module. The initiative-level variable update behavior was approved as automatic POST followed by PUT only on HTTP 409; that behavior belongs to the `variables` spec.
