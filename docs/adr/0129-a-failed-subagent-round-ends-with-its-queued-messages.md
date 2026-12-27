# ADR-0129: A failed subagent round ends with its queued messages

- **Status:** Accepted
- **Date:** 2026-12-26
- **Amends:** [ADR-0071](0071-subagent-result-waits-for-its-own-background-work.md)
- **Amends:** [ADR-0115](0115-subagent-rounds-are-recorded-per-round-and-backfilled-from-evidence.md) — FailStart, not FailResume, ends the round of a subagent that cannot start

## Context

A root whose run cannot start retains its input under one error notice. Its
user can repair the cause and retry. A subagent's parent instead waits for a
result: a foreground `task` call remains suspended, and background work owes a
completion. Leaving the subagent retryable gives the parent no result or retry
trigger.

Failed starts recorded the session as `error` while leaving its link and round
open. Finalization required an empty inbox even for failure, but a start that
never accepted its assignment necessarily left it pending. The same guard
prevented a failed run from ending when a follow-up was queued. Stop did not
select these inactive errored sessions; restart resumed their open links and
ran the old assignments, including beneath a stopped root.

ADR-0071 already ends a foreground round that cannot regain runner capacity.
That is one failed-start cause, and it needs the same transaction as every
other failed round.

## Decision

A failed subagent round ends in `error`, including one whose run could not
start. Its parent receives one error result through the existing foreground
call result or background completion. The parent can send a new follow-up or
launch another subagent after repairing the cause. Root behavior stays unchanged:
input remains queued under the existing notice and can run on retry or restart.

The link, session status, round end and cancellation of pending `user` and
`agent` inbox rows commit in one transaction. Cancellation records the reason
`subagent failed`. Failure bypasses the pending-input and live advertised-process
guards; successful finalization keeps both. Stop and kill fences still suppress
failure finalization. A subagent start that fails after the service-ending signal
keeps its round and messages for restart, even before daemon shutdown begins.

Completion facts and call results (`process`, `subagent`, `schedule`,
`call_result`) stay queued. They cannot wake an errored subagent; its next
explicit round reads them. A retained call result may be the only fact that
can settle the subagent's own suspended call.

`FailStart` replaces `FailResume` for any open subagent round that cannot start.
The daemon keeps background capacity waits queued and uses this transition for
the existing foreground re-admission failure. The transition shares the ordinary
finalization transaction. A failed start carries its redacted reason and, when
available, the last answer. A confirmed completion check's answer row takes
precedence over the trailing confirmation text, as for successful finalization.

## Consequences

- A parent receives the failure once, and restart cannot run messages cancelled
  with that round. Follow-ups accepted after its end belong to a new round.
- A subagent that worked before restart but cannot start afterwards also ends,
  for example while its folder is not mounted. Its history stays; the parent
  must send it on.
- A follow-up queued behind a run that fails is cancelled with it. The failure
  text does not enumerate those messages.
- Foreground re-admission failure now cancels queued messages too. Its existing
  capacity text does not mention that cancellation.
- A transcript-load storage error leaves the round open and is logged; restart
  retries it, as before.
- Previously stuck subagents can run once at the first restart after upgrade,
  even under a stopped root. No migration or recovery sweep change is added.
- A later failure may quote a previous round's answer, or its confirmation if
  the later round already read its input. It is labelled as the last answer
  before interruption; distinguishing rounds would require additional state.
- A crash between a run's error commit and its round ending can still leave
  the queued follow-up to run once on restart. No recovery machinery is added
  for that window between adjacent writes.
- A foreground spawn refused for capacity before any runner exists still
  leaves its subagent armed, so restart can run it. That separate admission
  path remains unchanged.

## Alternatives Considered

- **Keep failed starts retryable like roots.** The parent cannot observe the
  failure or decide to retry while its foreground call waits. This would need
  another retry trigger and changes to stop and recovery.
- **End the round but keep its messages queued.** Foreground completion delivery
  immediately re-arms the failed subagent, and restart can run old work under a
  stopped root. Cancellation must share the ending transaction.
- **Teach stop and restart about errored sessions with open links.** This would
  address the stranded work but still leave the parent without its owed result.
