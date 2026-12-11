# AGENTS.md

Instructions for AI coding agents working on `fjo`.

## Project

- `fjo` is a Go CLI (module `github.com/maymeow/fjo`); the entry point is `cmd/fjo`.
- All application code lives under `internal/` (`api`, `cli/...`, `config`, `git`, `iostreams`, `output`, ...).
- `tools/fmtwrite` and `tools/termsanitize` are separate Go modules holding custom golangci-lint plugins. They are not part of the `fjo` build.

## Commands

| Task | Command |
|---|---|
| Build | `make build` |
| Unit tests | `make test` |
| Race tests | `make race` |
| Format | `make fmt` |
| Lint | `make lint` |
| Full release check | `make check` |
| Integration tests (Docker) | `make test-integration` |

- `make lint` builds `bin/golangci-lint-fjo` (golangci-lint v2.15.0 with project plugins, see `.custom-gcl.yml`) and runs it. Do not run plain `golangci-lint run`; it does not know the `fmtwrite` linter and fails.
- Run `make fmt`, `make test` and `make lint` before you call a change done.

## Git workflow

- **Never work on `main`.** Do not commit to `main` and never push to it directly.
- Before making any change, check the current branch (`git branch --show-current`). If it is `main`, create a new branch first (e.g. `git switch -c phase-3d-pr-write`).
- Changes reach `main` only through a reviewed pull request.

## Shared helpers

- Helpers used by more than one command package live in `internal/cli/cmdutil` (`AddRepoFlag`, `JSONOptions`, `TableOptions`, `Page`, `OpenBrowser`, `OneLine`, `ReportAction`, `CheckClobberFlags`, `RequireDir`, `StreamError`, `ReadBody`, `ResolveMilestoneID`, `ResolveUserLogins`, ...); formatting helpers live in `internal/output`. Check both before writing a new helper.
- Do not create a new command package by copying an existing one. Start from the shared helpers and add only what is specific to the new commands.
- `forbidigo` rejects direct `output.WriteOptions`, `output.TableOptions`, `output.ResolvePager`, and `os.{Stdout,Stderr,Stdin,Getenv,LookupEnv}` use in command packages outside `cmdutil`.
- `TestNoDuplicateFunctions` (`internal/cli/duplicates_test.go`) fails when two functions in `internal/` have identical bodies (ignoring local variable and parameter names). Move the helper to a shared package instead. Only when the functions must stay separate, add them to `allowedDuplicates` with a comment giving the reason.
- Do not add fields to `internal/api` `*Options` / `*Search` structs until a CLI command assigns them. `TestAPIOptionsFieldsUsedByCLI` fails on unused fields; allowlist only with a reason in `allowedUnusedOptionsFields`.

## Writing output and data

- **CLI output** goes through `f.IO.Out` / `f.IO.ErrOut` (`internal/iostreams`). `fmt.Fprint*` is fine there; errcheck ignores `fmt.Fprint*` on purpose.
- **Never use `fmt.Fprint`, `fmt.Fprintf` or `fmt.Fprintln` to write to a file (`*os.File`), a network connection (`net.Conn`) or an HTTP response (`http.ResponseWriter`).** Those errors matter (full disk, broken connection) and would go unnoticed. Use one of:
  - `f.Write(...)` / `io.WriteString(...)` and check the error,
  - `io.Copy(dst, src)` and check the error,
  - a `bufio.Writer` (`fmt.Fprintf(bw, ...)` is allowed) followed by a checked `bw.Flush()`.
- The `fmtwrite` linter enforces this. Test files are exempt (fake HTTP servers in tests may use `fmt.Fprint(w, ...)`).
- Wrap server-provided strings from `internal/api` in `cmdutil.OneLine` or `output.Sanitize` before writing them to CLI output, or pass them to `cmdutil.ReportAction` (which sanitizes). The `termsanitize` linter enforces this in `internal/cli/`.

## Lint rules to keep in mind

- `make lint` must report no new issues in code you added or changed. Fix the cause; do not add `//nolint` just to make it pass.
- Check every returned error, including `Close`, `os.Remove` and `_ = fn()` (errcheck with `check-blank`). Do not silence errors without a reason.
- Every `//nolint` must name the linter and give a reason: `//nolint:gosec // reason`.
- Pass a `context.Context` to HTTP requests and external commands (noctx); always close `resp.Body` (bodyclose).
- Compare errors with `errors.Is` / `errors.As`, not `==` or type assertions (errorlint).
- Use `http.MethodGet`, `http.StatusNotFound`, etc. instead of string and number literals (usestdlibvars). Register API endpoints with `endpoint(http.MethodGet, …)` / `endpointSince(major, http.MethodGet, …)` — `TestEndpointRegistryUsesStdlibMethods` fails on `"GET"` literals there because usestdlibvars does not see those helpers.
- When calling `Client.JSON` / `Client.NewRequest` with a registered `Endpoint`, pass `ep.Method` (not `"GET"` or `http.MethodGet`); `TestJSONUsesEndpointMethod` fails on restated methods beside `ep.Expand`.
- `unsafe` is forbidden; `internal/api` must not import `internal/cli` (depguard).

## Documentation

- User documentation lives in `docs/` (`commands.md`, `authentication.md`, `compatibility.md`, `architecture.md`, `development.md`). When you change a command's behaviour, flags or output, update the relevant page in the same change. New or renamed `--json` fields in `output.*Fields` must appear under the matching `<!-- json-fields:Name -->` catalog in `docs/commands.md` (`TestJSONFieldsDocumented`).
- `docs/IMPLEMENTATION.txt` is the specification; follow it.
- **Changelogs are written as fragments, never into `CHANGELOG.md` or `docs/CHANGELOG.txt` directly** (those two files are only changed by `scripts/changelog-assemble.sh` at release). Format and naming: `changelog/README.md`. Use `<slug>` = task id + short slug (e.g. `5e-run-artifacts`) so two branches never pick the same name.
  - **User-facing** (`CHANGELOG.md`, [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)): add `changelog/<slug>.<added|changed|fixed|removed>.md` with Markdown bullets for every user-visible change. Write it from the user's point of view; internal refactors and lint fixes do not belong here.
  - **Internal development log** (`docs/CHANGELOG.txt`): add `changelog/dev/<slug>.md` recording what was actually implemented, starting with the `## YYYY-MM-DD — <title>` line. The log has no "Current status" block.
  - `scripts/changelog-assemble.sh --check` validates the fragments; `make test` runs it.
- **`docs/BACKLOG.txt`**: new ideas, scope changes, open decisions and unfinished work go here, never into code comments.

## Code Commenting & Clean Code Rules

- **No "what" comments:** Do not write comments inside function bodies explaining what the code is doing. Code must be self-explanatory.
- **Refactor instead of explaining:** If you feel the need to explain complex logic, refactor instead: extract smaller functions with descriptive names and use clear variable identifiers.
- **Short "why" comments are allowed:** A one-line comment inside a function body is allowed only when it explains a non-obvious reason the code cannot express (e.g. why an error is deliberately ignored, why an external command is safe).
- **No workaround or "slop" comments:** Never leave `TODO`, `FIXME`, `HACK`, `WORKAROUND` or `TEMP` comments (enforced by godox), nor comments justifying anti-patterns, temporary fixes or race conditions. Fix the root cause or handle errors properly; record unfinished work in `docs/BACKLOG.txt`.
- **No commented-out code:** Never leave dead or commented-out code in any file (enforced by gocritic `commentedOutCode`).
- **Allowed comments:** Apart from the "why" comments above, only these are allowed:
  - GoDoc comments directly above exported types, constants, variables, interfaces and functions, starting with the name (`// Client talks to ...`); required for every exported identifier (enforced by godoclint),
  - doc comments above unexported functions and types when their contract is not obvious from the name and signature (same `// name ...` form),
  - package comments above the `package` clause (`// Package api implements ...`) (enforced by godoclint),
  - compiler directives (`//go:build`, `//go:generate`, `//go:embed`),
  - `//nolint:<linter> // <reason>`,
  - `// want ...` annotations in analyzer testdata (`tools/*/testdata`).
