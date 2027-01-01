# ADR-0137: The web client is an admin client on Mantine

- **Status:** Accepted
- **Date:** 2026-12-28
- **Amends:** [ADR-0119](0119-the-loopback-listener-serves-the-embedded-web-client.md) — `style-src` of the page carries a nonce per response; the build lists its licences; CI opens the page in a real browser
- **Amended by:** [ADR-0138](0138-the-admin-client-is-drawn-with-its-own-pieces.md) — one icon set is bundled, and pages are drawn with the client's own pieces
- **Amended by:** [ADR-0140](0140-the-operators-client-changes-the-configuration.md) — the client changes configuration by typed acts and lists usable names from the secrets file
- **Amended by:** [ADR-0146](0146-the-client-draws-pipelines-with-xyflow-react.md) — one shared canvas draws pipelines and runs, and runs and sessions have separate lists

## Context

The embedded web client ([ADR-0119](0119-the-loopback-listener-serves-the-embedded-web-client.md)) is a chat: a tree of
sessions beside one conversation, with a design and 1,400 lines of CSS of its own. The owner decided on 2026-12-27 to replace it with an admin
client: projects, environments, secrets, runs and pipelines
([ADR-0136](0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md)), built from a component library named
Mantine.

Mantine writes `<style>` elements while the page runs: its theme variables, and the layout of its page shell. The policy
of ADR-0119, `style-src 'self'`, blocks them. The same policy protects the operator token in the browser's storage, so
it must not become weaker for scripts.

## Decision

- **The library is Mantine 9:** `@mantine/core` and `@mantine/hooks`, as pinned dependencies. No template is copied, and
  no router, icon set or table library is added.
- **Styles are allowed by a nonce.** The build writes a placeholder into the page. For every response with the page,
  `internal/webui` puts a fresh random value in its place and into the header: `style-src 'self' 'nonce-…'`. The client
  hands the value to the library. `script-src` stays `'self'` without a nonce, so an injected script stays blocked. Every
  other response, assets included, keeps the policy of ADR-0119 unchanged.
- **CI opens the built page in a real browser** and fails if the policy blocks anything but the script that the check
  injects.
- **The client is a menu of sections and one page.** A section appears with its page. The client shows nothing that the
  server does not serve, and no greyed-out promise.
- **Every page has an address in the URL's hash,** what is open beside a run's conversation included. The browser's Back
  works. An address that names no page opens the list of runs. No route reaches the server.
- **Everything comes through `coagent.v1`.** The page has no side channel and nothing baked in. The client is one client
  of that contract among others.
- **`coagent.v1` may list the names of secrets and their hosts, and no call reads or sets a secret's value,** not even
  a part of it. Only an operator gets the list; an app is refused. The operator writes values into the secrets file.
  The text of a conversation and the bytes of files are a different matter: what a human types and what a root's model
  answers cross unmasked, as [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) says, and a sent
  file is checked only for literal registered secrets, when it is sent ([ADR-0126](0126-sent-files.md)).
- **The build writes a file with the licences of what it bundles,** and the binary carries it.
- **The client is replaced in steps, and the binary never holds two.** The old conversation stays inside the new shell until
  its own page replaces it. The code behind it that nobody sees is kept: the calls and the token, the live list, durable
  sending, the output log, the merge of messages, and Markdown with its safety rules.

## Consequences

- The page differs with every response. It is served with `no-cache` and always together with its header, so a stored copy
  carries its own nonce.
- A script in the page could read the nonce. It gains nothing: a script that runs has the token already.
- An upgrade of the library that writes a style without the nonce breaks the layout. The browser check finds that on the
  pages it opens, and only there.
- The client grows by about half a megabyte, most of it the library's style sheet, which is taken whole.
- The browser check needs Chrome. It runs in the `Web client` job, and `make all` does not run it.
- Addresses of the old client (`#/s/…`, `#/p/…`) open the list of runs.
- Some things of the old client have no place in the new one: search across everything with Ctrl+K, a project's activity
  timeline, subagents drawn as lanes beside the conversation, the context split by part, and the three-pane phone layout.
  The facts behind them stay in `coagent.v1`.

## Alternatives Considered

- **`style-src 'unsafe-inline'`.** One word instead of a nonce. It allows every injected style, and a style can hide or
  imitate parts of the page.
- **Hashes of the styles in the policy.** The library computes them from the theme and the layout, so every change of
  either would change the server's policy.
- **Only components that write no styles.** The page shell is the first thing the client needs. We would write our own and
  check every upgrade.
- **An admin template,** such as *Mantis* by CodedThemes on the MUI library. Its source would be copied into the tree, and
  its paid edition forbids passing the source on.
- **A new client beside the old one, on a second address.** Two clients to keep working and to secure, for a change that can
  be made page by page.
- **Paths instead of the hash.** The server would have to know the client's routes, and a router package would come with them.
- **Values of secrets in the client, write-only.** A second way to the secrets file, with its own checks and errors. The
  operator who can write that file has it open already.
