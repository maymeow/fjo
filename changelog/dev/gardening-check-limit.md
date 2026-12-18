## 2026-12-18 — Shared --limit validation helper
Phase: gardening
Spec:  cmdutil helpers

Changed:
- Added `cmdutil.CheckLimit` and routed every list command's `--limit >= 1`
  check through it (removing `org.checkLimit` and the inline copies in
  issue/pr/release/run/repo/ssh-key list paths).
- `TestSharedLimitHelperIsNotCopied` fails when a command package embeds the
  Usage strings that belong in `CheckLimit`.
