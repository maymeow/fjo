# Task List: Secrets CLI

Source spec: `spec/SPEC-secrets.md`
Plan: `tasks/plan.md`
Status: complete — secrets module and short-value delta approved; variables specification next

## Task 1: Metadata projection and command group

**Description:** Establish the metadata-only output model, sanitized CLI view helper, and top-level command group without adding mutation commands or the JSON field catalog yet.

**Acceptance criteria:**
- [x] `output.Secret` and `NewSecret` expose only `name` and `createdAt`; projection tests prove that no value field exists.
- [x] The CLI view helper applies `cmdutil.OneLine` to names, and `secret.NewCmd` is registered in the root command with help coverage.
- [x] No `SecretFields` variable, subcommand implementation, dependency, or shared-helper change is introduced in this slice.

**Verification:**
- [x] Write projection/root tests first and confirm they fail before implementation: `go test ./internal/output ./internal/cli/secret -run 'Test(SecretProjection|RootIncludesSecret)'`.
- [x] Tests pass after implementation: `go test ./internal/output ./internal/cli/secret`.
- [x] Regression checks pass: `make fmt`, `make test`, `make lint`, and `make build`.

**Dependencies:** None.

**Files likely touched:**
- `internal/output/secret.go`
- `internal/output/secret_test.go`
- `internal/cli/secret/secret.go`
- `internal/cli/secret/secret_test.go`
- `internal/cli/root.go`

**Estimated scope:** Medium — 5 files; root registration is tested from the external `secret_test` package, as in the webhook harness.

## Task 2: SecretFields schema and documentation catalog

**Description:** Publish the two-field JSON contract and its catalog before list wiring so every intermediate state passes the catalog guards. Command usage documentation arrives with list in Task 3.

**Acceptance criteria:**
- [x] `SecretFields` contains exactly `createdAt` and `name`, with tests rejecting any value-bearing field.
- [x] The field catalog is registered in `documentedJSONFieldCatalogs()` and `docs/commands.md` contains the matching `<!-- json-fields:SecretFields -->` entry.
- [x] `TestJSONFieldsDocumented` and `TestJSONFieldsCatalogTableComplete` pass without implementing list yet.

**Verification:**
- [x] Add the field/catalog tests first and confirm they fail before implementation: `go test ./internal/output -run 'Test(SecretFields|JSONFields)'`.
- [x] Tests pass after implementation: `go test ./internal/output`.
- [x] Regression checks pass: `make fmt` and `make test`.

**Dependencies:** Task 1.

**Files likely touched:**
- `internal/output/secret.go`
- `internal/output/secret_test.go`
- `internal/output/fields_docs_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Task 3: Secret list end to end

**Description:** Deliver repository-scoped metadata listing with table, pager, limit, JSON, jq, template, documentation, and list no-leak coverage.

**Acceptance criteria:**
- [x] `secret list`/`ls` implements `-R`, default limit 30 and validation, `--no-pager`, `NAME`/`CREATED` table output, and the empty state.
- [x] JSON, jq, and template use the sanitized metadata projection and only `SecretFields`; unexpected server `data`/`value` markers never appear in any output or debug stream.
- [x] List error mappings and `docs/commands.md` usage are covered, including control-character sanitization and missing timestamps.

**Verification:**
- [x] Write list tests first and confirm they fail before implementation: `go test ./internal/cli/secret -run 'TestSecretList'`.
- [x] Tests pass after implementation: `go test ./internal/cli/secret ./internal/output`.
- [x] Checkpoint checks pass: `make fmt`, `make test`, `make lint`, and `make build`.

**Dependencies:** Tasks 1–2.

**Files likely touched:**
- `internal/cli/secret/secret.go`
- `internal/cli/secret/list.go`
- `internal/cli/secret/list_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Checkpoint: List contract

- [x] Tasks 1–3 meet their acceptance criteria and the standing Definition of Done.
- [x] Projection, catalog, list, sanitization, and list no-leak tests pass.
- [x] `make fmt`, `make test`, `make lint`, and `make build` pass; stop on any failure before mutation commands.

## Task 4: Secret set end to end

**Description:** Deliver secure secret creation/update through the existing `ReadSecret` and approved API, with created/updated reports and proof that values cannot leak.

**Acceptance criteria:**
- [x] `secret set <name>` implements `-R` and `--body-file`, including omitted-file stdin/TTY behavior, explicit-empty rejection, empty-name validation, and unknown value flags with zero requests.
- [x] The command calls `ReadSecret` and `SetRepoSecret` once on the mutation path, sends the exact escaped path/private body, reports created versus updated only when err is nil, and preserves API error text and exit codes.
- [x] Success, server-echoed error, action output, and `--debug` no-leak tests pass; `docs/commands.md` documents the input contract.

**Verification:**
- [x] Write set tests first and confirm behavioral RED before implementation: `go test ./internal/cli/secret -run 'TestSecretSet(CreatedAndUpdated|Stdin)'` failed with the unregistered command and zero requests.
- [x] Tests pass after implementation: `go test ./internal/cli/secret -run 'TestSecretSet'` and `go test ./internal/cli/secret ./internal/output`.
- [x] Regression checks pass: `make fmt`, `make test`, `make lint` (0 issues), and `make build`; `./bin/fjo secret set --help` shows only the approved flags.

**Dependencies:** Task 3 (shared command group and CLI harness).

**Files likely touched:**
- `internal/cli/secret/secret.go`
- `internal/cli/secret/set.go`
- `internal/cli/secret/set_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Task 5: Secret delete end to end

**Description:** Deliver confirmed deletion with no request on refusal and no success report before the server succeeds.

**Acceptance criteria:**
- [x] `secret delete <name>` implements `-R` and `-y/--yes`, validates the name, and calls `ConfirmAction` before `DeleteRepoSecret`.
- [x] Declining and non-TTY refusal send zero requests; success uses the escaped path and reports only after HTTP 204, with API errors preserving text and exit codes.
- [x] `docs/commands.md` documents confirmation and errors, and output remains sanitized.

**Verification:**
- [x] Write delete tests first and confirm they fail before implementation: `go test ./internal/cli/secret -run 'TestSecretDelete'` failed with the unregistered command.
- [x] Tests pass after implementation: `go test ./internal/cli/secret -run 'TestSecretDelete'` and `go test ./internal/cli/secret ./internal/output`.
- [x] Regression checks pass: `make fmt`, `make test`, `make lint` (0 issues), and `make build`; `./bin/fjo secret delete --help` shows `-R` and `-y/--yes` only.

**Dependencies:** Task 4 (shared mutation test scenarios).

**Files likely touched:**
- `internal/cli/secret/secret.go`
- `internal/cli/secret/delete.go`
- `internal/cli/secret/delete_test.go`
- `docs/commands.md`

**Estimated scope:** Medium — 4 files.

## Task 6: Changelog and final verification

**Description:** Complete the module-local user/developer changelog, review the full diff against the spec, and run final no-leak, mutation, and project checks.

**Acceptance criteria:**
- [x] `changelog/6e-secrets.added.md` and `changelog/dev/6e-secrets.md` follow `changelog/README.md`; command docs and the SecretFields catalog are accurate and complete.
- [x] Every spec success criterion has evidence, including all no-leak scenarios and mutation probes for the created/updated branch and a deliberate projection leak.
- [x] Final format, unit, lint, race, and build checks pass; `make check` and live integration remain explicitly deferred to `phase-close`.

**Verification:**
- [x] Fragment validation passes: `scripts/changelog-assemble.sh --check`.
- [x] Focused and final checks pass on restored HEAD `5dc912a`: `go test ./internal/cli/secret ./internal/output`, `make fmt`, `make test`, `make lint` (0 issues), `make race`, and `make build`.
- [x] Both original mutations fail for the expected reason, are restored, and the affected tests rerun green; the final diff was inspected against `spec/SPEC-secrets.md` and unrun checks are recorded below and in the delta tasks.

**Dependencies:** Tasks 1–5.

**Files likely touched:**
- `changelog/6e-secrets.added.md`
- `changelog/dev/6e-secrets.md`
- `docs/commands.md`
- `tasks/plan.md`
- `tasks/todo.md`

**Estimated scope:** Medium — 5 files.

## Checkpoint: Module complete

- [x] All six tasks and every spec success criterion are met with command evidence.
- [x] All no-leak scenarios and both original mutation probes pass; restored code reruns green.
- [x] `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the last edit.
- [x] `make check` and live Forgejo 15/17 integration remain assigned to `phase-close`, not claimed here.
- [x] Human reviews the completed module before the next dependent module is implemented (approved at final HEAD `2223c48`).

## Delta Task 1: Short-value boundary tests

Source spec: `spec/SPEC-secrets-short-values.md` (approved in `eab97f7`)
Status: approved — complete

**Description:** Add test-first coverage for the confirmed short-value leak and the exact byte boundary before changing `secret set`.

**Acceptance criteria:**
- [x] One-, two-, and three-byte values are asserted to fail with exit 10, exactly `repository secret must be at least 4 bytes`, zero HTTP requests, and no value echo.
- [x] File, stdin, and hidden-prompt input paths are covered; the prompt path still calls `Password` exactly once and never calls the visible input prompt.
- [x] A four-byte value is accepted with one exact private-body request; multibyte cases prove that length is measured in bytes rather than runes.

**Verification:**
- [x] `go test ./internal/cli/secret -run '^TestSecretSetShortValues$' -v` failed before implementation: all nine short-value cases sent a PUT and leaked the fake-server echo; both four-byte boundary cases passed.
- [x] After Delta 2, the same focused test and `go test ./internal/cli/secret ./internal/output` pass green.

**Dependencies:** Approved short-value delta spec; original Tasks 1–5 remain unchanged.

**Files likely touched:** `internal/cli/secret/set_test.go` only.

## Delta Task 2: Minimum guard and contract documentation

Status: approved — complete

**Description:** Implement the approved module-local guard without changing shared helpers, and make every module-local contract document state the new minimum.

**Acceptance criteria:**
- [x] Immediately after the existing single `ReadSecret` call and before `ResolveClient`, `runSet` rejects `len(value) < 4` using `fjoerr.Usage("repository secret must be at least 4 bytes")`.
- [x] Accepted values retain the existing redactor registration, one `SetRepoSecret` call, request body, action reports, and error mappings; no shared file changes are made.
- [x] `spec/SPEC-secrets.md`, `docs/commands.md`, `changelog/6e-secrets.added.md`, and `changelog/dev/6e-secrets.md` explicitly document the four-byte minimum and reference the approved delta where appropriate.

**Verification:**
- [x] Delta 1 tests pass, followed by `go test ./internal/cli/secret ./internal/output` and `scripts/changelog-assemble.sh --check`.
- [x] `make fmt`, `make test`, `make lint` (0 issues), and `make build` pass before final delta verification; the final date-only fragment edit was followed by fragment and focused-test revalidation.

**Dependencies:** Delta Task 1.

**Files likely touched:** `internal/cli/secret/set.go`, `spec/SPEC-secrets.md`, `docs/commands.md`, `changelog/6e-secrets.added.md`, `changelog/dev/6e-secrets.md`.

## Delta Task 3: Mutation evidence and delta close

Status: implemented — human module review complete

**Description:** Prove the new guard and the original module’s critical branches are test-covered, restore all mutations, and complete the paused Task 6 verification without expanding scope.

**Acceptance criteria:**
- [x] Inverting the length guard from `< 4` to `>= 4` made all 11 boundary cases fail for the expected reasons; restoring it made `TestSecretSetShortValues` pass with no diff.
- [x] The original created/updated inversion swapped both action reports, and the deliberate projection leak exposed `list-data-LEAK-MARKER` in all six structured-output scenarios; both were restored and their affected tests rerun green with no diff.
- [x] The delta status is marked `implemented`, and the parent spec/task records reflect the approved minimum and actual evidence.
- [x] Human reviews the completed secrets module before any `variables` implementation (approved at final HEAD `2223c48`).

**Verification:**
- [x] `scripts/changelog-assemble.sh --check` passes.
- [x] After restoration: `go test ./internal/cli/secret ./internal/output`, `make fmt`, `make test`, `make lint` (0 issues), `make race`, and `make build` pass on HEAD `5dc912a`.
- [x] `make check` and live Forgejo 15/17 integration were not run and remain assigned to `phase-close`.

**Dependencies:** Delta Task 2 and original Tasks 1–5; original Task 6 closes only with this delta.

**Files likely touched:** `spec/SPEC-secrets-short-values.md`, `tasks/plan.md`, `tasks/todo.md`; no application code beyond Delta Task 2.

## Follow-ups

Non-blocking review findings left unchanged because they are outside the approved module and delta boundaries:

- The shared redactor still ignores values shorter than four bytes for other commands. Repository `secret set` now rejects those values locally; any shared redaction change needs its own spec and security review.
- Shared `client.JSON` drains nil-output response bodies without a bound, which also affects `DeleteRepoSecret`. No shared HTTP-client change was made here.
- Delete confirmation interpolates a raw user-supplied name (self-injection, consistent with existing commands), and `secret set` reads before repository resolution (UX only, matching the approved webhook pattern).
- The general structured-output documentation could clarify that secret names are normalized in every output form. The secret-specific behavior and tests already follow the approved spec.
