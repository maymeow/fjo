## 2026-12-18 — Route --hostname through AddHostnameFlag
Phase: gardening
Spec:  cmdutil.AddHostnameFlag

Changed:
- Routed every command's `--hostname` registration through
  `cmdutil.AddHostnameFlag` (org, repo, api), aligning help text and the
  hidden `--host` alias with auth/ssh-key.
- `TestHostnameFlagUsesHelper` fails when a command package calls
  `StringVar`/`StringVarP` with `"hostname"` instead of the helper.
