# ADR-0151: A group is a block that holds a small pipeline

- **Status:** Accepted
- **Date:** 2027-01-02
- **Amends:** [ADR-0141](0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md), [ADR-0143](0143-the-server-walks-a-run-by-its-own-ledger.md)

## Context

A way back repeats blocks until a condition or a limit ends it. It has no items: a limit counts over the whole run,
so one bad ticket uses up the repairs of all others; a block reads what the block after it wrote for the ticket
before; and the run never says which ticket it is at. The operator wants several blocks carried out as one part of a
pipeline, once or for each entry of a list.

All blocks of a run work in the same project folder. A list can hold dozens of entries, and each can cost money.

## Decision

- **A group is a block whose settings hold blocks and connections, in the same document.** Nesting makes a connection
  across the border impossible by construction. Names stay unique in the whole pipeline, because references,
  environment variables, executions and addresses use the bare name, and all blocks count towards the 30. A group
  cannot hold a group.
- **On the canvas a group is one closed card.** The editor will show its inside on the same canvas, one level down.
- **The list is one reference, read once when the group starts and frozen on the group's execution.** Lines or a
  JSON array, at most 100 items. A longer, cut or unreadable list, or one that is not there, fails the group before
  its first item. An empty list ends it as done: there is nothing to do.
- **Items run one after another.** Each item is a walk of its own by the rules of ADR-0143, over the executions that
  name the group's execution and the item's number. Limits, rounds, joins and data are therefore those of one item.
- **The item's end, the next item's start or the group's end, and what follows the group commit in the transaction
  that ends the last block.** No row says "between items", so a restart finds an ordinary running block and treats it
  as any other. The group's own row is left out of what boot settles.
- **A failed item ends the group as failed. With `go_on` the other items still run, and the group fails then.** A
  stopped item always stops the group.
- **The group hands on a JSON array** with `item`, `state`, `block`, `output` and `errors` for each item that was
  carried out, the output being that of the block that began last, or of the block it failed or stopped at. To fit
  into 24 KiB, outputs and errors are shortened first. Only if the array is still too large without them does an item
  become a shortened string. `cut` marks what has something missing; no element is dropped for its size. Without a
  list the group hands on that block's output.
- **Running a failed or stopped group again keeps its list and finished items if the list could be read.** Its row
  is opened again, its unfinished items begin anew, and what came after it is replaced. Running one block inside it
  again names the item and goes on from there. A group that is done, has no list, or could not read its list begins
  anew with a new row.
- **A list of runs shows of a group's inside only the blocks at work**, because a hundred items of several blocks each
  would be sent for every run on the page.

## Consequences

The pure rules of ADR-0143 serve both levels unchanged. A group's row can run, end and run again, which no other
execution does; `held` and `dead_end` are judged anew at each of its ends, and its duration spans the pause.

An AI block in a group is a root session per item, so a long list fills Sessions for a day, and an agent stays up to
30 idle minutes after its item. A script interrupted by a restart fails its item, as it fails any block. An item from
a block's output is framed as data in a message; one from an input stands as the assignment it is.
A block named `item` is refused only where a group has a list, so that stored pipelines keep validating.

## Alternatives Considered

- **A frame drawn round blocks on the outer canvas.** Every layout and routing rule assumes cards of one size on one
  plane; both would become recursive, and dragging across the border needs rules for connections and references.
- **A block that calls another pipeline.** Right for reuse. It links runs to runs, needs a stop that reaches children
  and a guard against circles, and splits one change over two documents.
- **For each as a setting of a single block.** It cannot lint and repair each item by the pipeline's own rules.
- **A flat document with a parent field on each block.** Connections across the border would be possible and have to be
  refused, and every reader of the two lists would have to filter.
- **Several items at once.** Blocks would edit the same files in the same folder. The rows allow it later.
- **A new row for each continuation of a group.** Finished items would have to move to it, and the page of the first
  attempt would lose them.
