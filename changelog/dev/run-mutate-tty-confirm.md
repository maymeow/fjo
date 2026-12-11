## 2026-12-11 — TTY-only run mutation confirmations
Phase: gardening
Spec:  cmdutil.ReportAction (PR for ReportAction sanitization)

Changed:
- `run rerun` / `run cancel` / `run delete` report success through
  `cmdutil.ReportAction` instead of always writing to stderr, so scripts
  get no confirmation noise (same behaviour as repo/org mutations).
- Tests lock non-TTY success paths to empty stderr and TTY paths to the
  `✓ …` line; reintroducing an unconditional `fmt.Fprintf(f.IO.ErrOut, …)`
  fails those tests.
