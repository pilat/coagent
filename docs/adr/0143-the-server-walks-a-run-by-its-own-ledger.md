# ADR-0143: The server walks a run by its own ledger, and judges each connection once

- **Status:** Accepted
- **Date:** 2026-12-30
- **Amends:** [ADR-0136](0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md), [ADR-0141](0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md)
- **Amended by:** [ADR-0149](0149-the-run-ledger-is-a-package-of-its-own.md)
- **Amended by:** [ADR-0151](0151-a-group-is-a-block-that-holds-a-small-pipeline.md)

## Context

This amends ADR-0141's document-only contract: the server now launches and walks stored pipelines;
its document and validation decisions remain in force, while its no-execution statements remain history.

ADR-0136 named the durable facts an engine would need. Projects now hold checked pipeline documents
([ADR-0141](0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md)), and sessions already persist,
resume after a restart and accept input through one durable inbox. Launching a pipeline must keep an execution's
end, the connections it takes and the next blocks' sessions and first messages consistent.

The operator wants deterministic server rules between blocks, including conditions, joins and bounded ways back.
The document is data supplied by a client. Its text must gain neither command authority nor an escape from the
project's box. Runs must also keep working after the operator edits or removes their pipeline.

## Decision

- **The server walks the document with its own ledger.** `pipeline` derives moves and judges connections without
  persistence; `pipelinestore` owns runs and their executions. Only session-store writes sessions and inbox entries.
  Every AI execution gets a new root through the existing root-creation path. No second wake or outcome path exists.
- **A run keeps its starting document and inputs.** Its number comes from the sessions' sequence, so one number
  names a run or a session without changing existing addresses. The image in that document fixes the box of each
  block's session, including after restart and when the operator later writes into an ended block's session.
- **An execution's end judges its outgoing connections once.** A compare-and-swap on `running`, stored `held` and
  `dead_end`, earlier-round changes, next roots and their first inbox messages commit in one transaction.
  Reporting the same end again changes nothing. Joins and limits use stored judgements rather than later values.
- **Joins wait until every incoming connection except ways back is settled.** At least one must arrive and none
  refuse. A skipped source passes on the refusal that kept it from starting; another taken route reaching the join
  is neutral. A source on a loop stays unsettled while that loop can still turn.
  An outer loop remains open until every way-back source inside it, including inner loops, has ended without
  holding that way back.
  What comes after the loop waits for those sources even when a limit is used up, only until the last turn ends.
- **Only the nearest eligible way back holds and counts.** It waits for the affected work to end, then makes the
  target and everything reachable from it without ways back an earlier round. An inner loop leaves outer work alone.
  Running an ended run again from a block resets that block, what follows it and the earlier rounds whose limits
  would otherwise prevent reaching it again. The stored document stays unchanged.
- **Stored session facts decide an AI block's end.** The same `blockEnd` question is asked at turn outcome and boot:
  killed or stopped means stopped, except a budget park; an error means failed; a quiet completed session with a
  final answer newer than its last accepted input means done. Background work and pending input keep it running.
  This closes the ordinary restart between storing an answer and recording its block's end.
- **An explicit `/stop` joins the tree's work before advancing its block, including preserved work after a budget park.**
  A working session stays stopping during cleanup, so a finishing runner cannot end the block as done.
  `CompleteExplicitStop` then commits the stopped session and clears stopping; the server forces its block
  stopped before reactivating for a pending schedule.
  A block-end error returns after the session is stopped and prevents schedule reactivation; another `/stop`,
  `/kill` or `StopRun` remains admitted. Boot logs that ledger error and continues; other stop-completion
  errors still fail startup.
  An already stopped block uses the same tree cleanup, with admission fenced until it finishes; a cleanup error
  restores stopped status, leaves that end unrecorded and admits another `/stop`. Later work follows ordinary
  session rules: an already stopped session keeps its preserved processes and answer, unless `StopRun` still
  owns the unfinished stop and no later sender continued it.
- **The first message is a run's sent message, with `source=agent` and `sender_run`.** Slash commands remain text
  and release no budget. Earlier answers are bounded, masked before storage and framed as data; substitution runs
  once. A later conversation in an ended block's session never moves the run. Clearing that session is refused.
- **Stopping a run reaches only sessions ended by that stop or an earlier stop of the run.** A repeated stop leaves
  out a session with a pending or accepted `user` or `agent` message newer than its execution's end, including
  app and orchestrator work; handled commands do not count. Apps start runs in their project scope and stop
  only those they started; only operators run again.
  Sessions stop one after another: a message sent to one still working before its stop is reached is cancelled as with
  `/stop`, while a message sent after that session has stopped is left alone.
- **Only `ChatSessions` omits quiet old block sessions.** Both the run's end and the root's last update must be
  older than 24 hours, with no pending input and no active, suspended or stopping status. This limits the live
  list's cost without changing titles, focus, project visibility, detailed lists or address reads. The API's
  `ListSessions` and orchestrator mode's `list_sessions` read that query and share the omission. New input or
  running the run again brings the session back into the list.

## Consequences

Every control-flow feature is ours to design and test. Stored judgements let clients show the route actually
taken. Old runs retain old documents and images; removed pipelines and earlier rounds remain readable. Independent
blocks share the project's folder and can disturb each other, as independent sessions already can.

`endSessionBlock`, `stopSessionBlock` and boot settlement hold the session's tree fence. `StartRun`, `StopRun` and
`RunAgain` span trees and rely on their transactions and the compare-and-swap on `running`. Immutable `Image`,
`Instructions` and block-membership reads, and startup enumeration, need no fence. The ledger never waits for
an agent or runs inside another store's transaction. Agent startup and wake follow commit, so restart can recover
committed work.

A panicking runner or a failed block-end write can leave a run working until restart or an explicit stop; a status
request also retries deriving an end. A crash after the stop transaction but before its sessions stop can leave
them working; repeating Stop finishes it. A manually stopped side branch may run in the next round. An optional
branch with a false test and no alternative path to a join makes the join skipped. JSON reference paths cannot
name keys containing dots. An unavailable or unusable image fails the first block needing it with the original
box error. Existing default-box dialogs may still include sessions working in another image's box.

- A later migration rebuilding `sessions` must preserve its sequence's high-water mark, or new sessions could reuse run ids.
- A registered secret written with JSON escapes can bypass literal masking and reappear through `{{A.json.x}}`.
- A rendered message has no total bound: twenty references at 24 KiB contribute about 480 KiB plus fixed text and frames.
- An answer larger than 24 KiB is cut and may no longer parse as JSON for a reference.
- A schedule set by a block's model does not hold the block open.
- A background process that never ends keeps its block running until stopped.
- An old session working on its own schedule can be stopped again by a later `StopRun`.
  Work that only its schedule began is no later message, so `/stop` after a budget park there also ends the preserved processes.
- A crash between a stop's receipt and its block's end with a fired budget leaves the block parked until stopped again.

## Alternatives Considered

- **An engine library such as go-workflows or DBOS.** Their workflows are Go code. A second durable truth cannot
  commit a transition with our sessions and inbox, and our stored document would still need an interpreter.
- **Import the pure core of deepnoodle-ai/workflow.** The investigated v0.2 core had been rewritten two months
  earlier and brought its own vocabulary and script language. Adapting it would retain those concepts while
  leaving our persistence and session integration to write.
- **A model chooses what comes next.** The operator requires the server's rules between blocks. Models remain
  free to choose work inside an AI block.
- **Judge connections again when reading or advancing.** A later output or round could change an earlier choice,
  spend an untaken limit or start a join differently after restart. Persisting the judgement makes it final.
