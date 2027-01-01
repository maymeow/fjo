## 2027-01-01 — Phase 6e: repository Actions variables
Phase: 6e
Spec: §5.8, §9, §10, §13; spec/SPEC-variables.md; spec/capability-map.md

Added:
- `internal/output/variable.go`: the exact `name`/`value` projection and
  `VariableFields`, mapping Forgejo's `data` response field to public `value`
  and registering the JSON documentation catalog.
- `internal/cli/variable/`: top-level `variable list` (`ls`), `get`, `set`, and
  `delete` commands registered in `internal/cli/root.go`. List implements
  limits, pagination, pager control, tables/TSV, and structured output. Get
  writes a sanitized raw value plus one newline by default and one object for
  JSON. Every output form uses the same sanitized `NewView` projection.
- Set implements exact `--body`, file/stdin/visible-prompt input, source
  validation, trailing CR/LF rules, and safe explicit empty values. The omitted
  TTY source honors `CanPrompt` and refuses disabled or unavailable prompting
  before requests; explicit dash stdin remains available. It calls POST once
  and uses `errors.As` plus concrete `APIError.StatusCode == 409` to permit one
  value-only PUT fallback, with path-appropriate Created/Updated reports and no
  fallback for other errors. Delete validates the name, resolves the repository,
  calls `cmdutil.ConfirmAction`, and reports success only after one DELETE
  succeeds.
- A variable-local `addVariableJSONFlags` wrapper preserves the approved usage
  exit 10 for list/get flag parse failures despite Cobra construction order;
  shared error mapping and shared helpers are unchanged.
- Tests cover escaped names, exact request methods/paths/queries/bodies,
  pagination and limits, every structured output form, empty and multiline
  values, malicious terminal controls, all input sources, mixed-TTY and
  prompt-disabled refusal with an explicit-dash control, POST/PUT fallback
  sequences, confirmation refusal, and API error classification.
- `docs/commands.md` documents all four commands, input and confirmation
  contracts, error exits, and the `VariableFields` catalog.

Notes / next steps:
- B-76, aggregate phase-close documentation, live Forgejo 15/17 integration,
  and `make check` remain separate approved work; no live integration result is
  claimed here.
