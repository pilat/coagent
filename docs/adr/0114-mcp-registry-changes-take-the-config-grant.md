# ADR-0114: MCP registry changes take the `/config` grant

- **Status:** Accepted
- **Date:** 2026-11-30
- **Amends:** [ADR-0004](0004-mcp-registry-in-sqlite.md), [ADR-0031](0031-user-commands-grant-one-turn-tool-authority.md)

## Context

[ADR-0004](0004-mcp-registry-in-sqlite.md) let the model manage the MCP registry
conversationally: `mcp_add`, `mcp_remove`, `mcp_enable` and `mcp_disable` ran on
every root with no authority check. They were meant for the configuration
assistant, which [ADR-0008](0008-config-tools-restart-apply.md) confined to a
system project and [ADR-0060](0060-telegram-service-topics-own-daemon-management.md)
removed. The tools stayed on every root.

A model can therefore add a server on its own judgment. The row is stored
enabled, in project or global scope, and the server runs in every later session
of that scope. Since [ADR-0112](0112-mcp-skills-load-like-disk-skills-from-verified-copies.md)
its skills are also operator-trusted instructions. Content that steers the
model, such as an injected web page, can thus plant a persistent, trusted
extension across sessions and projects.

`config_edit` already needs the human: only a manager-owned user message
beginning with `/config` creates its one-turn grant
([ADR-0031](0031-user-commands-grant-one-turn-tool-authority.md),
[ADR-0093](0093-one-turn-grants-and-config-apply-live-in-the-process.md)).
ADR-0031 also allowed only one tool per activation command.

## Decision

The owner decided that only a human, through `/config`, may change the MCP
registry. `mcp_add`, `mcp_remove`, `mcp_enable` and `mcp_disable` declare the
`/config` activation command beside `config_edit`. There is no second authority
mechanism and no new command.

An activation command may now have several declaring tools. The command index
lists them sorted by ID, and a `/config` turn's grant names all of them. Every
gated tool revalidates the grant at execution through one shared check: this
session, this command, this tool named. The first successful mutation by any of
them posts a receipt and spends the grant, and the response that calls one must
contain no other tool call. A `/config` message therefore authorizes one change:
an edit or one registry change.

A registry mutation without the grant is refused with the `config_edit` wording,
"This change requires a current user message beginning with /config.", and the
tool descriptions tell the model to ask the user for such a message rather than
retry. `mcp_list` stays ungated.

## Consequences

- A model, a schedule, an orchestrator or an app's plain-text message can no
  longer add, remove, enable or disable an MCP server; subagents never had these
  tools.
- The user sees each registry change as a host receipt in chat.
- Changing two servers takes two `/config` messages, and a `/config` message
  that changed a server cannot also edit the configuration.
- The host activation instruction for `/config` names every declaring tool.

## Alternatives Considered

- **Gate the tools like `config_read`, sharing the grant without declaring the
  command.** Rejected: the mutation would not spend the grant, would not be
  isolated from sibling calls, and a turn that only changed a server would still
  end with "/config was not changed".
- **A separate `/mcp` command.** Rejected by the owner: one human authority for
  daemon-wide configuration, not a second command to learn.
- **Remove the registry tools.** Rejected: the user then has no conversational
  way to manage MCP servers.
- **Let one `/config` turn authorize several registry changes.** Rejected:
  ADR-0031's one successful mutation per command turn is the bound the human
  delegated, and a per-tool exception would be a second grant rule.
