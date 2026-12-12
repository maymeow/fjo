## 2026-12-12 — Phase 6b: teams and collaborators
Phase: 6b
Spec:  §5.8, §16 Phase 6

Added:
- `internal/api/teams.go` and `internal/api/collaborators.go`; `fjo org teams`
  (with `members` and `repos`) and `fjo repo collaborator`.
- `cmdutil.WriteUsers` and `cmdutil.CheckPermission`, shared by both.

Changed:
- `fjo org members` prints through `cmdutil.WriteUsers`.
Deviations from spec:
- Team names are resolved from `/orgs/{org}/teams`, not `teams/search`, and a
  404 on a team write by a non-owner is reported as exit 11 (B-73).
Tests:
- Unit tests for both command groups; `test/integration/teams_test.go` on
  Forgejo 15.0.11 and 17.0.1. `make race` not run (no C compiler on Windows).
