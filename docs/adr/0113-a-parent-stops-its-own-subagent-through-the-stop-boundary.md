# ADR-0113: A parent stops its own subagent through the stop boundary

- **Status:** Accepted
- **Date:** 2026-11-30
- **Amends:** [ADR-0025](0025-stop-settles-active-calls-before-parking.md), [ADR-0085](0085-core-names-no-extensible-tool-by-literal.md)

## Context

A parent model has `task`, `get_subagent_result` and `send_to_subagent`, but cannot
end a subagent that loops, runs away or is no longer needed. The operator's
`/stop` reaches it only by stopping the whole root tree, parent included.
The stop boundary already works on a subtree, and boot already finishes a
half-done subtree stop. A parent waiting on a foreground `task` is suspended
and cannot act.

[ADR-0095](0095-only-human-input-carries-session-commands.md) and
[ADR-0101](0101-an-orchestrator-ends-only-sessions-it-spawned.md)
reserve `source=user` command rows for the human's authority. A model's tool call
must not impersonate that authority.

## Decision

The `stop_subagent` tool, registered wherever `send_to_subagent` is, asks the
daemon to stop one child the caller launched. Under the tree fence, the daemon
checks that the caller is the link's parent, the link is open and it is not a
foreground task, then runs the existing non-explicit stop on the child's subtree.
No inbox command row, output-log row or outcome signal is written; the tool
result is the parent's outcome. Finished children are a no-op.

The child keeps its session, and a later `send_to_subagent` starts a new round
on the same history. There is no kill tool. `stop_subagent` joins ADR-0085's
core-forever list, named by literal like `get_subagent_result`: it is part of the
subagent lifecycle, not an extension point.

## Consequences

- The parent can contain a runaway subagent without the operator.
- The stop boundary has one more caller and no second implementation.
- The operator sees only the parent's tool-trail line.
- A stopped child is not listed among its parent's running or awaited subagents
  on later activations.
- A foreground child the parent waits on still needs the root `/stop`.
- A foreground Bash inside its in-turn grace can delay runner join until
  promotion; a subagent stop inherits this bounded latency from root `/stop`.
- The stopped child's settled calls retain the notice `Stopped by user.`.

## Alternatives Considered

- **A `/stop` command row in the child's inbox like `stop_session`.** Rejected:
  `source=user` means the human's authority, and a subagent has no output log to
  key the command row.
- **A `kill_subagent` tool as well.** Rejected: it only removes the parent's
  option to resume the child and frees nothing a stop does not.
- **Stopping any descendant.** Rejected: a grandchild can be a foreground task
  its own parent waits on. Stopping it alone needs a new settlement path for
  that pending call; stopping the child covers it through the existing boundary.
- **Stopping at the next round boundary.** Rejected by the owner: force means now.
