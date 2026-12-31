# Task List: Actions API

Source spec: `spec/SPEC-actions-api.md`
Plan: `tasks/plan.md`
Status: approved — Module review pending

## Task 1: Secret metadata, list, and delete

**Description:** Establish the new API file and test fixture, register the secret collection/item endpoints, and deliver the read/delete portion of the secret contract without exposing a value field.

**Acceptance criteria:**
- [x] `Secret`, `ListRepoSecrets`, and `DeleteRepoSecret` match the approved signatures; GET and DELETE endpoints are registered with stdlib methods.
- [x] Tests prove pagination/limits, metadata decoding, escaped item paths, HTTP 204 deletion, and classified error responses using `URL.EscapedPath()` where relevant.
- [x] The model and requests contain no secret value outside the later set operation’s private body, and existing registry/endpoint tests remain green.

**Verification:**
- [x] Write the focused tests first and confirm they fail before the implementation: `go test ./internal/api -run 'Test.*Secret'`.
- [x] Tests pass after implementation: `go test ./internal/api -run 'Test.*Secret'`.
- [x] Regression checks pass: `make fmt`, `make test`, and `make build`.

**Dependencies:** None.

**Files likely touched:**
- `internal/api/actions_vars.go`
- `internal/api/endpoints.go`
- `internal/api/actions_vars_test.go`

**Estimated scope:** Medium — 3 files.

## Task 2: Secret set and mutation status

**Description:** Deliver the secret write slice, including the exact private `data` payload and the distinction between HTTP 201 creation and HTTP 204 update.

**Acceptance criteria:**
- [x] `SetRepoSecret` sends PUT to the escaped secret item path with only the private `{"data": value}` payload.
- [x] HTTP 201 returns `created=true`, HTTP 204 returns `created=false`, and an unexpected success status returns an error without misreporting an update.
- [x] Tests cover exact payloads, 400/403/404 responses, response-body cleanup, and absence of the value from URLs and locally constructed errors.

**Verification:**
- [x] Write the status/payload tests first and confirm they fail before the implementation: `go test ./internal/api -run 'Test.*Secret'`.
- [x] Tests pass after implementation: `go test ./internal/api -run 'Test.*Secret'`.
- [x] Checkpoint checks pass: `make fmt`, `make test`, `make lint`, and `make build`.

**Dependencies:** Task 1.

**Files likely touched:**
- `internal/api/actions_vars.go`
- `internal/api/endpoints.go`
- `internal/api/actions_vars_test.go`

**Estimated scope:** Medium — 3 files.

## Checkpoint: Secret contract

- [x] Both secret slices meet their acceptance criteria and the standing Definition of Done.
- [x] Focused secret tests, `make test`, `make lint`, and `make build` pass.
- [x] Review the recorded requests and status handling; stop on any failure before starting variable work.

## Task 3: Variable model, list, and get

**Description:** Add the variable read slice while retaining Forgejo’s `data` field at the API layer; the CLI’s normalized `value` projection remains outside this module.

**Acceptance criteria:**
- [x] `ActionVariable`, `ListRepoVariables`, and `GetRepoVariable` match the approved signatures; list/get endpoints are registered.
- [x] Tests prove pagination/limits, `name`/`data`/`owner_id`/`repo_id` decoding, escaped detail paths, and classified errors.
- [x] List uses `List[ActionVariable]`, detail uses `ep.Method`, and no CLI output or rename behavior is added.

**Verification:**
- [x] Write the focused tests first and confirm they fail before the implementation: `go test ./internal/api -run 'Test.*Variable'`.
- [x] Tests pass after implementation: `go test ./internal/api -run 'Test.*Variable'`.
- [x] Regression checks pass: `make fmt`, `make test`, and `make build`.

**Dependencies:** Tasks 1–2 (sequential shared-file order).

**Files likely touched:**
- `internal/api/actions_vars.go`
- `internal/api/endpoints.go`
- `internal/api/actions_vars_test.go`

**Estimated scope:** Medium — 3 files.

## Task 4: Variable create, update, and delete

**Description:** Complete the API module with separate variable create/update methods and deletion, leaving the automatic 409 fallback to the later CLI module.

**Acceptance criteria:**
- [x] POST, PUT, and DELETE endpoints and methods match the approved contract; create/update send only private `{"value": value}` bodies and never the optional rename field.
- [x] Tests prove exact methods/escaped paths/payloads, empty-success handling, deletion, and 400/403/404/409 errors; the 409 retains its `APIError.StatusCode` for the future fallback.
- [x] No automatic retry, CLI behavior, new dependency, exported options field, or shared error-mapping change is introduced.

**Verification:**
- [x] Write the focused tests first and confirm they fail before the implementation: `go test ./internal/api -run 'Test.*(Secret|Variable)'`.
- [x] Final checks pass: `make fmt`, `make test`, `make lint`, `make race`, and `make build`.
- [x] Inspect the final diff against every success criterion in `spec/SPEC-actions-api.md`; record any unrun check rather than claiming it passed.

**Dependencies:** Task 3.

**Files likely touched:**
- `internal/api/actions_vars.go`
- `internal/api/endpoints.go`
- `internal/api/actions_vars_test.go`

**Estimated scope:** Medium — 3 files.

## Checkpoint: Module complete

- [x] All four tasks and every spec success criterion are met with command evidence.
- [x] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit.
- [x] `make check` and live Forgejo 15/17 integration remain explicitly assigned to `phase-close`, not claimed here.
- [ ] Human reviews the completed module before the next dependent module is implemented.
