## 2027-01-01 — Phase 6e: repository Actions secrets
Phase: 6e
Spec: §5.8, §9, §10, §13; spec/SPEC-secrets.md; spec/SPEC-secrets-short-values.md; spec/capability-map.md

Added:
- `internal/api/actions_vars.go` and `internal/api/endpoints.go`: the
  repository Actions secret endpoints and `ListRepoSecrets`, `SetRepoSecret`,
  and `DeleteRepoSecret`. Secret writes send only the private `data` body;
  201 and 204 distinguish creation from update, and set-response draining is
  bounded.
- `internal/output/secret.go`: the metadata-only `Secret` projection and
  `SecretFields` (`createdAt`, `name`), registered with the JSON documentation
  catalog guards.
- `internal/cli/secret/`: top-level `secret list` (`ls`), `set`, and `delete`
  commands registered in `internal/cli/root.go`. List output uses one sanitized
  metadata view for tables, TSV, JSON, jq, and templates. Set reads through
  `cmdutil.ReadSecret` exactly once, supports file/stdin/hidden-prompt input,
  rejects empty, oversized, and shorter-than-four-byte values and
  value-carrying flags, and registers accepted values with the redactor before
  one API call. The byte minimum is checked before repository resolution under
  `spec/SPEC-secrets-short-values.md`, leaving shared helpers unchanged. Delete
  validates the name, resolves the repository, and calls
  `cmdutil.ConfirmAction` before one DELETE,
  and reports success only after the API succeeds.
- Tests cover escaped names, exact request paths and bodies, pagination and
  limits, every structured output form, empty and malicious metadata,
  confirmation refusal, API error classification, short-value rejection across
  file/stdin/prompt input, four-byte and UTF-8 boundaries, and fake-server
  echoed markers proving that values do not leak through action output, errors,
  or `--debug`.
- `docs/commands.md` documents the three commands, input and confirmation
  contracts, error exits, and the `SecretFields` catalog.

Notes / next steps:
- The variables module, the B-76 cross-origin redirect delta, aggregate
  phase-close documentation, live Forgejo 15/17 integration, and `make check`
  remain separate approved work; no live integration result is claimed here.
