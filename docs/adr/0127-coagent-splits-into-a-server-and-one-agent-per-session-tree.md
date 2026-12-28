# ADR-0127: Coagent splits into a server and one agent per session tree

- **Status:** Accepted
- **Date:** 2026-12-18
- **Amends:** [ADR-0084](0084-rot-metrics-ratchet-with-zero-slack.md) — `paths` counts raised only by hand, and `holds` markers the recorder may raise
- **Amends:** [ADR-0120](0120-coagent-web-provisions-the-browser-client.md) — the server prepares the web-token directory when a tree's agent starts, not the tool stack
- **Amends:** [ADR-0034](0034-vision-via-referenced-tool-result-attachments.md) — the agent reads image bytes when it assembles a model request; drivers no longer open references
- **Amends:** [ADR-0063](0063-explicit-filesystem-boundary.md) — the policy also confines the agent process; an agent's tool resources end with the agent, after 30 idle minutes at the latest
- **Amends:** [ADR-0093](0093-one-turn-grants-and-config-apply-live-in-the-process.md) — the server holds, checks and spends the one-turn grant and writes its receipt
- **Amends:** [ADR-0125](0125-input-files.md) — the agent writes uploaded input files and inspects named ones; the server writes the note from its answer; an operator may name any regular file the tree's policy lets the agent read, and a file it hides is refused as missing
- **Amends:** [ADR-0126](0126-sent-files.md) — the server checks a sent file for registered secrets and reads it through the agent
- **Amends:** [ADR-0065](0065-daemon-owns-lifecycle-composition.md) — the daemon keeps the runner and its loop; the agent opens and runs each run it is sent
- **Amends:** [ADR-0096](0096-a-finished-subagent-retires-its-tool-resources.md) — the agent retires a finished subagent's resources and answers before the outcome is delivered, outside the tree fence; a root's resources also end after 30 idle minutes
- **Amends:** [ADR-0122](0122-the-local-api-lists-background-processes-by-their-command-and-serves-their-output.md) — the server serves process output through the agent
- **Amends:** [ADR-0083](0083-core-recognises-tools-by-declared-traits.md) — the MCP registry tools move from `mcpstore` to `tool/builtin`, so their names move with them
- **Amends:** [ADR-0085](0085-core-names-no-extensible-tool-by-literal.md) — the tools' trail arguments are one table in `tool`, and the server redacts and clips them
- **Amends:** [ADR-0112](0112-mcp-skills-load-like-disk-skills-from-verified-copies.md) — the agent, not the daemon, writes the verified copies of MCP skill files
- **Amends:** [ADR-0097](0097-orchestrator-mode-is-a-human-granted-capability-on-an-ordinary-root.md) — the server, not the session, writes the chat line that names a sent message's sender
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — agents run in a container that the trees of one project share, without the server's environment variables; a folder replaced on the host is seen once the container has restarted; the server no longer creates worktrees
- **Amended by:** [ADR-0132](0132-the-egress-proxy-is-a-boxs-only-way-out.md) — an MCP server gets virtual keys, not the operator's secrets
- **Amended by:** [ADR-0135](0135-the-server-follows-one-link-of-the-operators-own.md) — a global input may link into a project, but no further link is followed

## Context

Today the daemon is one process. The agent loop, the LLM drivers, SQLite, every tool and the Bubblewrap sandbox all
live in it, and sessions work in the operator's folders. The owner wants the same experience on Linux, macOS and a
server, and a boundary that is a real wall rather than a filter laid over a live host. The October attempt
(`feat/execution-runtime`, ADR number 0070 burned) kept the loop and the model in the core and moved only the tools out.
That put a wire call on every file read and every process effect: +9,655 / -4,754 non-test Go lines for a narrower cut.

Measured at `1ca02063`:
- One loop iteration that calls one tool makes 7 store calls, 1 model call and 3–4 events.
- A Bash call makes about 40 ledger polls per second while it waits, and every file tool does at least one filesystem
  operation.
- The rare, coarse traffic is the database and the model. The frequent, fine traffic is files and processes.

## Decision

**Roles.**
- The **server** holds what must survive or stay secret: history and every ledger, provider keys, the web search key,
  rights, settings and the operator API (`coagent.v1`). It has no model and no model-facing tools.
- An **agent** runs the agent loop for one session tree, a root and its subagents. It assembles each model request,
  image bytes included, and runs every tool beside the files.
- A **box** is where an agent runs. It holds one kind of secret, the environment variables of the MCP servers that run
  in it, and everything in the box can read them.
- The **environment** of a tree is its box plus its work directory. The server creates it before the agent starts. It
  outlives its agent: a new agent of the tree uses the same environment, and `/clear` moves the old tree's environment
  to the new root.
- The **wall** is the boundary between the two. Below it the server trusts nothing an agent tells it beyond the
  agent's own tree.
- The agent reaches the server only for the database, the model and web search. The server reaches the agent only for
  what lives next to the files. Boxes never talk to each other. In the first version several trees of one project share its
  process directory on the host, so boxes are apart in the protocol and not yet on disk.

**Owner decisions recorded here** (from the owner's design brief of 2026-12-18):
- History and provider keys never enter a box. There are two exceptions. A key that a human types in chat is
  conversation text. A provider key, or the web search key, that the operator's configuration names for an MCP server is
  delivered with it.
- Keys are used where they live, on the server. An agent asks the server to call the model or to search the web, and the
  server makes the outbound request. MCP servers are the accepted difference: they run in the box with their credentials.
  An agent gets the server's environment variables unchanged; a key that the operator exported to the service himself is his exception.
- The agent is stateless: a new agent loads everything from the server.
- Images and files stay in the box, and history stores their paths. A file read while its box is gone is
  "unavailable".
- An orchestrator is an agent like any other. Its tools are clients of the server, which checks the human-granted
  mode on every call.
- Enforcing a budget against a box that misbehaves is not designed here; the one-shot budget keeps working through
  its calls.
- Environments are the server's responsibility.
- After the first version the server never opens a project file by path. Its own inputs are the exception, named under
  "What the server may open" below.
- A worktree, a temporary project and an existing folder are all "create an environment".
- Agents do not run forever.
- The protocol is ConnectRPC ([ADR-0128](0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md)).
- All of this lands on the branch `boxes` and reaches `main` only at parity.

**First version.**
- The agent is a separate process of the same binary on the same computer, started by the server.
- The server starts it from its own running image, opened as `/proc/self/exe` before launch and bound by descriptor
  read-only at `/dev/coagent`; a plain child executes the descriptor. When the descriptor's image cannot be bound
  by its path, Bubblewrap copies it into the box's memory, costing about the binary's size, because it cannot bind an unlinked file.
  It never looks the binary up by path, so an install in progress cannot hand an agent a different build.
- The agent is selected by the hidden argument `__coagent_agent`, as the process guardian is today. There is no new
  CLI verb.
- A project is still a host path, and the environment is still the operator's machine.
- Before it became a process, the agent was an object inside the daemon, reached over the same protocol through
  Connect's in-process transport. The transport and process boundary changed when it moved out.

**Where each piece lives.** Each piece goes to the package that already owns the responsibility.
- **Server:**
  - catalog, config loading and secrets, configops, controllerapi, install, llm (drivers, client creation, retries),
    localapi, managers, managers/telegram, managerdelivery, managercontrol, managerdiscovery, marketplace, migrate,
    migrations, progressruntime, projectpath, sessionbus, sessionstore, websearch, webui, worktree
  - the daemon's runner registry, admission, tree fence, boot recovery and commands
  - the ledgers and their transactions: subagent links, process ledger, schedules, memory, MCP registry, budget,
    config apply
- **Agent:**
  - session, sessionbuild (stack half), sessionprompt, registry, loader, hooks, lsp, mcp, safefile
  - every model-facing tool: the built-in ones, all of them in tool/builtin, and the MCP servers' tools in mcp
  - the part of a run that needs the files: session assembly, and the open, `Run` and close step of
    `runOnce`. The runner loop stays on the server: `runSession`, the activation under the tree fence and the runner's bookkeeping
    (live state, deferral announcements), `concludeRun`, `settleRunBudget`, the restart after an applied
    config, waiting publication and start-failure reporting. For each run:
    - The server reads the record and decides what it alone knows: pending runnable input, and whether the
      activation is settled. It sends both with `Activate`. In the same hold of the tree fence it takes the snapshot that `OpenSession` returns to the agent.
    - The agent opens the session. It skips the run when there is no pending input, the live session has no pending
      work, and the activation is settled, the same test `runOnce` makes today.
    - Otherwise the agent calls `ReportRunStart`, where the server marks the runner as having run and publishes the
      running state, and then runs.
    - The agent closes the session and calls `ReportRunEnd` with today's `RunResult` facts, or with the open error or
      the skip.
    - The server then settles the run's budget and concludes the run, then signals the restart after an applied
      config, as the deferred call does today. Settling the budget now follows the session's close. Its inputs are the
      run result and the store, and closing changes neither.
- **Shared vocabulary:** api/coagent/agent/v1, api/coagent/v1, llmwire, transcript, sessionevent, progress, coagenthome,
  git, logger, id, humanize, version, procexec, sandboxpolicy, tool (the tool contract, ids and traits), todo,
  `sessionfile`, whose note, names and errors the server uses and whose calls that touch a disk run only on the agent,
  and config's types.
  It also holds the pure transcript helpers the server runs on stored rows (context estimate, trail rendering and its
  argument table, compaction summary text, settling unresolved calls), and `orchestrator`, which keeps its `Host`
  contract and types. The orchestration tools leave it for `tool/builtin`.
  `bashsandbox`, because the server starts an agent's box with it, and `shellenv`, whose snapshot folder it hides, are shared too.
  The agent never loads configuration or secrets: loading them is allowed only in the server's composition root.
- **Seven new packages** (packages split by these decisions and their dividing lines):
  - `internal/agent`: the agent runtime. It attaches, follows the control stream, runs the runs it is sent and holds
    the tree's tool resources (`builtin.Resources`, which keeps its job).
  - `internal/agentclient`: the agent's adapters of the agent protocol. Each implements an interface its consumer
    declares: `session.Store`, `session.Events` and the model interface in `session`, the stores behind the built-in
    tools in `tool/builtin`, and the shared `orchestrator.Host`. Where the owner declares the interface today
    (`llm.Client`, `memory.CuratedStore`, `backgroundprocess.Service`), the consumer declares the part it needs, because
    the agent side does not import the owner.
  - `internal/agentserver`: the server's side of the protocol. It holds the tree token table and the handlers that call
    each owner.
  - `internal/environment`: creates environments (folder, temporary project, worktree) and starts and stops agents.
    It creates and checks project work directories, calls `worktree` for Git, and takes over `projectpath`'s existence
    check. `worktree` takes over the functions that resolve symlinks (`RepoNamespace`,
    `ValidateNoOverlap`, `WorktreePath`, `RepoDisplayName`), leaving `projectpath` only its pure path rules.
    It keeps no record. The caller that asked for a work directory registers it in the session store, and an environment moves at `/clear` because the replacement transaction gives the new root the old root's project and worktree attributes.
    Creating a project by name leaves `managerdiscovery`, which then only reads, for `managercontrol`, which already registers the project of a new session.
  - `internal/sessionwire`: the commit, inbox, state-patch, output and record vocabulary a live session exchanges with
    its store. Today these are 16 DTOs that `internal/session` imports from `sessionstore`. Its commit result carries
    the budget fact the loop reads (`BudgetFired`), not `budget.Record`. The background-process record, with its states,
    intents and end reasons, moves here from `backgroundprocess`, because both sides use it.
    So do a subagent's states and outcomes, the spawn request, the result with its text and the stop answer, from `subagent`.
    So do a schedule, a curated memory, an MCP server's definition, and a root's budget state, limits and receipt, from their ledgers.
    So do the outcome of a configuration edit and a web search result.
    So do the facts a session opens with for one run and the report of that run's end.
    So do the tree's facts and the sources of a run, with the readers of a skill and a subagent directory, which take an `fs.FS` and open nothing themselves.
  - `internal/marketplace`: the marketplace repositories on the server: the clone cache, its refresh and the plugin
    layout. `loader` keeps parsing and precedence on the agent.
  - `internal/websearch`: the clients of the web search providers (Tavily, SearXNG) on the server. The composition root
    gives it an HTTP client with `webfetch`'s block on link-local and metadata addresses. The `websearch` tool, its schema
    and its result text stay in `tool/builtin` and call the server.
- **One new agent package, `internal/processsupervisor`.** Background-process supervision leaves `backgroundprocess`
  for it: per-session admission, launch, guardian, output capture and the readers of captured output,
  deadline/overflow/stop terminalization and the waits Bash and `cancel_process` poll today. These come to about 1,700
  lines. `backgroundprocess` keeps the ledger, its completion delivery, and the settling of rows whose process nobody
  supervises (about 600 lines), and stays the owner of that durable protocol.
- **The model-facing tools of server-held domains move to `internal/tool/builtin`,** beside `memory_save`, the
  existing precedent: subagent, schedule and sleep, MCP registry, budget, config, orchestration. That is about 2,540
  lines. The domain packages keep their ledgers on the server, and `orchestrator` keeps its contract.
- **sessionbuild:** `prepareClientInput` is split. Building the provider's client moves to the server. Resolving the
  agent type and writing the model's prompt section stay with the agent, because they read the project's files and the
  prompt's own rules. The rules that pick a session's model and effort (`RunningModel`, `ResolveReasoningLevel`) are
  pure and become shared vocabulary. The agent sends the model and effort it was granted with each model call, as an input
  the server checks (Rights).
- **llm:** `vision.go`'s reads and root-identity check move to the agent's request assembly.
- **cmd/coagent:** becomes two composition roots in one binary, the daemon and the agent mode.

**What the server may open.** The guarantee is about paths inside a project: a work directory, a worktree or a project's
process directory.
- After the first version, `environment`, `worktree` and `coagenthome` are the only server packages that may open or
  resolve such a path. `environment` builds an agent's box through `sandboxpolicy` and `bashsandbox`: there the server
  looks up, creates and pins the project folder, the worktree, the main repository's `.git` and the process directory
  by name. It never lists them or opens what is inside. `worktree` does part of its work through `internal/git`.
  These helpers are shared vocabulary. The others may hold paths as text.
- One exception: `sandboxpolicy` resolves the symlinks of a sandbox rule's project key when a configuration is
  validated. It resolves a name and opens nothing, and it ends when a project stops being a path.
- One migration that has shipped removes the process directories of the old management projects. It runs once, on the
  first start after such a version, and no other migration may touch a project.
- The server still reads its own inputs wherever they are: the configuration and secrets files, the Google
  service-account key, and the global context, skill, subagent-definition and hook files it sends in `LoadSources`.
  `coagenthome` names and opens the global files, `agentserver` sends their raw bytes, and the agent parses them. Of the global context files the server sends only the first that has any text. Any of these may be a symlink
  to a file outside the coagent home, even inside a project, and the guarantee does not cover them.
- Two checks enforce the guarantee. Static: `make arch` counts the path-based file calls of every package the agent
  does not reach, and the uses of agent-side packages that hold such calls directly or through another agent-side
  package. A count can only go down, unless somebody types a higher one by hand
  ([ADR-0084](0084-rot-metrics-ratchet-with-zero-slack.md)). It does not inspect third-party implementations or count
  `net.Listen`/`net.Dial` on Unix socket paths. Dynamic: an end-to-end test runs the real server under a seccomp system call
  filter that answers "no such file" for everything inside a project, to the server and to its own children, while
  its agent sees it. The server may look up the predetermined folder names above, create directories and pin them
  with `O_PATH`; reading or listing them is refused. Worktree creation permits exactly ten predetermined Git commands,
  each once and in order; empty commands may check a new box any number of times. Outside these exceptions,
  the server must not even try.
  The dynamic check covers shared-package and third-party opens only on the flows it takes.

**Rights.**
- The server learns the session from the token of the calling tree and checks that the calling session belongs to it.
- The server scopes every ledger call from the checked session, not only `Commit`, and takes no owner key from the
  agent:
  - the project of a memory or of a project's MCP server is the session's project in the store;
  - a process id must belong to the calling session; a schedule or a subagent is checked against it as today;
  - `RegisterProcess` takes the session from the envelope and the root from the store, checks that the process id has
    the form of one, and derives the output path from the project, the session and that id;
  - a listing keeps the scope it has today: processes and schedules are the calling session's, subagents its
    descendants, memories its project's, and MCP servers its project's and the global ones. An orchestrator's
    `ListSessions` follows the rules of `orchestrator.Host`;
  - an MCP server is listed with the names of its environment variables, never their values; and a call whose tool only a root has refuses a session id that is a subagent's. The tree is one trust zone, so this does not stop a subagent's agent from naming its root.
  - an answer on the control stream is bound to the agent it was asked of and to its request, so `RecoverProcesses`
    settles only the rows the server named in it.
- `Commit` stops trusting its fields:
  - the session comes from the checked envelope;
  - the root comes from the store;
  - the mode is always the loop's, and lifecycle commits stay server-only;
  - an output may not name another session.
- The model and effort a session runs on are the server's right. The value an agent sends is an input, never the
  authority. Whatever the daemon checks or records today when a model is resolved, the server still checks or records,
  by today's rules and on the model that results from them: the model is configured, the model accepts the effort, an
  explicit choice for a subagent follows the tagged-model rule, an armed cost budget refuses a model without catalog
  pricing, and the choice is recorded for a subagent at its spawn and for a root in its record. So an agent type with a
  pinned model still ignores a choice made in the call, and a recorded model that is no longer configured still falls
  back to the default while the record keeps it. The agent supplies only what comes from files it reads, such as an
  agent type's model override.
  The model and effort pinned for the built-in `browser` type are configuration, so the server applies them itself and ignores what the
  call or the agent names.
  These checks run when a model is chosen, not on every call: when a root is created, at a spawn, and when the operator
  switches the model. When a session opens for a run, the server resolves the recorded model and effort and gives the session
  a client for them; a switch during the run gives it a second one. `Chat` refuses every model and effort the session was not
  given. The first call on a newer model retires the older one, so a turn under way finishes on the model it started with.
  What the session was given ends with the run.
- The one-turn grant is created by the server when a commit accepts a human input whose leading command opens one.
  Which commands open a grant, and which server calls each permits, is a table the server owns over its own calls:
  - `/config` permits `ReadConfig`, `EditConfig` and `ChangeMcpServer`;
  - `/budget` permits `ChangeBudget`.
- The grant lives for the run in which its input was accepted, as today. A read checks it, and the first mutation
  spends it. The run's closing commit, which the agent marks, expires an unspent grant with the unchanged notice, where
  `finishRun` expires it today. A run that ends any other way (stopped, cancelled, failed to open, or its agent lost)
  drops an unspent grant silently, as cancellation and restart do today. The agent adds the activation instruction to
  the accepted row in the same commit, as today, when the input's leading command is one its tools declare. The
  instruction is prompt text and carries no authority: the server opens the grant from the stored input by its own
  table, its calls check the grant, and it does not check the instruction. The tools' declarations and the server's
  table are one fact in one binary, and a test in the stage that moves the rights pins that they agree. Every commit result names the command whose grant is open; the loop keeps it only when one of its tools declares that command, so it holds back later input and allows a gated tool only as the sole call, and a gated tool can refuse early. An undeclared grant ends silently with the run. None of this is authority.
- Receipts and rejections are written by the server. A gated change posts its receipt under
  `input:<input id>:activation:applied`, naming the input that opened its grant, right after the change and before the call is answered.
  One grant permits one change, so the key is unique; the agent neither chooses nor writes it. The budget's mutation and receipt share a transaction.
  An accept carries only facts: a rejection's reason, the answer to a command when the stored input does not hold one,
  and a skill name only for accepted human `/skill` input at a root. `Commit` refuses an output whose key is not one of
  the loop's own rows or a status the loop never sets, in either state patch; its key constructors and their check share one definition in `sessionwire`.
  Call results permit any resolution; handled is limited to `/help`, `/status`, `/schedules` and `/compact`, including
  scheduled commands, and rejected is limited to human slash commands. Every other input, including a scheduled
  `/config` or `/budget`, must be accepted. The server also writes every host-authored chat row whose text the
  server already holds in the stored input: the scheduled announcement, the line that names a sent message's sender, and
  the signal notice an orchestrator receives. The server takes the sender from the provenance stored with the input, and
  it ignores a `source` attribute on an agent's output. The line in the model's input that names the sender stays with
  the agent, because it is prompt text.
- The agent still decides what only the files can tell: `/help`, the skill a command names, the agent type a subagent
  uses. The skill receipt text is rendered by the server from the skill name.
- Limits inside a tree are checked by the agent, because a tree is one trust zone, as one sandbox is today.
  Curated memory also checks its 200-byte text limit and 50-entry project limit in the server's ledger before saving,
  using the same refusal texts as the tool. Runner admission, including the total, per-parent and nesting limits, stays with the server.
- **Masking.** The server is the one place that masks registered secrets. The agent is given no value for
  recognizing one; it holds the MCP servers' environment variables only to start them. The server masks:
  - the content of every output row of a commit, whether the agent sent it or the server worded it, except the model's own text (the reply and final phases, which are not masked today either). This covers direct messages, tool-trail lines, sent-file notes, session error notices, sender lines, announcements, signal notices, rejections and command answers.
  - the message of every live event it receives;
  - client-visible input text and sender names unless the input is the human's own, repaired to valid UTF-8 without clipping;
  - the error notice of a run's end report and the error texts `Chat` and `WebSearch` return.
  A reply output carries the model's text alone. The server renders the trail from the calls of the assistant message in the same commit, masks and clips it, then joins the two. The exemption is for the model's text, not for the phase.
  What the server already masks when it serves it (tool calls, process output) stays as it is and is not masked twice.
  The git-state probe error reaches only the model's input and is not a masking site, like any tool output the
  model reads. The agent never clips or truncates text the server masks: the tool-trail width and the direct-output
  budget are applied by the server after masking, so a secret cut at a clip boundary cannot leak its prefix. The
  trail's other rewrites (whitespace collapsed, backticks replaced) move to the server with the clip. A new key the
  human types in chat still passes through the agent as conversation text.
- **Logs.** An agent process writes its log lines to stderr. The server reads them and writes them through its own
  logger, which masks registered values and prefixes their project source.
- **`send_file`** streams the file's bytes to the server with `CheckSentFile` before it keeps a copy and commits the row. The server refuses a
  file that contains a registered secret, at call time and with today's reason, and keeps nothing. The guarantee stays
  pinned by `TestSendFile_RefusesARegisteredSecret` in `internal/tool/builtin`, with a refusing checker, and by
  `TestHarnessScenario_SendFileRefusesARegisteredSecret` through the real protocol. A server test of the check includes a secret split between two parts.

**Lifetime.** An agent follows today's tool resource lease, not the runner, except at a budget park.
- **Started** at the first runner start of any session in the tree, the single `start` path that today's eleven
  activation sites share. It is also started when the operator reads something that needs the tree's files.
  Such a read follows the replacement chain without a depth bound and asks the newest root's agent, because that tree
  holds the environment. A failed walk is unavailable. An agent started only for a read stays until the tree or the
  server ends, or the idle rule ends it.
- **Busy** while a runner of the tree is active, a background process is not terminal, a sleep is pending, an
  operator read is in flight or the tree awaits recovery.
- **Stopped:**
  - at a stop that also ends the tree's processes: stop, kill, `/clear`'s old tree;
  - on daemon shutdown;
  - before a run, when a folder or file mounted in its box was replaced on the host: a box keeps its mounts for life, and the next agent gets the new ones;
  - otherwise 30 minutes after it stopped being busy, or 1 minute after its last read when it has run nothing: the 30 minutes keep MCP clients, the browser page and shell snapshots warm, and an agent that only read or recovered has none.
  A budget park is not such a stop. It retires the tree's tool resources, as today, but leaves the agent running,
  because the agent supervises the background processes that a park keeps. They keep it busy, and it then stops by the
  idle rule.
  For a finished subagent, the server asks the agent to retire that session's resources and waits for its answer
  before it delivers the outcome, the order [ADR-0096](0096-a-finished-subagent-retires-its-tool-resources.md) keeps
  today. It does not hold the tree fence while it waits.
  A config change still restarts the daemon, which ends every agent.
- **Stop:** the server asks for stop on the control stream and waits until the agent reports the end of every named
  run. It waits up to 30 seconds and then kills the agent process, ending its box too when sandboxed. The store already refuses a late commit from a stopping session.
  A new agent of the same environment, also the replacement root's after `/clear`, starts only when the old one has left; a subagent that survives a kill keeps the old one, and then the new one does not wait.
  The operations that end work in a tree (stop, kill, `/clear`, a subagent's stop, a budget park) take a lock of their own for that tree before the tree fence and keep it while they wait. The tree fence is never held across a wait for the agent.
- **Dies with the server.** A sandboxed agent dies with the server through Bubblewrap's `--die-with-parent`. An
  unsandboxed agent exits when its control stream closes, and its process guardians end their processes as they do today
  when the daemon dies. "Restart means everything died" still holds once the old process groups are confirmed gone, and
  boot recovery keeps its order and transactions. For a tree that left running process rows, the server first starts its
  agent and sends `RecoverProcesses`, then settles the rows with the previews it answers. A row is settled only once its
  old process group is confirmed gone; a missing preview does not hold it back. If the agent cannot confirm that, the
  tree's rows stay as they are, its sessions are not woken, the error is logged, and the other trees recover. The next
  start of that tree's agent asks again before it runs anything.
  The server asks in the background: the input that started the attempt stays pending, and runs or is reported once the answer is there.
  Stopping or killing the tree ends that state: both
  settle its rows in the ledger alone.
- **Agent loss:** an agent that dies while the server lives (a crash, or a kill after the stop deadline) is settled by
  boot recovery scoped to its tree. Its processes are marked interrupted, its unresolved calls are settled, and pending
  input wakes a new agent. The same rule holds: nothing in the tree runs before its old process groups are confirmed
  gone. A loss in the middle of a turn shows nothing in the chat. After three losses in a row without a finished run the server stops resuming the tree and posts one error; the next message tries again. An end that was asked for does not count, nor does a kill after the stop deadline. A tree with nothing to do gets no replacement; running processes count as something to do.
  An agent that closes in order settles its processes as interrupted with the shutdown cause, which still delivers advertised completions.

**The sandbox in the first version.**
- With `sandbox.enabled: true`, the agent process runs under Bubblewrap with an outer policy: the tree's effective
  policy, plus write access to the project's process directory, an empty in-memory folder in place of the **shellenv** cache, which trees would otherwise share, the agent socket, and the running image, bound at `/dev/coagent`.
- Inside it, Bash, LSP, stdio MCP, shell capture and sandboxed writes keep today's per-launch Bubblewrap with today's
  policy, nested. Their policy gains one mandatory mask, the agent socket, beside `~/.coagent/web/`. File tools keep
  `safefile` under the same compiled policy.
- With `sandbox.enabled: false`, the agent is a plain unprivileged child and nothing else changes.
- The project's process directory (process output, input files, sent files, MCP attachments) belongs to the box. The
  agent writes it, children read it, and the server reaches it only through the agent.
- In the first version the box is the host, so `~/.coagent/secrets` is as readable from a sandbox as it is today. That
  is a property of the first environment, not of the protocol. Hiding the coagent home is the Docker box's, where it is
  structural.
- An operator's `deny: ~/.coagent` applies to both boxes; with it neither keys nor history can be read from a box.
- What a box is handed is decided by the operator's configuration, and by a change made under their `/config` grant. One
  key may serve a provider or web search and an MCP server, so a key named there is delivered, not refused.

## Consequences

- Each iteration crosses the wall a few times, not once per file effect. Bash, file tools, LSP and MCP stay local to
  the agent.
- The protocol never carries history the agent does not own. It carries a provider key, or the web search key, only as
  conversation text typed by a human, or when the operator's configuration names it for an MCP server. A dead agent is
  replaced by one that reloads history, and only live state is lost: processes, MCP clients, the browser page and shell
  snapshots.
- An idle tree loses its MCP processes and browser page after 30 minutes; an agent that only read or recovered leaves after one idle minute.
- Operator reads of process output, sent files, uploads, the branch and the skill list start an agent when none runs;
  `/help` sent as a session's input is answered by a run, while Telegram's own `/help` and `/start` read the skill
  list. The server needs no agent types.
  In the first version the box is the host, so beyond a refusal of the file itself such a read fails in two ways: finally, when the agent cannot start, and as unavailable, when the agent ends first or misses the read's deadline.
  A skill read that gets no answer, or cannot resolve the session's newest replacement, fails as unavailable. Any other failed one warns and returns an empty list for a valid root; built-in commands remain available.
- Stop and kill have deadlines; killing the agent forcibly ends a program that ignores cancellation.
- The server needs nested user namespaces for a sandboxed agent's children. Both this host and CI allow them. Ubuntu 25.04 and newer refuse them until one AppArmor profile is disabled; there a daemon with the sandbox on refuses to start and says so.
- Under a Docker box, three things must be redone:
  - environment creation gets a second implementation;
  - the executable is bind-mounted into the container instead of passed by descriptor;
  - skill files the activation bundle names by host path must be copied into the box.
  Nothing else in this decision is undone.
- `tool/builtin` grows by about 2,540 lines of moved tools, and six packages lose their tool files.

## Alternatives Considered

- **The October cut ("core and hands", ADR number 0070 burned).** It puts a wire call on every tool effect, and the
  owner rejected its edges.
- **The whole daemon inside one VM.** History and keys would sit in the untrusted machine.
- **A Seatbelt or container backend beside Bubblewrap behind the runner seam.** Two security contracts again, the
  reason for [ADR-0062](0062-linux-only-supported-runtime.md) and for deleting shields in ADR-0063.
- **Firecracker or our own VMM.** No macOS, no shared folders, privileged networking.
- **Server-executed tools behind one `ExecuteServerTool` call** (11 calls in all, about 850 lines). It puts
  model-facing tools on the server and contradicts the server having none.
- **Orchestration over `coagent.v1` with a tree credential.** It would change the operator API, which stays unchanged,
  and make its token table mutable.
- **An agent per session rather than per tree.** Subagents would lose their parent's uncommitted edits and the shared
  sandbox.
- **Per-domain tool packages instead of `tool/builtin`.** Six new packages for about 2,540 lines of tools, against
  the existing home of built-in tools and its memory precedent.
- **Leaving the session DTOs in `sessionstore`.** The agent would import the SQL owner.
- **Moving them into `transcript`.** Commits and inbox rows are not conversation rows.
- **Starting the agent by path (`os.Executable`).** It can resolve to a binary an install has just replaced.
- **Marketplace repositories in `managerdiscovery` or `agentserver`.** The first serves listings and owns no sources;
  the second serves the protocol and owns no cache.
- **Reading the global files in `marketplace` or `agentserver`.** They have no plugin, clone or refresh, and `marketplace` would come to own hook settings. `agentserver` serves the protocol and opens no file by path.
- **The search clients on the agent, with the key in the box.** It saves one call, but everything in the box could then
  read the key.
