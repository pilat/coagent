# ADR-0115: Subagent rounds are recorded per round and backfilled from evidence

- **Status:** Accepted
- **Date:** 2026-12-05
- **Amended by:** [ADR-0129](0129-a-failed-subagent-round-ends-with-its-queued-messages.md)

## Context

A subagent can have many serialized rounds: its spawn, then follow-ups, and wakes by its own background work.
The subagent link ledger keeps only the current round (`activation_seq`, `delivered_at`), by design. A client
that draws a root's conversation as a spine of output rows needs every round of every subagent, with where it
left the caller's conversation and where its result rejoined the parent's. Background rounds outlive the
parent's turn, and subagents spawn their own subagents, so time alone cannot place a round on the spine.

Older rounds were never written down. What survives is partial: the parent's result rows keyed
`task:<child>:<seq>` or `subagent:<child>:<seq>`, global commit-ordered message and inbox ids, base64 tool-call
arguments, and the current round on the link. The owner asked for the history to be restored honestly and
written honestly from then on.

## Decision

We add `subagent_rounds`, one row per round keyed `(child_id, seq)` where `seq` is the link's
`activation_seq` for that round. Only the `subagent` package writes it, inside the transaction that changes the
link column the row mirrors: `Create`, `Rearm` and `Resume` insert the new round; `Finalize`, `FailResume`,
`MarkLinkStopped` (now a transaction) and `Kill` end it; `deliver` records the delivery. Each update is
conditional on the round being in the earlier phase and must affect exactly one row (except `Kill`, which ends
only an open round), otherwise the whole transition rolls back. A record that drifts from the link is a bug we
want to see, not to absorb.

Rows store ids, not positions: the input that opened the round, the caller's assistant message carrying the
`task` or `send_to_subagent` call, and the parent's result input. Output-row anchors for a root and round
anchors for a subagent caller or parent are derived at read time from those ids, because message, inbox and
output ids are global and commit-ordered. A follow-up input carries the caller session and call id as
attributes so its round can find the call; the model never sees them.

A Go migration rebuilds past rounds from durable evidence only and sets `backfilled = 1` on every row it
writes. A fact the database cannot prove is stored as `unrecorded` or NULL: the start and time of a round after
an undelivered one, the start time of every later round, the end time of every non-killed round, and the end of
a past round whose result envelope does not name it. CHECK constraints let only backfilled rows be incomplete.

## Consequences

- `ListSubagents` serves every round with exact anchors for live rows; backfilled rows say they were
  reconstructed, and the client shows unrecorded facts as such.
- Every link transition costs one more indexed write, and a missing round row now fails the transition. Test
  fixtures that insert links directly must insert the round row too.
- The rows reference inbox and message rows, which are never deleted today. A future pruning feature must
  handle rounds first.
- Follow-ups that join an open round get no anchor of their own; only the opening hand-over is recorded.
- `Kill` over an already-ended round leaves that round's recorded end while the link reads `killed`.
- The backfill reads by index seeks. A task call missing from the parent's history costs a backward walk over
  the parent's messages; on real histories the call is found within a few rows.

## Alternatives Considered

- **An event log** (`round_started`, `round_ended`, `round_delivered`). Every read would fold events, each kind
  would need its own uniqueness rule, and agreement with the link would become a property of a fold instead of
  a row. The link already serializes rounds, so a row per round with three guarded updates is simpler.
- **Columns on `subagent_links`.** The link holds one round by design; history is an append-only sibling table
  owned by the same package.
- **Time-based placement**, storing times and letting the client place loops by them, or filling unknown
  backfilled times from neighbouring facts. Times from different clocks and precisions misplace rounds that
  overlap a parent's turn, and an inferred time presented as recorded is the dishonesty the owner ruled out.
