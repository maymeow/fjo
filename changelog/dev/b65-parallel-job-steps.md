## 2026-12-08 — Load job steps with bounded concurrency (B-65)
Phase: Phase 5 follow-up (B-65)
Spec:  §5.7; BACKLOG B-65

Changed:
- `Client.LoadJobSteps` (`internal/api/actions_jobs.go`) now fetches up to
  6 jobs in parallel (`jobStepsConcurrency = 6`) instead of one after
  another, preserving slice order and cancelling remaining requests on the
  first error or context cancellation.
- Added concurrency-bound, error-cancellation and context-cancellation
  tests in `internal/api/actions_jobs_test.go`, and made `jobRequests`
  atomic in `internal/cli/run/jobs_test.go`.
- Marked BACKLOG B-65 as done.
