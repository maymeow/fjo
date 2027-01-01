# Task List: Variables CLI

Source spec: `spec/SPEC-variables.md`
Plan: `tasks/plan.md`
Status: complete — variables module approved; B-76 delta specification next

## Task 1: Projection and command group

**Description:** Establish the two-field output model, sanitized CLI view, and top-level command group without publishing `VariableFields` or implementing subcommands yet.

**Acceptance criteria:**
- [x] `output.Variable` and `NewVariable` expose only `name` and `value`, map `ActionVariable.Data` to `Value`, and leave owner/repository IDs out of the projection.
- [x] CLI `NewView` applies `cmdutil.OneLine` to names and `output.Sanitize` to values without collapsing multiline values; `variable.NewCmd` is registered at the root.
- [x] No `VariableFields` variable, subcommand implementation, dependency, or shared-helper change is introduced in this slice.

**Verification:**
- [x] `go test ./internal/output ./internal/cli/variable -run 'Test(VariableProjection|RootIncludesVariable)'` failed before implementation with undefined `NewVariable` and no non-test files in the command package.
- [x] After implementation, the focused tests, `go test ./internal/output ./internal/cli/variable`, `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass; built `variable --help` exits 0 and shows the group description.

**Dependencies:** None.

**Files likely touched:**
- `internal/output/variable.go`
- `internal/output/variable_test.go`
- `internal/cli/variable/variable.go`
- `internal/cli/variable/variable_test.go`
- `internal/cli/root.go`

**Estimated scope:** Medium — 5 files.

## Task 2: VariableFields schema and documentation catalog

**Description:** Publish the exact two-field JSON contract and catalog before list wiring so every intermediate state passes the catalog guards.

**Acceptance criteria:**
- [x] `VariableFields` contains exactly `name` and `value`, with tests rejecting `data`, owner/repository IDs, and other unapproved fields.
- [x] The catalog is registered in `documentedJSONFieldCatalogs()` and `docs/commands.md` contains the matching `<!-- json-fields:VariableFields -->` entry.
- [x] `TestJSONFieldsDocumented` and `TestJSONFieldsCatalogTableComplete` pass without implementing list yet.

**Verification:**
- [x] `go test ./internal/output -run 'Test(VariableFields|JSONFields)'` confirmed three RED gates: undefined `VariableFields`, missing catalog registration, then missing `<!-- json-fields:VariableFields -->` documentation.
- [x] After implementation and documentation, the focused tests, `go test ./internal/output`, `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass.

**Dependencies:** Task 1.

**Files likely touched:**
- `internal/output/variable.go`
- `internal/output/variable_test.go`
- `internal/output/fields_docs_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Task 3: Variable list end to end

**Description:** Deliver repository-scoped listing with table/TSV, pager, limit, structured output, sanitization, empty state, and the shared harness used by later command tests.

**Acceptance criteria:**
- [x] `variable list`/`ls` implements `-R`, default limit 30 and validation, `--no-pager`, NAME/VALUE output, automatic pagination, and `repository <full-name> has no variables` / JSON `[]` empty forms.
- [x] JSON, jq, template, and debug use the sanitized two-field projection; multiline structured values and malicious server controls follow the spec.
- [x] `docs/commands.md` documents list behavior and the exact JSON catalog.

**Verification:**
- [x] `go test ./internal/cli/variable -run 'TestVariableList'` failed before implementation with the missing subcommand and zero requests.
- [x] After implementation, `go test ./internal/cli/variable ./internal/output` passes, including exact multiline JSON/jq/template and shared table/TSV whitespace behavior.
- [x] Checkpoint checks pass: `make fmt`, `make test`, `make lint` (0 issues), and `make build`; built list help exposes only approved flags.

**Dependencies:** Tasks 1–2.

**Files likely touched:**
- `internal/cli/variable/variable.go`
- `internal/cli/variable/list.go`
- `internal/cli/variable/list_test.go`
- `internal/cli/variable/testdata/list.json.golden`
- `docs/commands.md`

**Estimated scope:** Medium — 5 files.

## Checkpoint: Foundation and list

- [x] Tasks 1–3 meet their acceptance criteria and the standing Definition of Done.
- [x] Projection, catalog, list, sanitization, pagination, and structured-output tests pass.
- [x] `make fmt`, `make test`, `make lint`, and `make build` pass before mutation commands.

## Task 4: Set input and POST success

**Description:** Implement the complete variable-specific input contract and the initial CreateRepoVariable path. POST 409 fallback is deliberately left for Task 5 and is not final module behavior.

**Acceptance criteria:**
- [x] `variable set <name>` implements `-R`, exact `--body`, `--body-file`/stdin, omitted non-TTY stdin, and visible TTY `Input("Paste your variable")`; source conflicts and invalid names fail before requests.
- [x] `--body` is preserved exactly and alone may be empty; file/stdin/prompt trim trailing CR/LF and reject empty results with the approved message; explicit empty `--body-file` and unknown flags fail with zero requests.
- [x] POST success sends one escaped-path, `value`-only request and reports `Created variable <name>` only on a TTY; non-TTY success is silent.

**Verification:**
- [x] `go test ./internal/cli/variable -run 'TestVariableSet(Input|Post)'` failed before implementation with the missing subcommand and zero requests.
- [x] After implementation, those tests and `go test ./internal/cli/variable ./internal/output` pass; no interim 409 behavior was pinned.
- [x] `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass before Task 5; built set help exposes only `--body`, `--body-file`, and `-R`.

**Dependencies:** Task 3 (shared command group and CLI harness).

**Files likely touched:**
- `internal/cli/variable/variable.go`
- `internal/cli/variable/set.go`
- `internal/cli/variable/set_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Task 5: POST 409 fallback and set errors

**Description:** Complete set with the approved single PUT fallback, path-based Updated reports, and full mutation error behavior.

**Acceptance criteria:**
- [x] Only a concrete APIError with StatusCode 409 after POST triggers exactly one UpdateRepoVariable call; 400/403/404/422/network/other errors never fall back.
- [x] POST and PUT bodies contain only `value`, never rename `name` or owner/repository IDs; PUT failure returns its sanitized error with no further request.
- [x] Successful fallback reports `Updated variable <name>` only on a TTY; initial POST success keeps Created reports, and set API errors preserve approved exit codes/server text.

**Verification:**
- [x] `go test ./internal/cli/variable -run 'TestVariableSet(Fallback|Errors)'` failed before implementation: fallback cases stopped after POST and every PUT scenario was missing.
- [x] After implementation, all `TestVariableSet` tests and `go test ./internal/cli/variable ./internal/output` pass.
- [x] Checkpoint checks pass: `make fmt`, `make test`, `make lint` (0 issues), and `make build`; built set help exposes only the approved flags.

**Dependencies:** Task 4.

**Files likely touched:**
- `internal/cli/variable/set.go`
- `internal/cli/variable/set_test.go`
- `docs/commands.md`

**Estimated scope:** Small — 3 files.

## Checkpoint: Set contract

- [x] Every input/empty/newline case and POST/PUT request sequence passes, including zero-request validation failures.
- [x] Format, full unit tests, lint, and build pass before get/delete.

## Task 6: Variable get end to end

**Description:** Deliver single-variable reads with gh-style raw-value default output and the same sanitized two-field structured projection as list.

**Acceptance criteria:**
- [x] `variable get <name>` implements `-R`, exact argument/name validation, escaped-path GET, and sanitized raw value plus one newline by default, including multiline values.
- [x] `--json` emits one object and jq/template use only `name`/`value` through `NewView`; no pager or unapproved fields are added.
- [x] Missing names, 400/403/404/409/422 errors, malicious server strings, and `docs/commands.md` behavior match the spec.

**Verification:**
- [x] `go test ./internal/cli/variable -run 'TestVariableGet'` failed before implementation with the missing subcommand and zero requests.
- [x] Unknown-flag tests for list and get also failed with exit 1 before the variable-local flag-handler wrapper; both now exit 10 with zero requests, and the missing `--json` fields diagnostic is preserved.
- [x] After implementation, `go test ./internal/cli/variable ./internal/output`, `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass; built get help exposes only the approved flags.

**Dependencies:** Tasks 1–3 and the established shared view/harness; independent of set internals.

**Files likely touched:**
- `internal/cli/variable/variable.go`
- `internal/cli/variable/get.go`
- `internal/cli/variable/get_test.go`
- `internal/cli/variable/list.go`
- `internal/cli/variable/list_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 6 files.

## Task 7: Variable delete end to end

**Description:** Deliver confirmed deletion with no request on refusal and no success report before the server succeeds.

**Acceptance criteria:**
- [x] `variable delete <name>` implements `-R` and `-y/--yes`, validates the name, and calls `ConfirmAction` before `DeleteRepoVariable`.
- [x] Declining and non-TTY refusal send zero requests; success uses the escaped path and reports `Deleted variable <name>` only after success, with non-TTY silence.
- [x] API errors preserve sanitized text/exit codes, output remains sanitized, and `docs/commands.md` documents confirmation.

**Verification:**
- [x] `go test ./internal/cli/variable -run 'TestVariableDelete'` failed before implementation with the missing subcommand, no prompts, and zero requests.
- [x] After implementation, `go test ./internal/cli/variable ./internal/output` passes, including accepted/declined prompts, --yes prompt skipping, and zero-request refusals.
- [x] Checkpoint checks pass: `make fmt`, `make test`, `make lint` (0 issues), and `make build`; built delete help exposes `-R` and `-y/--yes` only, and group help lists all four commands.

**Dependencies:** Task 3 shared harness and Task 5 mutation error scenarios.

**Files likely touched:**
- `internal/cli/variable/variable.go`
- `internal/cli/variable/delete.go`
- `internal/cli/variable/delete_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Checkpoint: All commands

- [x] List/get/set/delete meet their command contracts and existing tests remain green.
- [x] Format, full unit tests, lint, and build pass before final close-out.

## Task 8: Changelog and final verification

**Description:** Complete module-local user/developer changelog, review the full diff against the spec, and run final mutation and project checks before human review.

**Acceptance criteria:**
- [x] `changelog/6e-variables.added.md` and `changelog/dev/6e-variables.md` follow `changelog/README.md`; command docs and the VariableFields catalog are accurate and complete.
- [x] Every spec success criterion has evidence, including mutation probes for the 409 fallback condition, `data`→`value` projection, and delete confirmation; all mutations are restored and affected tests rerun green.
- [x] Final format, unit, lint, race, and build checks pass; `make check` and live integration remain explicitly deferred to `phase-close` and B-76 remains separate.

**Verification:**
- [x] `scripts/changelog-assemble.sh --check` passes.
- [x] The 409→422 status, `Data`→`Name` projection, and forced-confirmation mutations each failed for the expected reason; HEAD restoration and affected focused reruns passed with no production diff.
- [x] POST/PUT 401 regression cases pass with exit 4 and exact request counts; approved API pagination tests and the CLI limit-stop test cover both pagination directions.
- [x] Independent review's Required prompt finding was reproduced RED for mixed TTY and `FJO_PROMPT_DISABLED` (prompt plus POST), then fixed with a `CanPrompt` guard; exact refusal/zero requests and the explicit-dash control pass.
- [x] After the last edit and restoration: `go test ./internal/cli/variable ./internal/output`, `make fmt`, `make test`, `make lint` (0 issues), `make race`, and `make build` pass; built group help lists all four commands.
- [x] The spec is marked `implemented` after behavior verification, every spec line is traced to evidence, and unrun checks are recorded.
- [x] Independent re-review at `2d51242` completed: both read-only reviewers approved with no unresolved Critical/Required findings; non-blocking notes remain recorded for human follow-up.
- [x] Human module review completed at technical ref `2d51242` before `phase-close` depends on it.

**Dependencies:** Tasks 1–7.

**Files likely touched:**
- `changelog/6e-variables.added.md`
- `changelog/dev/6e-variables.md`
- `docs/commands.md`
- `internal/cli/variable/set.go`
- `internal/cli/variable/set_test.go`
- `spec/SPEC-variables.md`
- `tasks/plan.md`
- `tasks/todo.md`

**Estimated scope:** Medium — 8 files.

## Checkpoint: Module complete

- [x] Every spec success criterion is met with command evidence.
- [x] All eight tasks, including independent and human review, are complete.
- [x] All mutation probes fail for the expected reason, are restored, and affected tests rerun green.
- [x] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit.
- [x] `make check` and live Forgejo 15/17 integration remain assigned to `phase-close`, not claimed here.
- [x] Human reviews the completed module before the next dependent module is implemented (approved at technical ref `2d51242`).
