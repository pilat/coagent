# ADR-0130: Marketplace Git runs outside the sandbox

- **Status:** Accepted
- **Date:** 2026-12-26
- **Amends:** [ADR-0121](0121-the-sandbox-hides-the-hosts-execution-sockets.md) — marketplace Git no longer runs under the global rules, so a rule for the agent socket need not be global for its sake
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — the server uses no Bubblewrap at all

## Context

The server clones and refreshes marketplace repositories itself. With the sandbox on, that Git ran under Bubblewrap
with the operator's global rules; with it off, a supported configuration, it ran as a plain child with the
repository's hooks enabled. No ADR had decided the first, and nothing protected the second.

Since [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) an agent's box is the
environment's business and may later be a container. Marketplace Git would then be the last reason for the server to
need Bubblewrap, which ties the server to Linux.

## Decision

- **Marketplace Git is a plain unprivileged child in every configuration.** The server uses Bubblewrap only for agents'
  boxes: to start them, and to probe at its own start that the host can run them.
- **Hooks, fsmonitor, the `ext::` transport and submodule recursion are off.** Every command carries
  `core.hooksPath=/dev/null`, an empty `core.fsmonitor`, `protocol.ext.allow=never` and `submodule.recurse=false` on
  the command line, which outranks every configuration file. `internal/git` defines them once, for this client, the
  state probes and agent-created worktrees.
- **Git LFS is off for marketplace Git only.** `.gitattributes` lets a repository start the LFS filter from the
  operator's global configuration, and LFS reads settings from the repository in turn (CVE-2026-105803). Marketplace
  content is text. The agent's Git and `/gwt` keep LFS.
- **The operator's Git configuration stays in effect,** because credential helpers and `insteadOf` serve private
  marketplaces.

## Consequences

- **A defect in Git itself, while it parses a hostile repository, is no longer contained.** No setting closes one, so
  the server relies on the operator's Git being up to date. Known ones a clone or pull can reach: CVE-2022-23521
  (fixed in 2.39.1), CVE-2026-105437 and the `.git` overwrite of CVE-2026-111760 (both fixed in 2.56.1), each with
  backports. A marketplace already puts its text into the model's prompt, which is the wider door.
- Files a marketplace keeps in Git LFS arrive as pointer texts. A clone made earlier with such files checked out in
  full can stop refreshing when one changes upstream; deleting its folder under `~/.coagent/cache/marketplaces` cures it.
- Filter drivers, merge drivers and configuration-defined hooks that the operator set up himself still run.
- Other keys that start a program, such as `credential.helper`, `core.sshCommand` or `filter.*`, still work when they
  stand in a clone's own `.git/config`. A fetched repository cannot write that file without a defect in Git, such as
  CVE-2026-111760; whoever can write the cache folder can.
- Marketplace Git reaches the operator's SSH agent and credential files even where the sandbox rules deny them to
  sessions, so a private marketplace may start to work with the sandbox on.
- A global sandbox rule that cannot be compiled, such as a `deny` of a missing folder, no longer stops the server from
  starting. Every session's start reports it, and nothing runs unconfined.

## Alternatives Considered

- **Keep Bubblewrap for marketplace Git.** It contains a defect in Git, but only on Linux and only with the sandbox
  on, and it keeps the server dependent on it.
- **Run marketplace Git in an agent's box.** The repositories serve every tree and are refreshed when none runs.
- **Ignore the operator's Git configuration.** It would also silence his own filters, and break private marketplaces.
- **Switch LFS off for all of coagent's Git.** A `/gwt` worktree of a project that uses LFS would hold pointer texts.
- **Check the global rules at server start.** One missing folder would still take the whole server down, where a
  session can name the problem in the chat.
