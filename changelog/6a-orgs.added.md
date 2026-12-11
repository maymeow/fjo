- `fjo org list|view|create|edit|delete|members` manage Forgejo
  organizations. `list`, `view` and `members` support `--json`, `--jq` and
  `--template`; `delete` asks for confirmation and requires `--yes` without a
  terminal. `org view` and `org members` report a private
  organization as "not found or not visible to this account" (exit 12) to
  accounts that cannot see it. On Forgejo 15 the creation time is not
  available (`createdAt` is `null`).
