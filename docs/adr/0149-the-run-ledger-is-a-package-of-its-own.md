# ADR-0149: The run ledger is a package of its own, and reads stay with the pipelines

- **Status:** Accepted
- **Date:** 2027-01-01
- **Amends:** [ADR-0143](0143-the-server-walks-a-run-by-its-own-ledger.md)

## Context

ADR-0143 gave runs and their executions to `pipelinestore`, which already held the pipeline documents. Schedules,
command logs, the operator's baseline for Undo and the line to a project's chat followed, and the package reached twice
the size the style guide allows. The rules of a run are protected by what one transaction contains, so a cut may not
split a transaction or let a second package write a run's rows.

## Decision

- **`runstore` is the run ledger.** It alone writes `runs` and `run_blocks`: starts, ends, moves, stop, run again,
  command logs, the line to the project's chat, and a schedule's firing.
- **`pipelinestore` keeps the documents and every read for clients**, those of runs included. It also keeps schedule
  definitions and finds the occurrences that are due.
- **`runstore` imports `pipelinestore`, never the reverse.** `pipelinestore` exports one function for it, `PipelineTx`,
  which reads a pipeline inside the ledger's own transaction.
- **Two packages write `pipeline_schedules`.** A save writes its rows in `pipelinestore`; a firing writes the last fired
  minute, the note and the last run in `runstore`, in the transaction that starts or skips the run.

## Consequences

No transaction, statement or stored row changed. Who may write a run is now a package boundary. A change of the run
tables touches two packages, because `pipelinestore` reads them. `runstore` is still somewhat over the size guide.
Code that needs both holds two stores built with the same rule for settling a block's model.

## Alternatives Considered

- **Only the reads of runs move out.** The package that remained would still have been far over the guide.
- **Documents apart from everything about runs.** The cleanest split by subject, but the run package stays almost as
  large as the whole was after its second stage.
- **`pipelinestore` as the only writer of `pipeline_schedules`.** It needs three more exported functions that act inside
  another package's transaction, and the firing could no longer be read in one file.
