## 2026-12-11 — Bump Go to 1.27.5 and golang.org/x/net to v0.64.0
Phase: maintenance
Spec:  none

Changed:
- go.mod: `go 1.27.4` -> `go 1.27.5` (CI reads the version from go.mod), and
  `golang.org/x/net` v0.62.0 -> v0.64.0 (pulls `golang.org/x/text` v0.43.0 ->
  v0.44.0).

Fixed:
- govulncheck in CI failed on every branch: GO-2026-7052, GO-2026-7051,
  GO-2026-7049 and GO-2026-7038 (net/http, net/http/internal/http2,
  encoding/json, golang.org/x/net). All are fixed in Go 1.27.5 or x/net v0.64.0.
  `govulncheck ./...` now reports no vulnerabilities.
