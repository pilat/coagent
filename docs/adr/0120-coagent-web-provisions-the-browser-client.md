# ADR-0120: coagent web provisions the browser client

- **Status:** Accepted
- **Date:** 2026-12-05
- **Amends:** [ADR-0104](0104-the-local-api-is-the-two-durable-ledgers.md)

## Context

[ADR-0119](0119-the-loopback-listener-serves-the-embedded-web-client.md) made the loopback listener serve the web
client, but getting a token into it still took five manual steps: `coagent token web`, pasting the printed block into
`config.yaml`, adding `api.listen`, restarting the daemon and pasting the token into the page. The operator wants
`coagent install` and a new `coagent web` command to end with a link that signs the browser in.

ADR-0104 says `coagent token <id>` "edits nothing" and that "a configuration change runs only through a session's
`/config` flow". Provisioning the browser means the operator's own CLI edits `config.yaml` outside `/config` and keeps a
plaintext token on disk for him. No RPC is involved: "no RPC mutates configuration" stays true.

`config.yaml` is hand-written, with comments and the operator's layout. A yaml.v3 round-trip keeps comments but drops
blank lines and normalizes indentation, so re-encoding the document would rewrite text the operator owns.

## Decision

- **The command.** `coagent web [--new-token]` runs as the login user and refuses root, since root's home is not where
  the config lives. It ensures `api.listen` and an operator API client `web` in `config.yaml`, keeps that client's
  plaintext token in `~/.coagent/web.token` (written to a 0600 temp file in `~/.coagent`, created 0700, then renamed),
  and prints `http://<api.listen>/#token=<token>`. It never opens a browser, so the token never appears in another
  process's arguments.
- **The edit.** Config operations own it: `configops.EnsureAPIClient` inserts or replaces whole lines at yaml.v3 node
  positions and leaves every other byte alone. With no `api` key it appends a block. In a block-style `api` it inserts
  `listen:` and `clients:` after the `api:` line at its first key's indentation, inserts the `web` item before the first
  `-` of `clients` at that column, or replaces the `web` item's `token_sha256` value on its own line. Flow style, a null
  `api`, aliases and any other shape are refused. The result is re-parsed and must equal the original configuration
  except for `api.listen` (only when absent) and the `web` entry, or nothing is written. `configops.StageEdit`
  validates the candidate with secrets resolved, like `StageDocument` minus its models guard, so a fresh install's
  api-only document passes. The CLI commits through the same `Commit` as `/config`: a backup, an unattended
  pending-apply marker (session 0, no chat notice) and boot rollback.
- **Token and listen.** The token in `web.token` is reused while `web` has role `operator` and its hash equals
  `token_sha256`. A missing or mismatching file, a missing entry or `--new-token` mints a new token with
  `localapi.NewToken`. A `web` client with role `app` is refused, never rewritten: that authority is the operator's
  choice. An existing `api.listen`, any loopback address, is kept. When absent, `127.0.0.1:7878` is used if it can be
  bound right now, else the command refuses. The token file is written before the config, so a crash between them
  leaves a mismatch the next run rotates.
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
- A sandboxed session can read `~/.coagent/web.token` as it can read `~/.coagent/secrets` today: the sandbox is a write
  boundary, not a read one. The trust model does not change and no read protection is added.
- The token appears in the terminal's output and scrollback, in the browser's history entry for the `#token=` visit and
  in the browser profile's `localStorage`, all readable by the same OS user.
- A port squatter on `api.listen` ([ADR-0110](0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md))
  receives the token when the browser opens the link; nothing checks the daemon's identity on the port first.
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
