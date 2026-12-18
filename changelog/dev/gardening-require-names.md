## 2026-12-18 — Shared empty-name validation helper
Phase: gardening
Spec:  cmdutil helpers

Changed:
- Added `cmdutil.RequireNames` and routed `org.requireNames`,
  `repo.requireUser`, and the inline empty-name checks in `org edit`,
  `org delete`, and `repo create` through it.
- `TestSharedRequireNamesHelperIsNotCopied` fails when a command package
  embeds the Usage strings that belong in `RequireNames`.
