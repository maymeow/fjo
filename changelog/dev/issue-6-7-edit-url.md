## 2026-12-31 — Validate issue edit metadata and HTTP URL schemes
Phase: gardening
Spec: GitHub issues #6 and #7

Fixed:
- Issue URL normalization retains the original scheme for host normalization,
  including the default HTTP port, and plain HTTP is refused unless the
  matching configured host explicitly enables `insecure_http`.
- `issue edit` resolves labels, milestone and assignees before `ReadBody`.
  Assignee existence is checked with `GetUser`, so an unknown login also fails
  before an editor or another body source is consumed.
- Regression tests reproduce both reported bugs and cover configured HTTP
  hosts, default port 80, subpath URLs and every edited metadata type.
