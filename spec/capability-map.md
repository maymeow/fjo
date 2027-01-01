# Capability Map: Phase 6e — Secrets, Variables, Close-out

Status: implemented
Revision: 2027-01-01 — B-76 implemented and human-approved at a6eda91; phase-close implemented and verified in PR #74

| Module id | Responsibility | Depends on |
|---|---|---|
| `actions-api` | Repository Actions secret/variable models, registered endpoints, client methods, and response-status handling | Merged 6d |
| `secrets` | Top-level `fjo secret list\|set\|delete` with `-R`, secure input through 6d `cmdutil.ReadSecret`, created/updated reporting, no value disclosure, and its command docs/JSON catalog/changelog | `actions-api`, merged 6d |
| `variables` | Top-level `fjo variable list\|get\|set\|delete` with `-R`, JSON field `value`, automatic POST-to-PUT fallback on HTTP 409, and its command docs/JSON catalog/changelog | `actions-api` |
| `phase-close` | Aggregate compatibility/README/INSTALL documentation, Phase 6 checklist, and integrated verification evidence | `secrets`, `variables`, B-76 |

Build order: `actions-api` → `secrets` and `variables` in parallel → B-76 redirect delta → `phase-close`.

B-76 implementation is complete in `spec/SPEC-b76-redirect.md` at independently reviewed ref `c0ba056`, with real-client regression/preservation tests, restored mutation evidence, changelog fragments, and two APPROVE reviews with no unresolved Critical/Required findings. Human B-76 approval is recorded at technical ref `a6eda91`. `phase-close` is complete; B-71 and the v0.4.0 release remain separately gated human work.

Repository scope only. Organization and user scopes, `/user/actions/secrets`, the B-71 workflow edit, and the v0.4.0 release are outside this initiative; B-71 and the release require separate human-led work.
