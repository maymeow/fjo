# Implementation Plan: Variables CLI

Source spec: `spec/SPEC-variables.md`
Module id: `variables`
Status: complete — variables module approved; B-76 delta specification next
Task list: `tasks/todo.md`

The completed secrets plan and its human approval remain in Git history through `0c820f4`. It has no unchecked items, so replacing the default task files does not overwrite incomplete work.

## Overview

Deliver top-level `fjo variable list|get|set|delete` in small, test-first slices. Establish the two-field projection and catalog first, then list, the high-risk set input and POST/409-PUT behavior, get, delete, and finally module-local changelog, mutation evidence, full checks, and human review. Every slice keeps the branch buildable and tested; incomplete behavior is not merged.

## Architecture Decisions

- Use `internal/output.Variable` with exactly `name` and `value`; map API `ActionVariable.Data` to `Value` and leave owner/repository IDs API-only. Register `VariableFields` and its documentation catalog before list wiring.
- Use one CLI `NewView` for every output form: `cmdutil.OneLine` for names and `output.Sanitize` for values. Do not collapse multiline values in the projection; shared table/TSV cells retain their existing one-line rendering convention.
- Implement the approved input contract locally: exact `--body`, file/stdin/visible-prompt sources, trailing CR/LF trimming only outside `--body`, and empty values only through explicit `--body ""`. The omitted TTY prompt honors `CanPrompt`; explicit body/file/stdin sources remain independent of prompting permission. Reuse checked shared body-reading helpers where they fit without adding `--editor` or changing shared code.
- Detect POST HTTP 409 with `errors.As` to `*api.APIError` and `StatusCode == http.StatusConflict`, not conflict kind alone. Call PUT once with a `value`-only body and never send the optional rename `name`.
- Reuse `ResolveClient`, `RequireNames`, `CheckLimit`, `ConfirmAction`, `ReportAction`, JSON/table/pager helpers, and approved API methods. No shared helper, error-mapping, dependency, or transport changes.
- Wrap `output.AddJSONFlags` only inside the variable package so list/get flag parse failures retain the approved usage exit 10 despite Cobra construction order; shared error mapping remains unchanged.
- Ship command docs, the JSON catalog, and changelog fragments in this module. Aggregate close-out docs, B-76, live integration, and `make check` remain separate gates.

## Dependency Graph

```text
Task 1: projection + command group
  → Task 2: VariableFields + documentation catalog
  → Task 3: variable list and shared CLI harness
  → Task 4: set input validation + POST success
  → Task 5: POST 409 → one PUT fallback and path reports
  → Task 6: variable get
  → Task 7: confirmed variable delete
  → Task 8: changelog + mutation evidence + final checks + human review
```

The order is sequential because root registration, `variable.go`, documentation, and the test harness are shared. Set precedes get/delete so the highest-risk input and fallback behavior is proven early.

## Task List

### Foundation and list

- [x] Task 1: Add the two-field projection, sanitized view, and command group without `VariableFields` or subcommands.
- [x] Task 2: Publish `VariableFields` and its documentation catalog before any list implementation.
- [x] Task 3: Implement `variable list`/`ls` end to end and establish the shared CLI harness.

### Checkpoint: Foundation and list

- [x] Projection, catalog, list, sanitization, pagination, and structured-output tests pass.
- [x] `make fmt`, `make test`, `make lint`, and `make build` pass before mutation commands.

### Set mutation

- [x] Task 4: Implement all set input sources and validation plus POST success and Created reports.
- [x] Task 5: Add POST 409 detection, one value-only PUT fallback, Updated reports, and fallback error tests.

### Checkpoint: Set contract

- [x] Every input/empty/newline case and POST/PUT request sequence passes, including zero-request validation failures.
- [x] Format, full unit tests, lint, and build pass before get/delete.

### Read and delete commands

- [x] Task 6: Implement `variable get` with raw-value default and structured output.
- [x] Task 7: Implement confirmed `variable delete` with zero requests on refusal.

### Checkpoint: All commands

- [x] List/get/set/delete meet their command contracts and existing tests remain green.
- [x] Format, full unit tests, lint, and build pass before final close-out.

### Module close

- [x] Task 8: Add both changelog fragments, run fallback/projection/confirmation mutation probes, restore them, run final checks, and obtain independent and human module review.

### Checkpoint: Module complete

- [x] Every spec success criterion has command evidence and all mutations are restored green.
- [x] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit.
- [x] Human reviews the module before `phase-close` depends on it (approved at technical ref `2d51242`).

Full acceptance criteria and verification commands are in `tasks/todo.md`.

## Parallelization Opportunities

- No tasks within this module are safe to parallelize: they share root registration, `variable.go`, docs, and the CLI harness.
- B-76 may be specified separately, but its shared-client implementation must not be hidden in this module or run against the same working tree.
- `phase-close` starts only after variables human approval and the separate B-76 delta are complete.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Empty input or trailing newlines are handled inconsistently across sources | High | Pin exact source-specific tests first, including explicit empty `--body`, rejected empty file/stdin/prompt, and zero requests. |
| PUT runs for the wrong error or sends an accidental rename | High | Use `errors.As` plus `APIError.StatusCode == 409`, exact request-sequence/body tests, and a fallback mutation probe. |
| Multiline values or terminal controls are corrupted | High | Use `output.Sanitize` rather than `OneLine` for projection values; test multiline structured output, malicious controls, and a projection mutation. |
| Input helper work expands into shared code | Medium | Reuse checked body readers where they fit and keep variable-specific rules in `set.go`; stop for a delta if shared changes become necessary. |
| Delete sends a request without confirmation | High | Call `ConfirmAction` before `DeleteRepoVariable`; test decline/non-TTY zero requests and mutate the confirmation branch. |
| JSON catalog or docs drift | Medium | Land `VariableFields` and its catalog before list, update docs each slice, and run catalog guards plus full tests after every slice. |
| B-76 or aggregate close-out expands this module | High | Leave transport and aggregate docs untouched; track them only in their separate approved gates. |

## Definition of Done

A task is checked only when its acceptance criteria are met, new behavior tests failed before implementation and pass afterward, existing tests remain green, formatting and lint pass, and runtime behavior is exercised through the CLI harness. The module is complete only when all spec criteria, documentation, mutation probes, final checks, and human review are complete. `make check` and live Forgejo integration are not claimed here.

## Open Questions

None. Implementation starts only after the human approves this plan and `tasks/todo.md`.
