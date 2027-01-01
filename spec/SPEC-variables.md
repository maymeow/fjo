# Spec: Variables CLI — V1

Module id: `variables`
Status: implemented
Parent map: `spec/capability-map.md`
Dependencies: approved `actions-api` module and completed `secrets` module conventions

## Objective

Give repository administrators a top-level `fjo variable` command for listing, reading, creating, updating, and deleting repository Actions variables. Variables are configuration values, not secrets: `--body` is allowed and list/get output intentionally includes values. The command must follow existing fjo repository, output, confirmation, sanitization, and error conventions while handling empty input explicitly and using Forgejo's create-then-update behavior safely.

Success is a repository-scoped CLI that works on Forgejo 15 and 17, exposes exactly `name` and `value` in its public projection, maps Forgejo's response field `data` to JSON field `value`, performs POST with PUT fallback only on HTTP 409, and ships tests, command documentation, JSON catalog, and changelog fragments together.

## Tech Stack

- Go, Cobra, and the existing `app.Factory`, `internal/cli/cmdutil`, and `internal/output` helpers.
- Approved API methods `ListRepoVariables`, `GetRepoVariable`, `CreateRepoVariable`, `UpdateRepoVariable`, and `DeleteRepoVariable` from `internal/api/actions_vars.go`.
- Existing `output.JSONFlags`, table/pager helpers, `cmdutil.ResolveClient`, `RequireNames`, `CheckLimit`, `ConfirmAction`, and `ReportAction`.
- Existing `cmdutil.ReadBody`/`output.BodyOptions` may be reused for explicit body sources where their semantics fit. Variable-specific omitted-input, prompt, empty-value, and trailing-newline rules remain in the variables package; do not add `--editor` through `output.AddBodyFlags`.
- No new dependency, Forgejo SDK, capability branch, shared error-mapping change, shared input/redactor change, or shared HTTP-client change.

## Commands

Project verification commands:

```text
Build:          make build
Format:         make fmt
Unit tests:     make test
Focused tests:  go test ./internal/cli/variable ./internal/output
Race tests:     make race
Lint:           make lint
Full check:     make check
Integration:    make test-integration
```

`make check` and live Forgejo integration are final `phase-close` gates, not evidence claimed by this module alone.

CLI contract and examples:

```text
fjo variable list -R owner/repo --limit 30 --no-pager
fjo variable list -R owner/repo --json name,value
fjo variable list -R owner/repo --json name,value --jq '.[] | .value'
fjo variable list -R owner/repo --json name,value --template '{{range .}}{{.name}}={{.value}}{{"\n"}}{{end}}'

fjo variable get TOKEN -R owner/repo
fjo variable get TOKEN -R owner/repo --json name,value

fjo variable set TOKEN -R owner/repo --body 'value'
fjo variable set TOKEN -R owner/repo --body ''
fjo variable set TOKEN -R owner/repo --body-file ./value.txt
fjo variable set TOKEN -R owner/repo --body-file - < ./value.txt
fjo variable set TOKEN -R owner/repo < ./value.txt
fjo variable set TOKEN -R owner/repo

fjo variable delete TOKEN -R owner/repo --yes
```

The last `set` example reads non-TTY stdin or opens a visible TTY prompt. No organization, user, or environment scope is added.

## CLI Contract

### Command group and arguments

- Register `variable.NewCmd(f)` in `internal/cli/root.go` as top-level `fjo variable <command>`, with `list` (`ls` alias), `get`, `set`, and `delete` subcommands.
- Every command accepts `-R/--repo` through `cmdutil.AddRepoFlag`; repository selection otherwise follows the current repository/remotes through `cmdutil.ResolveClient`.
- `list` takes no positional arguments. `get <name>`, `set <name>`, and `delete <name>` take exactly one.
- Empty or whitespace-only names fail through `cmdutil.RequireNames("variable", name)` with usage exit 10 before any request. Name-format validation remains server-side; API HTTP 400 preserves the server text and exits 1 under the approved error decision below.
- Organization, user, and environment scopes are not added.

### Flags

| Command | Flags and behavior |
|---|---|
| `list` | `-L/--limit` defaults to 30 and values below 1 are usage exit 10; `--no-pager`; `--json`, `--jq`, and `--template` through `output.AddJSONFlags`. |
| `get` | `--json`, `--jq`, and `--template` through `output.AddJSONFlags`; no pager flag is added for the single-value default output. |
| `set` | `--body <value>` and `--body-file <path>` are mutually exclusive; `--body-file -` means stdin. No `--update`, `--editor`, `--env-file`, or JSON output flags. |
| `delete` | `-y/--yes` skips confirmation. Without it, `cmdutil.ConfirmAction` prompts on a TTY and refuses with usage exit 10 when prompting is unavailable. No JSON output flags. |

Unknown flags, including `--update` and mutation-command `--json`, fail during Cobra parsing with usage exit 10 and no HTTP request. `--jq` and `--template` retain the shared requirements that `--json` be present and that they are mutually exclusive.

### `set` input behavior

- `--body` supplies the value directly and preserves it exactly, including an explicitly empty `--body ""` and leading/trailing newlines. This is the only source allowed to produce an empty value.
- `--body-file <path>` reads the named file; `--body-file -` reads stdin. An explicitly empty `--body-file ""` is usage exit 10 rather than an omitted flag. Explicit `-` is intentional and reads stdin even on a TTY; omitted flags are what select the TTY prompt.
- With neither flag, non-TTY stdin is read. On a TTY, a visible prompt calls `f.Prompter.Input("Paste your variable")` only when `f.IO.CanPrompt()` permits prompting; disabled prompts or redirected stdout produce usage exit 10 with `cannot prompt for the variable value when not running interactively` before any request. `Password` is never used because variables are not secret. Explicit body, file, and stdin sources do not require prompting permission.
- For file, stdin, and prompt input, trailing CR and LF characters are trimmed with the same `strings.TrimRight(raw, "\r\n")` rule as the existing secret input helper. Other whitespace and interior newlines are preserved. Empty input after trimming from any of these sources is usage exit 10 with `variable value must not be empty; pass --body "" to explicitly set an empty value`.
- `--body` together with `--body-file` is usage exit 10 with `--body and --body-file cannot be used together`. Source conflicts, invalid names, empty paths, and empty non-`--body` values are rejected before any HTTP request.
- No secret-specific 64 KiB cap, hidden prompt, or redactor registration is added. File/stdin reading uses the existing checked body-reader behavior. Forgejo retains special characters and normalizes line endings server-side; the CLI does not Base64-encode values.

### Mutation behavior

- `set` validates the name and input, resolves the repository, and calls `CreateRepoVariable` once with the escaped variable name and processed value. The request body is exactly the JSON `value` field.
- Only when that POST returns an API error whose concrete `*api.APIError.StatusCode` is HTTP 409, detected with `errors.As`, does the CLI call `UpdateRepoVariable` once with the same name and value. Kind `conflict` alone is insufficient because 422 shares that kind. There is no fallback for 400, 401, 403, 404, 422, network errors, or any other result.
- The fallback PUT body also contains only `value`; it must not contain the optional rename field `name`, `owner_id`, `repo_id`, or any other field. There is no retry or second fallback. A failed PUT returns its own sanitized error and ends the operation.
- POST success (the pinned 201 or 204 response) reports `Created variable <name>` through `cmdutil.ReportAction`. Successful fallback PUT reports `Updated variable <name>`. Reports occur only when the relevant error is nil, go to stderr only on a TTY, and are silent on non-TTY. Neither report nor CLI-added URL, query, or log metadata contains the value.
- `delete` resolves the repository, confirms the name and repository through `ConfirmAction`, calls `DeleteRepoVariable` once, and reports `Deleted variable <name>` only after success. Declining or a non-TTY refusal sends no request; declining exits 2 and non-TTY refusal exits 10.

### Output and JSON schema

`internal/output/variable.go` defines the complete public projection:

```go
// Variable is the normalized form of a repository Actions variable.
type Variable struct {
    Name  string `json:"name"`
    Value string `json:"value"`
}

// VariableFields lists the selectable fields for variable JSON output.
var VariableFields = []string{"name", "value"}

// NewVariable converts Forgejo's response to the stable JSON schema.
func NewVariable(v api.ActionVariable) Variable {
    return Variable{Name: v.Name, Value: v.Data}
}
```

- Forgejo `data` maps to public `value`. `owner_id` and `repo_id` remain API-only and never appear in the output model or field catalog. No `data`, timestamp, visibility, or selected-repository field is added.
- A small CLI `NewView` helper applies `cmdutil.OneLine` to `Name` and `output.Sanitize` to `Value` before every output form. `output.Sanitize` neutralizes terminal controls while preserving tabs and newlines; variable values must not be collapsed with `OneLine` in the projection itself.
- `list` uses headers `NAME` and `VALUE`. Shared table/TSV rendering applies its existing one-line cell convention, so whitespace in table cells is collapsed. JSON, jq, template, and default `get` retain line breaks subject only to control-character sanitization.
- Non-TTY lists are TSV without headers. An empty non-JSON list writes `repository <full-name> has no variables` to stderr; JSON returns `[]`.
- Default `get` writes the sanitized value followed by one newline, matching gh's value-only behavior. `get --json` emits one object, not an array. List/get JSON, jq, and template all use the same sanitized `NewView` projection and exactly `VariableFields`.
- `VariableFields` is registered in `documentedJSONFieldCatalogs()` and documented under `<!-- json-fields:VariableFields -->` in `docs/commands.md` in this module.
- `set` and `delete` have no JSON output flags; their action reports go through `ReportAction` only.

### Errors and terminal safety

- Preserve existing API classification and sanitized server text: 400 → exit 1, 403 → exit 11, 404 → exit 12, and 409/422 → exit 13. Command-generated usage failures exit 10 and delete cancellation exits 2. The initial POST 409 is the sole exception because it triggers the approved PUT fallback; a fallback PUT 409 exits 13.
- This intentionally resolves the `docs/PHASE6.txt` invalid-name wording in favor of the existing API mapping and the completed secrets module convention; aggregate PHASE6 documentation remains a `phase-close` responsibility.
- Server-provided names, values, and messages pass through existing sanitizing output/error boundaries. Table cells additionally follow the shared one-line convention. No terminal-control sequence from a server string may reach output unchanged.
- Variables are not secrets, so values are allowed in `--body`, list/get output, and server-provided error text. The CLI nevertheless adds no value to action reports, URLs, queries, or diagnostic metadata.

## Project Structure

```text
internal/cli/variable/variable.go       → command group and shared sanitized view
internal/cli/variable/list.go           → metadata/value list, table, pager, JSON
internal/cli/variable/get.go            → value-only default and structured get
internal/cli/variable/set.go            → validated input and POST/409-PUT mutation
internal/cli/variable/delete.go         → confirmation and deletion
internal/cli/variable/*_test.go         → command, output, error, and regression tests
internal/cli/variable/testdata/         → exact structured-output goldens
internal/cli/root.go                    → top-level registration
internal/output/variable.go             → two-field JSON model and VariableFields
internal/output/variable_test.go        → projection and field-catalog tests
internal/output/fields_docs_test.go     → VariableFields catalog registration
docs/commands.md                        → variable commands and VariableFields catalog
changelog/6e-variables.added.md         → user-facing fragment
changelog/dev/6e-variables.md           → internal development fragment
```

Do not copy the secrets command package wholesale. Start from shared helpers and add only variable-specific projection, input, and POST-fallback behavior. Aggregate compatibility/README/INSTALL updates, `docs/PHASE6.txt` checklist updates, and live integration files belong to `phase-close`.

## Code Style

Follow the existing secret/webhook repository resolution and output structure without duplicating shared helpers. Exported identifiers have name-first GoDoc comments; command functions use `cmd.Context()`, API calls use the approved methods and registered `ep.Method`, and server strings are sanitized before output. Function bodies remain self-explanatory without “what” comments, and all returned errors—including file closes and response-body cleanup in shared code—remain checked.

## Testing Strategy

Use `httptest` servers and the `cli.Run`/`iostreams.Test` harness pattern from the secrets/webhook modules, with fake credentials only. Write behavior tests before each implementation slice.

- **Projection:** exact `name`/`value` schema, `data`→`value`, omitted owner/repository IDs, control-character sanitization, and multiline preservation in structured output.
- **List:** TTY table and exact TSV, empty state and `ls`, default/limited pagination, invalid limit, JSON golden, TTY JSON, jq, template, debug, missing/malicious values, and zero requests on usage errors.
- **Get:** raw value and multiline output, exact JSON object, jq, template, escaped name, argument validation, sanitization, and error mappings.
- **Set:** every input source, visible rather than hidden prompt, source conflicts, explicit empty `--body`, rejected empty file/stdin/prompt, trailing CR/LF handling, exact escaped path and `value`-only bodies, POST 201/204 without PUT, POST 409 followed by one PUT, no fallback for other errors, PUT failure, TTY/non-TTY reports, unknown flags, and debug metadata.
- **Delete:** `--yes`, accepted/declined prompts, non-TTY refusal with zero requests, escaped name, success report only after success, and API errors.
- **Errors:** table-driven 400/403/404/409/422 classification with sanitized server text across the commands, keeping the initial set POST 409 fallback scenario separate.
- **Catalog/docs:** projection tests prove only `name` and `value` are selectable; `TestJSONFieldsDocumented` and `TestJSONFieldsCatalogTableComplete` pass with the module’s documentation.
- Exercise every new branch and run focused tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build`. Use mutation probes for at least the 409 fallback condition, the `data`→`value` projection, and delete confirmation. Live Forgejo 15/17 permission and lifecycle tests remain explicit `phase-close` evidence.

## Boundaries

- **Always:** use shared helpers where they fit; validate CLI input before requests; preserve the approved empty/newline semantics; sanitize server strings; keep values out of action reports/URLs/queries/diagnostic metadata; preserve error mappings; write tests first; update command docs, JSON catalog, and changelog in this module; run all applicable checks.
- **Ask first:** new flags (including `--update`), scopes, JSON fields, dependencies, shared helper changes, error-mapping changes, or any shared HTTP-client/redirect change. B-76 requires its own approved delta spec.
- **Never:** add organization/user/environment scopes; reuse secret hiding/redaction for variables; send a rename `name` in PUT; fall back on non-409 errors; print a value in action reports or CLI-added diagnostic metadata; weaken tests; skip the JSON catalog; commit real credentials; or claim aggregate/live verification in this module.

## Success Criteria

- Top-level `fjo variable list|get|set|delete` is registered with the exact repository, argument, and flag contracts above.
- `list` and `get` expose only sanitized `name`/`value`, with `data` mapped to `value`, the approved default forms, limit/pager behavior, and structured output through one projection.
- `set` implements every approved input source and empty/newline rule, sends exact `value`-only bodies, calls POST once, and calls PUT once only after POST HTTP 409, with path-appropriate reports only after success.
- `delete` requires confirmation or `--yes`, sends nothing on refusal, and reports success only after deletion.
- Usage and API errors have the approved exit codes and preserve sanitized server text without terminal-control injection.
- `VariableFields`, its documentation catalog, command docs, and both changelog fragments land together and all catalog tests pass.
- Focused tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass, with mutation evidence for fallback, projection, and confirmation. No live integration or `make check` success is claimed here.

## Out of Scope (Deferred)

- Organization, user, and environment scopes; `/user/actions/variables`; variable rename; and visibility/selected-repository management.
- `--update`, `--editor`, `--env-file`, dotenv import, and bulk set.
- Timestamp, visibility, selected-repository, owner-ID, or repo-ID output fields not required by the approved two-field projection.
- Secret-style hidden prompts, redactor registration, secret-specific size limits, and secret no-leak requirements.
- B-76 cross-origin redirect handling — separate delta spec with security review before `phase-close`.
- Aggregate compatibility/README/INSTALL docs, `docs/PHASE6.txt` checklist, live Forgejo integration, `make check`, B-71, and release tagging — `phase-close` or separate human-led work.

## Open Questions

None. The human approved the safe-explicit-empty input contract, exact `name`/`value` schema, automatic POST→PUT-on-409 without `--update` and with path-based reports, and preservation of the existing HTTP 400→exit 1 mapping. The spec additionally records the shared table whitespace convention, visible prompt text, and intentional explicit `-` behavior for review with this document.
