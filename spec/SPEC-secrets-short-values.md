# Spec Delta: Secrets short-value redaction

Status: implemented
Parent spec: `spec/SPEC-secrets.md`
Module id: `secrets`

## Objective

Close the confirmed gap in the secrets module’s no-leak contract for accepted values shorter than four bytes. The current shared redactor deliberately ignores values shorter than `minSecretLen = 4`, while `cmdutil.ReadSecret` accepts every nonempty value. A fake server can therefore echo a one-to-three-byte repository secret in an error and the CLI prints it.

This delta proposes the smallest safe boundary change: repository `secret set` rejects values shorter than four bytes before repository resolution or any HTTP request. Shared redaction and input helpers remain unchanged.

## Current Behavior

- `secret set` calls `cmdutil.ReadSecret` once and sends every nonempty value up to 64 KiB to `SetRepoSecret`.
- `ReadSecret` registers the value with `f.Redactor`, but `logging.Redactor.Add` silently drops values whose byte length is below four.
- A disposable CLI probe using the value `Q7z` and a fake HTTP 400 response containing `server echo Q7z` failed with the value visible in stderr.
- The parent spec requires that values never appear in argv, environment variables, URLs, queries, logs, action output, tables, JSON, templates, errors, or `--debug` diagnostics, without a short-value exception.

## New Behavior

- After the existing single `ReadSecret` call, `secret set` rejects a value when `len(value) < 4` with usage exit 10 and the message `repository secret must be at least 4 bytes`.
- The length check happens before `cmdutil.ResolveClient` and `SetRepoSecret`; a rejected value produces zero HTTP requests and is not included in the error, hints, logs, or action output.
- Length is measured in bytes, matching the existing 64 KiB limit and redactor. A four-byte value remains valid; multibyte UTF-8 values are measured by their encoded byte length.
- Values of four bytes or more retain the existing file, stdin, hidden-prompt, request-body, created/updated, error-mapping, and redaction behavior.
- The parent spec, `docs/commands.md`, and both secrets changelog fragments are updated to state the new minimum explicitly. The shared `internal/logging` and `internal/cli/cmdutil` implementations are not changed by this delta.

## Success Criteria

- One-, two-, and three-byte values are rejected with exit 10, the exact approved message, zero requests, and no value echo; coverage includes file/stdin input and the hidden-prompt path.
- A four-byte value is accepted and sends exactly one request with the existing private `{"data":...}` body; a multibyte boundary case verifies byte rather than rune counting.
- Existing nonempty values of at least four bytes, including the long leak markers, retain all current success, error, debug, and redaction tests.
- The new length guard has a mutation probe: removing or inverting it makes the new boundary tests fail; restoring it makes them pass.
- `scripts/changelog-assemble.sh --check`, focused secret/output tests, `make fmt`, `make test`, `make lint`, `make race`, and `make build` pass after the final edit. `make check` and live Forgejo integration remain deferred to `phase-close`.

## Verification

```text
Focused: go test ./internal/cli/secret ./internal/output
Fragments: scripts/changelog-assemble.sh --check
Format: make fmt
Unit: make test
Lint: make lint
Race: make race
Build: make build
```

## Boundaries

- **Always:** preserve the single `ReadSecret` call, register accepted values before the API call, keep values out of every output and diagnostic, test the byte boundary and zero-request refusal, and update module-local docs/changelog together.
- **Ask first:** any change to shared redactor/input behavior, any different minimum length, or any decision to continue accepting one-to-three-byte values through a broader contextual-redaction design.
- **Never:** naively lower the global redactor minimum (short common substrings would be replaced throughout unrelated output), add a value-carrying flag, weaken existing no-leak tests, or fold variables/B-76/phase-close work into this delta.

## Alternatives Considered

- **Register short values in the shared redactor:** rejected for this delta because globally replacing one-to-three-byte strings can corrupt unrelated output; a safe contextual design would be a separate, larger security change.
- **Reject short values in shared `ReadSecret`:** deferred because it would also change webhook secrets and authorization headers outside this module’s approved boundary.
- **Redact only command errors:** rejected as incomplete because it does not establish a safe boundary for every current and future output/diagnostic path.

## Open Questions

Approval of this delta explicitly confirms that repository Actions secret values shorter than four bytes may be rejected as usage errors. If those values must remain valid, do not implement this proposal; a broader contextual-redaction spec and security review are required instead.
