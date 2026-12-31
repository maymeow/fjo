# Capability Map: Phase 6e — Secrets, Variables, Close-out

Status: approved
Revision: 2026-12-31 — module-local command docs approved; B-76 assigned to a separate delta spec before phase-close

| Module id | Responsibility | Depends on |
|---|---|---|
| `actions-api` | Repository Actions secret/variable models, registered endpoints, client methods, and response-status handling | Merged 6d |
| `secrets` | Top-level `fjo secret list\|set\|delete` with `-R`, secure input through 6d `cmdutil.ReadSecret`, created/updated reporting, no value disclosure, and its command docs/JSON catalog/changelog | `actions-api`, merged 6d |
| `variables` | Top-level `fjo variable list\|get\|set\|delete` with `-R`, JSON field `value`, automatic POST-to-PUT fallback on HTTP 409, and its command docs/JSON catalog/changelog | `actions-api` |
| `phase-close` | Aggregate compatibility/README/INSTALL documentation, Phase 6 checklist, and integrated verification evidence | `secrets`, `variables` |

Build order: `actions-api` → `secrets` and `variables` in parallel → `phase-close`.

Before `phase-close`, the separate B-76 redirect delta spec must also be approved and implemented with regression tests and security review.

Repository scope only. Organization and user scopes, `/user/actions/secrets`, the B-71 workflow edit, and the v0.4.0 release are outside this initiative; B-71 and the release require separate human-led work.
