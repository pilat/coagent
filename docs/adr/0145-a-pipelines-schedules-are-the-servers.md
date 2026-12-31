# ADR-0145: A pipeline's schedules are the server's

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

Pipelines already keep checked documents and launch runs through one ledger
transaction. Recurring launches must be deterministic and survive restart without
asking a model to decide when. Session schedules instead deliver turns, and their
existing behavior must stay unchanged.

## Decision

1. The document holds each schedule's expression, separate IANA zone, input texts
   and pause. `pipeline_schedules`, keyed by pipeline and expression, holds
   `last_fired_at`, `last_run_id` and `note`. Saving resets the firing time to now
   for new expressions and zone or pause changes, preserving the last run on
   those changes. Inputs alone do not reset it. Removed schedules lose their rows.
2. The existing executor checks session schedules first and then pipeline
   schedules. One due rule serves both; the session ledger stays separate.
   A broken pipeline document or zone does not stop other schedules.
3. Firing compares and advances `last_fired_at` in the same transaction that uses
   the ordinary run-start operation. Without a schedule reset, a minute fires once
   across restart or a backward clock jump. A late pass considers only its current minute.
4. A schedule starts nothing while its last run is currently `running` in the
   ledger. It consumes that minute with a note naming the minute and run.
   Stop or failure frees it; running that run again holds it while it works.
5. Document validation stays pure: it receives the expression-and-zone check as
   a function, as it receives model and image checks. It imports no schedule
   store and reads no clock. A zone is separate from the five-field expression;
   empty means UTC. Descriptors, zone prefixes, unknown zones including `Local`,
   impossible or duplicate expressions and invalid input texts are refused.
   Expressions that differ only in spacing are duplicates; their stored text stays as sent.
   A pipeline has at most 20 schedules; above that bound no individual schedule is checked.

## Consequences

Runs start unattended with the schedule's texts through the existing session and
command launch paths. The current last-run state prevents overlapping executions
of one schedule. The server checks for service ending before each firing.
`next_at` describes the next occurrence after now; a backward clock or working last run can prevent its start.
`note` records the latest overlap skip and clears after a successful start.

Like a session's, a pipeline schedule in a repeated hour starts twice unless its
first run still works, and one in a skipped hour does not start that night; use
UTC or another hour to avoid this.

Accepted limits:

- After a backward clock jump, a save that adds, re-zones or un-pauses a schedule
  resets `last_fired_at` to the earlier now and can repeat a fired minute; the same
  reset lets the operator free a schedule whose last firing lies in the future
  after the clock ran ahead.
- A minute while the server is down is missed; there is no catch-up.
- A missing project folder produces a failed run each due minute.
- A firing that fails is rolled back and tried again on each pass of its minute, leaving a warning in the log rather than a `note`.
- A stored document that can no longer be decoded cannot be overwritten by a save.
- Every pass decodes the document of each pipeline with schedules once to find what is due; hundreds of large
  documents would make that cost noticeable.
- Two schedules with one expression are refused; one can move by a minute.
- A changed expression is a new schedule and does not know the old expression's
  still-running run.
- Nothing deletes `runs` or `run_blocks`. Each command execution keeps up to
  about 288 KiB of log indefinitely; an AI block's session stays. Schedules make
  storage grow without anyone launching work: one command block every quarter
  of an hour keeps about 27 MB a day at worst. There is no retention, cap or cleanup.

## Alternatives Considered

- **A schedule delivers a session turn that starts a run.** That requires a model
  to act and makes a deterministic launch depend on its answer.
- **Start every due minute regardless of the previous run.** Unattended runs of
  the same schedule would work against one another in the same project folder.
