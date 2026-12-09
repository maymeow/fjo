# Changelog

All notable user-facing changes to fjo are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project uses [Semantic Versioning](https://semver.org/).

Development progress is tracked in [docs/CHANGELOG.txt](docs/CHANGELOG.txt).
Changes that are not released yet are collected as fragments in
[changelog/](changelog/README.md) and added here when a version is released.

## [Unreleased]

## [0.3.0] - 2026-12-09

Supports Forgejo 15 and 17. Of the new Actions commands, `workflow run`, `run list`, `run view` and `run watch` work on both; the rest need Forgejo 17.

### Added

- `fjo run list` and `fjo run view` show Forgejo Actions workflow runs on Forgejo 15 and 17. `run list` filters by event, status, branch, workflow file and commit; both support `--json`, `--jq` and `--template`, and `run view` supports `--web` and `--exit-status`.
- `fjo run watch` follows a workflow run until it finishes, with `--interval`, `--timeout` and `--exit-status`.
- `fjo workflow run` triggers a workflow that has a `workflow_dispatch` trigger, with `--ref` and inputs from `-f`, `-F` or `--json`, and prints the ID of the new run.
- `fjo run jobs` lists the jobs of a workflow run, and `fjo run view` lists the jobs (`--json jobs` adds them, with their steps, to the JSON output; `run jobs --json steps` shows the steps). Forgejo 17 only; on Forgejo 15 `run view` says the jobs are not available and `run jobs` exits with code 15.
- `fjo run logs` prints the log of one job (`--job`, with `--step`, `--attempt` and `--grep`) or saves the logs of a whole run as a ZIP archive, or unpacks them into a directory with `--dir`. Forgejo 17 only. Logs on a terminal are filtered so a workflow cannot send escape sequences to it.
- `fjo run rerun` reruns a workflow run, or one job of it with `--job`; `fjo run cancel` cancels a run; `fjo run delete` deletes a run with its jobs and logs. Forgejo 17 only; on Forgejo 15 they exit with code 15. `run cancel` and `run delete` ask for confirmation on a terminal and require `--yes` in a script.
- `fjo run artifacts` lists the artifacts of a workflow run (`-n/--name` filter, `--json/--jq/--template`) and `fjo run download` downloads them as `<name>.zip` (`-n/--name`, `-D/--dir`, `--clobber`, `--skip-existing`), streaming each archive to a temporary file and verifying transfer completeness before it gets its final name. Forgejo 17 only; on Forgejo 15 they exit with code 15.

### Fixed

- `fjo release download --skip-existing` no longer overwrites a file that appears while the download is running.

## [0.2.1] - 2026-12-04

Supports Forgejo 15 and 17.

### Added

- `fjo api` now supports `-q, --jq` and `-t, --template` to filter and format JSON responses, including paginated responses with `--paginate`.

### Changed

- `fjo repo rename` run inside a clone now updates the git remotes that point to the renamed repository, keeping their URL form (HTTPS or SSH).

## [0.2.0] - 2026-11-20

Release management. Supports Forgejo 15 and 17.

### Added

- Prebuilt archives for Linux (amd64, arm64, armv7), macOS (amd64, arm64) and Windows (amd64, arm64) on GitHub Releases, with a SHA-256 `checksums.txt` and an SBOM per archive. `fjo version` in these builds shows the commit and its date.

- `fjo release create`, `edit` and `delete` manage releases by tag, including draft publication and optional Git tag cleanup.

- `fjo release list` and `fjo release view` show release notes, assets and metadata, with structured output for scripts.

- `fjo release upload` uploads release assets without loading them into memory, shows progress in a terminal and replaces existing assets with `--clobber` without losing the old asset when an upload fails.

- `fjo release delete-asset` deletes a release asset after confirmation (`--yes` without a terminal).

- `fjo release download` downloads release assets or the source archive, verifies sizes and SHA-256 checksums from a checksum manifest in the release, never leaves a partial file behind, and refuses unsafe asset names.

- `fjo release create <tag> <files>...` uploads the files as assets and publishes the release only after all uploads succeeded.

### Changed

- `--web` on `issue` and `pr` commands now says which URL it opens and, when the browser fails to start, suggests opening the URL manually or setting `FJO_BROWSER`, as `repo view --web` already did.

## [0.1.0] - 2026-11-18

First release. Supports Forgejo 15 and 17.

### Added

- Authentication: `fjo auth login/status/switch/logout/token` with tokens in the OS
  credential store (`--insecure-storage` for hosts without one), `FJO_TOKEN`, several
  accounts per host, and hosts with custom ports or base paths.
- Repositories: `fjo repo list/view/create/clone/fork/edit/rename/delete/archive/unarchive/sync`
  and `fjo repo set-default`, with repository detection from Git remotes.
- Issues: `fjo issue list/view/create/edit/close/reopen/comment/delete/pin/unpin`,
  including filters, issue URLs, body files, editor support, interactive prompts and
  browser shortcuts.
- Pull requests: `fjo pr list/view/diff/checks/create/checkout/merge/review/close/reopen/ready/edit/comment`.
  `pr review` approves, requests changes or comments; `pr checks` exits 8 while checks
  are pending, and 1 when a check failed or none were reported.
- `fjo api` for authenticated REST requests, with `{owner}`, `{repo}` and `{branch}`
  placeholders and `--paginate`.
- Structured output: `--json`, `--jq` and `--template` for repository, issue, pull
  request and check output; tables on a terminal and TSV otherwise; pager and editor
  support (`FJO_PAGER`, `FJO_EDITOR`).
- `fjo --help`, `fjo --version`, `fjo version` and shell completion.
- Global flags `--color`, `--verbose`, `--debug`; tokens never appear in debug output.
- User configuration file (`config.yaml`) with validation; location overridable by
  `FJO_CONFIG_DIR` or `XDG_CONFIG_HOME`.
- gh-compatible exit codes, plus fjo codes 10–16 (see docs/compatibility.md).

[Unreleased]: https://github.com/maymeow/fjo/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/maymeow/fjo/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/maymeow/fjo/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/maymeow/fjo/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/maymeow/fjo/releases/tag/v0.1.0
