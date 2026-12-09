## 2026-12-09 — Phase 6 plan from an API spike
Phase: 6
Spec:  §5.8, §16 Phase 6; docs/PHASE6.txt; BACKLOG B-67 .. B-70

Added:
- docs/PHASE6.txt: milestones 6a to 6e, endpoints, verified server behaviour
  and checklist for v0.4.0 (organizations, teams, collaborators, SSH and
  deploy keys, webhooks, secrets, variables).
- BACKLOG B-71: remove the redundant release notes step from release.yaml
  before v0.4.0 (needs a human push).
- BACKLOG B-67 .. B-70: where secret values come from, masking of webhook
  credentials, command layout, deferred endpoints.
- Spike method: both pinned swaggers compared, then a probe on Forgejo 15.0.11
  and 17.0.1 containers with an admin owner, a read collaborator and an
  outsider. The only difference in the status codes was
  `GET /user/actions/secrets` (404 on 15, 200 on 17).
- docs/PHASE6-TASKS.md: self-contained task specs 6a to 6e for agents (scope,
  checkable acceptance criteria, order, shared rules); `.agent/` added to
  .gitignore so task and status files are not committed.
- scripts/agent-task.sh <6a..6e>: writes `.agent/task.md` from that file.
- Review fixes: webhook model stays raw and output masks it (edit sends only
  changed fields), two stdin sources are a usage error, teams are matched by
  exact name, `ssh-key add` has no `--read-only` (probed: user keys ignore
  `read_only` on 15 and 17), task rules use the real exit-code mapping
  (422 -> 13, 400 -> 1), permission fixtures separate public (11) from private
  (12), the status file format is in the task file, agent-task.sh checks the id.

Changed:
- Spec §5.8: `webhook`, `secret` and `variable` move from `fjo repo ...` to
  top-level groups as in gh (B-69); `fjo org delete` added and `fjo user` marked deferred (B-70). B-67, B-68 and B-70 accepted as proposed.

Fixed:
- docs/PHASE5.txt: B-58 was still unticked although it was closed in 5d.
