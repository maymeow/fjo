# Implementation Plan: Phase 6e close-out

Source spec: `spec/SPEC-phase-close.md` (approved by the human in conversation)
Authoritative task: `docs/PHASE6-TASKS.md` section `6e — Secrets, variables, closing`
Task list: `tasks/todo.md`
Status: implemented — Tasks 1–7 complete; final verification evidence is in `tasks/todo.md` Task 7 and PR #74
Branch: `agent/6e-secrets-variables`
PR: https://github.com/maymeow/fjo/pull/74

The completed B-76 plan and its evidence remain in Git history through `38be55e`. It has no unchecked items, so replacing the default task files does not overwrite incomplete work. All seven close-out tasks are now complete; their evidence is in `tasks/todo.md`.

## Overview

Complete only the existing `6e-secrets-variables` task. Add real Forgejo acceptance coverage for the already implemented secret and variable commands, finish aggregate documentation, record only evidence-backed phase completion, run the full checks, and update PR #74. Do not start another phase or reimplement completed commands.

## Architecture Decisions

- Use `docs/PHASE6-TASKS.md` and the approved `spec/SPEC-phase-close.md` as the scope contract. The approved capability map already places `phase-close` after `secrets`, `variables`, and B-76; no new capability map or module is needed.
- Add acceptance coverage in thin slices in `test/integration/actions_vars_test.go`: secret lifecycle, variable lifecycle, then permissions. Reuse `configured`, `envRunner`, `envRunnerToken`, `createAccount`, and the typed API client.
- Secret coverage is set/list/update/delete; no secret GET will be invented. Variable coverage also includes get and the live POST 409 to PUT fallback.
- Permission fixtures use a public user repository for 403/exit 11 and a private organization containing a private repository for hidden-org 404/exit 12. Verify that denied commands do not mutate server state.
- Treat the new integration tests as acceptance characterization of existing behavior. Record first-run results honestly. A live contradiction stops for a human decision; it is not hidden or fixed by weakening a test.
- Keep v0.3.0 as the latest released version in README/INSTALL. Describe Phase 6e as unreleased where needed; do not claim that v0.4.0 exists. INSTALL needs no feature-specific change, and that decision will be recorded in the development log.
- Tick `docs/PHASE6.txt` boxes only with evidence. B-71, the v0.4.0 tag/release, and unmet acceptance criteria remain unchecked with an explicit reason.
- The session is interactive (`AGENT_MODE` unset and `.agent/task.md` absent), so the unattended `.agent/status.md` workflow does not apply and the stale 6c file is not touched.

## Dependency Graph

```text
Task 1: secret lifecycle integration
  → Task 2: variable lifecycle integration
  → Task 3: permission integration
  → Task 4: aggregate documentation
  → Task 5: preliminary full verification
  → Task 6: PHASE6/changelog/task evidence
  → Task 7: final verification, commit, push, and PR #74 update
```

The slices are sequential because they share one integration file, one Docker harness, and one PR. Docker integration runs must never run in parallel.

## Task List

- [x] Task 1: Add real-Forgejo secret lifecycle and non-disclosure acceptance tests.
- [x] Task 2: Add real-Forgejo variable lifecycle and update-fallback acceptance tests.
- [x] Task 3: Add public 403 and hidden-org 404 permission acceptance tests.
- [x] Task 4: Finish command, compatibility, README, and INSTALL status decisions.
- [x] Task 5: Run preliminary complete `make check` and `make test-integration`.
- [x] Task 6: Record evidence in PHASE6, the development changelog, and task files.
- [x] Task 7: Rerun final checks, commit and push, and update PR #74.

### Checkpoint: Live acceptance

- [x] Tasks 1–3 pass on Forgejo 15.0.11 and 17.0.1; no contradiction required a human decision.

### Checkpoint: Documentation

- [x] Task 4 leaves no stale `planned` Phase 6e label and no claim that an uncreated release exists.

### Checkpoint: Phase 6e close-out

- [x] Tasks 5–7 have actual command evidence after the final record edit; PR #74 contains that evidence and the remaining human-only B-71/release steps. Post-push facts (HEAD equality and PR inspection) are recorded in PR #74 because they can only be known after this commit is pushed.

## Parallelization Opportunities

- Read-only documentation and integration audits already completed independently; their findings are incorporated above.
- Implementation and Docker verification are sequential. No second Forgejo run may overlap the active one.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Real Forgejo behavior contradicts the task specification | High | Preserve the failing result, record it in BACKLOG/PHASE6, and stop for a human decision instead of weakening the test. |
| Secret markers leak into output or debug logs | High | Assert marker absence on every applicable CLI result and avoid printing markers in failure messages. |
| Containers or disposable accounts remain after a run | Medium | Use the project cleanup trap, inspect its output, and stop any process started for verification. |
| Documentation claims an uncreated v0.4.0 release | Medium | Keep v0.3.0 as latest release and label Phase 6e unreleased; leave B-71/tag boxes unchecked. |
| Scope expands beyond 6e | High | Touch only the files named in `tasks/todo.md`; record unrelated findings as follow-ups. |

## Open Questions

None about scope or acceptance. The human approved this plan and task list in conversation; Task 1 may start.
