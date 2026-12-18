# ADR-0122: The local API lists background processes by their command and serves their output

- **Status:** Accepted
- **Date:** 2026-12-07
- **Amended by:** [ADR-0123](0123-the-local-api-serves-a-tool-call-by-its-id-and-clients-read-tool-output-masked.md)
- **Amends:** [ADR-0073](0073-chat-shows-where-each-message-comes-from-and-every-model-step.md) — the process list names the starting command as the tool trail does
- **Amends:** [ADR-0117](0117-the-local-api-serves-read-projections-of-a-root-tree.md) — two more reads of a root tree, one of them captured output
- **Amended by:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — the server serves process output through the agent

## Context

A session's long commands run as background Bash processes. The daemon keeps a ledger row and one captured output file
for each, and prunes neither. A client could see only the running ones, through `GetSessionStatus`: id, state, times
and size. The operator asked to see the running and the ended ones and to open what each printed.

Two recorded decisions stood in the way. ADR-0073 let the tool trail show a Bash command, redacted and clipped, and kept
every other process surface without command text. ADR-0117 repeated that for `GetSessionStatus` and left full tool
results out of the API because they can be megabytes. But one root can start more than a hundred background processes,
and a list of `bgp_…` ids cannot be used to find one of them.

## Decision

`coagent.v1` gets two reads on `SessionService`. They are projections of the existing ledger and files, with no new log,
cursor or stream.

- `ListBackgroundProcesses` pages backwards through the background Bash processes that a root or a subagent, and its own
  subagents at all depths, started. Running and ended ones are in one list; the state says which is which. It uses the
  paging the API already has: `limit`, `before_id`, oldest first within a page, `has_more`.
- `GetBackgroundProcessOutput` returns the last `max_bytes` (at most 1 MiB) of one process's captured output as raw bytes,
  how many bytes precede them, and the process as the list shows it. The row is read before the file, so a row that says
  the process ended means the output is complete.

Both carry the **tool call that started the process**, as the existing `ToolCall` message: the call id, the tool and the
command. The text comes from the code that renders the tool trail, with the same redaction and clipping. It is looked up
through the ledger's tool call id in the stored conversation and is not stored again. When the call id names more than
one trail line, as for the calls of one `batch`, the field stays unset.

The old rule still holds for `GetSessionStatus`, Telegram's `/status`, completion previews and session events: no command
text there. The list differs because its reader picks one entry to open, and already reads the same text in the root's
step rows or in `ListSubagentMessages`.

Authority follows the root, as for every read in ADR-0117. The caller must be allowed to read the root of the named
session, and a process that this session's list does not contain reads as not found.

## Consequences

- An `app` token scoped to a project can read up to 1 MiB per read of what that project's background commands printed,
  raw, including anything a command printed that is not a registered secret. Registered secrets are not masked there
  either: the output is served as captured, like a subagent's tool results.
- This is the first read that serves a root's own command output. Foreground results are still not served.
- The command is rendered when it is read. A secret registered after the step was written is masked in the list and
  not in the old step row. A secret removed from the configuration since is the reverse.
- Finding the starting call scans the assistant messages of the sessions that own the listed processes. That cost grows
  with the conversation, not with the number of processes.
- A partial index covers the list. The ledger also holds every foreground Bash call, so without it each list would scan
  the whole history of the installation.
- Output files are still never pruned. When the operator deletes one by hand, the process stays listed and its output read
  is refused with the reason.

## Alternatives Considered

- **Ended processes in `GetSessionStatus`.** It is one unpaged capture of what `/status` renders, for roots only. History
  does not fit in it without a limit and a cursor of its own.
- **A list without the command.** It keeps the old rule whole and makes the list useless for a root with many processes.
- **The command in a ledger column.** The read would be cheaper and exact inside a `batch`. It would also store command
  text a second time for every Bash call ever made, and know nothing about the processes that already ran.
- **Lines of text instead of bytes.** A process can print anything. A byte limit over lines returns nothing for one long
  line, which is what progress output is.
- **A stream of new output.** Clients already re-read running work every few seconds. A stream needs its own resume
  position, and nothing needs the latency.
- **Process output for operator tokens only.** It would be the first read an app is refused inside its own project scope,
  and so a second read policy. ADR-0117 rejected that.
