# ADR-0148: Orchestrator mode is retired. A project's chat steers its runs

- **Status:** Accepted
- **Date:** 2027-01-01
- **Supersedes:** [ADR-0097](0097-orchestrator-mode-is-a-human-granted-capability-on-an-ordinary-root.md), [ADR-0098](0098-an-orchestrator-reads-output-logs-from-its-own-position.md), [ADR-0099](0099-turn-outcomes-signal-watchers-through-armed-watch-rows.md), [ADR-0101](0101-an-orchestrator-ends-only-sessions-it-spawned.md), [ADR-0103](0103-a-spawned-session-may-name-an-effort-level.md)
- **Amends:** [ADR-0100](0100-a-spawned-session-takes-a-tagged-model.md), [ADR-0108](0108-an-app-acts-with-delegated-authority.md), [ADR-0147](0147-a-project-has-one-chat-and-it-can-change-the-projects-pipelines.md)

## Context

The project's chat can work with its pipelines, runs and sessions. The operator asked to retire the switch that
gave a single session access to roots across projects.

## Decision

Remove the eight tools, their watch state and the UI for granting the mode. Apps retain scoped API access, their
delegated commands and the tagged-model rule for new sessions. Schedules keep their existing delivery flow.
The project's chat sends within its project and receives notices about runs it started, using `signal_run_id`.

Migration 64 drops `session_watches`, removes the `orchestrator` key from session attributes, and cancels pending
unkeyed subagent input carrying `signal_target_id`. That field identifies the target in old log rows, which stay
readable. Accepted messages and historical tool calls and results stay in the transcript.
The `spawned_by` attribute remains reserved and can stay in stored rows without a reader.

Keep the two deprecated RPCs and two deprecated fields in `coagent.v1`. The read verifies live root and scope
before returning false. The write returns a failed precondition. The fields default to false.
The `buf.yaml` breaking-check exclusion is `api/coagent/agent/v1`. Agent and server ship together, and
`Attach` compares `build_version` before granting access. The public package remains subject to breaking checks.

## Consequences

An AI session cannot see or steer sessions in other projects through the daemon's session tools. A client with
app authority can use the local API within its configured scope. Leaving the deprecated public members and
the unused stored `spawned_by` attribute avoids a public protocol break or an unrelated data rewrite.
Retiring the mode removes the route a session in that mode had to write into a project's chat, including when an app prompted it.

A stored step of a retired tool displays its name without the argument line. Opening the call still shows its arguments.
Migration 64 releases an armed budget as completed when a live root is at rest and its only outstanding work is a watch or signal that the migration removes.

## Alternatives Considered

Keeping the mode would retain two ways for an AI session to steer work and a separate grant that gives it a
cross-project view. The operator chose the project-scoped conversation.
