# ADR-0136: A project holds a pipeline, and a run is one launch of it

- **Status:** Accepted
- **Date:** 2026-12-28
- **Amended by:** [ADR-0141](0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md), [ADR-0143](0143-the-server-walks-a-run-by-its-own-ledger.md), [ADR-0147](0147-a-project-has-one-chat-and-it-can-change-the-projects-pipelines.md)

## Context

coagent has been a chat with agents: a client sees sessions, and a project is the folder they work in. The owner decided
on 2026-12-27 that it becomes a server that carries out work in its own environments
([ADR-0131](0131-agents-run-in-one-docker-box-per-project.md), [ADR-0132](0132-the-egress-proxy-is-a-boxs-only-way-out.md)).
A project then says what is to be done: in the simplest case one agent works, later blocks without a model come before
and after it. The order of the blocks is the server's, not a model's.

The part that would walk several blocks, the engine, is not built. The clients need the words and the objects now,
because the web client is rebuilt around them ([ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md)). Two
dangers follow. A client could draw a pipeline that the server does not know. And tables designed before the engine
would fix its shape without a user.

One word is taken. The glossary calls it a run each time the server's runner activates a session. The owner wants "run"
for one launch of a project's work.

## Decision

- **A project holds a pipeline.** A pipeline is an ordered list of blocks. A session is one execution of an AI block.
  The sessions of its subagents are part of that execution, not executions of their own. A block has a start condition.
  A project stays identified by its directory
  ([ADR-0124](0124-every-registered-project-is-listed-by-its-directory.md)) and keeps its box and its memory.
- **The server walks the pipeline.** No model decides which block comes next.
- **Every project has the same pipeline for now:** one AI block that starts when the run starts. The server serves it as
  data of the project. It is not stored and cannot be changed, because there is nothing to choose.
- **A run is one launch of a project's pipeline.** While the pipeline is one AI block, a run *is* a root session and
  shares its id, whoever started it: the operator, Telegram, an app or an orchestrator. `CreateSession` starts one.
  `/kill` ends it, and `/clear` ends it and starts another. A turn that a schedule brings belongs to the run that owns
  the schedule.
- **A run is live or ended.** A live one can show that its last activation ended in an error. The server records no outcome
  for an ended run, so no client shows one.
- **Nothing new is stored.** What `coagent.v1` says about an ended root, its title, project and dates, comes from rows
  that exist. There is no migration.
- **`coagent.v1` names only what the server does.** It has no kind of block and no start condition that nothing serves.
  Its calls keep the word session: a session is what they act on, also when a run later has several.
- **What the glossary called a run is an activation:** one pass of a session's agent loop, from `Activate` to its
  reported end. Code names keep their spelling until someone touches them. Accepted ADRs keep their text; "run" in an ADR
  before this one means an activation or a session's work.

The engine will need things that do not exist, durable state and a migration among them. Named here so that nobody takes
this version for it:

- a pipeline's definition per project, with its versions;
- a run of its own, with its state (paused, too), start, end and outcome;
- the executions of a run's blocks: an AI block's session, another block's output;
- a chat about a run: an AI session that sees the pipeline and the run's data and can change the run.

## Consequences

- Every root that exists is a run at once, ended ones included. No data moves.
- "Run" and "root session" name one thing for now. Where a client shows both, they have the same number.
- When a run gets an id of its own, existing roots become runs of one block, and every client that took the two ids for
  one has to change. In the web client that is the address of a run's page.
- Adding a kind of block or a start condition later is a compatible change of `coagent.v1`. Changing what a run's id
  means is not.
- A cleared and a killed run look the same: ended.
- Older texts say "run" for an activation. The glossary's list of ambiguities says how to read them.

## Alternatives Considered

- **Tables for pipelines and runs now.** They would hold one constant row per project and a copy of every root. The first
  editable pipeline will show what they need.
- **A run is only what someone starts as such,** and other sessions stay sessions. Two lists of the same rows, and no
  place in a client for the sessions of Telegram, apps and orchestrators.
- **Every session is a run, subagents included.** A subagent is a detail of how an AI block works, and `coagent.v1` lists
  it under its root.
- **A model decides what comes next,** as an orchestrator does. That stays possible inside an AI block. Between blocks the
  owner wants the server's own rules to decide, not a model.
- **Kinds and conditions for the planned blocks in the contract now.** A client could then offer what the server refuses.
- **Another word for a launch, "execution" or "job",** and "run" stays as it is. The operator reads the word for a launch
  every day; the word for an activation is read mostly by people who work on the code.
