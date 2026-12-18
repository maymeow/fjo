## 2026-12-18 — Route table timestamps through TableTime
Phase: gardening
Spec:  cmdutil.TableTime

Changed:
- Routed `org list`, `repo list`, `issue list`, and `pr list` table
  timestamps through `cmdutil.TableTime` (matching ssh-key / deploy-key).
- `TestTableTimeHelperIsNotCopied` fails when a command package calls
  `output.TimeAgo` directly instead of the helper.
