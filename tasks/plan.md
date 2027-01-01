# Implementation Plan: B-76 Redirect Body Replay

Source spec: `spec/SPEC-b76-redirect.md`
Status: complete — B-76 delta approved at a6eda915c5279d7deb06354bc1e69e5ae549914a; phase-close remains separately gated
Task list: `tasks/todo.md`

The completed variables plan and its human approval remain in Git history through `8115dbf`. It has no unchecked items, so replacing the default task files does not overwrite incomplete work. The B-76 spec and instance-scope decision are approved in `cc86b4f`.

## Overview

Prevent shared-client redirect hops from resending request bodies outside the existing instance scope. Prove the leak with real-client tests first, add the smallest scope-aware 307/308 guard and permanent error classification, then prove every required preservation case, mutation, changelog, and independent security review before human close. No transport code changes before this plan is approved.

## Architecture Decisions

- Bind `checkRedirect` to the existing `scope` computed in `New`; use the upcoming request's status and structural body (`Body != nil && Body != http.NoBody`) with `inScope`. Do not read or buffer bodies and do not change exported contracts.
- Refuse only 307/308 hops that would send a body outside scheme/host/base path. Return the static sentinel `refusing to resend a request body outside the instance scope` and classify it as general, non-transient, and non-retryable in `internal/api/errors.go`.
- Preserve same-scope method/body/token behavior, body-dropping 301/302/303 hops, nil/`http.NoBody` cross-scope downloads, custom no-`GetBody` no-follow behavior, and existing TLS/proxy/chain/token rules.
- Use real `http.Client`/`httptest` abuse and preservation tests, not only direct helper calls. Keep `authTransport` unchanged as defense in depth and add no dependency.
- Land both changelog fragments and fold the implemented outcome into the delta spec, parent API spec, capability map, and backlog only after verification and independent security review. Aggregate phase-close docs and live integration remain separate.

## Dependency Graph

```text
Task 1: scope-aware body refusal
  → Task 2: permanent classification/no retry
  → Task 3: preservation matrix
  → Task 4: mutations + full verification
  → Task 5: changelog fragments
  → Task 6: independent security review + parent record folding
  → Task 7: human close
```

The order is sequential because the policy, sentinel, classification, and real-client test harness share the same files. High-risk refusal and retry behavior come before documentation and close-out.

## Task List

### Refusal and classification

- [x] Task 1: Add real-client 307/308 body-leak tests and the minimal scope-aware refusal policy.
- [x] Task 2: Classify the policy sentinel as general and prove replayable requests are not retried.

### Checkpoint: Refusal contract

- [x] Cross-origin and out-of-base-path targets receive no marker; errors are general and non-retryable.
- [x] `make fmt`, `make test`, `make lint`, and `make build` pass.

### Preservation and verification

- [x] Task 3: Pin same-scope, multi-hop, body-dropping, body-less download, and no-`GetBody` behavior.
- [x] Task 4: Run guard/`NoBody`/classification mutations, restore them, and run all required checks.

### Checkpoint: Preservation contract

- [x] Every preservation control passes and all mutations are restored green with no diff.
- [x] Focused API tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass.

### Documentation and review

- [x] Task 5: Add the user-facing fixed fragment and internal development log.
- [x] Task 6: Obtain independent security review, then mark the delta implemented and fold parent records.
- [x] Task 7: Record task evidence and obtain separate human approval before phase-close (approved at `a6eda915c5279d7deb06354bc1e69e5ae549914a`).

### Checkpoint: Module complete

- [x] Changelog validation and the full required check suite pass after the final record edit; independent review has no unresolved Critical/Required findings.
- [x] Human approved technical ref `a6eda915c5279d7deb06354bc1e69e5ae549914a` at `2027-01-01T09:54:43.454Z`; `make check`, live integration, and phase-close remain unclaimed.

Full acceptance criteria and verification commands are in `tasks/todo.md`.

## Parallelization Opportunities

- No implementation slices are safe to parallelize: they share `client.go`, `transport.go`, `errors.go`, and the redirect test harness.
- Changelog writing follows the verified behavior so it contains evidence rather than predictions. Independent review follows the complete code/test/changelog diff.
- `phase-close` must not start in parallel; it depends on this delta's human approval.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Policy blocks only literal origin and misses same-origin/out-of-base-path leaks | High | Bind the existing `inScope` boundary and pin that exact case with a real-client test. |
| Guard breaks artifact/release downloads or body-dropping redirects | High | Add nil/`NoBody`, 301/302/303, `Download`, and `ArtifactZip` controls; mutate an overbroad guard to prove they catch it. |
| Policy error becomes unavailable and retries a replayable GET | High | Add the sentinel to permanent classification and count origin calls with `MaxRetries > 0`. |
| Policy reads or logs sensitive bodies | High | Use structural body presence and a static sentinel; assert markers are absent from errors/debug output. |
| Tests exercise only the helper and miss Go's actual redirect behavior | High | Require real `http.Client`/`httptest` leak and preservation tests, including multi-hop and no-`GetBody` cases. |
| Scope expands into aggregate docs or live verification | Medium | Stop at delta records/changelog; leave `make check`, live integration, and phase-close explicitly unclaimed. |

## Definition of Done

A task is checked only when its acceptance criteria are met, new abuse tests failed before the fix and pass afterward, preservation controls remain green, formatting/lint pass, and real-client behavior is exercised. The delta is complete only when all spec criteria, changelog, mutation evidence, required checks, independent security review, parent record folding, and human approval are complete. `make check` and live Forgejo integration are not claimed here.

## Open Questions

None. The spec and instance-scope choice are approved. Implementation starts only after the human approves this plan and `tasks/todo.md`.
