# Command reference

> Will be generated from the cobra command tree (IMPLEMENTATION §14).

## Global flags

| Flag | Description |
|---|---|
| `--color auto\|always\|never` | Use color in output |
| `--verbose` | Show progress details on stderr |
| `--debug` | Show sanitized diagnostic details on stderr (also `FJO_DEBUG=1`) |
| `-h, --help` | Show help |
| `-v, --version` | Show version |

## Output flags

Commands with structured output (`repo list`, `repo view`, the issue and
pull request list/view commands and `pr checks`) add:

| Flag | Description |
|---|---|
| `--json FIELDS` | Output JSON with a comma-separated field list |
| `-q, --jq EXPR` | Filter JSON output using a jq expression |
| `-t, --template TPL` | Format JSON output using a Go template |
| `--no-pager` | Disable the pager for this command |

`--json` requires at least one field. Bare `--json` is a usage error (exit 10)
that lists the available fields, sorted. Unknown fields, and `--jq` or
`--template` without `--json`, are usage errors too. JSON is indented when
stdout is a terminal and compact otherwise; `--json` is never sent through the
pager. As in gh, a `--jq` result that is a string is printed raw, without JSON
quotes (`--jq '.[].title'` prints one title per line); other results are JSON.

Text from the server (descriptions, titles, `--jq` strings and `--template`
string values) is sanitized before it is written to a terminal: control
characters are shown in caret notation (`^[` for ESC), so they cannot inject
terminal escape sequences (intentional ANSI sequences from the template `color`
helper are preserved). Tables are sanitized in TSV mode as well; raw `--json`,
piped `--jq` and piped `--template` output keep the exact values.

The pager is chosen from `FJO_PAGER`, the `defaults.pager` config value,
`PAGER`, then `less -FRX`. It is not started when stdout is not a terminal,
when `--no-pager` is given, or when the pager executable is missing. The
editor used by `--editor` follows `FJO_EDITOR`, `defaults.editor`, `VISUAL`,
`EDITOR`, then `notepad` on Windows or `nano` elsewhere. `--editor` needs a
terminal; without one it is a usage error. `--body ""` is an explicit empty
body (it conflicts with `--body-file` like any other `--body`).

Templates support `tablerow`, `tablerender`, `timeago`, `color`, `join`,
`pluck` and `truncate`.

## fjo version

Show version information.

```text
$ fjo version
fjo version 0.0.1
commit: abc1234def56
built: 2026-11-13T12:00:00Z
go: go1.27.4
platform: windows/amd64
```

## fjo auth

Manage Forgejo logins. Tokens are stored in the OS credential store, or in
`credentials.yaml` with `--insecure-storage`; they are never written to
`config.yaml`. See [authentication.md](authentication.md) for the full model.

```text
fjo auth login
fjo auth logout
fjo auth status
fjo auth switch
fjo auth token
```

### fjo auth login

```text
fjo auth login [flags]
```

| Flag | Description |
|---|---|
| `-h, --hostname HOST` | Host ID or URL (default: `FJO_HOST`, then a prompt) |
| `--with-token` | Read the token from standard input (required without a terminal) |
| `-w, --web` | Open the token settings page in the browser |
| `-p, --git-protocol ssh\|https` | Protocol for git operations on this host |
| `--insecure-storage` | Store the token in a plain-text file instead of the OS keyring |
| `--insecure-http` | Allow plain HTTP for this host (trusted development hosts only) |

The token is verified with `GET /user` before it is stored. `login` refuses to
run while `FJO_TOKEN` is set.

### fjo auth status

Verify every stored token and print the accounts per host. Exit code 1 if any
token is invalid or a host cannot be reached.

| Flag | Description |
|---|---|
| `-h, --hostname HOST` | Limit the report to one host |
| `-t, --show-token` | Print the tokens (sensitive) |
| `-a, --active` | Show only active accounts |

### fjo auth switch

Change the active account for a host. Without `--user`, the only other account
is used, or a prompt is shown; an ambiguous choice without a terminal fails.

| Flag | Description |
|---|---|
| `-h, --hostname HOST` | Host to switch (default: the only host with several accounts) |
| `-u, --user USER` | Account to switch to |

### fjo auth logout

Delete a stored token and forget the account. Removing the active account
promotes the next one; removing the last account removes the host entry.

| Flag | Description |
|---|---|
| `-h, --hostname HOST` | Host to log out of |
| `-u, --user USER` | Account to log out of |

### fjo auth token

Print the token for a host and account to standard output. This is sensitive;
it exists for scripting and is never included in diagnostic logs.

| Flag | Description |
|---|---|
| `-h, --hostname HOST` | Host whose token to print |
| `-u, --user USER` | Account whose token to print (default: the active account) |

## fjo repo

Work with repositories (IMPLEMENTATION §5.3). Commands that accept
`[<repository>]` (`[HOST/]OWNER/REPO` or a clone URL) use the repository of the
current directory when it is omitted:

1. `-R/--repo` on commands that accept it (view, fork, edit, rename, delete,
   archive, unarchive, sync)
2. `FJO_REPO`
3. the default chosen with `fjo repo set-default`
4. the git remote that points to a known Forgejo host (configured hosts and
   `FJO_HOST`). Remotes on other hosts are ignored; `origin` is not special.
   Several remotes pointing to *different* repositories are an error (exit 10)
   with a hint to use `set-default`.

HTTPS remotes are matched against host IDs including subpath installs
(`https://example.com/forgejo/owner/repo.git`); SSH remotes through
`ssh_hosts` of a host entry, else by hostname (ambiguous hostnames are
reported, not guessed).

### fjo repo view [<repository>]

| Flag | Description |
|---|---|
| `-R, --repo REPO` | Select the repository: `[HOST/]OWNER/REPO` |
| `-w, --web` | Open the repository in the browser (prints the URL when no browser is available) |
| `-b, --branch BRANCH` | Open a branch (with `--web`) |
| `--json FIELDS` | Output JSON with the selected fields |
| `-q, --jq EXPR` | Filter JSON output with jq (requires `--json`) |
| `-t, --template TPL` | Format JSON output with a Go template (requires `--json`) |
| `--no-pager` | Disable the pager |

<!-- json-fields:RepositoryFields -->
JSON fields: `name`, `nameWithOwner`, `description`, `isPrivate`,
`isInternal`, `isFork`, `isMirror`, `isTemplate`, `isArchived`, `isEmpty`,
`defaultBranch`, `primaryLanguage`, `topics`, `url`, `cloneUrl`, `sshUrl`,
`websiteUrl`, `stargazerCount`, `forkCount`, `openIssueCount`,
`openPullRequestCount`, `parent`, `createdAt`, `updatedAt`.

On a terminal: name, description, visibility/fork/archived, default branch,
counters and URL. Otherwise stable `key:<TAB>value` lines (`name`,
`description`, `visibility`, `default_branch`, `fork`, `parent`, `mirror`,
`archived`, `stars`, `forks`, `open_issues`, `open_pull_requests`, `url`,
`clone_url`, `ssh_url`).

### fjo repo list [<owner>]

Repositories owned by a user or organization (default: the authenticated
user), most recently updated first.

| Flag | Description |
|---|---|
| `-L, --limit N` | Maximum number of repositories (default 30) |
| `--visibility public\|private` | Filter by visibility |
| `--archived` / `--no-archived` | Only / no archived repositories |
| `--fork` / `--source` | Only forks / only non-forks |
| `--hostname HOST` | Forgejo host (default: `FJO_HOST`, `defaults.host`) |
| `--json FIELDS` | Output JSON with the selected fields |
| `-q, --jq EXPR` | Filter JSON output with jq (requires `--json`) |
| `-t, --template TPL` | Format JSON output with a Go template (requires `--json`) |
| `--no-pager` | Disable the pager |

JSON fields are the same as `repo view --json`. Non-TTY output is
tab-separated: `full_name`, description (one line), info (`private`, `fork`,
`archived`, `mirror`), updated time (RFC 3339).

### fjo repo create <name>

Create a repository for the authenticated user or an organization. `<name>`
may be `OWNER/NAME`; without `--private` or `--public` the server default
visibility is used.

| Flag | Description |
|---|---|
| `--hostname HOST` | Forgejo host (default: `FJO_HOST`, `defaults.host`) |
| `--owner ORG` | Organization that will own the repository |
| `--description TEXT` | Repository description |
| `--private` / `--public` | Visibility (mutually exclusive) |
| `--initialize` | Create an initial commit |
| `--gitignore NAME` | Gitignore template (requires `--initialize`) |
| `--license NAME` | License template (requires `--initialize`) |
| `--default-branch NAME` | Default branch (requires `--initialize`) |
| `--clone` | Clone the new repository after creating it |

The repository URL is printed on stdout. A failed creation changes nothing; a
failed clone reports the created repository and how to clone it manually.

### fjo repo clone <repository> [<directory>] [-- <gitflags>...]

Clone a repository using the installed `git`. The URL is chosen from the
host's `git_protocol` (`ssh` or `https`; see `fjo auth login --git-protocol`).
Arguments after `--` are passed to `git clone` unchanged. The default
directory is the repository name.

Clone URLs and repository names come from the server and are treated as
untrusted: only `https`, `http` and `ssh` URLs are accepted (no options,
`file://`, local paths or `<helper>::` transports), the URL and directory are
passed after `--`, and a server-provided name is used as a directory only if
it is a single safe path element (otherwise pass the directory explicitly).
The same applies to `repo create --clone` and `repo fork --clone`.

### fjo repo fork [<repository>]

Fork a repository into the authenticated user's account or an organization.

| Flag | Description |
|---|---|
| `-R, --repo REPO` | Select the source repository |
| `--org ORG` | Fork into this organization (default: your account) |
| `--name NAME` | Name of the fork (default: the source name) |
| `--clone` | Clone the fork and add the source as the `upstream` remote |

### fjo repo edit [<repository>]

Edit repository properties. Only flags that are passed are changed.

| Flag | Description |
|---|---|
| `-R, --repo REPO` | Select the repository |
| `--description TEXT` | Set the description (empty clears it) |
| `--homepage URL` | Set the homepage URL |
| `--visibility public\|private` | Change visibility |
| `--default-branch NAME` | Change the default branch |

Forgejo's API has no `internal` visibility value, so only public and private
are accepted.

### fjo repo rename <new-name> / rename <repository> <new-name>

Rename a repository. With one argument the repository is resolved normally
(`-R`, `FJO_REPO`, the default, or the only remote); the two-argument form
selects it explicitly. This is a destructive operation and asks for
confirmation; `--yes` skips the prompt (required without a terminal).

Inside a clone, every git remote that points to the renamed repository gets
the new name in its fetch and push URLs; the URL form (HTTPS, SSH, scp-like,
`.git` suffix) is kept. A remote that cannot be updated is reported as a
warning; the rename itself has already succeeded.

### fjo repo delete [<repository>]

Delete a repository and everything in it. On a terminal you must type the
repository name (`OWNER/REPO`, or `HOST/OWNER/REPO`) to confirm; "y" is not
enough. `--yes` skips the prompt and is required without a terminal. Accepts
`-R/--repo`.

### fjo repo archive [<repository>] / unarchive [<repository>]

Archive a repository (read-only) or make it writable again. `archive` asks for
confirmation and supports `--yes`; `unarchive` does not need confirmation.
Both accept `-R/--repo`.

### fjo repo sync [<repository>]

Sync a fork with its upstream repository. Without `--branch` only the default
branch is synced.

| Flag | Description |
|---|---|
| `-R, --repo REPO` | Select the fork |
| `-b, --branch BRANCH` | Sync this branch instead of the default branch |

### fjo repo set-default [<repository>]

Choose the repository used in this clone when several remotes point to
different repositories. Stored as `remote.<name>.fjo-resolved` in the local
`.git/config`. The repository must be one of the remotes; without an argument
the only candidate is taken, or a prompt is shown on a terminal.

| Flag | Description |
|---|---|
| `-v, --view` | Print the current default (`HOST/OWNER/REPO`) |
| `-u, --unset` | Remove the default |

### fjo repo collaborator

Work with the collaborators of a repository. All commands accept
`-R/--repo`. Changing collaborators requires admin permission on the
repository (exit 11 otherwise).

| Command | Flags and behavior |
|---|---|
| `repo collaborator list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `repo collaborator add <user>` | `--permission read\|write\|admin` (default `write`); for an existing collaborator it changes the permission; an unknown user is exit 13 |
| `repo collaborator remove <user>` | `--yes`/`-y` required without a terminal (exit 10); exit 12 when the user is not a collaborator |
| `repo collaborator permission <user>` | Prints the effective permission of the user |

`list` and `permission` support `--json FIELDS`, `--jq` and `--template`.
`list --json` uses the same fields as `org members`.
<!-- json-fields:CollaboratorPermissionFields -->
JSON fields for `permission`: `login`, `permission`, `roleName`.

### fjo repo deploy-key

Work with the deploy keys of a repository. All commands accept
`-R/--repo [HOST/]OWNER/REPO`. Listing, adding and deleting deploy keys requires
admin permission on the repository (exit 11 otherwise).

| Command | Flags and behavior |
|---|---|
| `repo deploy-key list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `repo deploy-key add` | `--title` (required), `--key-file <path>` (`-` or omitted reads stdin when it is not a TTY; reading from an interactive terminal without `--key-file` is exit 10), `--allow-write` (deploy keys are read-only by default) |
| `repo deploy-key delete <id>` | `--yes`/`-y` required without a terminal (exit 10); exit 12 for an id the repository does not have (checked before the confirmation, because Forgejo reports success for it) |

`list` supports `--json FIELDS`, `--jq` and `--template`. Tables show the
fingerprint, never the full key. A duplicate key answers 422 with the server
message (exit 13).
<!-- json-fields:DeployKeyFields -->
JSON fields: `databaseId`, `title`, `key`, `fingerprint`, `readOnly`, `url`,
`createdAt`.

## fjo org

Work with organizations (IMPLEMENTATION §5.8). All commands target the host
selected by `--hostname` (default: `FJO_HOST`, `defaults.host`). A private
organization answers 404 to `org view` from accounts that cannot see it; fjo
reports that as exit 12 with "not found or not visible to this account".
`org edit` and `org delete` on it answer 403 (exit 11).

| Command | Flags and behavior |
|---|---|
| `org list` (`ls`) | `--user NAME` lists the organizations that user belongs to (default: authenticated user), `-L/--limit` (default 30), `--hostname` |
| `org view <org>` | `--hostname`; TTY shows details, non-TTY prints `key:<TAB>value` lines |
| `org create <name>` | `--full-name`, `--description`, `--website`, `--location`, `--email`, `--visibility public\|limited\|private`, `--repo-admin-change-team-access`, `--hostname` |
| `org edit <org>` | Same property flags as `create`; only the flags you pass are changed; requires owner (exit 11 otherwise) |
| `org delete <org>` | `--yes`/`-y` required without a terminal (exit 10); otherwise a confirmation prompt |
| `org members <org>` | `-L/--limit` (default 30), `--hostname`; accounts that are not members see only public members; exit 12 when the organization is not visible |

`list`, `view` and `members` support `--json FIELDS`, `--jq`, `--template` and
`--no-pager`.
<!-- json-fields:OrgFields -->
JSON fields: `databaseId`, `name`, `displayName`, `description`, `email`,
`website`, `location`, `visibility`, `avatarUrl`, `repoAdminChangeTeamAccess`,
`createdAt` (`null` on Forgejo 15, which does not report it).
<!-- json-fields:OrgMemberFields -->
JSON fields for `org members`: `databaseId`, `login`, `fullName`, `avatarUrl`.

Non-TTY `org list` is a TSV: name, description (one line), visibility, created
time (RFC 3339; empty on Forgejo 15). `org members` lists login and full name. Empty lists print a
diagnostic to stderr; JSON is `[]`.

### fjo org teams

Teams are selected by name, ignoring case; an unknown name is exit 12. Accounts
that are not organization members cannot list teams (exit 11).
Changing teams requires organization owner permission (exit 11 otherwise). A
private organization that the account cannot see is exit 12.

| Command | Flags and behavior |
|---|---|
| `org teams list <org>` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `org teams view <org> <team>` | Prints `key:<TAB>value` lines |
| `org teams create <org> <team>` | `--description`, `--permission read\|write\|admin` (default `read`), `--includes-all-repositories`, `--can-create-org-repo`; a `read` or `write` team gets every repository section |
| `org teams edit <org> <team>` | Same flags as `create` plus `--name`; only the flags you pass are changed; the permission and repository access of the `Owners` team cannot be changed (exit 10) |
| `org teams delete <org> <team>` | `--yes`/`-y` required without a terminal |
| `org teams members list\|add\|remove <org> <team> [<user>]` | `remove` needs `--yes` without a terminal and is exit 12 for a non-member |
| `org teams repos list\|add\|remove <org> <team> [<repo>]` | `<repo>` is `REPO` or `ORG/REPO` of the same organization; `remove` needs `--yes` without a terminal and is exit 12 for a repository the team does not have |

All commands accept `--hostname`. `list`, `view`, `members list` and
`repos list` support `--json FIELDS`, `--jq` and `--template`. `members list`
uses the fields of `org members`, `repos list` those of `repo list`.
<!-- json-fields:TeamFields -->
JSON fields for teams: `databaseId`, `name`, `description`, `permission`,
`includesAllRepositories`, `canCreateOrgRepo`, `units`.

## fjo secret

Work with the Actions secrets of a repository. The repository is selected with
`-R/--repo [HOST/]OWNER/REPO`. Listing and changing secrets requires admin
permission on the repository (exit 11 otherwise); a repository that is not
visible answers exit 12.

| Command | Flags and behavior |
|---|---|
| `secret list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `secret set <name>` | `--body-file <path>` (`-` reads stdin; omitted reads non-TTY stdin or opens a hidden TTY prompt); no value-carrying or JSON flags |
| `secret delete <name>` | `-y/--yes` skips confirmation; otherwise prompts on a TTY and refuses without a terminal (exit 10); no JSON flags |

`list` supports `--json FIELDS`, `--jq` and `--template`. Tables show only the
secret name and creation time, never a value. Empty lists print a diagnostic to
stderr; JSON is `[]`.
<!-- json-fields:SecretFields -->
JSON fields for repository Actions secrets: `createdAt`, `name`.

`set` reads at most 64 KiB, trims trailing CR/LF, and rejects empty values and
values shorter than 4 bytes after trimming, as well as an explicitly empty
`--body-file ""` and `--body-file -` on a terminal, with usage exit 10. Short
values fail before repository resolution or any request with
`repository secret must be at least 4 bytes`. The value is sent only in the
request body and is registered with the redactor before the request; it never
appears in argv, the environment, URLs, action output, errors, or `--debug`.
HTTP 201 reports `Created secret <name>` and HTTP 204 reports
`Updated secret <name>` on a terminal. `delete` confirms the name and repository before sending one DELETE;
declining or a non-TTY refusal sends no request, and `Deleted secret <name>` is
reported only after success. For both mutation commands, server-side name
errors preserve the server text: HTTP 400 exits 1, 403 exits 11, 404 exits 12,
and 409/422 exit 13.

## fjo variable

Work with the Actions variables of a repository. The repository is selected with
`-R/--repo [HOST/]OWNER/REPO`. Listing and changing variables requires admin
permission on the repository (exit 11 otherwise); a repository that is not
visible answers exit 12.

| Command | Flags and behavior |
|---|---|
| `variable list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `variable get <name>` | `--json`, `--jq`, `--template`; no pager flag |
| `variable set <name>` | `--body <value>` or `--body-file <path>` (`-` reads stdin); omitted reads non-TTY stdin or a visible TTY prompt; no JSON flags |
| `variable delete <name>` | `-y/--yes` skips confirmation; no JSON flags |

`list` supports `--json FIELDS`, `--jq` and `--template`. Tables show `NAME`
and `VALUE`; shared table/TSV cells collapse whitespace, while structured
output preserves line breaks subject to terminal sanitization. Empty lists
print a diagnostic to stderr; JSON is `[]`. `get` prints the sanitized raw value
plus one newline by default, preserving line breaks. Its JSON output is one
object, not an array, and jq/template use the same two-field projection.
<!-- json-fields:VariableFields -->
JSON fields for repository Actions variables: `name`, `value`.

`set` preserves `--body` exactly and allows only an explicit `--body ""` to be
empty. File, stdin, and visible-prompt input trims trailing CR/LF and rejects
empty results with usage exit 10; an explicitly empty `--body-file ""` and
using both source flags are also usage errors. Explicit `-` reads stdin even on
a TTY. If omitted input would require a prompt but prompting is disabled or
standard output is redirected, `set` refuses before any request with usage exit
10 and `cannot prompt for the variable value when not running interactively`;
explicit `--body`, `--body-file`, and piped stdin still work. A successful POST
reports `Created variable <name>` on a terminal. A concrete POST 409 response
triggers exactly one PUT with the same `value`-only body and reports
`Updated variable <name>` instead; other POST errors and every
PUT error are returned without another request. Non-TTY success is silent.

`delete` confirms the variable name and repository before sending one DELETE.
Declining exits 2 and non-TTY refusal without `--yes` exits 10; both send no
request. Success reports `Deleted variable <name>` on a terminal only after the
server succeeds; non-TTY success is silent. Server-side name errors preserve
the server text: HTTP 400 exits 1, 403 exits 11, 404 exits 12, and
otherwise-unhandled 409/422 responses exit 13. A POST 409 alone triggers the
single value-only PUT described above.

## fjo ssh-key

Work with the SSH keys of the authenticated user. All commands target the host
selected by `--hostname` (default: `FJO_HOST`, `defaults.host`).

| Command | Flags and behavior |
|---|---|
| `ssh-key list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `ssh-key add` | `--title` (required), `--key-file <path>` (`-` or omitted reads stdin when it is not a TTY; reading from an interactive terminal without `--key-file` is exit 10) |
| `ssh-key delete <id>` | `--yes`/`-y` required without a terminal (exit 10); exit 12 for an unknown id |

`list` supports `--json FIELDS`, `--jq` and `--template`. Tables show the
fingerprint, never the full key. `POST /user/keys` ignores `read_only` on
Forgejo 15 and 17, so there is no `--read-only` flag. A duplicate or invalid key
answers 422 with the server message (exit 13). `ssh-key add` and
`repo deploy-key add` send only one public key (OpenSSH `ssh-*`,
`ecdsa-sha2-*` or `sk-*` line, SSH2 or PEM public key block); a private key or
any other input is refused locally (exit 10).
<!-- json-fields:SSHKeyFields -->
JSON fields: `databaseId`, `title`, `key`, `keyType`, `fingerprint`, `url`,
`createdAt`.

## fjo webhook

Work with the webhooks of a repository. The group is top-level as in gh
(B-69); the repository is selected with `-R/--repo [HOST/]OWNER/REPO` like the
other repository commands. Reading and changing webhooks requires admin
permission on the repository (exit 11 otherwise); an unknown hook id is
exit 12.

| Command | Flags and behavior |
|---|---|
| `webhook list` (`ls`) | `-L/--limit` (default 30), `--no-pager` |
| `webhook view <id>` | TTY shows details, non-TTY prints `key:<TAB>value` lines; `--no-pager` |
| `webhook create` | `--url` (required), `--type` (default `forgejo`), `--content-type json\|form` (default `json`), `--event` (repeatable), `--branch-filter`, `--active` (default on), `--secret-file <path>`, `--auth-header-file <path>` |
| `webhook edit <id>` | `--url`, `--content-type`, `--event`, `--branch-filter`, `--active`, `--secret-file`, `--auth-header-file`; only the flags you pass are sent in the PATCH (plus the stored events and branch filter, see below), and an edit that changes nothing is a usage error (exit 10) |
| `webhook delete <id>` | `--yes`/`-y` required without a terminal (exit 10); otherwise a confirmation prompt |
| `webhook test <id>` | Queues a test delivery; HTTP 204 confirms the delivery was queued, not that it succeeded |

`list`, `view`, `create` and `edit` support `--json FIELDS`, `--jq` and
`--template`.
<!-- json-fields:HookFields -->
JSON fields: `active`, `branchFilter`, `config`, `contentType`, `createdAt`,
`events`, `hasAuthorizationHeader`, `id`, `type`, `updatedAt`, `url`.

`webhook edit --secret-file` may have no effect: the Forgejo 15 and 17 sources
never apply a secret sent in a PATCH (B-74, not verified against a live
delivery). To rotate a webhook secret, delete the webhook and create it again.

Secret values are never passed as plain flag arguments (B-67): `--secret-file`
and `--auth-header-file` name a file, `-` reads standard input, and an
interactive terminal gets a hidden prompt. At most one value may come from
stdin per invocation; two stdin sources are a usage error (exit 10) before any
request is sent. Every value read this way is registered with the output
redactor so `--debug` diagnostics cannot leak it.

All output forms — table, detail, `--json`/`--jq`/`--template` and `--debug`
diagnostics — mask credentials (B-68): the authorization header appears only
as the `hasAuthorizationHeader` set/unset indicator and the config `secret`
entry is never shown. `webhook edit` never re-sends the
`authorization_header` or `config.secret`, so values already stored on the
server are not overwritten by an unrelated edit. Forgejo resets the events to
`push` and clears the branch filter when a PATCH omits them, so `webhook edit`
reads the stored hook and re-sends those two fields unless you pass `--event`
or `--branch-filter`. `fjo api` is the raw fallback: it
returns the `authorization_header` of a hook in clear text (Forgejo returns it
on both 15 and 17) and does not mask it; use `fjo webhook` when the value must
not appear in output.

## fjo issue

Work with repository issues. All commands accept `-R/--repo [HOST/]OWNER/REPO`
and otherwise use the same repository selection as `fjo repo`. An issue
argument accepts `42`, `#42` or a full issue URL; the URL selects the host
and repository even when `--repo` or `FJO_REPO` selects something else.

| Command | Flags and behavior |
|---|---|
| `issue list` (`ls`) | `-s/--state open\|closed\|all` (default open), `--author`, `-a/--assignee`, repeatable `-l/--label`, `-m/--milestone`, `-S/--search`, `-L/--limit` (default 30), `-w/--web` |
| `issue view <number\|url>` | `-c/--comments`, `-w/--web`; Markdown bodies are plain text |
| `issue create` | `-t/--title`, `--body`, `--body-file` (`-` reads stdin), `--editor`, `-l/--label`, `-a/--assignee`, `-m/--milestone`, `-w/--web` |
| `issue edit <number\|url>` | `-t/--title`, body flags, `--add-label`, `--remove-label`, `--add-assignee`, `--remove-assignee`, `-m/--milestone`, `--remove-milestone` |
| `issue close <number\|url>` / `reopen` | `-c/--comment` adds a comment before changing state; `close --reason` is unsupported (exit 15) |
| `issue comment <number\|url>` | Body flags; a nonempty body is required |
| `issue delete <number\|url>` | Type the issue number to confirm; `--yes` skips this and is required without a terminal |
| `issue pin <number\|url>` / `unpin` | Supported by both Forgejo 15 and 17 |

`list` and `view` support `--json FIELDS`, `--jq`, `--template` and
`--no-pager`.
<!-- json-fields:IssueFields -->
JSON fields: `number`, `title`, `state`, `author`, `url`,
`body`, `labels`, `milestone`, `assignees`, `comments`, `createdAt`,
`updatedAt`, `closedAt`. The `comments` field is a count; `view --comments`
prints the discussion as text and cannot be combined with `--json`.

Non-TTY lists are TSV: number (with `#`), title, label names, updated time
(RFC 3339). Empty lists print a diagnostic to stderr; JSON is `[]`.
Pagination is automatic and `--limit` is the maximum total item count.
Labels match any requested label, following Forgejo's API. Unknown label or
milestone names fail explicitly. Text search uses Forgejo's index and newly
created issues may take a moment to appear.

Author/assignee filters and assignee mutations accept `@me`. Labels use
names; milestones accept titles or IDs, with an exact title preferred.
Editing retains fields that were not supplied; `--body ""` clears the body,
and `--remove-milestone` clears the milestone. Assignee edits preserve other
assignees. Label changes use separate API requests: if one fails, the error
reports that the issue may be partially updated.

On a terminal, missing creation title/body and comment body are prompted.
Without a terminal, creation requires `--title` and comments require a body
source; no prompt is started. Creation and comments print the resulting URL
to stdout; other mutation diagnostics go to stderr.

`create --web` opens the browser form with title/body prefilled. Metadata
flags are unsupported in this mode (exit 15); select them in the form.
`list --web` carries its filters into the browser URL; `view --web` opens
the issue directly. When no browser is available the URL is printed.

```text
fjo issue list -R org/project --assignee @me --label bug
fjo issue view '#42' --comments
fjo issue create --title "Bug" --body-file issue.md
fjo issue edit 42 --add-label bug --remove-milestone
fjo issue close 42 --comment "Fixed in the next release"
fjo issue list --json number,title --jq '.[].title'
```

## fjo api

Make an authenticated request to the Forgejo REST API (IMPLEMENTATION §5.9).
The fallback for endpoints without a dedicated command.

```text
fjo api <endpoint> [flags]
```

| Flag | Description |
|---|---|
| `--hostname HOST` | Forgejo host (default: `FJO_HOST`, `defaults.host`, the only configured host). No `-h` shorthand, as in gh. |
| `-X, --method METHOD` | HTTP method (default GET, or POST when fields or `--input` are given) |
| `-F, --field key=value` | Typed parameter: `true`, `false`, `null`, integers; `@file` / `@-` read the value from a file / stdin |
| `-f, --raw-field key=value` | String parameter |
| `-H, --header key:value` | Extra request header (repeatable) |
| `--input FILE` | Request body from a file (`-` = stdin); fields then go to the query string |
| `--paginate` | Follow `Link: rel="next"` within the instance and merge JSON arrays |
| `-i, --include` | Print the status line and response headers |
| `--silent` | Do not print the response body |
| `-q, --jq EXPR` | Filter JSON output using a jq expression |
| `-t, --template TPL` | Format JSON output using a Go template |

- `<endpoint>` is relative to the API root (`/user` → `https://host/api/v1/user`)
  or an absolute URL inside the same instance.
- For GET (and HEAD) fields become query parameters; otherwise a JSON object.
  Nested keys: `labels[]=1` (array), `meta[key]=v` (object).
- JSON is indented when stdout is a terminal, printed verbatim otherwise.
- `--jq` and `--template` cannot be combined with each other or with `--silent`.
  They use the same jq rules (raw string lines, sanitized on a terminal) and
  Go template helpers as `--json` commands, and apply to the merged array when
  `--paginate` is set.
- On HTTP status >= 400 the raw body is printed to stdout (without applying
  `--jq` or `--template`), the error to stderr, exit code 4/11/12/13/14 (see
  compatibility.md).
- `fjo api` is raw: webhook endpoints (`/repos/{owner}/{repo}/hooks`) return
  `authorization_header` in clear text and `fjo api` prints it unmasked,
  unlike `fjo webhook`, which masks it in every output form (B-68, see
  `fjo webhook`).
- Authentication is required (exit 4 without a login or `FJO_TOKEN`).
- `{owner}`, `{repo}` and `{branch}` in the endpoint are filled from the
  current repository (see `fjo repo`) and the checked-out branch; the request
  then goes to that repository's host unless `--hostname` is given.

```text
fjo api /user
fjo api /user --jq '.login'
fjo api /repos/owner/repo/issues --paginate --jq '.[].title'
fjo api /repos/owner/repo/issues --template '{{range .}}{{tablerow .number .title}}{{end}}{{tablerender}}'
fjo api /user/repos -F name=demo -F private=true
fjo api -X PATCH /repos/owner/repo -f description="New description"
```

## fjo completion

Generate shell completion scripts (bash, zsh, fish, powershell).

## Pull requests

All pull request commands accept `-R, --repo [HOST/]OWNER/REPO`.

### `fjo pr list`

```bash
fjo pr list --state merged --base main --limit 10 --json number,title,mergedAt
fjo pr list --head alice:feature --assignee @me --label bug --draft
```

`--state` accepts `open` (default), `closed`, `merged` and `all`.
Use `--author` or `--assignee` with a login or `@me`, repeat `--label`
to select labels, and use `--base` and `--head` to filter branches.
`--draft` selects drafts, including titles with a `WIP:` or `[WIP]` prefix.
`-L, --limit` defaults to 30 and counts matches after filtering.
`--web` opens Forgejo's pull request list and supports its state (open,
closed or all), author, assignee and label filters.

### `fjo pr view [<number|url|branch>]`

```bash
fjo pr view 42 --comments
fjo pr view alice:feature --json number,headRefName --jq '.headRefName'
fjo pr view https://git.example.org/team/project/pulls/42 --web
```

Pass a PR number, `#NUMBER`, a Forgejo PR URL or a branch. A URL selects
the instance and repository; a `--repo` naming a different repository is
rejected. Trailing
tabs such as `/files` or `/commits` are accepted. With no argument, fjo looks for an open PR
matching the current branch and head owner. A tracking branch on the same
Forgejo instance supplies the remote branch name and owner. If several PRs
match, specify a number or URL. `--comments` includes discussion as plain
text. `--web` opens the PR in a browser.

### `fjo pr diff [<number|url|branch>]`

```bash
fjo pr diff 42 --name-only
fjo pr diff 42 --patch --color=never > change.patch
```

The default streams a unified diff through the configured pager on a
terminal. `--patch` streams the patch format and `--name-only` lists
changed paths. `--no-pager` disables the pager. The PR is selected as in
`pr view`; with no argument, fjo resolves it from the current branch.

### `fjo pr checks [<number|url|branch>]`

```bash
fjo pr checks 42 --json name,state,bucket,url
```

Shows the latest status in each context for the head commit. Any failure
returns exit 1. Pending checks return exit 8 when there are no failures.
Passing or skipped checks return exit 0. A head commit without any
status returns exit 1 with "no checks reported", like gh; `--json` then
prints `[]`. The PR is
selected as in `pr view`; with no argument, fjo resolves it from the current
branch.

`pr list`, `pr view` and `pr checks` support `--json`, `--jq` and
`--template`. Pass `--json` without a field list to see the available fields.

<!-- json-fields:PullRequestFields -->
JSON fields for `pr list` / `pr view`: `additions`, `assignees`, `author`,
`baseRefName`, `body`, `changedFiles`, `closedAt`, `comments`, `createdAt`,
`deletions`, `headRefName`, `headRepository`, `isCrossRepository`, `isDraft`,
`labels`, `mergeable`, `mergedAt`, `milestone`, `number`, `reviewers`,
`state`, `title`, `updatedAt`, `url`. The `comments` field is a count.

<!-- json-fields:CheckFields -->
JSON fields for `pr checks`: `bucket`, `completedAt`, `description`, `name`,
`startedAt`, `state`, `url`.

### `fjo pr create`

```bash
fjo pr create --title "Add search" --body-file pr.md
fjo pr create --base main --fill --draft --push
fjo pr create --head alice:feature --title "Add search" --reviewer bob
```

The head defaults to the current Git branch. A configured push remote or
tracking branch can select a fork and its branch name. The base defaults to
the target repository's default branch. If an open pull request already
matches those branches, the command exits with code 13 and its URL.

`--fill` fills the title and body from commits in the base-to-head range.
`--fill-first` uses only the first commit in that range. Explicit
`--title` and body flags override commit-derived text. Without a terminal,
provide `--title`, `--fill` or `--fill-first`.

Use `--push` to publish a missing head branch. In a terminal, fjo asks
before pushing if the flag is absent. `--draft` sets the `WIP:` title
prefix. Support for metadata includes `--label`, `--assignee`,
`--reviewer` and `--milestone`. `--web` opens the comparison on Forgejo
so creation can be completed in the browser.

### `fjo pr checkout <number|url>`

```bash
fjo pr checkout 42 --branch review-42
```

Fetches the pull request head via a matching Git remote. The local branch
defaults to the PR head name. Existing local branches must be able to
fast-forward. `--force` allows replacing a diverged branch. Checkout rejects
a dirty working tree in both modes. For a fork, checkout sets an upstream
when the fork's remote-tracking branch is available locally.

### `fjo pr merge [<number|url|branch>]`

```bash
fjo pr merge 42 --squash --delete-branch
fjo pr merge 42 --merge --auto
```

Select a repository-enabled method with `--merge`, `--squash`, `--rebase`,
`--rebase-merge` or `--fast-forward-only`. With a terminal, fjo offers the
enabled methods when none is specified. `--auto` asks Forgejo to merge
when checks succeed. Use `--subject` and the body flags for the merge
message. `--delete-branch` requests deletion of the remote head branch.
After an immediate merge, local deletion requires a matching branch tip
and Git's safe branch deletion checks.

### `fjo pr review [<number|url|branch>]`

```bash
fjo pr review 42 --approve
fjo pr review 42 --request-changes --body "Please add tests"
fjo pr review --comment --body-file review.md
```

Choose one of `-a, --approve`, `-r, --request-changes` or `-c, --comment`.
`--request-changes` and `--comment` need a nonempty body from `--body`,
`--body-file` (use `-` for standard input) or `--editor`; an approval body
is optional. In a terminal, fjo asks for a missing review type and body.
Without a terminal, the type flag and the required body are mandatory and
no prompt starts. The review is attached to the head commit fjo read.

Before submitting, fjo checks that the server exposes the review API and
exits with code 15 if it does not. Forgejo rejects approving or requesting
changes on your own pull request; fjo reports the server message with
exit code 13. The PR is selected as in `pr view`.

### `fjo pr close`, `reopen`, `ready`, `edit`, `comment`

```bash
fjo pr close 42 --comment "Superseded" --delete-branch
fjo pr reopen 42
fjo pr ready 42 --undo
fjo pr edit 42 --base main --add-label bug --remove-assignee alice --add-reviewer bob
fjo pr comment 42 --body-file notes.md
```

`ready` removes the WIP title prefix. `ready --undo` adds it.
`edit` supports `--title`, `--base`, body flags, label, assignee and
reviewer additions and removals, and `--milestone` or `--remove-milestone`.
Body flags are `--body`, `--body-file` (use `-` for standard input) and
`--editor`.

## Releases

All release commands accept `-R, --repo [HOST/]OWNER/REPO`.
`release list` and `release view` support `--json`, `--jq`, `--template`
and `--no-pager`.

<!-- json-fields:ReleaseFields -->
JSON fields: `assets`, `author`, `body`, `createdAt`, `id`, `isDraft`,
`isPrerelease`, `name`, `publishedAt`, `tagName`, `tarballUrl`,
`targetCommitish`, `url`, `zipballUrl`.

### `fjo release list`

```bash
fjo release list --exclude-drafts --exclude-pre-releases
fjo release list -O asc -L 5 --json tagName,publishedAt
```

Lists visible releases, including drafts the token can read. Use
`--exclude-drafts` or `--exclude-pre-releases` to filter the list.
`-O, --order` sorts by creation time, as gh does: `desc` for newest
first (the default) or `asc` for oldest first. `-L, --limit` caps the
results and defaults to 30. In the default order fjo fetches only as many
releases as it shows; `asc` has to read the whole list first.

### `fjo release view [<tag>]`

```bash
fjo release view v1.2.0
fjo release view --json tagName,assets --jq '.assets[].name'
fjo release view v1.2.0 --web
```

Displays the release notes and asset names and sizes. Without a tag, it
shows the latest stable published release. If Forgejo has no stable
published release, the command exits with code 12. Supply a tag to view
a draft or a pre-release. `-w, --web` opens the release in a browser.

### `fjo release create [<tag>] [<files>...]`

```bash
fjo release create v1.2.0 --title "Version 1.2.0" --notes-file notes.md
fjo release create v1.2.0-rc.1 --draft --prerelease --target stable
fjo release create v1.2.0 --verify-tag --notes-from-tag
fjo release create v1.2.0 dist/fjo_linux_amd64.tar.gz dist/checksums.txt
```

Forgejo uses the repository's default branch when `--target` is omitted.
Use `--verify-tag` to require an existing remote Git tag. A release that
already uses the tag causes exit 13. In a terminal, fjo prompts for a missing
tag or title. Without a terminal, supply a tag. The title defaults to the tag
and notes can be empty.

Use `-n, --notes` for inline notes, `-F, --notes-file` for a file or `-`
for stdin, or `--notes-from-tag` for an annotation from the local Git
repository. Use `--hide-archive-links` to hide Forgejo's source archive
links.

Files after the tag are uploaded as release assets. fjo then creates the
release as a draft, uploads the files and publishes the release only after
every upload succeeded, unless `--draft` was given. If an upload fails, the
draft stays and the error names the files that were uploaded, so you can
continue with `fjo release upload` and publish with
`fjo release edit <tag> --draft=false`.

### `fjo release edit <tag>`

```bash
fjo release edit v1.2.0-rc.1 --tag v1.2.0 --title "Version 1.2.0" --draft=false --prerelease=false
fjo release edit v1.2.0 --notes-file notes.md
```

Updates the supplied fields. Use `--target` to change the release target,
`--draft=false` to publish a draft and `--prerelease=false` to clear
pre-release status. Forgejo ignores empty
title and notes updates. fjo returns exit 15 when an empty value would
otherwise leave existing text in place.

### `fjo release delete <tag>`

```bash
fjo release delete v1.2.0-rc.1 --yes
fjo release delete v1.2.0-rc.1 --yes --cleanup-tag
```

Type the release tag to confirm deletion in a terminal, or pass `--yes`.
Without a terminal, `--yes` is required. `--cleanup-tag` deletes the remote
Git tag after deleting the release. If the tag deletion fails, the command
reports that the release was already deleted.

### `fjo release upload <tag> <files>...`

```bash
fjo release upload v1.2.0 dist/fjo_linux_amd64.tar.gz dist/checksums.txt
fjo release upload v1.2.0 dist/checksums.txt --clobber
```

Uploads files as release assets. The asset name is the file name. Files are
streamed from disk, so large files are not loaded into memory, and an upload
is never retried automatically. In a terminal, progress is shown on stderr;
otherwise the command prints nothing on success.

Before uploading, fjo checks that every file is a regular file, that no two
files share a name, and that the instance has attachments enabled (exit 15
if not). An existing asset with the same name causes exit 13; `--clobber`
replaces it. The new file is uploaded under a temporary name first, then the
old asset is deleted and the new one renamed, so a failed transfer keeps the
old asset. Files are uploaded one after another; on a failure fjo stops and
names the assets that were already uploaded. When Forgejo rejects a file
as too large or over the storage quota (HTTP 413), the command exits 13.

### `fjo release delete-asset <tag> <asset-name>`

```bash
fjo release delete-asset v1.2.0 fjo_linux_amd64.tar.gz --yes
```

Type the asset name to confirm deletion in a terminal, or pass `--yes`.
Without a terminal, `--yes` is required. A missing asset causes exit 12.

### `fjo release download [<tag>]`

```bash
fjo release download v1.2.0 -D dist
fjo release download -p '*linux_amd64*' -p '*checksums.txt'
fjo release download v1.2.0 -p fjo_linux_amd64.tar.gz -O - | tar -xz
fjo release download v1.2.0 -A zip
```

Downloads release assets into the current directory or `-D, --dir`
(created when missing). Without a tag, it uses the latest stable published
release. Without `--pattern` or `--archive`, every asset is downloaded.

- `-p, --pattern` selects assets by glob (`*`, `?`, `[...]`); repeat it
  to match several patterns. No match causes exit 12.
- `-A, --archive zip|tar.gz` downloads the source archive as
  `<repo>-<tag>.<ext>` instead of assets.
- `-O, --output` writes the single selected file to a path, or to
  stdout with `-`.
- An existing file causes exit 13. `--clobber` overwrites it and
  `--skip-existing` keeps it.

Each file is streamed into a temporary file in the target directory and
gets its final name only after the transfer is complete, the byte count
matches the size Forgejo reported and, when the release contains a checksum
manifest (`checksums.txt`, `*_checksums.txt`, `SHA256SUMS`), the SHA-256
digest matches. A mismatch exits 1 and leaves no file; `--skip-verify`
turns the checksum check off. An interrupted download (Ctrl-C) exits 130 and
removes the temporary file. Partial downloads are not resumed.

Asset names come from the server and must be plain file names: names with
path separators, `..` or control characters are refused, and on Windows
also reserved device names such as `CON` or `NUL`. The token is sent only to
the Forgejo instance; downloads from other hosts, including redirects to
external storage, go without it. Progress is shown on stderr in a terminal.

## Actions runs

Forgejo Actions runs are available on Forgejo 15 and 17. `run jobs`,
`run logs`, `run rerun`, `run cancel`, `run delete`, `run artifacts` and
`run download`, and the job list in `run view`, need Forgejo 17 (see the table
at the end of this section). All commands accept
`-R, --repo [HOST/]OWNER/REPO`; `run list`, `run view` and `run jobs` also
accept `--json`, `--jq`, `--template` and `--no-pager`. Forgejo reports a run `status` (`waiting`, `running`,
`success`, `failure`, `cancelled`, `skipped`, `blocked`, `unknown`) and has
no separate conclusion. fjo derives `conclusion` from `status`: it is empty
until the run has finished and then equals the final status.

Commands take the run ID, which is the `ID` column of `fjo run list` and the
`databaseId` JSON field. It is not the per-repository run number shown in
the web interface; that number is the `number` JSON field.

<!-- json-fields:RunFields -->
JSON fields: `actor`, `conclusion`, `createdAt`, `databaseId`, `displayTitle`,
`event`, `headBranch`, `headSha`, `name`, `needApproval`, `number`,
`startedAt`, `status`, `updatedAt`, `url`.

### `fjo run list`

```bash
fjo run list
fjo run list -b main -s failure -L 5
fjo run list -w ci.yml -e push --json databaseId,status,conclusion,headBranch
```

Lists recent runs, newest first. `-L, --limit` defaults to 20.
`-e, --event` and `-s, --status` can be repeated. `-b, --branch` takes a
branch name or a full ref such as `refs/tags/v1`. `-w, --workflow` takes the
workflow file name, for example `ci.yml`, because Forgejo has no other
workflow identifier. `-c, --commit` takes a full commit SHA. On a terminal
the table shows the status (the conclusion once a run has finished), title,
workflow, branch, event, ID and elapsed time; elsewhere it is tab-separated
without a header.

### `fjo run view [<run-id>]`

```bash
fjo run view 42
fjo run view 42 --exit-status
fjo run view 42 --json status,conclusion --jq .conclusion
fjo run view --web
```

Shows the summary of one run. On a terminal without a run ID, fjo lists the
ten most recent runs and asks you to pick one; without a terminal the run ID
is required (exit 10). `-w, --web` opens the run in a browser.
`--exit-status` exits with status 1 when the run has finished without
success (failure, cancelled or skipped); a run that is still going exits with
0 because it has no result yet. A run that does not exist exits with code 12.

On Forgejo 17 the summary also lists the jobs of the run (status, name, job
ID and attempt). It does not list the steps: Forgejo returns them one job at a
time, so they cost one request per job. `fjo run jobs --json steps` shows them
with their numbers, which is what `fjo run logs --step` takes. `--json jobs`
adds the jobs to the JSON output, with their steps; the jobs and steps are
fetched only when asked for. On Forgejo 15 the summary says that jobs are not
available, and `--json jobs` exits with code 15.

<!-- json-fields:RunViewFields -->
JSON fields: `actor`, `conclusion`, `createdAt`, `databaseId`, `displayTitle`,
`event`, `headBranch`, `headSha`, `jobs`, `name`, `needApproval`, `number`,
`startedAt`, `status`, `updatedAt`, `url`.

### `fjo run watch [<run-id>]`

```bash
fjo run watch 42
fjo run watch 42 --exit-status --timeout 30m
fjo run watch "$(fjo workflow run ci.yml)" --exit-status
```

Checks the run every `--interval` (default 3 s, at least 1 s) until it has
finished. Forgejo has no log stream, so fjo polls the run and shows only its
status. On a terminal one status line is redrawn; elsewhere each change of
status is printed on its own line to stdout. Without a run ID, a terminal
offers the ten most recent runs and a script must pass the ID (exit 10).

- A run that has finished ends the watch. By default the exit code is 0 for
  every result; `--exit-status` exits with 1 when the run did not succeed
  (failure, cancelled or skipped).
- `--timeout` (default: wait for ever) ends the watch with exit code 16 and
  names the last status.
- A `blocked` run keeps being watched like a `waiting` one: it can be
  waiting for a job it `needs`.
- A run that needs approval (`need_approval`) will not start by itself. The
  watch stops at once with exit code 1 and the URL where it can be approved,
  because Forgejo has no API to approve a run.
- Ctrl+C stops the watch with exit code 130.
- A failed check is retried up to five times in a row when the server is
  unreachable or answers 5xx. Authentication errors and a missing run end the
  watch at once (exit 4, 11 or 12).

### `fjo run jobs [<run-id>]` (Forgejo 17)

```bash
fjo run jobs 42
fjo run jobs 42 --json databaseId,name,conclusion
fjo run jobs 42 --json name,steps --jq '.[] | .name, (.steps[] | "  " + .name)'
```

Lists the jobs of a run: status (the conclusion once a job has finished), job
name, job ID, attempt and the jobs it `needs`. The job ID is what
`fjo run logs --job` takes. Without a run ID a terminal offers the ten most
recent runs; a script must pass the ID (exit 10). A run with no jobs is
reported on stderr.

<!-- json-fields:JobFields -->
JSON fields: `attempt`, `conclusion`, `databaseId`, `name`, `needs`, `runId`,
`runsOn`, `status`, `steps`, `url`.

Forgejo does not list steps with the jobs, so fjo reads each job once more, and only when
`steps` is among the requested fields. A job that no runner has taken has no
steps. A run that does not exist exits with code 12; on Forgejo 15 the
command exits with code 15 without sending the request.

### `fjo run logs [<run-id>]` (Forgejo 17)

```bash
fjo run logs --job 71
fjo run logs --job 71 --step 2
fjo run logs --job 71 --grep error --ignore-case
fjo run logs 42
fjo run logs 42 --dir logs/
```

With `--job` it prints the log of one job to stdout as it arrives; it takes
no run ID. Every line starts with the time the runner wrote it. `--step N`
prints only that step (the number from `fjo run jobs --json steps`; 0 is "Set up
job"), `--attempt N` an earlier attempt instead of the latest, and
`-q, --grep TEXT` only the lines that contain the text (`-i, --ignore-case`
ignores case; the server does the filtering, and it is a plain text match,
not a regular expression). Job IDs come from `fjo run jobs`.

On a terminal the log is filtered, because anyone who can push a workflow
controls its text: colours are kept (or removed when colour is off), every
other escape sequence is printed as visible text such as `^[]52`, and
control characters are shown in caret notation. When stdout is redirected the
log is passed through unchanged.

Without `--job` it downloads the logs of the whole run, which Forgejo
delivers as one ZIP archive with a log file per job
(`<job-name>-<job-id>-attempt-<n>.log`). By default the archive is saved as
`run-<id>-logs.zip` in the current directory; `-D, --dir DIRECTORY` unpacks it
into that directory instead, one file per job. A job that has not run yet is
in the archive as `<job-name>-<job-id>-attempt-<n>.MISSING`. Nothing is held
in memory: the download goes to a temporary file in the target directory and
gets its final name only when it is complete, so an interrupted download
leaves no partial file. Existing files are not overwritten (exit 13) unless
`--clobber` is given; `--skip-existing` keeps them and carries on.

fjo does not trust the file names in the archive. An archive with a name that
has a path in it (`..`, an absolute path, a subdirectory), a link, a repeated
name (names that differ only in case count as repeated, because macOS and
Windows treat them as one file), a reserved Windows name, more than 1000
files or more than 1 GiB of logs is refused before anything is written. The
same holds for a file in `--dir` that already exists: without `--clobber` or
`--skip-existing` the command exits 13 before it writes the first file.

A job or run that does not exist, or a job that has not run yet, exits with
code 12; on Forgejo 15 the command exits with code 15 without sending the
request.

### `fjo run rerun [<run-id>]` (Forgejo 17)

```bash
fjo run rerun 42
fjo run rerun --job 71
```

Runs a workflow run again, or with `--job` only one job of it (job IDs come
from `fjo run jobs`). Without a run ID a terminal offers the ten most recent
runs; a script must pass the ID (exit 10), unless `--job` is given, because
job IDs are unique on their own. Forgejo has no "rerun failed jobs only", so
there is no `--failed` flag. Rerunning a run that is still running is
rejected by the server and exits with code 13. A run or job that does not
exist exits with code 12; on Forgejo 15 the command exits with code 15
without sending the request. On success a short confirmation is printed to
stderr only when stderr is a terminal (same as other mutation commands).

### `fjo run cancel [<run-id>]` (Forgejo 17)

```bash
fjo run cancel 42
fjo run cancel 42 --yes
```

Cancels a workflow run. On a terminal fjo asks for confirmation; without a
terminal `--yes` is required (exit 10). Cancelling a run that has already
finished is accepted by Forgejo and changes nothing. A run that does not
exist exits with code 12; on Forgejo 15 the command exits with code 15
without sending the request. On success a short confirmation is printed to
stderr only when stderr is a terminal.

### `fjo run delete [<run-id>]` (Forgejo 17)

```bash
fjo run delete 42
fjo run delete 42 --yes
```

Deletes a workflow run together with its jobs and logs. This cannot be
undone: on a terminal fjo asks for confirmation, and without a terminal
`--yes` is required (exit 10). Deleting a run that is still running is
rejected by the server. A run that does not exist exits with code 12; on
Forgejo 15 the command exits with code 15 without sending the request. On
success a short confirmation is printed to stderr only when stderr is a
terminal.

### `fjo run artifacts [<run-id>]` (Forgejo 17)

```bash
fjo run artifacts 42
fjo run artifacts 42 -n coverage
fjo run artifacts 42 --json databaseId,name,sizeInBytes,expired
```

Lists the artifacts of a run: name, size in bytes, whether the artifact has
expired, when it expires and its ID. `-n, --name` asks the server for one
name only. Without a run ID a terminal offers the ten most recent runs; a
script must pass the ID (exit 10). A run without artifacts is reported on
stderr. A run that does not exist exits with code 12; on Forgejo 15 the
command exits with code 15 without sending the request.

<!-- json-fields:ArtifactFields -->
JSON fields: `archiveUrl`, `createdAt`, `databaseId`, `expired`, `expiresAt`,
`name`, `runId`, `sizeInBytes`, `updatedAt`.

### `fjo run download [<run-id>]` (Forgejo 17)

```bash
fjo run download 42
fjo run download 42 -n coverage -n report -D artifacts/
fjo run download 42 --skip-existing
```

Downloads the artifacts of a run, each as `<name>.zip`, into `-D, --dir`
(the current directory by default). `-n, --name` picks artifacts by exact
name and can be repeated; without it every artifact of the run is downloaded.
Existing files are not overwritten (exit 13) unless `--clobber` is given;
`--skip-existing` keeps them and carries on. Without a run ID a terminal
offers the ten most recent runs; a script must pass the ID (exit 10).

Each archive is streamed to a temporary file in the target directory and
gets its final name only when the transfer is complete, so an interrupted
download leaves no partial file. Target names and existing files are checked before any transfer starts.
Without `-n/--name`, expired artifacts are skipped (matching `gh run download`),
failing with exit 13 only when every artifact of the run has expired; requesting
an expired artifact explicitly with `-n` exits 13 before downloading anything.
Artifact names come from the server and are validated like release asset names:
a name with a path, a reserved Windows name and similar are refused. A run or
artifact that does not exist exits with code 12; on Forgejo 15 the command exits
with code 15 without sending the request. The token is sent only to the Forgejo
instance, also when the download redirects to the artifact storage on another
host.

### What works on Forgejo 15 and 17

| Command | Forgejo 15 | Forgejo 17 |
|---|---|---|
| `workflow run`, `run list`, `run view`, `run watch` | yes | yes |
| Jobs in `run view`, `run jobs` | note in `run view`; `run jobs` exits 15 | yes |
| `run logs`, `run rerun`, `run cancel`, `run delete`, `run artifacts`, `run download` | exit 15 | yes |

## Workflows

### `fjo workflow run [<workflow-file>]`

```bash
fjo workflow run ci.yml
fjo workflow run ci.yml --ref release/1.0 -f environment=staging
fjo workflow run deploy.yml -F notes=@notes.txt
echo '{"environment":"staging"}' | fjo workflow run deploy.yml --json
```

Triggers a workflow run (the workflow should have an `on: workflow_dispatch` trigger). Forgejo has
no workflow objects, so the workflow is its file name inside
`.forgejo/workflows`; fjo does not check the name, the server does (exit 12
with a hint if the workflow file does not exist, exit 13 if the branch or tag
does not exist or the inputs are rejected). Forgejo 15 and 17 do not check
for the `workflow_dispatch` trigger and start a run of any workflow file they
find, so fjo cannot warn about it.

- `-r, --ref` is the branch or tag to run on; the default is the default
  branch of the repository.
- `-f, --raw-field key=value` sets a workflow input and can be repeated.
  `-F, --field key=value` does the same, and `@file` or `@-` as the value
  reads it from a file or standard input. Values stay strings, because
  Forgejo workflow inputs are strings.
- `--json` reads all inputs from standard input as one JSON object of
  strings; it cannot be combined with `-f` or `-F`.
- A terminal asks for the file name when it is missing; a script must pass it
  (exit 10).
- On success the new run's ID is printed to stdout and a confirmation to
  stderr, so `fjo run watch "$(fjo workflow run ci.yml)"` follows the run.
  If a server answers without run information, only the confirmation is
  printed.

