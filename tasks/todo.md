# Task List: B-76 Redirect Body Replay

Source spec: `spec/SPEC-b76-redirect.md`
Plan: `tasks/plan.md`
Status: complete — B-76 delta approved at a6eda915c5279d7deb06354bc1e69e5ae549914a; phase-close remains separately gated

## Task 1: Scope-aware body refusal

**Description:** Prove the current 307/308 body leak with real-client tests, then bind redirect policy to the existing instance scope and add the minimal structural body guard and static sentinel.

**Acceptance criteria:**
- [x] Cross-origin and same-origin/out-of-base-path 307/308 tests fail before the fix because the target receives a marker; after the fix the origin is called once, the target zero times, and the exact static refusal is returned without the marker in errors/debug output.
- [x] The policy uses the upcoming 307/308 request, non-nil/non-`http.NoBody` body, and existing `inScope` target check; it does not read bodies, change exported contracts, or alter `authTransport`.
- [x] Same-scope requests and existing downgrade behavior remain green; the chain-limit check remains unchanged and in the same precedence position.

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
- [x] Independent security review at identified clean ref `c0ba0568ad0fc2e0719b0669bc1c281255767dd2` completes with no unresolved Critical/Required findings. No PR or push exists; any future PR must be marked `needs human review: security`.
- [x] `spec/SPEC-b76-redirect.md` becomes `Status: implemented`; `spec/SPEC-actions-api.md` references the implemented delta; `spec/capability-map.md` records B-76 implementation complete.
- [x] `docs/BACKLOG.txt` marks B-76 done and appends the actual decision/evidence without rewriting earlier entries; post-fold focused API tests, changelog validation, and all required project checks pass.

**Verification:**
- [x] `/root/b76-security-review` returned APPROVE at `5abb477` and refreshed APPROVE at `c0ba056`, with no unresolved Critical/Required findings. At `c0ba056` it ran focused refusal/multi-hop tests and `go test ./internal/api -count=1` (pass, 14.867s); at `5abb477` it also ran the full API package and focused redirect/download/artifact race tests successfully.
- [x] `/root/b76-code-review` returned APPROVE at `5abb477` and refreshed APPROVE at `c0ba056`, with Critical none and Required none. At `c0ba056` it ran focused tests, `TestRedirectBody`, the full API package (pass, 14.9s), `gofmt -l`, and `go vet`; at `5abb477` it also ran focused race tests including token/retry controls, `internal/fjoerr` tests, and changelog validation. Neither reviewer ran the Makefile suite; the main-agent evidence is recorded separately.
- [x] The direct returned-error marker-absence evidence gap was resolved by test-only commit `c0ba056`; both reviewers re-reviewed that exact three-line delta and confirmed it is nil-safe, non-vacuous, and regression-free. No production code changed after the initial APPROVE refs.
- [x] Non-blocking follow-ups are recorded in `docs/BACKLOG.txt`: pre-existing escaped-path/dot-segment scope semantics shared with B-27, raw redirect `Location` debug logging, and missing direct chain-limit/proxy-focused evidence. Default-port handling fails closed; the `NoBody` mutation nuance is documented; the original RED run has no separate identifiable ref; optional retry-test error-marker consistency and other test nits remain unchanged. None is a Critical/Required finding or expanded into this delta. Task 1 wording no longer claims direct chain-limit test evidence.
- [x] Review limitation: the code reviewer reported extra mutations in an isolated temporary copy despite the read-only brief. Those results are not gate evidence and were not repeated; acceptance relies on the main-agent in-worktree mutation record and the reviewers' read-only project tests and source analysis.
- [x] Post-fold verification: `go test ./internal/api && scripts/changelog-assemble.sh --check && make fmt && make test && make lint && make race && make build && git diff --check` passed on the folded records (lint 0 issues; race API 37.871s). The same command is rerun after this final record edit and before the Task 6 commit.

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
- [x] `tasks/plan.md` and `tasks/todo.md` reflect Tasks 1–6 evidence, independent review, deferred checks, and every completed checkpoint.
- [x] The human approved the B-76 delta at technical ref `a6eda915c5279d7deb06354bc1e69e5ae549914a` (`2027-01-01T09:54:43.454Z`); approval is recorded without claiming `make check` or live integration.
- [x] `phase-close` has not started and remains separately gated.

**Verification:**
- [x] On identified clean ref `a6eda915c5279d7deb06354bc1e69e5ae549914a`, `go test ./internal/api && scripts/changelog-assemble.sh --check && make fmt && make test && make lint && make race && make build` passed. After this final approval record edit, the same suite plus `git diff --check` is rerun before the approval commit.
- [x] The candidate ref passed `git diff --check` and contained only the preserved unrelated untracked `PLAN.md` before approval recording; the approval diff is limited to `tasks/plan.md`, `tasks/todo.md`, `spec/capability-map.md`, and `docs/BACKLOG.txt`.
- [x] Human approval and technical ref `a6eda915c5279d7deb06354bc1e69e5ae549914a` are recorded in the final task records and approval commit.

**Dependencies:** Tasks 1–6.

**Files likely touched:**
- `tasks/plan.md`
- `tasks/todo.md`
- `spec/capability-map.md`
- `docs/BACKLOG.txt`

**Estimated scope:** Small — 4 record files.

## Checkpoint: Module complete

- [x] Every spec success criterion has command evidence; changelog validation and the full required check suite pass after the final record edit.
- [x] Independent security review has no unresolved Critical/Required findings and human approval is recorded at `a6eda915c5279d7deb06354bc1e69e5ae549914a`.
- [x] `make check`, live Forgejo integration, aggregate phase-close docs, B-71, and release work remain unclaimed and separately gated.
