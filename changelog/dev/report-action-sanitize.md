## 2026-12-11 — Sanitize ReportAction confirmations
Phase: gardening
Spec:  prior pass PR #42 (termsanitize)

Changed:
- Added `cmdutil.ReportAction` (TTY-only stderr confirmation) that runs
  `name` through `OneLine` before printing, and pointed `repo.reportName` /
  `repo.reportRepo` at it so confirmations cannot inject terminal sequences.
- `termsanitize` documents `ReportAction` as a trusted sanitizing sink and
  covers the hand-rolled `fmt.Fprintf(…, apiField)` confirmation anti-pattern
  in its analysistest fixtures; `TestReportActionSanitizesAndSkipsNonTTY`
  fails if the helper stops sanitizing.
