## 2026-12-09 — Phase 6a: organizations
Phase: 6a
Spec: §16 Phase 6, docs/PHASE6.txt

Added:
- `internal/api/orgs.go`: `Org` model, `CreateOrgOptions`/`EditOrgOptions` and
  client calls for `/user/orgs`, `/users/{username}/orgs`, `/orgs`,
  `/orgs/{org}`, `/orgs/{org}/members`; all endpoints registered via
  `endpoint(...)` so the pinned-swagger test covers them.
- `internal/cli/org`: `fjo org list|view|create|edit|delete|members` with
  `--json/--jq/--template` on list, view and members. A 404 on an organization
  is reported as "not found or not visible to this account" (exit 12), 403
  keeps exit 11; `delete` uses `cmdutil.ConfirmAction` (`--yes` without TTY,
  exit 10). `edit` sends only the flags the user passed (pointer fields).
- `internal/output/org.go`: `Org` and `OrgMember` JSON schemas with
  `OrgFields`/`OrgMemberFields`; both catalogs added to
  `fields_docs_test.go` and `docs/commands.md`.
- `cmdutil.ReportAction`: shared stderr confirmation helper; the identical
  `repo.reportName` now delegates to it (TestNoDuplicateFunctions).
- Integration: `createAccount` helper in `test/integration/accounts_test.go`
  creates extra accounts through `POST /admin/users` and
  `POST /admin/users/{username}/tokens` with the admin token (no change to
  `scripts/test-forgejo.sh`); `TestOrgsAgainstForgejo` exercises
  owner/member/outsider on Forgejo 15 and 17.

Docs: `docs/commands.md` (`fjo org` section, JSON field catalogs),
`docs/compatibility.md` (15/17 matrix, command parity).
