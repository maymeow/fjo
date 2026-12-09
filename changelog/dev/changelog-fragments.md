## 2026-12-09 — Changelog fragments
Phase: tooling

Added:
- `changelog/` holds one fragment file per change: `<slug>.<type>.md` for
  `CHANGELOG.md` and `dev/<slug>.md` for this log, so branches no longer
  conflict on the same changelog lines. Format in `changelog/README.md`.
- `scripts/changelog-assemble.sh --check` validates the fragments;
  `scripts/changelog-assemble.sh X.Y.Z` writes the release section and
  compare links into `CHANGELOG.md`, adds the dev entries at the top of this
  file and deletes the fragments. Covered by `internal/cli/changelog_test.go`.

Changed:
- `## [Unreleased]` in `CHANGELOG.md` is kept empty; the `run list` / `run view`
  entry moved to `changelog/5a-run-list-view.added.md`.
- AGENTS.md, CONTRIBUTING.md and docs/development.md describe the fragment
  workflow and the new release step.

Removed:
- The "Current status" block of this file: every PR edited it, so it
  conflicted on each merge. The latest release and docs/PHASE*.txt show the
  project state.

Notes / next steps:
- docs/BACKLOG.txt is still one shared file and can conflict the same way.
