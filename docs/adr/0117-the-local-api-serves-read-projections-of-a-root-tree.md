# ADR-0117: The local API serves read projections of a root tree

- **Status:** Accepted
- **Date:** 2026-12-05
- **Amended by:** [ADR-0122](0122-the-local-api-lists-background-processes-by-their-command-and-serves-their-output.md)
- **Amended by:** [ADR-0123](0123-the-local-api-serves-a-tool-call-by-its-id-and-clients-read-tool-output-masked.md)
- **Amends:** [ADR-0104](0104-the-local-api-is-the-two-durable-ledgers.md)
- **Amends:** [ADR-0107](0107-every-root-is-a-root.md)
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — `sandbox_enabled` is always false

## Context

ADR-0104 made `coagent.v1` the two durable ledgers: keyed input into `session_inbox` and a tail of
`session_outbox`, plus chat state, settings and discovery. That was enough for Telegram, which renders the output
log and nothing else. A web client draws more: a session list with previews, a conversation opened at its end
and paged back, what the operator sent, `/status` as data, every subagent and its rounds, and a subagent's own
conversation. ADR-0107 kept subagents internal: no output rows, no manager events. Today a client can see a
subagent only through the root's tool trail.

Each new read could have been a new ledger or event stream. The question is which reads are projections of
state the daemon already keeps, and what authority reading them needs.

## Decision

The local API serves read-only projections of a root tree, computed on demand from existing durable rows and
runner state, with no new log, cursor or event stream:

- `ListSessions` returns one row per live root with everything a list shows (project, title, settings, newest
  output preview, runtime state, `turn_over` as `GetTurnOutcome` computes it, the temporary flag), paged by
  `(last_activity, id)`. `ListOutput` also pages backwards (`newest`, `before_id`). `OutputRow` gains
  `created_at` and a `kind` (step, answer, notice) derived from the row's existing source key, the
  classification `read_session` already uses.
- `ListInputs` pages backwards through a root's human, app, orchestrator and scheduled inputs, slash commands
  included. Its ids are inbox ids, a separate id space. A client merges inputs and output by time and keeps its
  tail position on output ids, so `TailOutput` resume and the chat cursor stay output ids only. Completion facts
  and call results are not listed. Each branch of the read seeks a partial index, so resolved rows without an
  idempotency key, which no index covers, are left out.
- `GetSessionStatus` returns the facts `/status` renders as data, through the same `/status` capture, plus the
  root's environment: work directory, worktree origin, model, effort, agent type, orchestrator mode, the
  daemon-wide sandbox switch and enabled MCP server names. Background processes appear without their command text
  or output, as in `/status`.
- `ListSubagents` lists every subagent of a root at all depths with its rounds from `subagent_rounds`
  ([ADR-0115](0115-subagent-rounds-are-recorded-per-round-and-backfilled-from-evidence.md)) and, while running,
  its newest tool call as a tool trail line shows it. `ListSubagentMessages` pages backwards through one
  subagent's stored conversation, compacted entries included. Its ids are message ids, a third id space.
  Reasoning is not served; tool results are clipped to 400 characters and other text to 4000.
- `ListCommands` lists the slash commands the daemon handles as session input, from the one table in
  `controllerapi` that input classification, boot recovery SQL and `/help` also read, plus the root's skills as
  `/skill <name>`. Manager navigation such as `/new`, `/switch` and `/gwt` is not session input and is not listed.

Subagents still publish no output rows and raise no session events or wake hints. They are visible to API
clients only through these reads.

Authority follows the root. Every new read naming a root is authorized as `ListOutput` for that root;
`ListSubagentMessages` is authorized as `ListSubagents` for the subagent's root, and a root id, an unknown id
or a subagent outside an app's project scope reads as not found. `ListCommands` is authorized as `ListSkills`.
An app that may read a root's output may read its whole tree: inputs, status, subagents and their
conversations. The app controller implements each read explicitly, as ADR-0108 requires for every capability.

## Consequences

- A web client can draw a whole session from reads plus wake hints, with no server-side state per client and
  no migration beyond ADR-0115's ledger.
- An app within its project scope reads everything the operator sent to those roots, `/config` requests
  included, the manager and client ids that sent them, and subagents' tool results as clipped text. Tool results
  can carry file contents a session read; this is the root's own work, already partly visible in its output log.
- A client renders three id spaces and must not mix them: a tail cursor is an output id, never an inbox or
  message id.
- Subagent conversations raise no wake hints. A client re-reads on the root's hints and periodically while a
  subagent runs.
- Each `ListSessions` row costs a turn-outcome computation and a preview lookup; each running subagent costs one
  indexed lookup for its latest tool call; each `GetSessionStatus` costs one `/status` capture.
- Inputs resolved without an idempotency key (a `StopSession` `/stop`, an orchestrator message cancelled by
  `/stop`) are not listed.
- A non-message output row committed between a subagent result's acceptance and the next step may sit on either
  side of the round's rejoin anchor.
- A new session command is added to one table. Its read-only and immediate flags drive dispatch and boot
  recovery as well as what `ListCommands` and `/help` show, so the advertised flags cannot drift from behaviour.

## Alternatives Considered

- **Subagent output rows in the output log.** Every chat, tail and orchestrator read would have to filter them,
  and the log's contract (one root's user-visible output) would change for one client's view.
- **Inputs as output rows, or inbox ids in the output id space.** It changes what `TailOutput` streams and what
  the chat cursor counts, two protocols that reconnect by id.
- **A server-side view model per client.** It needs durable per-client state and invalidation; projections from
  the ledgers already answer the questions.
- **Exposing reasoning and full tool results.** Reasoning stays out of every client surface, and full results
  can be megabytes; a client that needs a file reads it from the project.
- **A narrower app read surface.** Project scope already decides what an app may read. A second read policy
  per call would be another authority model to keep in step with ADR-0108.
- **A second hand-written command list for `ListCommands`.** Classification lived in four places already; a
  fifth copy would be wrong the first time a command changes.
