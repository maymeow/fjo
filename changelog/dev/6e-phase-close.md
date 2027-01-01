## 2027-01-01 — Phase 6e: close-out verification
Phase: 6e (phase-close)
Spec: docs/PHASE6-TASKS.md section 6e; spec/SPEC-phase-close.md; docs/PHASE6.txt

Added:
- `test/integration/actions_vars_test.go`: real CLI acceptance tests on
  Forgejo 15.0.11 and 17.0.1. Secret coverage includes parse-time value-flag
  rejection, invalid-name exit 1 with server text, create/list/update/delete,
  HTTP 405 readback, non-TTY delete refusal, missing delete, and marker absence
  in output and `--debug`. Variable coverage includes create/list/get, the live
  POST 409 to one value-only PUT fallback, updated readback, `data` to `value`
  projection, invalid names, missing objects, and delete confirmation.
- Permission coverage uses a public user repository for 403/exit 11 and a
  private organization containing a private repository for hidden-org 404/exit
  12. Nine denied operations per target leave the seeded secret metadata and
  variable value unchanged, create no intruder values, and leak no marker.
- `docs/PHASE6.txt` now records only evidence-backed completion and distinguishes
  invalid-name exit 1 from usage exit 10 and automatic variable fallback from
  the rejected `--update` alternative.

Changed:
- `docs/compatibility.md` marks repository Actions secrets and variables as
  supported on both pinned versions, with repo-only scope and no secret GET.
  `docs/commands.md` documents the variable error mapping. README keeps v0.3.0
  as the latest release and labels Phase 6 as unreleased.
- INSTALL intentionally remains unchanged: its examples describe the latest
  release and version bumps belong to the separate release PR. Existing
  user-facing fragments already cover secrets, variables, and B-76; this entry
  adds only close-out evidence and no duplicate user-facing fragment.

Verification:
- Focused live runs passed on both versions for `TestSecretsAgainstForgejo`,
  `TestVariablesAgainstForgejo`, and `TestActionsVarsPermissionsAgainstForgejo`.
  Integration `go vet` and project lint with the integration build tag reported
  0 issues, and no Forgejo containers remained after the runs.
- The first `make check` attempt stopped at the missing `govulncheck` binary.
  After installing the project-declared `govulncheck v1.9.0` into ignored
  `bin/`, `PATH="$PWD/bin:$PATH" make check && make build &&
  scripts/changelog-assemble.sh --check` passed completely, including
  `No vulnerabilities found`.
- Full unfiltered `GOFLAGS='-json' make test-integration` exited 0. Metadata
  reported package pass on 15.0.11 (50.855s) and 17.0.1 (70.093s), 53 run and
  56 pass actions with no fail actions, and all three new Actions tests passing
  on both versions. Raw output was excluded from the transcript so disposable
  tokens were not printed.
- Final verification after the last record edit: `make fmt`,
  `PATH="$PWD/bin:$PATH" make check`, `make build`, full unfiltered
  `GOFLAGS='-json' make test-integration`,
  `scripts/changelog-assemble.sh --check`, and `git diff --check` all passed.
  Task status is recorded in `tasks/todo.md` Task 7 and exact command metadata
  in PR #74; raw integration output was again excluded so disposable tokens
  were not printed.

Notes / next steps:
- B-71, the v0.4.0 tag/release, and post-merge release evidence remain
  unchecked for a separate human-led release PR. No CI workflow was changed.
- Organization/user scopes, other phases, and unrelated follow-ups remain out
  of scope. No live contradiction with the task specification was found.
