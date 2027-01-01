## 2027-01-01 — Phase 6e: B-76 redirect body replay protection
Phase: 6e (B-76)
Spec: §7.4; spec/SPEC-b76-redirect.md; spec/SPEC-actions-api.md; docs/BACKLOG.txt B-76

Fixed:
- `internal/api/client.go` binds the redirect policy to the existing instance
  scope. `internal/api/transport.go` refuses an upcoming 307/308 request when
  its body is non-nil, not `http.NoBody`, and its target is outside that scope.
  The static sentinel is `refusing to resend a request body outside the
  instance scope`; policy code does not read or log the body.
- `internal/api/errors.go` classifies the sentinel as `fjoerr.KindGeneral`,
  non-transient, and not retryable. `authTransport`, exported client
  contracts, TLS/proxy behavior, chain limits, and token stripping are
  unchanged.
- Real TLS `httptest` coverage proves the original cross-origin and
  out-of-base-path marker leaks failed before the guard and pass afterward,
  with origin once, target zero, and no marker in errors/debug output. Other
  controls cover general/non-transient classification, replayable-GET retry
  refusal, exact same-scope method/body/token preservation, multi-hop
  refusal, body-dropping 301/302/303, nil/`http.NoBody`/empty-reader hops,
  custom no-`GetBody` no-follow behavior, and real `Download`/`ArtifactZip`
  body-less cross-scope success.
- Four temporary mutations failed for the expected reasons: guard removal
  leaked markers; removing the `http.NoBody` exemption refused empty-reader
  replays; removing permanent classification caused four origin calls; and
  an overbroad all-out-of-scope guard broke body-dropping and body-less
  download controls. Every mutation was restored with focused green reruns
  and an empty production diff.
- At clean ref `f2cab5f`, `go test ./internal/api`, `make fmt`, `make test`,
  `make lint` (0 issues), `make race`, and `make build` all passed after the
  final restoration. Detailed commands and results are in `tasks/todo.md`.

Notes / next steps:
- Independent security review, parent-record folding, and separate human
  close remain gated tasks. Aggregate phase-close documentation, `make check`,
  and live Forgejo 15/17 integration remain deferred; no live result is
  claimed here.
