# Spec: Phase 6e close-out — V1

Module id: `phase-close`
Status: implemented
Parent map: `spec/capability-map.md`
Implementation and verification evidence: `tasks/todo.md` Tasks 1–7 and PR #74. B-71 and the v0.4.0 release remain separate human-led work.
Authoritative task specification: `docs/PHASE6-TASKS.md` section `6e — Secrets, variables, closing`
Phase checklist: `docs/PHASE6.txt` section `6e` and `Acceptance criteria fázy 6`
Existing PR: https://github.com/maymeow/fjo/pull/74

## Objective

Complete the existing `6e-secrets-variables` task; do not start another phase or reimplement completed commands. The Actions API, `fjo secret list|set|delete`, `fjo variable list|get|set|delete`, and B-76 redirect body-replay protection already exist on `agent/6e-secrets-variables`.

The remaining work is to prove the complete task against real Forgejo 15.0.11 and 17.0.1, finish aggregate documentation and phase evidence, run the full release checks, and update PR #74 with only evidence that actually exists.

Decisions fixed by the authoritative task specification:

- Secret lifecycle coverage is set/list/update/delete. Forgejo does not expose a secret value readback, so no secret GET command or test expectation will be invented. Variable lifecycle coverage also includes get.
- Public-repository permission failures must produce exit 11 (403); private-repository outsiders must produce exit 12 (404), with server text preserved and no mutation.
- README and INSTALL must not claim that v0.4.0 has been released before the separate release PR exists. They may describe Phase 6e as unreleased work while keeping v0.3.0 as the latest released version.
- B-71 and the v0.4.0 tag/release remain separate human-led work. Their checklist boxes stay unchecked until that work actually happens.

## Tech Stack

- Go, module `github.com/maymeow/fjo`; existing `internal/api`, `internal/cli`, `internal/fjoerr`, and integration helpers.
- Go `testing` with the `integration` build tag and the existing `test/integration` runner.
- Docker with the project-declared `codeberg.org/forgejo/forgejo:15.0.11`, `codeberg.org/forgejo/forgejo:17.0.1`, and runner images through `scripts/test-forgejo.sh`.
- No new dependency and no CI workflow change.

## Commands

```text
Format:          make fmt
Unit tests:      make test
Lint:            make lint
Race tests:      make race
Build:           make build
Full check:      make check
Live integration: make test-integration
Focused packages: go test ./internal/api ./internal/cli/secret ./internal/cli/variable
Fragment check:  scripts/changelog-assemble.sh --check
```

`make test-integration` runs `scripts/test-forgejo.sh`, which starts disposable Forgejo 15.0.11 and 17.0.1 containers, provisions disposable accounts/tokens, runs `go test -tags=integration ./test/integration -count=1 -v`, and removes the containers through its cleanup trap.

## Project Structure

```text
test/integration/actions_vars_test.go  → new real-Forgejo lifecycle and permission acceptance tests
test/integration/accounts_test.go      → existing disposable account/token helpers; reuse, do not duplicate
test/integration/forgejo_test.go       → existing runner, envRunner, and repository helpers
docs/commands.md                      → existing command/JSON reference; audit, change only if inaccurate
docs/compatibility.md                 → Forgejo 15/17 matrix and gh compatibility status
README.md                             → accurate released versus unreleased status
INSTALL.md                            → accurate installation/version status
docs/PHASE6.txt                       → evidence-backed 6e and phase acceptance checkboxes
changelog/dev/6e-phase-close.md        → actual close-out implementation and verification evidence
tasks/plan.md                         → execution plan, written only after spec approval
tasks/todo.md                         → acceptance and command evidence, written only after spec approval
```

## Code Style

Follow the existing integration tests and project lint rules. Use real CLI invocations and real Forgejo state, descriptive test/helper names, checked errors, `t.Context()` for requests, `context.Background()` only in cleanup, and no production comments explaining what the code does.

```go
func TestActionsSecretsAndVariablesAgainstForgejo(t *testing.T) {
	inst := configured(t)
	r, env := envRunner(t, inst)

	res := r.run(env, "", "variable", "get", name, "-R", full, "--json", "name,value")
	if res.code != fjoerr.ExitOK {
		t.Fatalf("variable get: exit %d, stderr %q", res.code, res.stderr)
	}
}
```

Test values are disposable markers. Never print real credentials, tokens, `.env` contents, or secret bodies. Failure messages must not intentionally include a secret marker.

## Testing Strategy

- Add `test/integration/actions_vars_test.go` with the `integration` build tag.
- On both Forgejo versions, exercise secret set/list/update/delete and variable set/list/get/update/delete through the real CLI. Verify variable readback and the variable POST 409 to PUT update path. Verify secret readback is rejected rather than adding a secret GET.
- Cover invalid-name server 400 behavior as exit 1 with server text, and verify `secret set --body ...` is rejected at parse time without creating a secret.
- For both new command groups, cover public-repository 403/exit 11 and private-repository outsider 404/exit 12. Verify the original server state remains unchanged.
- Assert that no tested output or `--debug` line contains a disposable secret marker. Variable values remain intentionally readable through `variable get` and structured output.
- These are acceptance tests for already implemented behavior. Record their actual first-run result honestly. If live behavior contradicts the task specification, preserve the failing evidence, record the contradiction in `docs/BACKLOG.txt` and `docs/PHASE6.txt`, and make only a separately approved minimal correction.
- After the final edit, run the complete `make check` and the complete `make test-integration`, not only the new tests. Do not claim either command until its actual result is available.

## Boundaries

- **Always:** reuse the existing task specification and integration helpers; test both Forgejo versions; preserve server text and exit mapping; check every error; clean up disposable repositories/accounts/containers; update PR #74 with exact commands and results; tick checklist boxes only with evidence.
- **Ask first:** any production behavior change caused by a live contradiction, any new dependency, any expansion beyond the existing 6e task, or any change to released-version labeling.
- **Never:** edit `.github/workflows` or other CI configuration, perform B-71, tag or publish a release, touch another phase, read or print real secrets, weaken or skip tests, hide a server/specification contradiction, or tick B-71/release/acceptance boxes without evidence.

## Success Criteria

- Real integration tests pass on Forgejo 15.0.11 and 17.0.1 for every applicable secret and variable lifecycle operation, public 403/private 404 permission behavior, invalid-name handling, parse-time secret-flag rejection, and secret-marker non-disclosure.
- The complete `make test-integration` suite passes on both versions, including pre-existing integration tests.
- `make check` passes after the final edit, including formatting, vet, project linters, unit tests, race tests, and `govulncheck`.
- `docs/commands.md` remains accurate; `docs/compatibility.md`, README, and INSTALL no longer describe Phase 6e as merely planned and do not claim an uncreated release.
- `docs/PHASE6.txt` records only evidence-backed completion. B-71, the v0.4.0 tag/release, and any acceptance criterion not actually met remain unchecked with an explicit reason.
- PR #74 contains the exact verification evidence and retains `needs human review: security`. It does not claim that B-71, release, or any unrun check is complete.

## Out of Scope (Deferred)

- Organization/user Actions scopes, `/user/actions/secrets`, runners, and other B-70 work.
- B-71 editing `.github/workflows/release.yaml`; the app lacks permission and project rules forbid CI changes here.
- The v0.4.0 tag, GoReleaser release, and release-body verification; these belong to the separate human-led release PR after B-71.
- Other Phase 6 milestones, unrelated refactoring, and the non-blocking pre-existing B-76 advisories already recorded in `docs/BACKLOG.txt`.

## Open Questions

None for this close-out. B-71 and release ownership/timing remain explicit human follow-ups outside this spec, not reasons to claim those steps are complete.
