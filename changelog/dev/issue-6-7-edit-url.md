## 2026-12-31 — Validate issue edit metadata and HTTP URL schemes
Phase: gardening
Spec: GitHub issues #6 and #7

Fixed:
- Issue URL normalization retains the original scheme for host normalization,
  including the default HTTP port, and plain HTTP is refused unless the
  matching configured host explicitly enables `insecure_http`.
- `issue edit` resolves labels and milestone before `ReadBody`. Assignee
  prevalidation skips current assignees, checks other logins through the
  repository-scoped assignees endpoint, and falls back to the previous
  server-side validation on 403 so restricted tokens gain no new scope requirement.
- Assignee conflict detection, removal and deduplication use case-insensitive
  login comparisons, matching validation and Forgejo semantics.
- Regression tests reproduce both reported bugs and cover configured HTTP
  hosts, default port 80, subpath URLs, every edited metadata type, repository
  assignee validation, current-assignee lookup elimination and 403 fallback.
