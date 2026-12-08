# ADR-0123: The local API serves a tool call by its id, and clients read tool output masked

- **Status:** Accepted
- **Date:** 2026-12-07
- **Amended by:** [ADR-0126](0126-sent-files.md) — sent-file bytes are served unchanged after a registered-secret check when sent
- **Amends:** [ADR-0117](0117-the-local-api-serves-read-projections-of-a-root-tree.md) — a call's full arguments and result can be read, and a subagent's texts are masked
- **Amends:** [ADR-0122](0122-the-local-api-lists-background-processes-by-their-command-and-serves-their-output.md) — captured output is masked

## Context

A root's output log shows a step's tool calls as tool trail lines: the tool, and its main argument clipped to 80
characters. What else was asked and what came back was readable for subagents only, with results clipped to 400
characters. The operator asked to open every call, to see which calls failed, and to open a subagent from the `task`
call that spawned it.

ADR-0117 left full tool results out of the API because they can be megabytes. What clients could read of tool output was
also masked unevenly: the trail masks registered secrets (the credentials in the daemon's configuration), while a
subagent's tool results and captured process output were served as stored.

## Decision

A tool call is read by the session that made it and its stored call id. `SessionService.GetToolCall` takes a root or a
subagent and returns the arguments, the result and how the call ended. The caller sets `max_bytes` (at most 1 MiB), which
bounds the arguments and the result separately, and the response says how many bytes were left out. There is no listing of
calls. Clients get the ids where calls already appear:

- `OutputRow.tool_calls` gives the calls of a step row as the existing `ToolCall` message;
- `ToolCall.state` says whether a call is `PENDING`, `COMPLETED` or `FAILED`, from its stored result;
- `Subagent.task_call_id` is the parent's `task` call that spawned the subagent, from the subagent link ledger.

Everything is read from stored messages and links. There is no new table, column, index, log or stream.

**Clients read tool output masked.** Registered secrets are replaced, with the function the tool trail uses, in what
`GetToolCall` returns, in every text of `ListSubagentMessages`, in a subagent's `description` and `result_preview`, and in the
output of `GetBackgroundProcessOutput`. A text that is cut is masked first. Captured output is read from its end, so a secret that
the start of the window would split is left out whole. The stored messages and files, and what the model reads, stay as
they are.

Authority follows the root, as for every read in ADR-0117. A call that the named session did not make reads as not found.

## Consequences

- An `app` token scoped to a project can read the complete arguments and the stored result of every tool call in that
  project's root trees. That includes the contents of files the models read and wrote, and what commands printed.
  An orchestrator root in the app's scope also serves its stored `read_session` and `list_sessions` results,
  which can include other roots' conversations outside that scope.
- Only registered secrets are masked. In arguments, complete JSON strings are decoded before masking, so JSON
  escapes do not hide a secret; complete strings are handled even in an incomplete document. Other text is matched
  literally. Masking cannot recover a secret cut in storage or decode JSON escapes embedded inside result text
  or an argument string. Any other credential in a file or in a command's output is served as stored. Text that
  a root's model wrote itself is published in the output log as written, as before.
- `ListSubagentMessages`, `ListSubagents` and `GetBackgroundProcessOutput` return `[REDACTED]` where they returned a
  registered secret before.
- `FAILED` is what the stored result says. A `batch` is one call, so one failed call inside it makes it `FAILED`. A
  foreground `task` whose subagent failed is `COMPLETED`, because its result is stored without the error mark;
  `Subagent.state` tells the rest.
- A step row is published before its calls have run, and a stored result raises no wake hint. A client that follows the
  log reads a step again, with `ListOutput`, when the next row arrives.
- Each page of output rows reads the stored calls of its step rows. Finding a call by its id scans the messages of its
  session, so that cost grows with the conversation.
- Call ids are assumed to be unique within a session, as transcript pairing already assumes. An id that two responses of
  one session carry is not found.

## Alternatives Considered

- **`ListSubagentMessages` for roots too.** It would give a root a second log beside its output log, with the host's own
  messages in it, and its results would still be clipped. A client with one call id would have to page to find it.
- **Full results in `ListSubagentMessages` or in output rows.** Every reader of a page would pay for results that almost
  nobody opens.
- **A call addressed by output row and position.** It exists only for roots, and a position inside a trail changes when
  the way a batch is shown changes.
- **The failure as a new stored flag.** The result row already has one.
- **Raw results and output.** The operator could see a masked argument in the trail and the same secret in the opened call.
- **Masking when results are stored.** The model would then work with masked text, and old rows would stay unmasked.
