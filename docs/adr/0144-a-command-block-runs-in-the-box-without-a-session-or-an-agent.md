# ADR-0144: A command block runs in the box without a session or an agent

- **Status:** Accepted
- **Date:** 2026-12-31
- **Amends:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — commands share box entry and ending without creating an agent
- **Amends:** [ADR-0141](0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md) — documents also carry scripts, command kinds and log references

## Context

A pipeline needs deterministic checks, builds and publishing beside AI work.
Its document already fixes the image for a run. Reusing the box boundary must
preserve the user, project mounts, network route, virtual keys and process cleanup
that agents receive, without inventing a session whose lists and budgets have
to pretend a script is an agent.
This extends ADR-0141's AI-only document contract with scripts and log references;
schedules remain outside it.

A script is code supplied by the operator. Inputs and earlier block output are
data and must never become part of it or enter a host process's arguments or
environment. An exit status from Docker alone cannot distinguish the script's
own failure from losing its execution.

## Decision

- **Commands share box entry with agents.** `environment.RunCommand` enters the
  box of the run's stored image through `boxEntry`, running the hidden
  `__coagent_command` mode as the same user, with the same mark, virtual keys,
  relay and trust. A command counts as work only in its own box. Replaced-folder
  admission still ends idle agents across every box of the project.
- **A command token opens only egress.** The server registers it and its virtual
  keys with the proxy, never with the agent socket. Revocation follows the
  command's end. Invoking the hidden mode by hand keeps the caller's rights and
  network token; it grants no agent-protocol authority and tells the ledger nothing.
- **Scripts and values travel on standard input.** The script is kept and run
  verbatim; values become only `COAGENT_INPUT_*` and `COAGENT_BLOCK_*` environment
  variables, including errors and status. Reserved server names are refused.
  NUL bytes are removed from values because process environments cannot carry
  them. There is no log environment variable. Bash gets captured shell functions;
  Python and Node get exported variables.
- **The hidden mode emits a random ending mark with the program's status.**
  The server removes it from stdout across arbitrary read boundaries. Without
  that mark, Docker loss and startup errors fail with a reason rather than
  claiming the script returned a particular status.
- **Physical work ends before its block's end can advance the run.** Normal
  exit, cancellation, lost execution and failed start all join marked work.
  StopRun first marks the run stopped so nothing further starts, cancels the exact
  executions that stop returned, stops its sessions, then joins commands within
  the caller's context. RunAgain waits for cancelled commands before its ledger
  transaction, bounded by the caller's context. The registry is process-local;
  the ledger never waits for a program or runs within another store's transaction.
- **A command is never replayed automatically.** Shutdown ends its program and
  leaves an interrupted block running. Boot fails only commands left by an
  earlier server with
  `interrupted by a restart of the server`. Commands started by boot's own
  session settlement are fresh work. An observed natural end keeps its real result.
  A signal or configuration restart announces ending before shutdown; from then on
  no command is handed to its box. One whose box is already being prepared can still
  start before the shutdown reaches it, and is interrupted like any running program.
- **The ledger owns handed-on text.** EndBlock masks and bounds output, errors
  and reason to their last 24 KiB and trims trailing line breaks; log references
  use the same unexported function when read. Complete text is masked before it
  is cut; an already captured tail omits secrets split by its beginning. Live logs
  retain the last 256 KiB of both streams in server arrival order, with a margin
  for cuts through secrets, saved at most every two seconds plus the final save.
  GetBlockOutput masks when serving and applies the app's project scope.

## Consequences

The server starts a second kind of process through the same box boundary. A
command has no session, budget or agent-protocol rights. Its end uses the existing
ledger transaction for judgement and what follows; AI-only pipelines keep their
session lifecycle. Each script can receive thirty blocks at their output and
error bounds plus the bounded inputs without adding logs to its environment.

Accepted limitations:

- A process that clears its environment escapes its mark until the box stops,
  as in ADR-0131. Programs of one project can read each other's environments,
  tokens and files; this is one trust domain.
- There is no command time limit; a script can use `timeout`, or the operator Stop.
- Python and Node cannot use shell functions such as `nvm`. Node must exist in
  the run's image or be installed under the shared home and exported on PATH.
  A missing Node reports `find node in the project's box: executable not found: node`.
- A Python or Node script near 64 KiB with a third of its characters single quotes fails to start with `argument list too long`.
- The Restart dialog currently lists sessions without naming command blocks;
  restarting fails those blocks with the interruption reason.
- A crash between commit and start, or service ending before launch, leaves an unstarted command that boot fails as interrupted; only an operator's RunAgain retries it.
- A cancelled command may take time to disappear while Docker is unavailable;
  the server does not advance its block or start its replacement during that wait.
- A RunAgain arriving between the stop being stored and its programs being
  cancelled does not wait for those programs.
- If Docker does not answer startup cleanup after a crash, the run's block is
  failed as interrupted while its old program may continue until that box is
  entered or stopped again.
- Near-simultaneous writes to separate stdout and stderr pipes have only the
  order in which the server received them, not an independently known program order.
- Literal masking has its existing limits: encoded or unregistered values are
  not recognized, and a cut answer may cease to be valid JSON.
- A registered value written in two parts with a pause can show its first part
  in live output until the rest is written, as with background processes.
- A taken relay port in the random 20000–29999 range fails the block without a retry.
- Root in the box can replace the tools that find a tree by its mark, as for agents.
- Each execution normally retains up to about 288 KiB of log indefinitely; nothing deletes `run_blocks` rows.
- After a registered value is replaced in the secrets file and the server restarts, that old value is no longer masked in stored raw logs.
- A client following live output re-reads up to 256 KiB each time; there is no cursor.

## Alternatives Considered

- **A session that never calls a model.** Lists, stops and budgets would all need
  to recognize a session that is not an AI conversation.
- **Bare Docker exec.** It would introduce another path into the box without the
  established user, network relay and cleanup by mark.
- **Substitute values into scripts.** It turns data into code and lets output of
  an earlier block execute instructions outside the operator's stored program.
- **Trust Docker's exit status as the script's.** It cannot distinguish an
  interpreter's result from a failed relay or lost execution.

