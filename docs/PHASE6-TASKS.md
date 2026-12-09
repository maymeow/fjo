# Phase 6 — task specs for agents

One section per task. To run a task, copy its section (from the `###` heading
to the next one) into `.agent/task.md` and start the agent in a fresh worktree.
Each section is self-contained apart from the shared reading list below.

The plan, endpoints and the behaviour verified on Forgejo 15.0.11 and 17.0.1
are in `docs/PHASE6.txt`. Decisions are BACKLOG B-67 to B-70. Do not restate
them here; read them.

## Shared reading (every task)

1. `AGENTS.md` (commands, lint rules, comment rules, changelog fragments).
2. `docs/PHASE6.txt`: your milestone, the endpoint list, "Overené správanie".
3. `docs/IMPLEMENTATION.txt` §5.8, §9, §10, §13 (commands, errors, JSON, security).
4. A recent command package for style, not for copying: `internal/cli/run`
   (list, view, delete with `ConfirmAction`, `--json/--jq/--template`).
5. `internal/cli/cmdutil` and `internal/output` before writing any helper.

## Rules that apply to every task

- Branch `agent/<task-id>-<slug>`; one PR per task; never touch `main`.
- Register every endpoint in `internal/api/endpoints.go` with `endpoint(...)`;
  the swagger test must pass. Do not add unused fields to `*Options` structs.
- Exit codes come from the existing error mapping (403 -> 11, 404 -> 12,
  409 -> 13, 422 -> usage). Check that it holds; do not add a second mapping.
- Wrap server strings in `cmdutil.OneLine` or `output.Sanitize` before printing.
- Destructive commands use `cmdutil.ConfirmAction` and need `--yes` without a TTY.
- Never print, log or put into `--debug` output a secret value, a webhook
  secret or an `authorization_header`. Add a test that proves it.
- Every command has `--json/--jq/--template` where it lists or shows data, and
  its fields appear in `docs/commands.md` under `<!-- json-fields:Name -->`.
- Update `docs/commands.md` and `docs/compatibility.md` in the same PR.
- Changelog fragments only (`changelog/README.md`): one user-facing fragment
  per change type and one `changelog/dev/<slug>.md`.
- Tick the matching boxes in `docs/PHASE6.txt` as items are done.
- Verification, all must pass: `make fmt`, `make test`,
  `PATH="$PWD/bin:$PATH" make lint`, `make race`, `make test-integration`.
- Write `.agent/status.md` as the last step (format in the global AGENTS.md).
- A fact the server contradicts (swagger vs. real behaviour): record it in
  BACKLOG and PHASE6.txt, do not hide it in a code comment.

## Order and parallelism

    6a  ->  6b
    6a  ->  6c
    6a  ->  6d  ->  6e

6a first: it adds the integration test helper that creates extra accounts, and
the first reusable org/user plumbing. After 6a is merged, 6b, 6c and 6d can run
in parallel; expect trivial conflicts only in `internal/cli/root.go`,
`internal/api/endpoints.go`, `docs/commands.md` and `docs/compatibility.md`.
6e needs the secret-input helper from 6d. Tag v0.4.0 is a separate release PR
after 6e (see `docs/development.md`), plus BACKLOG B-71 first.

---

### 6a — Organizations

Task id: `6a-orgs`. Depends on: nothing.

Goal: `fjo org list|view|create|edit|delete|members`.

Scope:
- `internal/api/orgs.go` (models, options, calls), endpoints registered.
- `org list [--user <login>]` (default: the authenticated user),
  `org view <org>`, `org members <org>`.
- `org create <name>` and `org edit <org>`: flags for every writable field of
  `CreateOrgOption` / `EditOrgOption`; `--visibility public|limited|private`.
- `org delete <org>`: confirmation via `ConfirmAction`.
- Integration helper in `test/integration`: create extra accounts through
  `POST /admin/users` with the admin token (owner, read-only member, outsider).
  Do not change `scripts/test-forgejo.sh`.

Acceptance criteria:
- [ ] All six commands work against Forgejo 15.0.11 and 17.0.1 (integration).
- [ ] An outsider gets exit 11 on `edit` and `delete`, and exit 12 with the text
      "not found or not visible to this account" when viewing a private org.
- [ ] `org delete` without `--yes` and without a TTY exits 10 and deletes
      nothing; with `--yes` it deletes.
- [ ] `--json` output is covered by a golden test; fields documented.
- [ ] No other command's behaviour changes.

Out of scope: teams, avatar, rename, block, quota, `fjo user` (B-70).

---

### 6b — Teams and collaborators

Task id: `6b-teams`. Depends on: 6a merged.

Goal: `fjo org teams ...` and `fjo repo collaborator ...`.

Scope:
- `internal/api/teams.go`, `internal/api/collaborators.go`.
- `org teams list|view|create|edit|delete <org> [<team>]`. Teams are selected by
  name via `/orgs/{org}/teams/search`, never by numeric id. An ambiguous or
  missing name is a usage error that lists the matches.
- `org teams members list|add|remove`, `org teams repos list|add|remove`.
- `repo collaborator list|add|remove|permission`; `add --permission
  read|write|admin` (default write).
- `collaborator remove` first checks that the user is a collaborator (the server
  answers 204 even for a stranger) and reports "not a collaborator" instead of
  success.
- Destructive removals use `ConfirmAction`.

Acceptance criteria:
- [ ] Integration on 15 and 17: create team, add member, add repo, list, remove,
      delete; add/permission/remove collaborator.
- [ ] `collaborator remove` of a stranger exits 12 and changes nothing.
- [ ] An outsider and a read-only member get exit 11 on every write command.
- [ ] Teams are found by name; a duplicate-name case is tested with a mock.
- [ ] JSON golden tests; fields documented.

Out of scope: team units editing beyond `--permission` and
`--includes-all-repositories` (record the rest in BACKLOG if wanted).

---

### 6c — SSH keys and deploy keys

Task id: `6c-ssh-keys`. Depends on: 6a merged.

Goal: `fjo ssh-key list|add|delete` and `fjo repo deploy-key list|add|delete`.

Scope:
- `internal/api/keys.go`.
- `ssh-key add --title <t> [--key-file <path>] [--read-only]`; key from the file
  or stdin. Tables show the fingerprint, not the whole key.
- `ssh-key delete <id>` and `repo deploy-key delete <id>` with `ConfirmAction`.
- `repo deploy-key add` is read-only unless `--allow-write` is given.
- A 422 (duplicate, invalid key) prints the server text and exits with usage.

Acceptance criteria:
- [ ] Integration on 15 and 17: add, list, delete a user key and a deploy key.
- [ ] Duplicate key -> 422 text shown; unknown id -> exit 12.
- [ ] A non-admin gets exit 11 on deploy-key commands for someone else's repo.
- [ ] Deploy key without `--allow-write` is created with `read_only: true`
      (unit test on the request body).
- [ ] JSON golden tests; fields documented.

Out of scope: GPG keys, `/admin/users/{u}/keys`, `fjo user keys` (B-70).

---

### 6d — Webhooks (and the secret-input helper)

Task id: `6d-webhooks`. Depends on: 6a merged.

Goal: top-level `fjo webhook list|view|create|edit|delete|test` (B-69), repo
scope via `-R`.

Scope:
- `internal/api/hooks.go`. The model masks `authorization_header` for output
  (B-68) so no command can forget it; table and `--json` show set/unset only.
- `webhook create`: `--url`, `--type` (default `forgejo`), `--content-type`,
  `--event` (repeatable), `--branch-filter`, `--active`. The secret and the
  authorization header come from a file or stdin, never from a flag (B-67).
- Shared helper `cmdutil.ReadSecret` (stdin, `--...-file`, hidden TTY prompt),
  used again by 6e. It must not echo, must not be logged, and must keep
  `TestNoDuplicateFunctions` green.
- `webhook test` says the test was queued (204), not that delivery worked.
- `webhook delete` with `ConfirmAction`.

Acceptance criteria:
- [ ] Integration on 15 and 17: create, list, view, edit, test, delete.
- [ ] Golden test: no command output (table, `--json`, `--debug`) contains the
      webhook secret or the `authorization_header` value.
- [ ] `fjo api` is documented as returning the raw value.
- [ ] A user without admin on the repo gets exit 11.
- [ ] `ReadSecret` has unit tests for stdin, file, TTY and the no-TTY refusal.

Out of scope: organization and user webhooks (B-70), git hooks.

---

### 6e — Secrets, variables, closing

Task id: `6e-secrets-variables`. Depends on: 6d merged.

Goal: top-level `fjo secret list|set|delete` and
`fjo variable list|get|set|delete`, repo scope via `-R`; close Phase 6.

Scope:
- `internal/api/actions_vars.go`.
- `secret set <name>`: value through `cmdutil.ReadSecret` only; reports created
  (201) vs. updated (204). `secret list` shows name and creation time.
- `variable set <name>`: `--body`, `--body-file` or stdin; `POST`, and on 409
  `PUT` (or an explicit `--update`; pick one and document it). `--json` field
  is `value`, not the server's `data`.
- A 400 for a bad name is a usage error with the server text.
- Docs: `docs/commands.md`, `docs/compatibility.md`, README status, a permission
  failure test for every new group (403, hidden org 404).
- Tick all boxes in `docs/PHASE6.txt`, including the acceptance criteria.

Acceptance criteria:
- [ ] Integration on 15 and 17: set, list, get, update, delete for both groups.
- [ ] Golden test: no output or `--debug` line contains a secret value.
- [ ] `secret set` with a value as a flag is rejected at parse time (no such flag).
- [ ] Every PHASE6.txt acceptance criterion is met with evidence in the PR.
- [ ] `make check` passes.

Out of scope: org and user scopes, `/user/actions/secrets` (B-70); the release
itself (separate PR, after B-71).
