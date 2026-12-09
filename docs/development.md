# Development

## Requirements

- Go (version in `go.mod`), Git.
- Linters: `staticcheck`, `govulncheck`
  (`go install honnef.co/go/tools/cmd/staticcheck@v0.8.2`,
  `go install golang.org/x/vuln/cmd/govulncheck@v1.9.0`).
- `go test -race` needs cgo and a C compiler; on Windows install MinGW-w64 gcc.
- Docker for the opt-in integration tests against Forgejo 15 and 17.

## Tasks

| Task | Linux / macOS | Windows |
|---|---|---|
| Build | `make build` | `./scripts/build.ps1 build` |
| Unit tests | `make test` | `./scripts/build.ps1 test` |
| Integration tests (Docker) | `make test-integration` | — (Linux runner/CI) |
| Race tests | `make race` | `./scripts/build.ps1 race` |
| All release checks | `make check` | `./scripts/build.ps1 check` |

Integration tests are opt-in and excluded from `go test ./...` by the
`integration` build tag. `make test-integration` starts Forgejo 15.0.11 and
17.0.1 containers, creates a temporary admin token and runs
`go test -tags=integration ./test/integration`. The images are pulled on the
first run; set `FJO_TEST_FORGEJO_VERSIONS` to test a subset. The test package
can also target an existing instance through `FJO_TEST_FORGEJO_URL`,
`FJO_TEST_FORGEJO_TOKEN` and (optionally) `FJO_TEST_FORGEJO_VERSION`; it skips
when the URL or token is missing.

## Releases

Releases are built by GoReleaser (`.goreleaser.yaml`) and published to
GitHub Releases by `.github/workflows/release.yaml` when a `v*` tag is
pushed. The workflow first runs `make check`, then builds the archives for
Linux (amd64, arm64, armv7), macOS (amd64, arm64) and Windows (amd64,
arm64) with `CGO_ENABLED=0` and `-trimpath`, sets version, commit and
commit date through `-ldflags`, and uploads `checksums.txt` and one SBOM per
archive (syft). Tags with a pre-release suffix (`v0.3.0-rc.1`) become
GitHub pre-releases.

To cut a release:

1. Run `scripts/changelog-assemble.sh X.Y.Z`. It turns the fragments in
   `changelog/` into the `## [X.Y.Z] - YYYY-MM-DD` section of `CHANGELOG.md`
   with the compare links, adds the development-log entries from
   `changelog/dev/` to `docs/CHANGELOG.txt` and deletes the fragments. Add
   an introductory line to the section if needed and merge the change through
   a pull request. The release notes are taken from that section
   (`scripts/release-notes.sh vX.Y.Z`); the workflow fails without it.
   In the same pull request set the version in `INSTALL.md` (the
   `version=` and `$version =` lines and the `@vX.Y.Z` example) and the
   `Status:` line of `README.md`.
2. Tag the merge commit on `main` and push the tag:
   `git tag -a vX.Y.Z -m "fjo X.Y.Z" && git push origin vX.Y.Z`.

Every pull request runs `goreleaser check` and a snapshot build in the
GitHub CI job `goreleaser`. Locally: `goreleaser check` and
`goreleaser release --snapshot --clean` (add `--skip=sbom` without syft);
the archives land in `dist/`.

## Project documents

- `docs/IMPLEMENTATION.txt` — the plan and contracts.
- `docs/CHANGELOG.txt` — development log (what was done).
- `docs/BACKLOG.txt` — ideas, open decisions, tech debt.
- `CHANGELOG.md` — user-facing changes.
- `changelog/` — fragments of both changelogs until the next release
  ([format](../changelog/README.md)).

## CI runners

CI runs on Forgejo Actions on the project's own instance
(`.forgejo/workflows/ci.yaml`) with self-hosted runners:

| Label | Platform | Needs |
|---|---|---|
| `fjo-linux-amd64` | Linux amd64 | Go, git, gcc; Docker for Forgejo integration tests (Phase 1+) |
| `fjo-windows-amd64` | Windows amd64 | Go, git, Git Bash, MinGW-w64 gcc |
| `fjo-macos-arm64` | macOS arm64 | Go, git, Xcode command-line tools |

Security:

- Runners must not have access to production credentials.
- Require maintainer approval before running workflows from forks.
- Prefer ephemeral or regularly reset runner workspaces.

Runner registration: see the Forgejo runner documentation for your instance version
(`forgejo-runner register --labels fjo-linux-amd64:host ...`).

The same jobs (test matrix on Linux, Windows and macOS, Forgejo integration
tests, lint and govulncheck) also run on GitHub Actions with GitHub-hosted
runners (`.github/workflows/ci.yaml`). Keep both workflow files in sync when
you change CI.
