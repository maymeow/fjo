## 2026-12-09 — Release workflow sets the release notes explicitly
Phase: tooling

Fixed:
- The GitHub releases v0.2.0, v0.2.1 and v0.3.0 were published with an empty
  body (`"\n"`) although the workflow passed `--release-notes` to GoReleaser
  and `scripts/release-notes.sh` produced the right text. The GoReleaser log
  has no changelog step because `changelog.disable` is true; a run at the
  v0.3.0 tag with `--skip=publish` shows the step only with
  `disable: false`. The cause is likely that, but it is not confirmed.
- `.github/workflows/release.yaml` now runs `gh release edit` with the same
  notes file after GoReleaser, so the body no longer depends on that.
  The body of v0.3.0 was set by hand with the same command.

Notes / next steps:
- Untested until the next tag: a workflow cannot be run locally. After the
  next release check that the release body is not empty.
