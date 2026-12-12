## 2026-12-11 — Shared download flag and stream-error helpers
Phase: gardening
Spec:  cmdutil.SaveFile / ExistingFromFlags

Changed:
- Added `cmdutil.CheckClobberFlags`, `cmdutil.RequireDir` and
  `cmdutil.StreamError`; `release download`, `run download` and `run logs`
  call them instead of copying the Usage strings or the
  write/cancel/network classification switch.
- `TestSharedDownloadHelpersAreNotCopied` fails when a command package
  embeds those Usage strings or reimplements the StreamError switch.
