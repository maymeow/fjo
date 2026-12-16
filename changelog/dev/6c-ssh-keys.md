## 2026-12-16 — Phase 6c: SSH keys and deploy keys (API and output layer)
Phase: 6c
Spec:  §5.8, §9, §16 Phase 6

Added:
- `internal/api/keys.go`: registered endpoints (`GET|POST /user/keys`,
  `DELETE /user/keys/{id}`, `GET|POST /repos/{owner}/{repo}/keys`,
  `DELETE /repos/{owner}/{repo}/keys/{id}`), models `PublicKey`, `DeployKey`,
  `CreateKeyOptions`, and client methods `ListUserKeys`, `CreateUserKey`,
  `DeleteUserKey`, `ListDeployKeys`, `CreateDeployKey`, `DeleteDeployKey`.
- `internal/output/key.go`: normalized `SSHKey`/`DeployKey` JSON schemas
  with `SSHKeyFields` and `DeployKeyFields` (fields common to Forgejo 15 and
  17 only; `updated_at`/`verified` of Forgejo 17 are omitted), registered in
  `fields_docs_test.go`.
- `docs/commands.md` sections for `fjo ssh-key` and `fjo repo deploy-key`,
  `docs/compatibility.md` marks Phase 6c as supported on 15 and 17.

Changed:
- Split the create payloads per the review: `CreateUserKeyOptions{Title, Key}`
  (Forgejo ignores `read_only` on `/user/keys`) and
  `CreateDeployKeyOptions{Title, Key, ReadOnly}`; `PublicKey.ReadOnly` removed
  because `/user/keys` never reports it.
Tests:
- `TestEndpointsExistInPinnedSpecs` covers the six new endpoints on both
  pinned specs; `TestJSONFieldsDocumented` covers the new catalogs.
