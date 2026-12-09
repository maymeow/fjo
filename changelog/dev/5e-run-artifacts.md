## 2026-12-06 — Phase 5e: run artifacts, run download; Phase 5 closed
Phase: 5e (v0.3.0 in progress)
Spec:  §16 Phase 5; docs/PHASE5.txt; §7.4; BACKLOG B-66

Added:
- `fjo run artifacts [<run-id>]` (Forgejo 17): table of name, size, expired,
  expiry and ID, `-n/--name` filter, `--json/--jq/--template`
  (`output.ArtifactFields`).
- `fjo run download [<run-id>]` (Forgejo 17): `-n/--name` (repeatable),
  `-D/--dir`, `--clobber`, `--skip-existing`; target names and existing
  files are validated up front via `cmdutil.CheckTargets` before any
  transfer starts, each artifact streams into `<name>.zip` through
  `cmdutil.SaveFileIn` (temporary file, fsync, rename), so a transfer that
  ends early fails with exit 14 and leaves no file. A repeated `-n` name is
  downloaded once. Bare
  `run download` skips expired artifacts (like `gh`), failing with exit 13
  only if all artifacts are expired or an expired one is requested with
  `-n`; unknown run/artifact IDs exit 12. Artifact names from the server go
  through `cmdutil.SafeFileName`.
- internal/api/actions_artifacts.go: `ActionArtifact`, `ListRunArtifacts`
  (`api.List` pagination, `name` query), `ArtifactZip` (stream).
- Tests: httptest (table, filter, JSON, 404/15/usage paths, download,
  size mismatch leaves no file, --skip-existing, expired = 13, and a
  redirect of the ZIP endpoint to another host that receives no
  Authorization header); integration on 15.0.11 (exit 15) and 17.0.1
  (empty run, bad IDs = 12). A real artifact is not producible in the test
  setup (host runner has no node for upload-artifact@v4) — BACKLOG B-66.
- Docs: commands.md (both commands, version table), compatibility.md
  (parity rows, differences), changelog/5e-run-artifacts.added.md,
  IMPLEMENTATION.txt §16,
  PHASE5.txt 5e and acceptance criteria. BACKLOG B-58 closed (verified in
  5c); B-45 stays open.
