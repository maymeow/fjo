# Task List: B-76 Redirect Body Replay

Source spec: `spec/SPEC-b76-redirect.md`
Plan: `tasks/plan.md`
Status: approved — Task 5 complete, Task 6 in progress

## Task 1: Scope-aware body refusal

**Description:** Prove the current 307/308 body leak with real-client tests, then bind redirect policy to the existing instance scope and add the minimal structural body guard and static sentinel.

**Acceptance criteria:**
- [x] Cross-origin and same-origin/out-of-base-path 307/308 tests fail before the fix because the target receives a marker; after the fix the origin is called once, the target zero times, and the exact static refusal is returned without the marker in errors/debug output.
- [x] The policy uses the upcoming 307/308 request, non-nil/non-`http.NoBody` body, and existing `inScope` target check; it does not read bodies, change exported contracts, or alter `authTransport`.
- [x] Same-scope requests and existing downgrade/chain-limit behavior remain green.

**Verification:**
- [x] `go test ./internal/api -run 'TestRedirectBodyReplayRefused'` failed before implementation in all four cases: each target received the marker with empty Authorization and a nil error; all four pass afterward.
- [x] `go test ./internal/api`, `make fmt`, and `make lint` (0 issues) pass after the slice.

**Dependencies:** None; approved spec `cc86b4f` and plan approval are required before starting.

**Files likely touched:**
- `internal/api/client.go`
- `internal/api/transport.go`
- `internal/api/transport_test.go` (new)

**Estimated scope:** Medium — 3 files.

## Task 2: Permanent classification and no retry

**Description:** Add classification and real-client retry tests for the new sentinel, then make the smallest `internal/api/errors.go` change needed to keep policy refusal general and permanent.

**Acceptance criteria:**
- [x] `errors.Is` finds the sentinel through the client error chain; `fjoerr.KindOf` is general (exit 1), and `IsTransient` is false.
- [x] A replayable GET with a body and `MaxRetries > 0` calls the origin exactly once and never calls the redirect target after refusal.
- [x] Existing network, TLS, downgrade, and chain-limit classification remains unchanged.

**Verification:**
- [x] `go test ./internal/api -run 'TestRedirectBody(PolicyErrorNotRetried|ErrorClassification)'` failed after Task 1 with unavailable/transient errors and four origin calls; both tests pass after the classification fix, and the strengthened refusal tests also pass.
- [x] `go test ./internal/api` passes.

**Dependencies:** Task 1.

**Files likely touched:**
- `internal/api/errors.go`
- `internal/api/transient_test.go`
- `internal/api/transport_test.go`

**Estimated scope:** Medium — 3 files.

## Checkpoint: Refusal contract

- [x] Cross-origin and out-of-base-path targets receive no marker; policy errors are general and non-retryable.
- [x] `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass before preservation work.

## Task 3: Redirect preservation matrix

**Description:** Add the required characterization and preservation controls around the new guard, making only minimal corrections if a control exposes an overbroad implementation.

**Acceptance criteria:**
- [x] Same-scope 307/308 preserves exact method/body/token handling; a multi-hop case allows an in-scope first hop and refuses the later out-of-scope hop before its target.
- [x] Cross-scope 301/302/303 delivers Go's expected GET/HEAD with no body or Authorization; nil, `http.NoBody`, and empty-reader cross-scope 307/308 requests succeed without body/token, including real `Download` and `ArtifactZip` controls.
- [x] A custom body without `GetBody` retains Go's original-response/no-follow behavior and sends nothing to the target.

**Verification:**
- [x] `go test ./internal/api -run 'TestRedirect|TestDownloadRedirect|TestArtifactRedirect' -v` passes all refusal, same-scope, multi-hop, body-dropping, body-less, download, artifact, and no-`GetBody` controls. The first run exposed a test mux path mismatch (404 before redirect); correcting only the registrations made the controls pass without production changes.
- [x] `go test ./internal/api`, `make fmt`, `make lint` (0 issues), and `git diff --check` pass. Task 4's overbroad-guard mutation must still make these controls fail, proving they are not vacuous.

**Dependencies:** Tasks 1–2.

**Files likely touched:**
- `internal/api/transport_test.go`
- `internal/api/release_assets_test.go` (new if needed)
- `internal/api/actions_artifacts_test.go` (new if needed)

**Estimated scope:** Medium — 3 files.

## Task 4: Mutation and full verification

**Description:** Prove the new guard and controls catch regressions, restore every mutation, and run the complete required local verification before documentation close.

**Acceptance criteria:**
- [x] Removing the out-of-scope body guard fails the leak tests; treating `http.NoBody` as protected fails download controls; removing permanent classification fails the replayable-GET retry test. An overbroad all-out-of-scope guard also fails preservation controls.
- [x] Every mutation is restored and affected tests rerun green with no production diff.
- [x] After the last restoration, `go test ./internal/api`, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass; `make check` and live integration remain unclaimed.

**Verification:**
- [x] Guard-removal mutation: `go test ./internal/api -run 'TestRedirectBodyReplayRefusedCrossOrigin|TestRedirectBodyReplayRefusedOutsideBasePath|TestRedirectBodyReplayMultiHop' -v` failed as expected; every cross-origin/out-of-base-path 307/308 target and the multi-hop target received its marker with a nil error.
- [x] `NoBody`-exemption-removal mutation: `go test ./internal/api -run 'TestRedirectBodylessAllowed|TestDownloadRedirectBodylessAllowed|TestArtifactRedirectBodylessAllowed' -v` failed in both empty-reader subtests because their upcoming replay body is `http.NoBody`. Initial nil/`NoBody` requests have no `GetBody`, so Go gives those upcoming requests a nil body; the real nil-body `Download`/`ArtifactZip` controls therefore stayed green under this mutation and were proven non-vacuous by the overbroad mutation below.
- [x] Classification-removal mutation: `go test ./internal/api -run 'TestRedirectBodyErrorClassification|TestRedirectBodyPolicyErrorNotRetried' -v` failed with `unavailable`/transient errors and four origin calls instead of one.
- [x] Overbroad mutation (`if !inScope(...) { return errRedirectBody }`): `go test ./internal/api -run 'TestRedirectBodyReplaySameScope|TestRedirectBodyDroppingAllowed|TestRedirectBodylessAllowed|TestDownloadRedirectBodylessAllowed|TestArtifactRedirectBodylessAllowed|TestRedirectBodyWithoutGetBodyNotFollowed' -v` failed all six body-dropping controls, all six body-less controls, and both real `Download` and `ArtifactZip` 307/308 controls; same-scope and no-`GetBody` controls passed as expected.
- [x] Every mutation was restored by its exact inverse string edit. The same focused command without `-v` passed after each restoration, and `git diff --exit-code -- internal/api/transport.go internal/api/errors.go` returned 0 after every restoration.
- [x] After the last restoration, `go test ./internal/api && make fmt && make test && make lint && make race && make build` passed; lint reported 0 issues.
- [x] `git diff --check` and tracked/cached diff inspections confirm no mutation remains; status contains only the preserved unrelated untracked `PLAN.md` at clean ref `f2cab5f`.

**Dependencies:** Tasks 1–3.

**Files likely touched temporarily:**
- `internal/api/transport.go`
- `internal/api/errors.go`
- `internal/api/transport_test.go`
- `tasks/plan.md`
- `tasks/todo.md`

**Estimated scope:** Medium — 5 files; all production mutations restored.

## Checkpoint: Preservation contract

- [x] Every preservation control passes and all mutations are restored green with no diff.
- [x] Focused API tests, `make fmt`, `make test`, `make lint` (0 issues), `make race`, and `make build` pass.

## Task 5: Changelog fragments

**Description:** Record the user-visible security fix and the actual implementation/verification evidence without expanding into aggregate phase-close documentation.

**Acceptance criteria:**
- [x] `changelog/6e-b76-redirect.fixed.md` explains refused out-of-scope body replay and preserved body-less downloads from the user's point of view.
- [x] `changelog/dev/6e-b76-redirect.md` follows `changelog/README.md`, uses the actual write date `2027-01-01` from `2027-01-01T09:11:25.965Z`, and records only implemented behavior and evidence from Tasks 1–4.
- [x] No aggregate compatibility/README/INSTALL/PHASE6 edit or unrun live-integration claim is introduced; the development log explicitly leaves independent review, human close, `make check`, and live integration gated.

**Verification:**
- [x] `scripts/changelog-assemble.sh --check` passes after both fragments are written.
- [x] `make test` passes after fragment validation, invoked as `scripts/changelog-assemble.sh --check && make test`.

**Dependencies:** Tasks 1–4.

**Files likely touched:**
- `changelog/6e-b76-redirect.fixed.md`
- `changelog/dev/6e-b76-redirect.md`

**Estimated scope:** Small — 2 files.

## Task 6: Independent security review and parent records

**Description:** Review the complete code/test/changelog diff independently, resolve any Critical/Required findings, then mark the delta implemented and fold the outcome into parent records.

**Acceptance criteria:**
- [ ] Independent security review at an identified clean technical ref completes with no unresolved Critical/Required findings; any PR is marked `needs human review: security`.
- [ ] `spec/SPEC-b76-redirect.md` becomes `Status: implemented`; `spec/SPEC-actions-api.md` references the implemented delta; `spec/capability-map.md` records B-76 complete.
- [ ] `docs/BACKLOG.txt` marks B-76 done and appends the actual decision/evidence without rewriting earlier entries; post-fold focused API tests, changelog validation, and all required project checks pass.

**Verification:**
- [ ] Record reviewer, ref, verdict, findings/resolution, and the fact that reviewers could or could not execute tests.
- [ ] After the last record edit, run `go test ./internal/api`, `scripts/changelog-assemble.sh --check`, `make fmt`, `make test`, `make lint`, `make race`, `make build`, and `git diff --check`.

**Dependencies:** Tasks 1–5.

**Files likely touched:**
- `spec/SPEC-b76-redirect.md`
- `spec/SPEC-actions-api.md`
- `spec/capability-map.md`
- `docs/BACKLOG.txt`

**Estimated scope:** Medium — 4 files.

## Task 7: Human close

**Description:** Record the complete task evidence and obtain separate human approval of the identified technical ref before any phase-close work.

**Acceptance criteria:**
- [ ] `tasks/plan.md` and `tasks/todo.md` reflect Tasks 1–6 evidence, independent review, deferred checks, and every completed checkpoint.
- [ ] The human approves the B-76 delta at an identified technical ref; approval is recorded without claiming `make check` or live integration.
- [ ] `phase-close` has not started and remains separately gated.

**Verification:**
- [ ] After the final task-record edit and before the approval commit, rerun `go test ./internal/api`, `scripts/changelog-assemble.sh --check`, `make fmt`, `make test`, `make lint`, `make race`, and `make build` on the identified clean ref.
- [ ] `git diff --check` passes and status contains only the preserved unrelated untracked `PLAN.md` before the approval commit.
- [ ] Human approval and its technical ref are recorded in the final task records and commit.

**Dependencies:** Tasks 1–6.

**Files likely touched:**
- `tasks/plan.md`
- `tasks/todo.md`

**Estimated scope:** Small — 2 files.

## Checkpoint: Module complete

- [ ] Every spec success criterion has command evidence; changelog validation and the full required check suite pass after the final record edit.
- [ ] Independent security review has no unresolved Critical/Required findings and human approval is recorded.
- [ ] `make check`, live Forgejo integration, aggregate phase-close docs, B-71, and release work remain unclaimed and separately gated.
