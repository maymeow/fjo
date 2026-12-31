# Implementation Plan: Actions API

Source spec: `spec/SPEC-actions-api.md`
Module id: `actions-api`
Status: approved
Task list: `tasks/todo.md`

## Overview

Add the approved repository Actions secret and variable client to `internal/api`, with registered Forgejo 15/17 endpoints, private request payloads, focused `httptest` coverage, and no CLI behavior yet. Four vertical slices deliver secret reads/deletes, secret writes, variable reads, and variable writes in that order.

## Architecture Decisions

- Register endpoints in `internal/api/endpoints.go` with `endpoint(http.Method...)`, reusing `actionsRepoPath`; every client call passes `ep.Method`.
- Keep `Secret` metadata-only and retain `ActionVariable.Data` at the API layer. Use private request payload structs so no exported options fields are added before CLI consumers exist.
- Implement `SetRepoSecret` with `NewRequest`, `Do`, and `CheckResponse` so HTTP 201 and 204 can be distinguished. Do not change the shared `Client.JSON` signature.
- Keep variable creation and update as separate API methods. The approved automatic POST-to-PUT fallback on HTTP 409 belongs to the later `variables` module.
- Preserve existing error classification and response-body cleanup. Names are escaped only through `Endpoint.Expand`; no new validation or capability registry is introduced.

## Dependency Graph

```text
Task 1: secret list/delete foundation
  → Task 2: secret set/status handling
  → Task 3: variable list/get
  → Task 4: variable create/update/delete
  → final verification checkpoint
```

The order is sequential because every slice shares `actions_vars.go`, `endpoints.go`, and `actions_vars_test.go`. Later `secrets` and `variables` CLI modules may proceed in parallel only after this module is complete.

## Task List

### Secret slices

- [x] Task 1: Add secret metadata, list, and delete support.
- [x] Task 2: Add secret set with created/updated status handling.

### Checkpoint: Secret contract

- [x] Focused secret tests and the full unit suite pass.
- [x] Build and lint pass; secret payloads and status handling are reviewed before variable work.

### Variable slices

- [x] Task 3: Add variable model, list, and get support.
- [x] Task 4: Add variable create, update, and delete support.

### Checkpoint: Module complete

- [x] Focused variable tests and all spec success criteria pass.
- [x] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass.
- [ ] Human reviews the completed module before it is considered ready for the next module.

Full task acceptance criteria and verification commands are in `tasks/todo.md`.

## Parallelization Opportunities

- No tasks within this module are safe to parallelize: they edit the same files and build on earlier test fixtures.
- After this module lands, the approved map permits `secrets` and `variables` specification and implementation to proceed in parallel.
- Live Forgejo integration remains a `phase-close` activity, after both CLI consumers exist.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| `Client.JSON` discards the status needed to distinguish secret creation from update | High | Use the approved raw-request path only for `SetRepoSecret`; test 201, 204, unexpected success, cleanup, and error paths. |
| Secret or variable values leak through URLs, logs, or locally constructed errors | High | Send values only in private JSON bodies; assert escaped request paths and exact payloads; leave output/redaction golden tests to the CLI modules. |
| Encoded names are tested incorrectly because `URL.Path` decodes them | Medium | Assert `URL.EscapedPath()` in `httptest` handlers and cover spaces and slashes. |
| Registry, endpoint-method, duplicate-body, or unused-options tests reject the addition | Medium | Use registered endpoints and `ep.Method`, keep payloads private, share helpers where needed, and run the full suite after every slice. |
| A later 409 fallback cannot distinguish conflict from other error kinds | High | Preserve the classified `*api.APIError` and pin its status code in Task 4; do not alter the global error mapping. |

## Definition of Done

A task is checked only when its acceptance criteria are met, its new tests fail without the change and pass with it, existing tests remain green, formatting and lint pass, and the runtime behavior is exercised through `httptest`. The module is complete only after the final checkpoint and human review. Documentation of the exported contract already lives in the approved spec; user documentation remains deferred to `phase-close`.

## Open Questions

- Human review of the completed module is pending.
- B-76 in `docs/BACKLOG.txt` is open: cross-origin 307/308 redirects can resend request bodies. Shared redirect behavior was not changed under this spec and requires a separate human security decision.
