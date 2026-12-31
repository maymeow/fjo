# Capability Map: Phase 6e — Secrets, Variables, Close-out

Status: approved

| Module id | Responsibility | Depends on |
|---|---|---|
| `actions-api` | Repository Actions secret/variable models, registered endpoints, client methods, and response-status handling | Merged 6d |
| `secrets` | Top-level `fjo secret list\|set\|delete` with `-R`, secure input through 6d `cmdutil.ReadSecret`, created/updated reporting, and no value disclosure | `actions-api`, merged 6d |
| `variables` | Top-level `fjo variable list\|get\|set\|delete` with `-R`, including JSON field `value` and automatic POST-to-PUT fallback on HTTP 409 | `actions-api` |
| `phase-close` | Command and compatibility documentation, changelog fragments, Phase 6 checklist, and verification evidence | `secrets`, `variables` |

Build order: `actions-api` → `secrets` and `variables` in parallel → `phase-close`.

Repository scope only. Organization and user scopes, `/user/actions/secrets`, the B-71 workflow edit, and the v0.4.0 release are outside this initiative; B-71 and the release require separate human-led work.
