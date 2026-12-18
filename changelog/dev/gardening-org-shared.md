## 2026-12-18 — Shared org property flags and name validation
Phase: gardening
Spec:  org helpers (Phase 6a leftovers)

Changed:
- Added `addOrgPropertyFlags` / `orgProps` so `org create` and `org edit`
  share one registration of the seven property flags.
- Added `parseOrgName` and routed create/edit/delete/view/members and team
  commands through it (empty and OWNER/NAME rejected everywhere).
- `TestOrgSharedHelpersAreNotCopied` fails when those Usage/help strings
  are re-embedded outside `name.go` / `props.go`.
