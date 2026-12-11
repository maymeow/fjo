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
  keeps exit 11 (also `edit`/`delete` on a private org, B-72); `delete` uses `cmdutil.ConfirmAction` (`--yes` without TTY,
  exit 10). `edit` sends only the flags the user passed (pointer fields).
- `internal/output/org.go`: `Org` and `OrgMember` JSON schemas with
  `OrgFields`/`OrgMemberFields`; both catalogs added to
  `fields_docs_test.go` and `docs/commands.md`.
- `cmdutil.ReportAction`: shared stderr confirmation helper; the identical
  `repo.reportName` now delegates to it (TestNoDuplicateFunctions).
- Integration: `createAccount` helper in `test/integration/accounts_test.go`
  creates extra accounts through `POST /admin/users` with the admin token and
  generates their tokens with `forgejo admin user generate-access-token` in the
  test container (no change to `scripts/test-forgejo.sh`);
  `TestOrgsAgainstForgejo` exercises owner/member/outsider on Forgejo 15 and 17.
- `api.Org.Created` and `output.Org.CreatedAt` are `*time.Time`: Forgejo 15's
  Organization has no `created` field, so `org list` shows an empty CREATED
  cell and `createdAt` is `null` there. `org members` checks the organization
  with `GET /orgs/{org}` when the list is empty (exit 12 when invisible).

Docs: `docs/commands.md` (`fjo org` section, JSON field catalogs),
`docs/compatibility.md` (15/17 matrix, command parity).
