# Task List: Phase 6e close-out

Source spec: `spec/SPEC-phase-close.md` (implemented)
Plan: `tasks/plan.md`
Status: implemented — Tasks 1–7 complete
PR: https://github.com/maymeow/fjo/pull/74

## Checkpoint: Specification and plan

- [x] `spec/SPEC-phase-close.md` covers objective, commands, structure, style, testing, boundaries, success criteria, deferred work, and open questions.
- [x] The human approved the spec in conversation.
- [x] The human approved the plan and task list in conversation. Task 1 may start.

## Task 1: Secret lifecycle integration

**Description:** Add the integration build-tagged file and the first real-Forgejo acceptance slice for repository Actions secrets, reusing the existing runner and API helpers.

**Acceptance criteria:**
- [x] On Forgejo 15.0.11 and 17.0.1, secret set/create, list, update, and delete work through the real CLI; list metadata is correct and no value is exposed.
- [x] Invalid-name server 400 behavior is exit 1 with server text; `secret set --body ...` is rejected at parse time without creating a secret.
- [x] Non-TTY delete without `--yes` exits 10 and deletes nothing; deleting a missing secret exits 12.
- [x] No tested stdout, stderr, or `--debug` line contains the disposable secret marker. Raw secret readback returned HTTP 405; no secret GET was added.

**Verification:**
- [x] First live run passed on both versions: `GOFLAGS='-run=^TestSecretsAgainstForgejo$ -json' make test-integration` reported `TestSecretsAgainstForgejo` pass on 15.0.11 (0.83s) and 17.0.1 (0.66s). The jq filter emitted only test metadata and excluded raw output.
- [x] `gofmt` completed; compile-only `go test -tags=integration ./test/integration -run '^TestSecretsAgainstForgejo$' -count=1 -v` skipped as expected without live env; `go test ./internal/api ./internal/cli/secret` passed.
- [x] `go vet -tags=integration ./test/integration` and `./bin/golangci-lint-fjo run --build-tags integration ./test/integration` passed (0 issues). `git diff --check` passed and no `fjo-forgejo` containers remained.

**Dependencies:** Approved spec, plan, and task list.

**Files likely touched:**
- `test/integration/actions_vars_test.go` (new)

**Estimated scope:** Medium — one focused integration file.

## Task 2: Variable lifecycle integration

**Description:** Extend the same integration file with real variable create/list/get/update/delete coverage and the live POST 409 to one PUT fallback.

**Acceptance criteria:**
- [x] On both Forgejo versions, variable set/create, list, get, update, and delete work through the real CLI.
- [x] Structured output maps server `data` to public `value`; get returns the updated value after the live POST 409 fallback and list contains one logical variable.
- [x] Invalid-name behavior is exit 1 with server text; missing get/delete exits 12; non-TTY delete without `--yes` exits 10 and changes nothing.

**Verification:**
- [x] First live run passed on both versions: `GOFLAGS='-run=^TestVariablesAgainstForgejo$ -json' make test-integration` reported `TestVariablesAgainstForgejo` pass on 15.0.11 (0.57s) and 17.0.1 (1.12s). The jq filter emitted only test metadata and excluded raw output.
- [x] `gofmt` completed; compile-only `go test -tags=integration ./test/integration -run '^TestVariablesAgainstForgejo$' -count=1 -v` skipped as expected without live env; `go test ./internal/cli/variable` passed.
- [x] `go vet -tags=integration ./test/integration` and `./bin/golangci-lint-fjo run --build-tags integration ./test/integration` passed (0 issues). `git diff --check` passed and no `fjo-forgejo` containers remained.

**Dependencies:** Task 1.

**Files likely touched:**
- `test/integration/actions_vars_test.go`

**Estimated scope:** Medium — one focused integration file.

## Task 3: Permission integration

**Description:** Add real public-repository and hidden-organization permission fixtures for both new command groups.

**Acceptance criteria:**
- [x] A non-admin on a public repository receives exit 11 (403) for every applicable secret and variable list/read/write/delete operation.
- [x] An outsider receives exit 12 (404) for the same operations on a private repository inside a private organization.
- [x] Denied operations leave the seeded secret metadata and variable value unchanged, create no intruder values, and leak no secret marker.

**Verification:**
- [x] First live run passed on both versions: `GOFLAGS='-run=^TestActionsVarsPermissionsAgainstForgejo$ -json' make test-integration` reported `TestActionsVarsPermissionsAgainstForgejo` pass on 15.0.11 (2.86s) and 17.0.1 (2.36s). Nine denied commands per target returned the expected exit and admin-side state checks passed.
- [x] Compile-only `go test -tags=integration ./test/integration -run '^TestActionsVarsPermissionsAgainstForgejo$' -count=1 -v` skipped as expected without live env; `go test ./internal/api ./internal/cli/secret ./internal/cli/variable` passed.
- [x] `gofmt`, `go vet -tags=integration ./test/integration`, and `./bin/golangci-lint-fjo run --build-tags integration ./test/integration` passed (0 issues). `git diff --check` passed and no `fjo-forgejo` containers remained; account/repository/org cleanup is registered in the test.

**Dependencies:** Tasks 1–2.

**Files likely touched:**
- `test/integration/actions_vars_test.go`

**Estimated scope:** Medium — one focused integration file.

### Checkpoint: Live acceptance

- [x] Tasks 1–3 have actual passing evidence on Forgejo 15.0.11 and 17.0.1; no server/specification contradiction occurred.

## Task 4: Aggregate documentation

**Description:** Remove stale Phase 6e planning labels and align command/error documentation without claiming an uncreated release.

**Acceptance criteria:**
- [x] `docs/compatibility.md` marks repository secrets and variables supported on Forgejo 15 and 17, notes repo-only scope and no secret GET, and no longer says `planned` for Phase 6e.
- [x] `docs/commands.md` has consistent invalid-name/error-mapping documentation for both secrets and variables.
- [x] README describes Phase 6 as unreleased while keeping v0.3.0 as latest release. INSTALL kept its released-version examples unchanged; the no-change decision is recorded for Task 6.

**Verification:**
- [x] `scripts/changelog-assemble.sh --check`, `make test`, and `git diff --check` pass.
- [x] Manual diff inspection confirmed no v0.4.0 release claim and no org/user-scope promise; the Phase 6e `planned` grep returned no matches in the four documentation files.

**Dependencies:** Tasks 1–3 and their live evidence.

**Files likely touched:**
- `docs/commands.md`
- `docs/compatibility.md`
- `README.md`
- `INSTALL.md` (read-only decision; edit only if the approved labeling decision requires it)

**Estimated scope:** Medium — at most four documentation files.

### Checkpoint: Documentation

- [x] Task 4 leaves no stale `planned` Phase 6e label and no claim that an uncreated release exists.

## Task 5: Preliminary full verification

**Description:** Run the complete required checks on the implementation and documentation before writing final phase evidence.

**Acceptance criteria:**
- [x] `make check` passes, including formatting, vet, project linters, unit tests, race tests, and `govulncheck`.
- [x] The complete `make test-integration` suite passes on Forgejo 15.0.11 and 17.0.1, including all pre-existing integration tests.
- [x] `make build` and `scripts/changelog-assemble.sh --check` pass.

**Verification:**
- [x] The first `make check` attempt reached `govulncheck` and failed only because the binary was absent. After installing the project-declared `govulncheck v1.9.0` into ignored `bin/`, `PATH="$PWD/bin:$PATH" make check && make build && scripts/changelog-assemble.sh --check` passed completely, including `No vulnerabilities found`.
- [x] Full unfiltered `GOFLAGS='-json' make test-integration` exited 0. Metadata reported package pass on 15.0.11 (50.855s) and 17.0.1 (70.093s), 53 run / 56 pass / 0 fail, and all three new Actions tests passing on both versions. Raw output was excluded from the transcript.
- [x] No live contradiction or out-of-scope failure occurred. No `fjo-forgejo` containers remained, `git diff --check` passed, and the worktree contained only the preserved unrelated `PLAN.md`.

**Dependencies:** Tasks 1–4.

**Files likely touched:** none; this is a verification slice.

**Estimated scope:** Small — verification only.

## Task 6: Phase and changelog evidence

**Description:** Record only the evidence established by Tasks 1–5 and leave human-only or unmet items explicitly open.

**Acceptance criteria:**
- [x] `docs/PHASE6.txt` ticks implemented 6e items and only those acceptance criteria with evidence. B-71, tag/release, and every unmet criterion remain unchecked with a reason.
- [x] `changelog/dev/6e-phase-close.md` uses the actual write date `2027-01-01` from `2027-01-01T10:20:54.787Z` and records implemented close-out work and exact verification evidence without claiming B-71, release, or unrun checks.
- [x] `tasks/plan.md` and `tasks/todo.md` contain the same evidence and explicitly preserve the completed B-76 history in Git through `38be55e`.

**Verification:**
- [x] `scripts/changelog-assemble.sh --check` and `git diff --check` pass.
- [x] Manual checkbox audit found only the three intended open boxes: B-71 at line 205, the v0.4.0 tag at line 209, and the post-merge release criterion at line 227. Each names the separate human release PR as its reason.

**Dependencies:** Task 5.

**Files likely touched:**
- `docs/PHASE6.txt`
- `changelog/dev/6e-phase-close.md` (new)
- `tasks/plan.md`
- `tasks/todo.md`

**Estimated scope:** Medium — four record files.

## Task 7: Final verification and PR update

**Description:** Confirm the final saved state after the last record edit, commit and push the branch, and update the existing PR with only actual evidence.

**Acceptance criteria:**
- [x] After the final record edit, `make fmt`, `PATH="$PWD/bin:$PATH" make check`, `make build`, full unfiltered `GOFLAGS='-json' make test-integration`, `scripts/changelog-assemble.sh --check`, and `git diff --check` all pass.
- [x] The spec, plan, task records, integration tests, and documentation are committed in small Conventional Commits on `agent/6e-secrets-variables`; no force-push, merge, or approval is performed.

**Verification:**
- [x] The final full integration run passed on Forgejo 15.0.11 and 17.0.1 with no fail actions, and no `fjo-forgejo` containers remained. Exact command metadata is recorded in PR #74; raw output was excluded so disposable tokens were not printed.
- [x] `git diff --check` passed and the worktree contains only the preserved unrelated untracked `PLAN.md` besides the committed record edits.

**Delivery evidence (recorded in PR #74, not in this file):** push without force, local/remote HEAD equality, final status, and PR head/base/`needs human review: security` inspection can only be known after this commit is pushed, so PR #74 is their record. PR #74 contains the exact final commands/results; B-71, the v0.4.0 tag/release, and every unrun check remain explicit human follow-ups.

**Dependencies:** Task 6.

**Files likely touched:**
- All files from Tasks 1–6, committed in small logical slices

**Estimated scope:** Medium — final verification and delivery only.

### Checkpoint: Phase 6e close-out

- [x] Every applicable task acceptance criterion has command evidence after the final record edit.
- [x] B-71, v0.4.0 tag/release, other phases, and all unrun checks remain unclaimed and separately gated.
