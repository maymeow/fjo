## 2026-12-06 — Phase 5d: run rerun, run cancel, run delete
Phase: 5d (v0.3.0 in progress)
Spec:  §16 Phase 5; docs/PHASE5.txt; BACKLOG B-9

Added:
- `fjo run rerun [<run-id>]` (whole run, or one job with `--job`),
  `fjo run cancel [<run-id>]` and `fjo run delete [<run-id>]`, all Forgejo
  17 only; on Forgejo 15 they exit 15 from `Capabilities` before any
  request (B-9). Cancel and delete ask for confirmation on a terminal and
  require `--yes` without one.
- internal/api/actions_mutate.go: `RerunRun`, `RerunJob`, `CancelRun`,
  `DeleteRun` (the endpoints were already registered for the swagger test
  and the capability groups in 5a).
- internal/cli/run/mutate.go: the three commands; 404 maps to exit 12
  ("run/job N not found"), the 400 of a still-running run on rerun maps to
  exit 13 with a hint.
- internal/cli/cmdutil/command.go: `ConfirmAction` moved here from
  internal/cli/repo/mutate.go, now shared by repo and run commands.
- Tests: httptest (204, 400 on rerun, 404, 403, declined and accepted
  confirmation, `--yes` required without a terminal, exit 15 on 15 via
  swagger and version table, unclassified server proceeds), integration on
  15.0.11 and 17.0.1 (cancel a waiting run, delete it, rerun a finished run
  and a single job with a runner, bad IDs are exit 12).
- Docs: commands.md (three commands, version table), compatibility.md
  (`--failed` does not exist, cancel of a finished run is a 204 no-op),
  changelog/5d-run-mutations.added.md, IMPLEMENTATION.txt §16, PHASE5.txt 5d.
