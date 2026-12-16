## 2026-12-16 — Phase 6c: SSH key and deploy key commands
Phase: 6c
Spec:  §5.8, §9, §16 Phase 6

Added:
- `fjo ssh-key list|add|delete` (`internal/cli/sshkey`) and
  `fjo repo deploy-key list|add|delete` (`internal/cli/repo/deploykey.go`).
- `cmdutil.ResolveHostClient`, `cmdutil.ParsePositiveID`,
  `cmdutil.ReadKeyInput` (64 KiB limit, refuses a terminal on stdin) and
  `cmdutil.TableTime`.
- `cmdutil.ReadKeyInput` returns only an OpenSSH public key line or an SSH2
  or PEM public key block, and refuses private keys and any other input
  (exit 10), so a wrong `--key-file` does not send a secret to the server.
  Forgejo 15.0.11 and 17.0.1 accept all of these forms.

Changed:
- `fjo org` uses `cmdutil.ResolveHostClient` instead of its own `orgClient`.
- `allowedUnusedOptionsFields` is empty again: the commands assign every
  `CreateKeyOptions` field.

Verified on Forgejo 15.0.11 and 17.0.1:
- `DELETE /repos/{owner}/{repo}/keys/{id}` succeeds for an unknown id, so
  `repo deploy-key delete` looks the id up first and exits 12.
- The deploy key endpoints need repository admin permission; write is not
  enough.
