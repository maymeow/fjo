# Spec: Secrets CLI — V1

Module id: `secrets`
Status: approved
Parent map: `spec/capability-map.md`
Implemented delta: `spec/SPEC-secrets-short-values.md` (four-byte minimum)
Dependencies: approved `actions-api` module and merged 6d `cmdutil.ReadSecret`

## Objective

Give repository administrators a top-level `fjo secret` command for listing metadata, creating or updating repository Actions secrets, and deleting them without exposing secret values. The command must make safe input the default, distinguish creation from update, require confirmation for deletion, and preserve the existing Forgejo error and output contracts.

Success is a repository-scoped CLI that works on Forgejo 15 and 17, exposes only `name` and `createdAt`, never accepts a secret value through argv or prints it to any output or debug stream, and ships its tests, command documentation, JSON catalog, and changelog together.

## Tech Stack

- Go, Cobra, and the existing `app.Factory`, `internal/cli/cmdutil`, and `internal/output` helpers.
- Approved API methods `ListRepoSecrets`, `SetRepoSecret`, and `DeleteRepoSecret` from `internal/api/actions_vars.go`.
- Merged 6d `cmdutil.ReadSecret`, `SecretSource`, and the factory redactor; no new input or redaction helper.
- Existing `output.JSONFlags`, table/pager helpers, `cmdutil.ConfirmAction`, and `cmdutil.ReportAction`.
- No new dependency, Forgejo SDK, capability branch, or shared HTTP-client change.

## Commands

Project verification commands:

```text
Build:          make build
Format:         make fmt
Unit tests:     make test
Focused tests:  go test ./internal/cli/secret ./internal/output
Race tests:     make race
Lint:           make lint
Full check:     make check
Integration:    make test-integration
```

`make check` and live Forgejo integration are final `phase-close` gates, not evidence claimed by this module alone.

CLI contract and examples:

```text
fjo secret list -R owner/repo --limit 30 --no-pager
fjo secret list -R owner/repo --json createdAt,name
fjo secret list -R owner/repo --json createdAt,name --jq '.[] | .name'
fjo secret list -R owner/repo --json createdAt,name --template '{{range .}}{{.name}}{{"\n"}}{{end}}'

fjo secret set TOKEN -R owner/repo --body-file ./token.txt
fjo secret set TOKEN -R owner/repo --body-file - < ./token.txt
fjo secret set TOKEN -R owner/repo < ./token.txt
fjo secret set TOKEN -R owner/repo

fjo secret delete TOKEN -R owner/repo --yes
```

The last `set` example uses a hidden prompt only on an interactive terminal. Non-interactive stdin is read when `--body-file` is omitted. No example places a value in argv or the environment.

## CLI Contract

### Command group and arguments

- Register `secret.NewCmd(f)` in `internal/cli/root.go` as top-level `fjo secret <command>`, with `list` (`ls` alias), `set`, and `delete` subcommands.
- Every command accepts `-R/--repo` through `cmdutil.AddRepoFlag`; repository selection otherwise follows the current repository/remotes through `cmdutil.ResolveClient`.
- `list` takes no positional arguments. `set <name>` and `delete <name>` take exactly one.
- Empty or whitespace-only names fail through `cmdutil.RequireNames` with usage exit 10 before any request. Name-format validation remains server-side: HTTP 400 prints the server text and exits 1.
- Organization and user scopes are not added.

### Flags

| Command | Flags and behavior |
|---|---|
| `list` | `-L/--limit` defaults to 30 and values below 1 are usage exit 10; `--no-pager`; `--json`, `--jq`, and `--template` through `output.AddJSONFlags`. |
| `set` | `--body-file <path>` names the input file; `-` means stdin. An explicitly empty `--body-file ""` is usage exit 10 rather than being treated as an omitted flag. No `--body`, `--value`, `--secret`, or other value-carrying flag exists. |
| `delete` | `-y/--yes` skips confirmation. Without it, `cmdutil.ConfirmAction` prompts on a TTY and refuses with usage exit 10 when prompting is unavailable. |

`--jq` and `--template` retain the shared requirements that `--json` be present and that they are mutually exclusive. Unknown value-carrying flags fail during Cobra parsing with usage exit 10 and no HTTP request.

### Input and mutation behavior

- `set` calls `cmdutil.ReadSecret` exactly once with noun `repository secret`. Omitted `--body-file` reads non-TTY stdin or opens a hidden TTY prompt; `--body-file -` reads stdin and is refused on a TTY. The helper’s 64 KiB cap, trailing-newline handling, empty-value rejection, and no-TTY prompt refusal remain unchanged. Immediately afterward, `set` rejects values shorter than 4 bytes with usage exit 10 and `repository secret must be at least 4 bytes`, before repository resolution or any request; length is measured in bytes under the approved short-value delta.
- The value is registered with `f.Redactor` before `SetRepoSecret` is called. The API is called once with the resolved owner, repository, name, and value; there is no retry or create/update fallback in the CLI.
- HTTP 201 reports `Created secret <name>` and HTTP 204 reports `Updated secret <name>` through `cmdutil.ReportAction`. The boolean returned by the API is used only when its error is nil.
- `delete` resolves the repository, confirms the name and repository through `ConfirmAction`, calls `DeleteRepoSecret` once, and reports `Deleted secret <name>` only after success. Declining or a non-TTY refusal sends no request.

### Output and JSON schema

Use one metadata-only projection for table, JSON, jq, and template output. `internal/output/secret.go` defines:

```go
// Secret is the normalized metadata of a repository Actions secret.
type Secret struct {
    Name      string     `json:"name"`
    CreatedAt *time.Time `json:"createdAt"`
}

// SecretFields lists the selectable fields for `secret list --json`.
var SecretFields = []string{"createdAt", "name"}

// NewSecret converts Forgejo metadata into its stable JSON schema.
func NewSecret(s api.Secret) Secret {
    return Secret{Name: s.Name, CreatedAt: s.CreatedAt}
}
```

A small CLI view helper sanitizes `Name` with `cmdutil.OneLine` before constructing this projection, and every output form uses that helper. No `data`, `value`, or other value field is added to the API model, output model, or field catalog.

- Table headers are `NAME` and `CREATED`. `cmdutil.TableTime` renders relative time on a TTY, RFC 3339 otherwise, and blank for a missing timestamp.
- An empty non-JSON list writes `repository <full-name> has no secrets` to stderr. JSON returns an empty array.
- `SecretFields` is registered in `documentedJSONFieldCatalogs()` and documented under `<!-- json-fields:SecretFields -->` in `docs/commands.md` in this module.
- `set` and `delete` have no JSON output flags; their action reports go to stderr only on a TTY through `ReportAction`.

### Errors and terminal safety

- Preserve existing API classification and server text: 400 → exit 1, 403 → exit 11, 404 → exit 12, and 409/422 → exit 13. Usage failures listed above exit 10.
- Server-provided names and messages pass through the existing sanitizing output/error boundaries. Table and all structured output forms use the sanitized metadata projection.
- The CLI defines no value-carrying flag and never places a secret value in argv or environment variables itself. Values are confined to request bodies and must not appear in URLs, query strings, logs, action reports, tables, JSON, jq, templates, errors, or `--debug` diagnostics.

## Project Structure

```text
internal/cli/secret/secret.go          → command group and shared view helper
internal/cli/secret/list.go            → metadata list, table, pager, JSON
internal/cli/secret/set.go             → validated ReadSecret input and create/update report
internal/cli/secret/delete.go          → confirmation and deletion
internal/cli/secret/*_test.go          → command, output, error, and no-leak tests
internal/cli/root.go                   → top-level registration
internal/output/secret.go              → metadata-only JSON model and SecretFields
internal/output/secret_test.go         → projection and field-catalog tests
internal/output/fields_docs_test.go    → SecretFields catalog registration
docs/commands.md                      → secret commands and SecretFields catalog
changelog/6e-secrets.added.md          → user-facing fragment
changelog/dev/6e-secrets.md            → internal development fragment
```

Do not copy another command package. Start from `cmdutil` and `internal/output`, adding only secret-specific wiring and projections. Aggregate compatibility/README/INSTALL updates, `docs/PHASE6.txt` checklist updates, and live integration files belong to `phase-close`.

## Code Style

Follow the existing `webhook` repository resolution and `sshkey` list/delete structure without duplicating their helpers. Exported identifiers have name-first GoDoc comments; command functions use `cmd.Context()`, API calls use the approved methods, and server strings are sanitized before output. Function bodies remain self-explanatory without “what” comments, and all returned errors—including response-body cleanup in shared code—remain checked.

## Testing Strategy

Use `httptest` servers and the `cli.Run`/`iostreams.Test` harness pattern from `internal/cli/webhook`, with fake credentials only. Write behavior tests before each implementation slice.

- **List:** table and empty state, limit and invalid limit, pager disabling, pagination through the approved API, JSON golden output, jq, template, missing timestamps, and control-character sanitization in every output form.
- **Set:** file and stdin input, hidden-prompt delegation, 201 versus 204 action reports, exact escaped path and private `data` request body, one request only, explicit empty `--body-file`, empty name, empty/oversized value, one-to-three-byte rejection and four-byte/UTF-8 boundaries, and unknown `--body`/`--value` flags with zero requests.
- **Delete:** `--yes`, accepted and declined prompts, non-TTY refusal with zero requests, success report, escaped name, and missing-name errors.
- **Errors:** table-driven 400/403/404 and 409/422 classification with server text and exit codes across the three commands; public-repository 403 and private-repository 404 fixtures are distinguished rather than normalized.
- **No-leak goldens:** a fake server returns an unexpected `data`/`value` marker during list, and `set` uses a distinct marker in success and error scenarios, including echoing that marker in a fake server error message to prove redactor coverage. Assert that table, JSON, jq, template, action output, errors, and `--debug` never contain either marker. Request-body recordings are test evidence only and are not CLI output.
- **Catalog/docs:** projection tests prove only `createdAt` and `name` are selectable; `TestJSONFieldsDocumented` and `TestJSONFieldsCatalogTableComplete` pass with the module’s documentation.
- Exercise every new branch and run focused tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build`. Use mutation probes for at least the created/updated branch and a deliberate value-projection leak. Live Forgejo 15/17 permission and lifecycle tests remain explicit `phase-close` evidence.

## Boundaries

- **Always:** use shared helpers; validate CLI input before requests; keep values out of argv/env/URLs/logs/output; register values with the redactor; sanitize server strings; preserve error mappings; write tests first; update command docs, JSON catalog, and changelog in this module; run all applicable checks.
- **Ask first:** new flags, scopes, JSON fields, dependencies, shared helper changes, error-mapping changes, or any shared HTTP-client/redirect change. B-76 requires its own approved delta spec.
- **Never:** add a value-carrying flag or secret GET; expose organization/user scopes; log or print a value; weaken redaction or tests; skip the JSON catalog; commit real credentials; change shared redirect behavior in this module.

## Success Criteria

- Top-level `fjo secret list|set|delete` is registered with the exact repository, argument, and flag contracts above.
- `list` shows only sanitized `NAME`/`CREATED` metadata and supports limit, pager, JSON, jq, and template behavior with `createdAt`,`name` as the only fields.
- `set` supports file/stdin/hidden-prompt input through `ReadSecret`, rejects value flags, explicit empty input flags, and values shorter than 4 bytes before requests, calls the API once for accepted values, and distinguishes created from updated.
- `delete` requires confirmation or `--yes`, sends nothing on refusal, and reports success only after deletion.
- Usage and API errors have the specified exit codes and preserve server text without terminal-control injection.
- No-leak goldens prove that neither an input value nor an unexpected server-returned value appears in any output or `--debug` stream.
- `SecretFields`, its documentation catalog, command docs, and both changelog fragments land together and all catalog tests pass.
- Focused tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass. No live integration or `make check` success is claimed here.

## Out of Scope (Deferred)

- `fjo variable` and its POST-to-PUT fallback — separate `variables` module.
- Organization/user scopes, `/user/actions/secrets`, secret value retrieval, and secret rename — B-70 or unsupported by Forgejo.
- B-76 cross-origin redirect handling — separate delta spec with security review before `phase-close`.
- Aggregate compatibility/README/INSTALL docs, `docs/PHASE6.txt` checklist, live Forgejo integration, `make check`, B-71, and release tagging — `phase-close` or separate human-led work.

## Open Questions

None. Empty-name behavior is resolved by `cmdutil.RequireNames`; server-side name errors remain HTTP 400 → exit 1. The documentation boundary was resolved by the approved map revision assigning module-local command docs, JSON catalogs, and changelog fragments to this module. The short-value redaction gap is resolved by the implemented four-byte minimum delta referenced above.
