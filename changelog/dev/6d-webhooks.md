## 2026-12-18 — Phase 6d: repository webhooks
Phase: 6d
Spec:  §5.8, §9, §10, §13; docs/PHASE6.txt; BACKLOG B-67, B-68, B-69

Added:
- `internal/api/endpoints.go`: the six repository hook endpoints
  (`GET|POST /repos/{owner}/{repo}/hooks`, `GET|PATCH|DELETE
  /repos/{owner}/{repo}/hooks/{id}`, `POST .../hooks/{id}/tests`), identical
  in the pinned 15.0.11 and 17.0.1 specs, so no capability branching (B-69
  parity).
- `internal/api/hooks.go`: `Hook` keeps the raw `AuthorizationHeader`
  (B-68), `CreateHookOptions`, `EditHookOptions` (pointer/omitempty fields),
  and the client methods `ListRepoHooks`, `GetRepoHook`, `CreateRepoHook`,
  `EditRepoHook`, `DeleteRepoHook`, `TestRepoHook` (HTTP 204 = queued).
- `internal/cli/cmdutil/secret.go`: `ReadSecret` with `SecretSource` and
  `CheckSecretSources` (B-67): value from a file, `-`/piped stdin, or a
  hidden TTY prompt; never a plain flag argument; 64 KiB cap, empty value
  rejected, non-TTY prompt refusal and two stdin sources are usage errors
  (exit 10); accepted values are registered with the redactor.
- `internal/cli/webhook/`: top-level `webhook` group (B-69) with `list`
  (`ls`), `view`, `create`, `edit`, `delete`, `test`, registered in
  `internal/cli/root.go`. All output forms project through the single masked
  `HookView`/`newHookView` (B-68): `authorization_header` appears only as
  `hasAuthorizationHeader`, `config.secret` is omitted, server strings are
  sanitized, and returned credentials are registered with the redactor so
  `--debug` cannot leak them. `edit` sends only the flags that changed, so an
  existing `authorization_header` or `config.secret` is never re-sent or
  overwritten; a no-op edit is exit 10. Forgejo 15 and 17 reset the events to
  `push` and clear `branch_filter` when a PATCH omits them (live probe
  2026-12-18), so `edit` reads the stored hook and re-sends only those two
  fields unless `--event` or `--branch-filter` is given. Reported review events
  (`pull_request_review_approved/_rejected/_comment`) are sent back as
  `pull_request_review`, the only name the PATCH accepts.
- Tests: `internal/api/hooks_test.go` (all six methods, pagination, PATCH
  omission of unset fields, 403/404/422 mapping) and
  `internal/cli/cmdutil/secret_test.go` (full `ReadSecret` contract).
- Docs: `docs/commands.md` `fjo webhook` section with the
  `<!-- json-fields:HookFields -->` catalogue and the note that `fjo api`
  returns raw `authorization_header`; `docs/compatibility.md` marks Phase 6d
  as supported on 15 and 17 with the B-67/B-68/B-69 notes;
  `docs/PHASE6.txt` 6d checkboxes ticked.

Notes / next steps:
- CLI unit/golden tests (`internal/cli/webhook/webhook_test.go`: 26-scenario
  leak-prevention goldens, two-stdin exit 10 with zero HTTP requests,
  `edit --active=false` GET + PATCH keeping events and branch filter, delete TTY confirm, sanitization)
  and Forgejo 15/17 integration tests (`test/integration/hooks_test.go`:
  full lifecycle, preservation checks via raw GET, permission exits 11/12)
  are implemented and green; the PHASE6.txt golden-test checkbox is ticked.
- PATCH partial-config semantics verified live on 15.0.11 and 17.0.1:
  Forgejo MERGES a partial `config` map (content_type and
  authorization_header survive an url-only PATCH), so the changed-keys-only
  edit is safe for every API-observable field. Forgejo's editHook never
  reads `config.secret` (source of both tags), so the stored secret survives
  every edit and `edit --secret-file` is probably ignored; open as BACKLOG B-74.
