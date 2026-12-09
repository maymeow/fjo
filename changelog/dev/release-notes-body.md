## 2026-12-09 — GoReleaser uses the release notes file
Phase: tooling

Fixed:
- The GitHub releases v0.2.0, v0.2.1 and v0.3.0 were published with an empty
  body (`"\n"`) although the workflow passed `--release-notes` to GoReleaser
  and `scripts/release-notes.sh` produced the right text. Cause: in
  GoReleaser v2.20.3 only the changelog step reads `--release-notes`
  (`internal/pipe/changelog/changelog.go`), and `changelog: disable: true` in
  `.goreleaser.yaml` skips that step, so the file was never used. The block
  is removed; with `--release-notes` set GoReleaser takes the file as the
  body and does not generate a git changelog.
- The body of v0.3.0 was set by hand with `gh release edit v0.3.0
  --notes-file`.

Notes / next steps:
- `goreleaser release --snapshot` cannot show this: snapshot runs skip the
  changelog step. A run with `--skip=publish` at a tag prints
  "generating changelog" now and did not before.
- Check that the body of the next release (v0.4.0) is not empty.
