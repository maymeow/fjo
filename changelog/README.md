# Changelog fragments

Every change adds its own small file here instead of editing `CHANGELOG.md`
or `docs/CHANGELOG.txt`. Two branches then never touch the same lines, so
changelogs stop causing merge conflicts. A release folds the fragments into
the changelogs and deletes them.

Name the file `<slug>`: use the task id and a short slug, for example
`5e-run-artifacts`, so two branches never pick the same name. Lowercase
letters, digits and dashes only.

## User-facing change: `changelog/<slug>.<type>.md`

`<type>` is `added`, `changed`, `fixed` or `removed`. The file holds one or
more Markdown bullets written from the user's point of view:

    - `fjo run artifacts` lists the artifacts of a workflow run.

One file per type: a change that adds a command and fixes a bug adds
`<slug>.added.md` and `<slug>.fixed.md`. Internal refactors and lint fixes
need no fragment.

## Development log: `changelog/dev/<slug>.md`

One entry of the internal development log (`docs/CHANGELOG.txt`). The first
line is the heading, the rest follows the entry format described there:

    ## 2026-12-06 — Phase 5e: run artifacts
    Phase: 5e
    Spec:  §16 Phase 5

    Added:
    - ...

## Checks and release

- `scripts/changelog-assemble.sh --check` validates the fragments; `make test`
  runs it.
- `scripts/changelog-assemble.sh X.Y.Z` writes the `## [X.Y.Z] - date`
  section and compare links into `CHANGELOG.md`, adds the dev entries at the
  top of `docs/CHANGELOG.txt` (newest first) and deletes the fragments. The
  `## [Unreleased]` section of `CHANGELOG.md` stays empty; the script refuses
  to run when it has entries.
