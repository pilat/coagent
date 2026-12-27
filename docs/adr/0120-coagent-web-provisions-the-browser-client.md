# ADR-0120: coagent web provisions the browser client

- **Status:** Accepted
- **Amended by:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — the server prepares the web-token directory when a tree's agent starts, not the tool stack
- **Date:** 2026-12-05
- **Amends:** [ADR-0104](0104-the-local-api-is-the-two-durable-ledgers.md)
- **Amends:** [ADR-0110](0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md) — install turns the loopback listener on
- **Amends:** [ADR-0063](0063-explicit-filesystem-boundary.md) — every policy ends by masking coagent's own web-token directory
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — the web-token directory is not in a box, so nothing masks it

## Context

[ADR-0119](0119-the-loopback-listener-serves-the-embedded-web-client.md) made the loopback listener serve the web
client, but getting a token into it still took five manual steps: `coagent token web`, pasting the printed block into
`config.yaml`, adding `api.listen`, restarting the daemon and pasting the token into the page. The operator wants
`coagent install` and a new `coagent web` command to end with a link that signs the browser in.

ADR-0104 says `coagent token <id>` "edits nothing" and that "a configuration change runs only through a session's
`/config` flow". Provisioning the browser means the operator's own CLI edits `config.yaml` outside `/config` and keeps a
plaintext token on disk for him. No RPC is involved: "no RPC mutates configuration" stays true.

[ADR-0110](0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md) made the loopback listener opt-in:
`api.listen` is empty until the operator sets it. Ending `coagent install` with a link means install sets it.

[ADR-0063](0063-explicit-filesystem-boundary.md) leaves the host readable and ships no credential list: every rule is
the operator's, in a fixed order that ends with the process-output entry. A plaintext operator token on disk is
therefore readable by every sandboxed session, and with it a prompt-injected session could send `/config` as the
operator and turn its own sandbox off. A token that `coagent install` leaves on every machine is coagent's own file,
not an operator credential the operator chose to expose.

`config.yaml` is hand-written, with comments and the operator's layout. A yaml.v3 round-trip keeps comments but drops
blank lines and normalizes indentation, so re-encoding the document would rewrite text the operator owns.

## Decision

- **The command.** `coagent web [--new-token]` runs as the login user and refuses root, since root's home is not where
  the config lives. It ensures `api.listen` and an operator API client `web` in `config.yaml`, keeps that client's
  plaintext token in `~/.coagent/web/token` (written to a 0600 temp file in that 0700 directory, then renamed), and
  prints `http://<api.listen>/#token=<token>`. It never opens a browser, so the token never appears in another
  process's arguments.
- **The edit.** Config operations own it: `configops.EnsureAPIClient` inserts or replaces whole lines at yaml.v3 node
  positions and leaves every other byte alone. With no `api` key it appends a block. In a block-style `api` it inserts
  `listen:` and `clients:` after the `api:` line at its first key's indentation, inserts the `web` item before the first
  `-` of `clients` at that column, or replaces the `web` item's `token_sha256` value on its own line. Flow style, a null
  `api`, aliases and any other shape are refused. The result is re-parsed and must equal the original configuration
  except for `api.listen` (only when absent) and the `web` entry, or nothing is written. `configops.StageEdit`
  validates the candidate with secrets resolved, like `StageDocument` minus its models guard, so a fresh install's
  api-only document passes; it also refuses a `config.yaml` that cannot be written, such as a dangling link, before
  any token is written. The CLI commits through the same `Commit` as `/config`: a backup, an unattended pending-apply
  marker (session 0, no chat notice) and boot rollback.
- **Token and listen.** The stored token is reused while `web` has role `operator` and its hash equals
  `token_sha256`. A missing or mismatching file, a missing entry or `--new-token` mints a new token with
  `localapi.NewToken`. A `web` client with role `app` is refused, never rewritten: that authority is the operator's
  choice. An existing `api.listen`, any loopback address, is kept. When absent, `127.0.0.1:7878` is used if it can be
  bound right now, else the command refuses. The token file is written before the config, so a crash between them
  leaves a mismatch the next run rotates. When an existing `web` client's token is replaced without `--new-token`, the
  output says so.
- **The mask.** Every sandbox-enabled session's compiled policy ends with a coagent-owned `deny` of the directory
  `~/.coagent/web/`, after the process-output entry, so no operator or project `allow` reopens it. It covers Bash, MCP,
  LSP, shell capture and file tools of roots and subagents alike. Building a session's tool stack creates the directory
  0700, as it creates the process-output root, so the mask is an ordinary present `deny`: an empty tmpfs over the
  directory. A tmpfs hides what the host later creates or renames inside the directory, including the temp file, so a
  long-lived process never sees a token written after it started.
- **Migration.** An earlier build kept the token at `~/.coagent/web.token`. Preparing the directory, at stack build and
  in `coagent web` or `coagent install`, renames that file into it, keeping its inode and mode.
- **Applying.** With the service installed, a changed config, an outstanding pending-apply marker or an inactive
  service restarts it through the escalation gate (`sudo coagent restart`). The link is printed after `GetStatus`
  answers within 60 seconds and the listener accepts a connection; otherwise the link is printed with the reason and
  the exit code is 1. Without an installed service the command prints the link and says that `coagent install` sets
  the service up and that a daemon the operator runs himself needs a restart after a change.
- **Install.** `coagent install` run as the login user prepares the config in the unprivileged parent before the
  privileged re-exec, so the install's own restart applies it: one sudo prompt, one restart. It then waits and prints
  the link. A preparation or link failure only prints; the exit code is the install's. `sudo coagent install` run
  directly as root skips the web step.
- **The client.** `token.ts` adopts `#token=<[A-Za-z0-9_-]+>` at module load, before the hash routes read the URL,
  stores it like a pasted token and removes the fragment with `history.replaceState`. Both are kept in
  `localStorage`, so new tabs and bookmarks stay signed in. The paste screen stays as the fallback.

## Consequences

- One command turns a fresh machine or an existing config into a signed-in browser; reruns change nothing and print
  the same link.
- A sandboxed session cannot read `~/.coagent/web/token`, even one written after it started. Other operator token
  files and `~/.coagent/secrets` stay as readable as the operator's rules leave them: coagent masks its own credential
  and still ships no rule about the operator's machine.
- **The browser keeps a copy the mask does not reach.** The browser profile holds the token on disk, in
  `localStorage` and in the history entry for the `#token=` visit, and every token starts with `coagent_`, so a
  sandboxed session on the same host can search the profile and find it. On the daemon's own host, deny the browser
  profile directory in the sandbox rules, or open the client from another device.
- The token also appears in the terminal's output and scrollback.
- Removing or replacing `~/.coagent/web/` itself on the host lifts the mask in sessions already running; nothing in
  coagent does either.
- An earlier build's `~/.coagent/web.token` stays readable until the first session stack or `coagent web` moves it.
  The restart that loads the new binary ends every process that could have read it.
- With the sandbox disabled a session has the user's authority, token file included.
- A port squatter on `api.listen` ([ADR-0110](0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md))
  serves its own page on that origin. It receives the token when the browser opens the link and, since the token stays
  in that origin's `localStorage`, reads it on any later visit too; nothing checks the daemon's identity on the port.
- `coagent install` turns the loopback listener on by default; every local OS user can connect to it, and the token
  remains its only boundary.
- An unrelated boot failure right after the edit rolls it back as it would a `/config` edit; the listener check then
  fails and says so.
- A concurrent config edit between the read and the commit can be overwritten, and its pending-apply marker replaced.
- `coagent install` re-adds `api.listen` and `web` on every run, even after the operator removed them.
- `api` sections in flow style or built from aliases or merge keys are refused; the operator rewrites them in block
  style.
- A page opened at `#token=<another valid token of this daemon>` adopts that token.
- The port probe can race another binder; the listener check then fails and the daemon logs the failed bind.

## Alternatives Considered

- **Re-encoding the document with yaml.v3.** It loses blank lines and normalizes indentation in a file the operator
  writes by hand.
- **Printing a snippet to paste.** That is today's five manual steps.
- **A token-minting RPC or a one-time exchange code.** A secret-bearing RPC and new durable state, which ADR-0104
  rules out.
- **A query parameter instead of the fragment.** It reaches the server and any proxy log; a fragment stays in the
  browser.
- **Opening the browser with `xdg-open`.** A freshly launched browser keeps the URL in its process arguments, readable
  by every local OS user through `/proc` while it runs.
- **A 0600 local redirect page.** Snap-confined browsers cannot read `~/.coagent`.
- **Picking a free port automatically.** The address would change between runs and invalidate bookmarks; a fixed
  default with a refusal is predictable.
- **A daemon-identity check on the port before printing.** Deferred; the token-only boundary of ADR-0110 already
  accepts a squatter.
- **Leaving the token readable, like `secrets`.** Install would put an operator-authority token within reach of every
  sandboxed session on every machine.
- **Masking the token file itself.** A file mask is a mount on the file as it was at launch: renaming a new token over
  it, or creating it later, shows the new token to processes already running, and MCP servers live across turns.
- **Masking browser profile directories.** Coagent would have to know where every browser keeps its profile, the tool
  profiles ADR-0063 rejects.
