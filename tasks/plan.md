# Implementation Plan: Secrets CLI

Source spec: `spec/SPEC-secrets.md`
Module id: `secrets`
Status: approved — short-value delta spec and plan approved; Delta 1–2 complete, Delta 3 in progress
Task list: `tasks/todo.md`

The completed `actions-api` plan remains in Git history; it has no unchecked items, so replacing the default task files does not overwrite incomplete work.

## Overview

Deliver top-level `fjo secret list|set|delete` in six small slices: metadata projection and command group, JSON schema/catalog, list, set, delete, then changelog and final verification. Every slice keeps the branch buildable and tested. Intermediate commits remain on the feature branch; incomplete commands are not merged.

## Architecture Decisions

- Use `internal/output.Secret` as the metadata-only schema and one sanitized CLI view helper for table, JSON, jq, and template output. No value field is introduced.
- Publish `SecretFields` and its documentation catalog before wiring list JSON so `TestJSONFieldsCatalogTableComplete` and `TestJSONFieldsDocumented` pass at every increment.
- Reuse `cmdutil.ReadSecret`, `ResolveClient`, `RequireNames`, `ConfirmAction`, `ReportAction`, and the factory redactor. Do not add a parallel input, confirmation, or output framework.
- Call the approved API once per mutation. Use the secret creation boolean only when its error is nil; do not add retry or fallback behavior.
- Ship command docs, the JSON catalog, and changelog fragments in this module. Aggregate close-out docs and live integration remain in `phase-close`; shared redirect behavior remains untouched for the separate B-76 delta spec.

## Dependency Graph

```text
Task 1: metadata projection + command group
  → Task 2: SecretFields schema + documentation catalog
  → Task 3: secret list end to end
  → Task 4: secret set end to end
  → Task 5: secret delete end to end
  → Task 6: changelog + final verification
```

The order is sequential because the command group, documentation, and test harness are shared. The separate `variables` module may proceed in parallel only after its own spec is approved and root/docs conflicts are coordinated.

## Task List

### Foundation and list

- [x] Task 1: Add the metadata projection and secret command group.
- [x] Task 2: Publish SecretFields and its documentation catalog.
- [x] Task 3: Implement `secret list` end to end.

### Checkpoint: List contract

- [x] Projection, catalog, list, sanitization, and list no-leak tests pass.
- [x] Format, full unit tests, lint, and build pass before mutation commands begin.

### Mutation commands and close

- [x] Task 4: Implement `secret set` end to end.
- [x] Task 5: Implement `secret delete` end to end.
- [ ] Task 6: Complete changelog fragments and final verification.

### Checkpoint: Module complete

- [ ] All spec success criteria and no-leak scenarios pass, including mutation probes.
- [ ] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit.
- [ ] Human reviews the module before the next dependent module is implemented.

Full acceptance criteria and verification commands are in `tasks/todo.md`.

## Parallelization Opportunities

- No tasks within this module are safe to parallelize: they share the command group, docs, and test harness.
- `variables` can be specified in parallel after this plan is approved, but implementation must coordinate `internal/cli/root.go`, `docs/commands.md`, and changelog fragments.
- B-76 and live Forgejo integration are separate gates, not parallel work hidden inside this module.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Input values or server-echoed values leak through output, errors, or `--debug` | High | Register input with `ReadSecret` before API calls; use one metadata-only projection; run success, error, list, JSON, template, and debug no-leak goldens plus a deliberate leak mutation. |
| Omitted and explicitly empty `--body-file` are confused, causing an unexpected prompt or stdin read | Medium | Check `Flags().Changed("body-file")` and reject an explicitly empty value before `ReadSecret`; test zero requests on validation failures. |
| Created/updated is misreported, especially when an API error accompanies a result | High | Use the API boolean only when err is nil; pin 201/204 action reports and mutate the branch during final verification. |
| Delete sends a request without confirmation | High | Call `ConfirmAction` before `DeleteRepoSecret`; assert zero requests on decline and non-TTY refusal. |
| JSON catalog or command docs drift and break the full suite | Medium | Land schema/catalog before list wiring, update command docs in each feature slice, and run catalog tests plus `make test` after every slice. |
| New helpers violate duplicate, import, formatting, or sanitization rules | Medium | Reuse `cmdutil`/`internal/output`, run focused tests and lint after every slice, and do not copy command packages. |
| Shared redirect work expands this module beyond its approved boundary | High | Leave transport code unchanged; track B-76 only in its separate delta spec. |

## Definition of Done

A task is checked only when its acceptance criteria are met, new behavior tests failed before implementation and pass afterward, existing tests remain green, formatting and lint pass, and runtime behavior is exercised through the CLI harness. The module is complete only when all spec criteria, documentation, no-leak scenarios, mutation probes, final checks, and human review are complete. `make check` and live Forgejo integration are not claimed here.

## Open Questions

None. Implementation starts only after the human approves this plan and `tasks/todo.md`.

## Approved Delta: Short-value redaction

Source spec: `spec/SPEC-secrets-short-values.md` (approved in `eab97f7`)
Status: spec and plan approved — Delta 1–2 complete, Delta 3 in progress

The confirmed three-byte server-echo leak is closed by rejecting values shorter than four bytes in `secret set`, immediately after the existing single `ReadSecret` call and before repository resolution. Shared `internal/logging` and `internal/cli/cmdutil` code remains unchanged. This delta must finish before the original Task 6 final verification and module approval; it does not start `variables`, B-76, or `phase-close` work.

### Delta task list

- [x] Delta 1: Add short-value and byte-boundary tests first, then confirm the short-value cases fail on the current implementation.
- [x] Delta 2: Add the four-byte minimum guard in `secret set` and update the parent spec, command docs, and both changelog fragments.
- [ ] Delta 3: Run the new guard mutation plus the original Task 6 mutation probes, restore every mutation, run all final checks, close the delta records, and obtain human module review.

### Delta dependency and verification

```text
Delta 1: boundary tests (RED)
  → Delta 2: minimal guard + contract documentation (GREEN)
  → Delta 3: mutation restoration + final checks + human review
  → original Task 6/module checkpoint
```

Delta 1 touches only `internal/cli/secret/set_test.go`. Delta 2 touches `internal/cli/secret/set.go`, `spec/SPEC-secrets.md`, `docs/commands.md`, `changelog/6e-secrets.added.md`, and `changelog/dev/6e-secrets.md`. Delta 3 touches only the delta/parent task records and the delta status line after evidence is complete.

Required evidence includes one-, two-, and three-byte rejection through file/stdin/prompt with exact exit 10 message, zero requests, and no echo; four-byte and multibyte byte-length boundaries; all pre-existing secret tests; the new guard mutation; the original created/updated and deliberate projection-leak mutations; `scripts/changelog-assemble.sh --check`; focused tests; and `make fmt`, `make test`, `make lint`, `make race`, and `make build`. `make check` and live Forgejo integration remain deferred.

### Delta open questions

None after spec approval. Implementation starts only after the human approves this delta plan and its task list; approval of the original secrets plan is not being requested again.
