# Spec Delta: B-76 redirect body replay

Status: implemented
Parent specs: `spec/SPEC-actions-api.md`, `spec/SPEC-secrets.md`, `spec/SPEC-variables.md`
Parent map: `spec/capability-map.md`
Backlog: `docs/BACKLOG.txt` B-76; instance-scope decision B-27

## Objective

Prevent the shared HTTP client from disclosing request bodies when a Forgejo instance answers a redirect. Secret and variable values are sent in POST/PUT bodies, and the current client strips `Authorization` outside the instance scope but can resend the body itself.

This delta uses the existing instance-scope trust boundary selected by the human on 2027-01-01: scheme, host, and base path, matching B-27 and `authTransport`. It refuses only redirect hops that would resend a body outside that scope. Body-less cross-origin downloads and redirects that drop the body remain supported.

## Current Behavior

- `internal/api/transport.go` limits chains to 10 requests and refuses HTTPS-to-HTTP downgrades. `authTransport` attaches the token only inside the instance scope and strips `Authorization` on other hops.
- `internal/api/client.go` installs `checkRedirect` directly, so the policy currently has no access to the client's instance scope.
- Go 1.27.5 follows 301/302/303 with GET (or HEAD for an original HEAD) and no body. For 307/308 it preserves method and body when `Request.GetBody` is defined; `NewRequestWithContext` populates `GetBody` for common reader types and uses `http.NoBody` for known-empty bodies.
- Consequently, a cross-origin or same-origin/out-of-base-path 307/308 can receive a secret or variable body even though it receives no token. A body without `GetBody` is not followed by Go and does not have this leak.
- `internal/api/errors.go` classifies only the existing downgrade and chain-limit sentinels as permanent redirect-policy errors. A new policy error must not accidentally become `KindUnavailable` and be retried.

Official references verified for this delta:

- https://pkg.go.dev/net/http#Client.Do — 301/302/303 drop the body; 307/308 preserve method and body when `GetBody` is defined.
- https://pkg.go.dev/net/http#Client.CheckRedirect — `req` is the upcoming request and `via` contains earlier requests, oldest first; policy errors prevent that request from being issued.
- https://pkg.go.dev/net/http#NewRequestWithContext — common readers populate `GetBody`; known-empty bodies use `http.NoBody`.
- Installed `go1.27.5` source, `src/net/http/client.go` (`redirectBehavior` and redirect request construction) and `src/net/http/request.go` (`outgoingLength`).

## New Behavior

- Bind the redirect policy to the existing `scope` already computed in `New`, without changing the exported `Client` contract or `authTransport` behavior.
- For an upcoming 307 or 308 request, refuse the hop when both are true:
  - its `Body` is non-nil and is not `http.NoBody`, meaning Go will send a body on that hop; and
  - `inScope(req.URL, scope)` is false for the target URL.
- Return a static sentinel error with the exact text `refusing to resend a request body outside the instance scope`. Do not read, buffer, transform, or include the body or target URL in that sentinel.
- Classify this sentinel like the existing redirect-policy errors: `fjoerr.KindGeneral` (exit 1), `IsTransient == false`, and no retry even when the original method is otherwise replayable.
- Preserve all other behavior:
  - same-scope 307/308 requests retain their method, body, and normal token handling;
  - 301/302/303 hops remain allowed because Go drops the body before the policy runs;
  - nil and `http.NoBody` bodies remain allowed on cross-scope 307/308 downloads;
  - a body without `GetBody` retains Go's existing return-the-response behavior;
  - HTTPS downgrade, chain-limit, proxy, TLS, and token-stripping rules remain unchanged and take precedence where already applicable.
- Treat body presence structurally. The policy must not read a stream to decide whether it is empty; any non-nil, non-`http.NoBody` upcoming body is protected conservatively.

## Success Criteria

Real `http.Client`/`httptest` regression tests, not only direct policy-helper calls, prove:

- Cross-origin 307 and 308 requests with replayable secret/variable markers stop before the target receives anything. The origin is called once, the target zero times, and the marker is absent from the target, returned error, and debug output. `errors.Is` finds the new sentinel, the kind is general, and the error is non-transient.
- A same-origin target outside the instance base path is also refused for 307/308 with a body, pinning the selected instance-scope boundary rather than literal origin only.
- Same-scope 307/308 preserves the exact method and body. A multi-hop case allows an in-scope first hop and refuses the later out-of-scope hop before its target is called.
- Cross-scope 301, 302, and 303 preserve Go's body-dropping behavior: the target receives the expected GET/HEAD method, no body, and no `Authorization` header.
- Cross-scope 307/308 with nil or `http.NoBody` remains successful for body-less downloads, including the existing external release/artifact download path; the target receives no body or token.
- A custom body without `GetBody` retains Go's existing no-follow behavior and sends nothing to the redirect target.
- A replayable GET with a body and `MaxRetries > 0` is not retried after policy refusal: the origin is called exactly once and the error remains general and non-transient.
- Existing downgrade, chain-limit, scope-token, proxy/TLS, and ordinary API tests remain green.

Mutation evidence must show that removing the out-of-scope body guard causes the leak tests to fail, treating `http.NoBody` as a protected body breaks the download controls, and removing permanent error classification causes the replayable-GET retry test to fail. Every mutation is restored and its affected tests rerun green with no diff.

`scripts/changelog-assemble.sh --check`, `go test ./internal/api`, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit. An independent security review finds no unresolved Critical/Required findings. Any PR is marked `needs human review: security`. `make check` and live Forgejo integration remain deferred to `phase-close` and are not claimed here.

## Verification

```text
Focused:  go test ./internal/api
Fragments: scripts/changelog-assemble.sh --check
Format:   make fmt
Unit:     make test
Lint:     make lint
Race:     make race
Build:    make build
```

Expected implementation touch points are `internal/api/client.go`, `internal/api/transport.go`, `internal/api/errors.go`, focused tests beside them (including a new `internal/api/transport_test.go` if useful), `docs/BACKLOG.txt`, `changelog/6e-b76-redirect.fixed.md`, and `changelog/dev/6e-b76-redirect.md`.

## Boundaries

- **Always:** use the upcoming request and existing `inScope` boundary; protect every hop; keep request bodies out of policy errors/logs and preserve existing sanitized URL handling; preserve body-less downloads and body-dropping redirects; write abuse-case tests first; obtain independent security review.
- **Ask first:** broadening the refusal to all cross-origin redirects, changing to literal origin only, altering retry/error mapping beyond this sentinel, adding header/query policies, or adding a dependency.
- **Never:** read or log request bodies in redirect policy, strip a body and continue a method-preserving redirect, retry a policy refusal, weaken existing token/TLS tests, or fold aggregate phase-close docs, B-71, or release work into this delta.

## Alternatives Considered

- **Refuse every cross-origin redirect:** rejected because it breaks legitimate body-less artifact and release downloads.
- **Use literal scheme/host/port origin only:** rejected because B-27 already treats another base path as outside the instance trust boundary; body protection should not be weaker than token protection.
- **Drop the body and follow 307/308 anyway:** rejected because it changes method semantics and can issue an unintended body-less POST/PUT. Refusal is explicit and safe.
- **Rely on `Authorization` stripping:** insufficient because the body is independent of that header.
- **Block in `authTransport.RoundTrip`:** deferred in favor of `CheckRedirect`, where Go's upcoming-request semantics and permanent policy-error handling are explicit.

## Open Questions

None. The human selected the existing instance scope (scheme, host, and base path), with body-less cross-origin downloads preserved. Approval of this spec also confirms the exact static refusal text and the general, non-retryable error classification above.
