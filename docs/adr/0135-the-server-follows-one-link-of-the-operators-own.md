# ADR-0135: the server follows one link of the operator's own

- **Status:** Accepted
- **Date:** 2026-12-28
- **Amends:** [ADR-0058](0058-context-artifact-resolution-first-match-wins.md) — a global context candidate is read through at most one link placed by the operator
- **Amends:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — a global input may link into a project, but no further link is followed

## Context

The server trusted global inputs through any chain of links because only the
operator wrote its home. Since
[ADR-0131](0131-agents-run-in-one-docker-box-per-project.md), a box can write its
project's folder. Operators commonly link global inputs into a dotfiles
repository that can also be a project. A command in its box could replace a
linked target or one of its parent folders with another link. The server would
then send an unrelated host file into a box, or overwrite it through
`config_edit`.

The operator's original link is useful and intentional. The next link can be a
box's, so trusting the complete chain no longer preserves that intention.

## Decision

The server follows at most one link of the operator's own to a global input and
refuses every further link on the way. A link counts as the operator's own only
inside the part of the coagent home that cannot be a project, or directly inside
the user's home. The coagent home itself is resolved before applying this rule.

This applies to skill folders, single-file skills, subagent definitions, the
global context file, hook settings and `config.yaml` when an agent reads or
changes it. The path is checked and opened in one `openat2` operation with
`RESOLVE_NO_SYMLINKS`; global file reads then use the held descriptor. Only
regular global files of at most 2 MB are read, through a limit while reading.
Global skill folders become an `os.Root` from the checked descriptor. Their
documents are read through that root: a document link inside the folder works,
and one outside it is refused. Configuration backups use the checked file
reader. Configuration changes compare the permitted target with the fully
resolved path and refuse when they differ. This applies
[ADR-0133](0133-a-box-shows-only-the-projects-own-folder.md)'s path rule while
allowing the operator's one link.

Marketplace sources keep their clone-confined roots, including single-file
skill, subagent and folder aliases. Their skill folders are opened through
`root.OpenRoot`; supporting-file links are skipped. The hidden-file rule applies
to supporting files inside a skill folder, not ordinary source names.

The fallback context folders `~/.claude`, `~/.codex`, `~/.config` and `~/.gemini`
can themselves be projects. Only their entry in the user's home may be a link;
a link inside them, including `~/.config/opencode`, is refused. A refused
candidate is logged and the first-non-empty search continues. The remedy for a
linked fallback file is one direct link from `~/.coagent/AGENTS.md` to its real
file.

## Consequences

- Inputs behind two links, or behind a target path that passes through another
  link, are left out. The log names the path and says it leads through a link
  that is not followed. Link directly to the real path instead.
- A linked global skill folder's `SKILL.md` must be a plain file. A refused skill
  is absent from the listing, with its cause logged; make its document plain.
  An unlinked folder can still use a document link inside that folder.
- A linked fallback context file is skipped in favour of a later candidate, or
  no global context is loaded. Link its real file to `~/.coagent/AGENTS.md`.
- Unreadable hook settings leave sessions without global hooks, including
  guards, as with any other settings read error.
- Global inputs over 2 MB or nonregular files are left out; reduce the file or
  use a regular one.
- `config_read`, `config_edit`, configuration writes from `coagent web` and
  rollback refuse additional links. Write refusals name the real path for the
  operator to link directly. The server's startup configuration read is
  unchanged, so this rule does not prevent it from starting.
- A folder replaced between the configuration target check and the write can
  still redirect one edit; the check and write remain separate operations.
- A box can still edit a linked input's contents and change instructions or
  hooks for every project. A linked `config.yaml` can add a host to
  `box.secrets`, causing the next restart to send secrets to that host. Never
  link the configuration or secrets file into a project.

## Alternatives Considered

- **No links at all:** breaks the linked global files that ADR-0058 supports.
- **A list of trusted folders, or a check against registered projects:** the
  list ages, and a folder can become a project after the check.
- **Refusing fallback context folders as projects:** operators do open those
  folders as projects, and a direct link to the real context file provides a
  remedy without that restriction.
