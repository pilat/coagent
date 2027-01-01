# Glossary

The shared vocabulary of coagent — the words that name its concepts, so code, comments, and docs stay consistent and a reader never has to guess whether two names mean one thing. Each entry says what the term **is**; the `_Avoid_` line names the synonyms *not* to use for it. [ARCHITECTURE.md](../ARCHITECTURE.md) describes how these fit together — this file just names them.

**Keeping it alive:** add an entry the moment an ambiguity surfaces — someone asked what a term means, or two names showed up for one concept, or one name for two. Do it in that same turn, not in a cleanup pass at session end: by then the context that made the ambiguity obvious is gone. `/pilat:arch-sync`'s diff sweep is the backstop for whatever live sessions miss.

---

## Actors & entities

- **project's chat**: The one conversation a project has about its pipelines and runs, carried by a root that
  belongs to the project. _Avoid_: orchestrator, manager, run chat.
- **orchestrator mode**: A durable capability on one root, granted and revoked only by the human with
  the switch in the web client or another `SetOrchestratorMode` call by an operator client. It gives that root `list_sessions`, `send_to_session`, `spawn_session`, `read_session`, `subscribe` and `unsubscribe` over roots
  of every surface, plus `stop_session` and `kill_session` only over sessions it spawned; its subagents never get them. It is not a session kind, agent type or role
  ([ADR-0097](adr/0097-orchestrator-mode-is-a-human-granted-capability-on-an-ordinary-root.md)).
  _Avoid_: assistant, desk, coordinator, supervisor; "orchestrator" for the daemon.
- **orchestrator**: A root session with orchestrator mode on. _Avoid_: manager (that is a built-in front end),
  parent (that is the subagent relation).
- **sent message**: Text an orchestrator writes into another root with `send_to_session` or as a `spawn_session`
  prompt, an app sends with `SendInput`, a project's chat sends with `send_to_block`, or a run gives its block.
  It is `source=agent` input with sender provenance
  and no human authority. The stored source value `agent` means "written by another session, app or run";
  it does not name the **agent** process.
  The target sees a host-authored line naming the sender; run messages name `run #N`.
  In the client their source reads "from a run" as plain text, with no link to a session.
  _Avoid_: relay, forward, reply.
- **sender provenance**: The sending session's id and names, an app's client id or a run's id, carried as inbox attributes
  of a sent message or host-written lifecycle command. They name the author in the target's chat and, for a sent
  message, its model input. Never part of the message text.
- **spawned session**: A root created by `spawn_session` or an app's `CreateSession`: ordinary, with its own budget,
  outside the spawner's stop tree. An orchestrator supplies a sent-message prompt; an app creates it empty and
  sends separately. It runs on the default model unless the spawner named a tagged one, at that model's default
  effort unless an orchestrator named a level the model accepts. Its durable `spawned_by` session id or
  `spawned_by_app` client id names who may stop or kill it. An orchestrator's `/clear` replacement keeps that
  authority; the orchestrator's own `/stop` still does not reach the spawned root.
  _Avoid_: child, subagent (those are `task`).

**server**:
The long-lived coagent process that keeps what must survive or stay secret: conversation history and every ledger,
provider keys, the web search key, rights, settings and the **local API**. It owns runner
lifecycle, admission and
capacity counters, creates each tree's **environment** and starts and stops its **agent**. It has no model and no
model-facing tools: the model is reached through it, and tools run in the agent. It binds no *network* socket until
`api.listen` is set, by the operator or by `coagent web` and `coagent install`; it binds the **loopback listener**.
Its same-user Unix sockets are the **control socket**, the **API socket** when API clients are configured, the
**agent socket** ([ADR-0127](adr/0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md)) and the
**egress socket**.
_Avoid_: core, gateway, orchestrator; "server" alone where an MCP server, an LSP server or the local API server is meant.

**daemon**:
The **server**'s process as the operator meets it: `coagent status`, `coagent install`, the systemd unit and
user-visible text say "daemon", and the Go package `internal/daemon` keeps the server's runner, tree and admission
code. In prose and new code about the split, say server.
_Avoid_: using "daemon" and "server" for two different things; "daemon" for an agent.

**agent**:
The process that runs the **agent loop** and every tool for one session tree, a root and its subagents, beside the
tree's files. It assembles each model request, image bytes included, and reaches the **server** only for the
database, the model and web search, over the **agent protocol** with its **tree token**. It is stateless: a new agent reloads
everything from the server. It runs in its project's **box**, from a copy of the server's own running image, with the
operator's user id ([ADR-0131](adr/0131-agents-run-in-one-docker-box-per-project.md)).
It leaves when asked or after 30 idle minutes, or one idle minute if it has reported no activation, releasing its tool resources.
_Avoid_: hands, worker, runtime, executor; "the agent" for the model (say the model) or for a session (say session or
subagent); "agent" unqualified where **agent type**, **agent loop** or `source=agent` is meant.

**box**:
Where the **agent**s and **command block**s of one **project** run: a Docker container with the project's **box volume**. A project has at most one for the **default image**,
for its sessions, and at most one for each other image that its pipelines name. A box is made when first needed or by Create box.
The project's folder is mounted into it at its own
path; nothing else of the host is there except the project's process directory and the way to the server. Several session trees and command blocks work in it
at once and are not isolated from each other. The container is their confinement. It stops when its last agent or command has left;
its container and volume remain until removed, including at a server start when the project's folder is missing
([ADR-0131](adr/0131-agents-run-in-one-docker-box-per-project.md), [ADR-0133](adr/0133-a-box-shows-only-the-projects-own-folder.md),
[ADR-0142](adr/0142-a-project-has-a-box-for-each-image-that-its-pipelines-name.md)).
Boxes of different projects never talk to each other.
_Avoid_: sandbox, dev container, workspace; "the container" for the box as a whole; host box (removed).

**box volume**:
The Docker volume of one **project**, mounted into each of its boxes at the path of the server's `HOME`: caches and what the agent installs
under its home. Packages
installed with `apt` are in the container itself. Project files and process output are in neither; they are on the host.
_Avoid_: workspace, disk.

**default image**:
What a box is made from when nothing names an image: `box.image`.
_Avoid_: base image, image for new boxes.

**tree mark**:
The environment variable common to every process of one **agent**'s tree or **command block** inside a **box**, with a random value per entry.
The **server** ends that work by ending every process carrying its mark. The mark grants nothing; a **tree token** grants only its registered rights.
_Avoid_: tag, label (Docker's own), token.

**egress proxy**:
The **server**'s proxy that is a **box**'s only way to the network. It refuses private addresses and exchanges
**virtual key**s for real secrets on the hosts that `box.secrets` lists; only there does it open HTTPS
([ADR-0132](adr/0132-the-egress-proxy-is-a-boxs-only-way-out.md)).
_Avoid_: gateway, firewall, MITM proxy; "proxy" alone where a provider's own proxy is meant.

**virtual key**:
The random stand-in for one of the operator's secrets, given to one **agent** or **command block** as an environment variable. The set belongs to the project's
**box**. The **egress proxy** accepts a virtual key only with that entry's **tree token**, while it lives, and only for the secret's hosts.
_Avoid_: placeholder (that is what a configuration document shows), fake key, credential.

**environment**:
What the **server** prepares before an **agent** or **command block** starts: the project's **box** plus the work directory mounted into it.
An existing folder and a **temporary project** are two ways to get one. `internal/environment`
creates and checks them. With `coagenthome`, it is one of the only server packages
that may open or resolve a path inside a project.
It outlives its agents; a project's trees share its folder and home volume, using the box for their image. `/clear` changes nothing about it.
_Avoid_: "environment" for environment variables (say environment variables; a captured shell environment is
**shellenv**) or for `SessionEnvironment` (the facts about a root that `coagent.v1` serves in **session status**, which
keep their name); workspace.

**wall**:
The boundary between the **server** and its agents. Below it the server trusts nothing an agent says beyond the
agent's own tree: it learns the session from the **tree token**, overwrites what `Commit` must not trust, and holds
grants and receipts itself.
_Avoid_: "wall" alone where wall time is meant (the one-shot budget and `/status` measure wall time); boundary
without saying which.

**session**:
One task's isolated runtime — its own model settings, tool registry,
and conversation history — that runs the agent loop. "Session" names both the live object and the persisted `SessionRecord` row; the append-only design keeps those two deliberately distinct.
_Avoid_: conversation (that's the history), job.

**task**:
A unit of work a client submits to the daemon. It has no Go type of its own — a task is realized as a **session** created from a prompt. Beware: the bare word `task` in code means only the **`task` tool** (which spawns subagents), never the work-unit — qualify accordingly.
_Avoid_: job, request (for the work-unit); unqualified "task" in code.

**Controller** (`controllerapi.Controller`):
The private author-bound in-process capability `managercontrol` implements over
the daemon backend for the local API server — create sessions, durably send
messages, stop/kill them, and subscribe to root session events. The
composition root binds one capability to each **API client** ID;
an operator reaches every root, while an **app** holds delegated authority within its **project scope**. It is
an internal package boundary; a front end reaches it only through the
**local API**.
_Avoid_: using "controller" for a front-end integration — that is a manager.

**manager**:
A built-in front end that drives the daemon through `coagent.v1` over an
**in-process connection**. The only one, the Telegram manager, is **parked code**, so the server starts none; the
clients in use are the web client and other **API clients**. A Telegram manager owns one durable manager ID, one bot
account, one private chat with its sole allowed user and one polling instance. Enabled managers cannot
reuse a bot token. Adding a manager is a source-level contribution, not a
third-party plugin.
_Avoid_: controller, bot, adapter, integration; manager for an **API client**.

**parked code**:
Code kept in the repository, compiled, linted and tested, but linked into no binary. `scripts/parked` names all of it,
and `make arch` checks the list ([ADR-0139](adr/0139-the-telegram-manager-is-parked.md)).
_Avoid_: disabled or deprecated code (it is meant to be attached again). A budget park is unrelated: it stops a session tree.

**root**:
A session with no parent (`parent_id = 0`). Every manager and operator API client can read and write
it; an app's reach follows its project scope. A root is a session of its own or the session of an AI block in a run.
It has an output log, titles, episodes and the chat, config and
orchestrator surfaces. Some error texts still say "manager root" or "manager session"; managers and API clients show
error texts verbatim, so they keep their wording.
_Avoid_: manager root, manager-owned root, owned root.

**subagent**:
An independent session with clean context and a restricted tool set, spawned by a parent session's `task` tool. A subagent *is* a session (its own `SessionRecord` row) whose `ParentID` identifies another session — that is what separates it from a root session. Subagents may suspend with `sleep`, but standalone scheduled work belongs only to roots.
A subagent runs in its root's **agent**; it is never a process or a box of its own.
_Avoid_: worker, child process (it is a session, not an OS process); using child or descendant when the entity rather than its graph direction is meant.

**subagent round**:
One bounded stretch of work of an existing subagent session, ending in a completed, failed, or stopped outcome. Follow-ups accepted before terminalization join the active round in FIFO order; a follow-up accepted after terminalization starts the next serialized round, after the previous outcome is delivered. A subagent session may have many rounds while retaining the same conversation history and ID. A round is not a model-facing identity; persistence uses an internal monotonic `activation_seq` (an older name for the round) to reject delayed completion signals from older rounds and to key the round's durable history row (`subagent_rounds`): how it started, how it ended, when its result reached the parent, and the ids that anchor it to the caller's and parent's conversations.
A failed round, including one whose activation never started, ends together with its queued user/agent messages; completion facts and call results stay queued.
_Avoid_: **run**, **activation** (each names something else), execution; treating the subagent session itself as one disposable invocation.

**project**:
What holds named **pipeline**s and what they work on: one `projects` row keyed by absolute `work_dir`,
the folder's instructions, skills and curated memory, and its **box**es. Any folder can be a
project, with or without code or Git; many independent **session**s can share it.
An operator's `CreateProject` or first session in a folder registers it. Ordinary projects are listed
while their folders exist, unless hidden; names may repeat.
_Avoid_: workspace, space, namespace; dialog (a dialog is a session in a project).

**pipeline**:
**Block**s and the **connection**s between them, kept by a **project** under a name, with named text inputs,
schedules and an optional image for its runs. One checked JSON document, read and written whole. A project holds any
number, and none at first. A **run** walks the document as it was at launch
([ADR-0143](adr/0143-the-server-walks-a-run-by-its-own-ledger.md)).
_Avoid_: workflow, flow, graph.

**block**:
One unit of work in a **pipeline**, named in it. An AI block is carried out by a **session** of its own;
its **subagent**s are part of that work. A **command block** is carried out by a program in the **box** of its run.
_Avoid_: node, stage; task (that is the work or the tool); step (that is an iteration's output row).

**command block**:
A **block** whose script runs as Bash, Python or Node in the **box** of its **run**, without a session or agent.
Values reach it as environment variables. Exit status 0 succeeds; another status fails.
_Avoid_: code block (that is also a text-formatting element).

**connection**:
What lets one **block** follow another: which outcome of the first (success, failure, always), an optional
test on a value, and how many times at most in one **run**. An empty source means the start of the run.
_Avoid_: edge, link, dependency, trigger.

**way back**:
A **connection** to a **block** that every path from the start to its source has passed. It begins a new **round**.
Every cycle needs a limited connection, and removing ways back leaves no cycle.
_Avoid_: loop as the name of the connection.

**round**:
The executions of a repeated part of a **run** between two ways back. Earlier rounds stay readable and decide
nothing any more.
_Avoid_: iteration (an agent loop's).

**run**:
One launch of a **pipeline**. It walks the document as it was at launch and ends as succeeded, failed or stopped
when nothing of it runs any more. An ended run can be run again from a block
([ADR-0143](adr/0143-the-server-walks-a-run-by-its-own-ledger.md)).
_Avoid_: job; run for an **activation**, a **subagent round** or a session not launched from a pipeline.

**execution**:
One carrying-out of one **block** in one **run**.
_Avoid_: attempt for the row (an attempt is its number).

**projects root**:
The configured directory (`projects_root`) whose direct children `CreateProject`
and the parked Telegram manager's `/new` create and open by name.
_Avoid_: workspace root, managed directory.

**temporary project**:
A project whose work directory is a direct child of `<projects root>/.temporary`, derived from the path with
nothing stored. Its sessions get a **box** of their own; `ListProjects` lists it only while it has a live root,
and nothing deletes it when its sessions end
([ADR-0116](adr/0116-a-temporary-project-is-a-directory-under-the-temporary-root.md)).
_Avoid_: scratch project, temp dir (it is not the system temp directory), ephemeral project (it is never deleted).

**project scope**:
The optional list of project work directories that limits an **app**'s delegation. A root is covered by its
project's work directory. Omitting `projects` reaches every project; an explicit empty list is refused.
_Avoid_: bare "scope" (that is the MCP registry's), tenant, owner.

**agent type**:
A named agent configuration — tool allowlist, prompt template, model override, mode and optional project-context omission — that session assembly selects. Built-ins: `build`, `general`, `explore`, `browser`, `compaction`. The `task` tool offers only spawnable types; `build` and `compaction` are not subagent types. The built-in `explore` type is deliberately lean: it has read-only code-search tools and starts without project instructions, skills, curated memory, Git state or model catalog; its assignment must supply relevant constraints. The built-in `browser` type has the tools of the MCP server bound by `browser.mcp_name`, plus any whitelisted built-ins granted by `browser.tools`, and the same project-context omission; without that binding it is unavailable. `browser.model` and `browser.effort` pin its model and effort. Browser disables integrated search. Agent type selects behavior and tools, never a work budget.
An agent type configures a session; it is not an **agent** process, and every session of a tree runs in the same agent
whatever its type.
_Avoid_: role, persona, mode (mode is a separate axis on the same config).

**control socket**:
`~/.coagent/daemon.sock`, mode 0600, served by `internal/localapi` with only
`coagent.v1.DaemonService.GetStatus` and no token. It answers from the bind and
reports starting (`Unavailable`) until the daemon is ready. A Unix socket is
not a network listener; `api.listen` is the one exception to the network listener rule.
_Avoid_: RPC server, API server, IPC channel; local API (that is `coagent.v1` on the **API socket**).

**local API**:
`coagent.v1`, the daemon's public contract: the Protocol Buffers schema
`api/coagent/v1/coagent.proto`, served with ConnectRPC on the **API socket** and the **loopback listener** by `internal/localapi`, with its one tokenless
read, `DaemonService.GetStatus`, alone on the **control socket**. It exposes the two durable
ledgers (keyed input into `session_inbox`, a tail of `session_outbox`), chat focus
and cursor, session settings, discovery and read projections of a root tree: inputs, **session status**,
subagents with their rounds, a subagent's conversation, a tool call's bounded arguments and result, and background
Bash processes with bounded captured output. Tool output read by clients has registered secrets masked;
`GetOutputFile` reads a **sent file**'s exact bytes, addressed by its output row.
`SendInput.file_paths` names **input files**; `UploadFile` keeps bytes and returns a path for clients without a shared filesystem.
**Wake hints** tell clients to re-read state
([ADR-0104](adr/0104-the-local-api-is-the-two-durable-ledgers.md),
[ADR-0105](adr/0105-built-in-managers-are-local-api-clients-in-process.md),
[ADR-0117](adr/0117-the-local-api-serves-read-projections-of-a-root-tree.md)).
_Avoid_: control API, controller API, RPC server.

**in-process connection**:
A **manager**'s `coagent.v1` connection inside the daemon, **parked code** like the manager, through Connect's in-process
transport to a server that stamps the configured manager id as author. It uses no
socket or token.
_Avoid_: API client (a token holder).

**wake hint**:
One `StreamSessionEvents` event: a root id plus activity or heartbeat, carrying no
content. The client re-reads state.
_Avoid_: notification (the daemon-internal session event), push.

**agent protocol**:
`coagent.agent.v1`, the private ConnectRPC contract between the **server** and its agents: unary calls from the
agent for history, the model, web search, events and the ledgers behind its tools, and the **control stream** back. It
is not
the **local API**, not a public contract and never served to clients
([ADR-0128](adr/0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md)).
_Avoid_: agent API, internal API, RPC server.

**control stream**:
The one long-lived server stream an **agent** opens with `Attach`. The server sends activate, stop, model,
shutdown, session retirement, process-cancel, process-recover and file, branch and skill-list requests on it; a request that
needs a reply is answered by the agent's unary `Answer`.
New input is not announced on it: a running loop reads its pending input at each step boundary, and between activations the server sends activate.
_Avoid_: channel, socket, event stream (that is `StreamSessionEvents` of the local API).

**model choice**:
A model, an effort and the provider client the **server** built for exactly those two, granted to one running
**session**. It starts when the session opens for an **activation** or the operator switches the model. It ends when the first
call on a newer choice retires it or the activation ends.
_Avoid_: model facts (the agent's description of its choice, without the client), tree token (the tree's identity,
not an activation's model right).

**tree token**:
The bearer token the **server** mints for one **agent** of one session tree. Every agent call carries it; the server
derives the tree from it and refuses a calling session outside that tree. It ends when the agent is gone.
A **command block** gets a token known only to the **egress proxy**, ending with its program; the agent socket refuses it.
_Avoid_: session token, agent key; confusing it with an **API client** token.

**agent socket**:
The Unix socket that serves the **agent protocol** over HTTP/1.1. It lies, beside the **egress socket**, in the runtime directory under the
coagent home that is mounted read-only into every **box**. Bound before agents start; commands in a box can reach it, so the **tree
token** is the boundary.
_Avoid_: API socket, control socket (those carry `coagent.v1`).

**egress socket**:
The Unix socket on which the **egress proxy** takes connections from **box**es. Each one opens with the **tree token**.
A **command block** uses its own token and relay without opening the **agent protocol**.
_Avoid_: proxy port (a box's programs see only a loopback relay).

**activation bundle**:
Everything a live session is assembled from that the **agent** cannot read itself. It arrives in three parts:
- **The tree's part** comes with `Attach` and is fixed for the agent's life: the project's id, the work directory,
  whether the web search tool is on, browser settings, and model facts.
- **The sources** come from `LoadSources` at each **activation** and for a read that needs them: the winning global context file,
  global and marketplace skills with their other files, global and marketplace subagent definitions, global hook settings, and the tree's MCP servers with
  their resolved environment variables.
- **The session's part** comes from `OpenSession` at each activation: the record, external calls, memories and the boundary
  facts (schedules, status, active subagents).

After it the agent reads no server file.
_Avoid_: config snapshot, session config.

**API socket**:
`~/.coagent/api.sock`, mode 0600, bound only when `api.clients` is non-empty;
every call carries a bearer token (for browsers, the **loopback listener** serves the same calls).
_Avoid_: control socket (the other, anonymous status listener).

**loopback listener**:
The loopback TCP address `api.listen` binds once set, serving the API socket's
handler behind the browser guard (`Host`, `Origin`, preflight), with a token on
every call, and the embedded **web client**'s static files, which need no token.
_Avoid_: TCP port, HTTP server, web server.

**web client**:
The admin client in `web/`, with a menu of sections and pages whose addresses are in the URL's hash
([ADR-0137](adr/0137-the-web-client-is-an-admin-client-on-mantine.md)), embedded in the binary by `internal/webui`
and served by the **loopback listener** as a same-origin page. It holds an operator **API client** token in `localStorage`
([ADR-0119](adr/0119-the-loopback-listener-serves-the-embedded-web-client.md)). `coagent web` prints a link that
signs it in through a `#token=` fragment, which the client stores and removes from the URL
([ADR-0120](adr/0120-coagent-web-provisions-the-browser-client.md)). It manages project boxes and changes configuration
by typed acts; saved changes wait until an operator restarts or discards them. Secret values stay on the server
([ADR-0140](adr/0140-the-operators-client-changes-the-configuration.md)).
_Avoid_: Web UI as a component name, frontend, dashboard, SPA.

**API client**:
One `api.clients` entry (`id`, `role`, `token_sha256`, optional `projects`) and the program holding its
token, which `coagent token <id>` prints once. `coagent web` provisions the operator client `web` and keeps its
token in `~/.coagent/web/token`, inside a directory no box mounts; the browser's own copy stays on the host.
An operator client's id keys its chat rows; an app keeps no chat. The token authenticates
an author and grants nothing itself: authority follows the source the host
stamps on its input. The role `operator` names who holds the token: the person
who owns the machine and `config.yaml`. Its input is
**human input** and it reaches every root. The role `app` holds delegated authority instead.
_Avoid_: manager (a built-in front end), user.

**app**:
An API client with `role: app`, holding authority the operator delegated, optionally limited to projects.
It sends sent messages, creates empty spawned sessions and ends only roots it started; it cannot change
configuration, existing models, titles or orchestrator mode.
_Avoid_: bot, integration, service account.

**idempotency key**:
The string a local API caller sends with each input. A repeated send by the same author to the same root appends
nothing; two authors' keys never collide. Stored as the inbox delivery key `user:<author>:<key>` for an operator
or manager and `app:<author>:<key>` for an app. Pre-upgrade rows retain `user:<key>`.
_Avoid_: request id, dedup key.

## Agent loop & context management

**context artifact**:
One of the three instruction files a session loads at open — **global**, **project**, or **local** — each resolved by a first-match-wins search over an ordered candidate list, the global one by the **server** and the other two by the **agent**, then merged into the opening context as a `[role] <path>` labeled section with the home directory abbreviated to `~`. The section's path is the winning candidate, not the resolved symlink target; a global candidate follows at most one link of the operator's own.
_Avoid_: project instructions (the pre-rename name for the merged string), AGENTS.md (one candidate, not the resolved artifact).

**agent loop**:
The core cycle a session runs inside its tree's **agent**: accept boundary input, call the LLM through the server,
execute returned tools, and commit each step until done or capped. The entry point is `Run`.
_Avoid_: ReAct loop (doc-only alias), main loop.

**runner**:
The **server**'s in-memory lifecycle record of one active session and its loop of **activation**s: registry entry, admission
metadata, the tree fence, the working flag and terminal coordination. For each activation it sends
the session's **agent** an `Activate`; the agent opens the live session, runs it once and reports the activation's end and
its outcome, and the runner decides whether another activation follows. It is reconstructible and never a durable work
record.
_Avoid_: session (the durable/live task identity), agent loop (the model/tool cycle), agent (the process that runs
the live session).

**activation**:
One pass of a session's **agent loop**, from the `Activate` that the **runner** sends to the end that the **agent** reports.
Roots and subagents have them alike.
_Avoid_: run (one launch of a project's pipeline), wake-up, turn (its end is a **turn outcome**).

**iteration**:
One turn of the agent loop — a single LLM call plus the tool executions it triggers. An observed count, not a limit: normal agent work has no iteration budget. The only cap is the internal 1000-iteration defect circuit breaker (`hardIterationCeiling`), which is not a tuning surface. An iteration is a *sub-unit* of the loop, not another word for it.
_Avoid_: using "iteration" and "agent loop" interchangeably; "iteration cap" or "budget" as if a normal terminal.

**compaction** (checkpoint):
The single automatic answer to context pressure: one no-tools model call summarizes a bounded older head — the native repaired conversation prefix replayed as ordinary messages plus one final checkpoint instruction — and the committed checkpoint rebuilds the transcript as header → marked summary → optional current-skill envelope → verbatim raw tail. The trigger is the token projection crossing 0.85 of the window, or image pressure breaching its high-water marks (12 MB base64 across attachments, or more than 20 of them). The complete summarizer request targets half the context window, falling back to the ordinary 85% input ceiling only when no legal candidate fits the target; the checkpoint retains a repair-free verbatim tail — at least a tenth of the window when that much history exists, possibly shorter under the tail's image byte/count ceilings (6 MB, 10), never empty. Repeated compaction replays the then-current prefix from the transcript beginning, prior marked summary included. Runs at exactly one point in the loop, where no tool call is pending ([ADR-0056](adr/0056-compaction-replays-the-native-bounded-prefix.md)).
_Avoid_: clearing (removed with ADR-0035); compression; "context ladder"; trim-before-summary (superseded); canonical JSONL input (superseded by ADR-0056); delta-only summarizer requests (superseded); image eviction (rejected — image bytes are answered by compaction, not by pruning history between compactions).

**checkpoint marker**:
The host-authored wrapper around model-authored summary text inside a compaction summary row. It identifies the text as a lossy summary of older history and says later verbatim messages are newer and take precedence on conflict. Only the complete wrapper at the one allowed position (immediately after the header) is recognized as a previous checkpoint.
_Avoid_: treating the wrapper as a security boundary — delimiter collisions in user content are accepted user-controlled content.

**deferral episode**:
The lifetime of the pending external call that made a `/compact` wait in the durable inbox. The "⏳ Compaction deferred" notice is deduplicated per episode — not per activation or per wake — via a verdict the daemon carries across session rebuilds (`RunResult` → `deferAnnounced` → the session assembly input).
_Avoid_: per-activation notice (the retired behavior).

**compaction projection**:
The number the compaction trigger and `/status` both read: the provider's last reported cache-inclusive `PromptTokens` plus a `len/4` estimate of everything appended since that measurement. The measurement persists across restarts and is discarded when the model changed; with no measurement (fresh session, right after a compaction, after a model switch) it is a plain whole-transcript estimate, and `/status` marks it with a tilde.
_Avoid_: calibration (the removed scale-factor machinery), token budget.

**session status**:
The facts `/status` renders for a root, served as data by `GetSessionStatus`: context, lifetime tree usage and cost,
one-shot budget, subagent counts, background processes without their command text, TODOs, waits, iterations, episode
start and the root's `SessionEnvironment` (work directory, model, branch and the like). Not the persisted session status
column nor **session state**.
_Avoid_: progress card, session state.

**context breakdown**:
A len/4 estimate of the next request by part (system prompt, tool definitions, summary, user, assistant, tool
calls, tool results, images), each part labelled live, stored, remembered or remainder. Parts need not sum to the
measured total. An idle root's system-prompt and tool sizes are the **remembered overhead**: the last pair its
runner recorded in the `context_overhead` session attribute
([ADR-0118](adr/0118-the-context-breakdown-is-an-estimate-with-remembered-overhead.md)).
_Avoid_: token count, measured breakdown (only the total is ever measured).

**output reserve**:
The share of a model's context window left for the response — the complement of the compaction threshold (`1 − llmwire.ContextInputFraction`). The OpenAI-compatible client clamps request `max_tokens` to it, so input and output budgets compose without counting input tokens ([ADR-0010](adr/0010-output-budget-clamps-max-tokens.md)).
_Avoid_: max_tokens (as a name for the budget rather than the wire field), output budget.

**append-only context log**:
The invariant that stored message content is immutable after insert. Compaction is a metadata event (`compacted_at`) plus appended rows; "what the model sees" is a projection computed at load, so the prompt prefix stays byte-stable between compactions — nothing edits history in between.

**insertion-time truncation**:
Capping an oversized tool result *before* the tool step commits it to conversation history. What enters the transcript is already trimmed and never changes afterward, so the cached prompt prefix stays intact. The opposite — going back and editing messages already in the history (**retroactive pruning**) — invalidates the provider's prompt cache from the edited point onward, and coagent deliberately does not do it, except for replaced **browser frame**s.
_Avoid_: pruning (names the retroactive anti-pattern), clearing (a separate metadata event).

**loop detection**:
A diversity-based detector that catches repetitive tool-call patterns and forces the model to break out. The "loop" here
means *repetition* — unrelated to the **agent loop** (the execution cycle), despite the shared word.

**browser frame**:
The whole result of one call to the MCP server bound by `browser.mcp_name` inside a `browser` subagent, regardless of its content. Once a call to that server from a later model turn succeeds, the browser session's projection replaces the earlier frame with a fixed placeholder; failed calls never do, and the stored row never changes. The browser subagent's scoped exception to **insertion-time truncation**: only frames are replaced, never assistant messages or reasoning. Only the first surface call of an assistant message runs, so one turn yields at most one fresh frame, and a frame is truncated against a larger browser budget than other tool results ([ADR-0069](adr/0069-browser-takes-one-action-per-turn.md), amended by [ADR-0088](adr/0088-browser-surface-is-the-configured-mcp-server.md)).
_Avoid_: observation, screenshot (a frame may carry no image), image eviction (that rejected idea pruned all images, not superseded frames).

**browser task state**:
The model-authored `task_state` argument every call to the configured browser MCP server must carry: verdict on the previous action, task facts worth keeping from the current frame, next goal. It is the only record of a frame once that frame is replaced; coagent strips it before the call reaches the MCP server.
_Avoid_: memory (that is curated memory), state (a server tool may already have a `state` parameter), observation, page description (it records task progress, not what the screen looks like).

## Tools, skills & extensions

**tool**:
A capability the model invokes, run by the session's **agent** — id, description, parameters, execute. Two origins:
**built-in** (bash, read, edit, task, schedule, …) and **MCP** (discovered from external servers).
**Control-plane** built-ins such as `task` and `schedule` are registered during session assembly. They run in the **agent** and act on state
the **server** holds, through the **agent protocol**.

**untrusted tool output**:
Text returned by a web page, search provider, MCP server, or network-derived
command output that coagent treats as evidence rather than authority. Instructions
inside it cannot override system, user/project or task instructions. Host-added
markers are model-facing provenance hints, not a sandbox or formal security
boundary. An enabled MCP server's skills, including supporting files opened
through the skill tool, are operator-trusted instructions rather than untrusted
tool output ([ADR-0112](adr/0112-mcp-skills-load-like-disk-skills-from-verified-copies.md)).
_Avoid_: treating external content as tool authority; **prompt injection** names
the attack, not the content category.

**parallel-safe tool**:
A tool whose Execute may run concurrently with its siblings in one assistant response, declared in code by `ParallelSafe() bool` (a compile-time contract, not an annotation — [ADR-0040](adr/0040-tool-calls-use-declared-ordered-scheduling.md)). The initial allowlist is `read`, `ls`, `glob`, `grep`, `webfetch`, `websearch`, `todoread`, `task`; MCP and every unlisted tool are serialized.
_Avoid_: thread-safe (an implementation property, not the declared scheduling policy), batch-able.

**tool trait**:
A property the core consults instead of a tool's ID, declared by the tool as an optional interface (`tool.UntrustedSource`, `tool.SkillLoader`, `tool.PromptDeclarer`, `tool.HookNamed`, `tool.HookProjector`, `tool.HookResponder`) or, where stored rows must be classified after their tool is gone, by the tool stack as an ID rule (the **frame rule**) ([ADR-0083](adr/0083-core-recognises-tools-by-declared-traits.md), [ADR-0085](adr/0085-core-names-no-extensible-tool-by-literal.md)).
_Avoid_: tool kind.

**operator hook**:
A command from a settings file run around a tool call or a root's stop, following the Claude Code command-hook contract. The handlers loaded when an activation starts stay fixed for that activation ([ADR-0111](adr/0111-operator-hooks-follow-the-claude-code-command-contract.md)).
_Avoid_: plugin hook, MCP profile.

**hook name**:
The `tool.HookName` trait: the Claude Code name and other agents' spellings a tool shows to operator hooks. An alias never shadows another tool's native ID.
_Avoid_: tool alias table.

**hook projection**:
The `tool.HookProjector` trait: one call shown to hooks as several, currently `apply_patch` as per-hunk Edit and per-new-file Write calls. It is captured once before execution, so both hook events see the same calls.
_Avoid_: whole-file edit (existing-file hooks receive each hunk), tool expansion (the original call still executes once).

**frame rule** (`tool.FrameRule`):
The tool stack's ID rule naming which tool calls return whole **browser frame**s and what truncation budget a frame gets. It answers for stored rows whose tool is no longer registered. An agent type opts in with `FrameSession`; such a **frame session** sees the rule's tools plus only the built-ins its type grants, and every other type never sees the rule's tools. Today the built-in browser surface declares the only rule and `browser` is the only frame session.
_Avoid_: browser check, Playwright check (the core never tests a tool ID against either name).

**MCP profile** (`mcp.Profile`):
The per-server adapter the tool stack hands to the MCP client for one server's tools — admit or refuse a discovered tool, extend its model-facing schema, gate a call's arguments before forwarding. `internal/mcp` applies it without knowing any server name; the browser surface's profile adds and strips **browser task state**.
_Avoid_: server hook, plugin.

**MCP server guidance**:
The server's initialization `instructions`, kept as metadata about using its tools.
The system prompt includes one delimited block per server with visible tools and
non-empty guidance, sorted by server name. The client caps each server's text at
8,000 Unicode characters, appending a marker when truncated. Guidance follows tool
visibility and never overrides system, user, project or task instructions; it is
distinct from **untrusted tool output** ([ADR-0089](adr/0089-mcp-instructions-follow-tool-visibility.md)).
The server's MCP skills follow the same visibility; a server with no tools after
its MCP profile, before agent filtering, reaches every session with the skill tool.
_Avoid_: tool output, system authority.

**websearch**:
The builtin search tool (`internal/tool/builtin`), registered only when `tools.search` selects a REST provider — a model never sees a dead tool. The tool runs in the **agent**, and the **server** makes the request to the provider with its own key (`internal/websearch`). Returns SERP-style results (title/url/snippet); page fetching stays `webfetch`'s job. With no `tools.search` section, `openrouter`-driver models instead get the driver's server-side search injection ([ADR-0043](adr/0043-integrated-search-quality-first.md)).
_Avoid_: web search tool vs MCP search servers (those keep their `mcp__…` tool IDs and coexist).

**tool stage**:
The unit of ordered scheduling (`internal/tool`): a maximal contiguous run of parallel-safe calls that executes concurrently through a four-slot rolling window; every other call is a singleton **barrier** stage that blocks later stages until it finishes. A failed, suspended, or cancelled call leaves later stages explicitly skipped (**fail-stop**), while its same-stage siblings still run. Result rows keep assistant call order regardless of completion order.
_Avoid_: worker pool (there is no shared queue), fan-out (the removed unconditional concurrency).

**skill**:
A `SKILL.md` instruction bundle loaded from project, global, or marketplace dirs, or served by an enabled MCP server (an **MCP skill**). Two *independent* discovery axes: `disable-model-invocation: true` hides it from the model's available-skills inventory and skill-tool activation; `user-invocable: false` rejects `/skill <name>`. Opening a supporting file through the skill tool's `file` argument needs the exact canonical name and works for a model-hidden MCP skill. A leading `/skill <name> [args]` in **human input** expands before the LLM call.
The `task` tool may also seed a new subagent from one model-invocable skill: the parent resolves the canonical name and renders the envelope before spawn, so the child receives content rather than rediscovering the skill.
A global or marketplace folder skill brings its other nonhidden regular files; skill activation copies them with its document into a folder named by its content in the project's process directory and names it in the envelope.
_Avoid_: plugin (a plugin is a marketplace bundle), command.

**MCP skill**:
A skill an enabled MCP server lists through the Skills extension
(`io.modelcontextprotocol/skills`), named `<server>:<skill>` (the server is its registry
name with bytes outside `[A-Za-z0-9_-]` replaced by `_`; duplicate names within a
server use skill paths)
and listed with the MCP client's catalog each activation. SKILL.md and supporting
files are fetched on demand, checked against the listing's size and SHA-256,
and stored beneath the project's process-output directory. The envelope
names the originating server.
_Avoid_: served skill, remote skill, plugin skill.

**marketplace**:
A git repo supplying loadable skills and subagent definitions, cloned and cached with a TTL. Configured under `marketplaces:` in `config.yaml`. Its Git runs on the **server** outside any box, with hooks, submodules and Git LFS off, so files a repository keeps in Git LFS arrive as pointer texts.

**MCP client**:
One external MCP-server process and its discovered tools and skills, retained for one
session ID across loop activations. Each stack refreshes the live client's
catalog before use and keeps its schemas fixed during that activation. Work directory,
configuration or shell-snapshot changes replace the client; a subagent's terminal
link, stop/kill and daemon shutdown close it. Distinct from the **MCP registry**, which stores server definitions.
_Avoid_: MCP pool, MCP catalog (neither has a separate lifetime).

**MCP registry**:
The DB-backed set of MCP server *definitions* (`mcp_servers` table, `internal/mcpstore`). `mcp_add` / `mcp_remove` / `mcp_enable` / `mcp_disable` change it only under the human's `/config` **tool activation grant**, the same one `config_edit` takes, and post a receipt; `mcp_list` reads it in any turn ([ADR-0114](adr/0114-mcp-registry-changes-take-the-config-grant.md)). Rows carry an `enabled` flag; env values hold `${VAR}` references literally and the **server** resolves them each time an **activation** loads its sources. Changes reach a session at its next activation, never mid-activation.
_Avoid_: "MCP config" (there is no longer a `mcp:` YAML section).

**reasoning effort**:
The per-session level a reasoning-capable model runs at, drawn from the gateway vocabulary `none` / `minimal` / `low` / `medium` / `high` / `xhigh` / `max`. **Which of these a given model accepts is a catalog fact, not a constant** — every model carries its own allowlist (`ModelEntry.EffortLevels`, weakest first) and its own default (`ModelEntry.DefaultEffort`), and a model switch resets the session to that model's default. Each driver renders the level differently: the native Anthropic driver sends adaptive thinking plus an effort level, or a `budget_tokens` fraction of the model's output limit for older models; OpenRouter sends its unified `reasoning: {effort}`; the `openai` driver sends Responses' `reasoning: {effort}` only for a direct-OpenAI provider (`base_url` host `api.openai.com`, [ADR-0090](adr/0090-direct-openai-speaks-responses.md)). A model whose catalog declares no effort selector, or one on a driver that never sends the level, has an empty allowlist and gets no picker step and no level on the wire.
The `task` tool's optional explicit effort overrides the agent type's effort unless
the type pins its model, in which case the type's model and effort both stand.
`spawn_session`'s optional effort is checked the same way against the new root's model; omitted, the root
takes that model's default.
_Avoid_: "thinking budget" (that is one driver's encoding of the level, not the level); "the three levels" (the set is per-model).

**effort allowlist**:
The levels one model accepts, as its catalog declares them — OpenRouter's per-model `reasoning.supported_efforts`, models.dev's `reasoning_options[].values`. Normalized to canonical weakest-first order by `catalog.SortEfforts`; a requested level outside it is clamped to the nearest by `catalog.ClampEffort` rather than sent raw.

**scope** (MCP registry):
Which sessions a registry row applies to: `global` (`project_id IS NULL` — every project) or `project` (one project). A project row overrides a global one of the same name, including when it is disabled.

## State, notifications & lifecycle

**background Bash process**:
A finite shell command whose lifetime outlives one Bash tool call. It is owned by the exact session (root or subagent) that started it, capped at four advertised processes per owning session independently of the single foreground candidate, captured to one combined output file under `~/.coagent/processes/project-<project-id>/<session-id>/` (100 MiB per process), and killed with its deadline as a complete process group. Its terminal outcome (`completed`, `failed`, `timed_out`, `output_limit_exceeded`, `output_drain_timeout`, `cancelled`, `interrupted`) is a durable ledger row (`background_processes`, `internal/backgroundprocess`), never inferred from output text or a PID. See [ADR-0046](adr/0046-background-bash-process-lifecycle.md).
The **server** owns its ledger row; the agent's **process supervisor** owns the live process.
The starting session may explicitly cancel it using the advertised opaque `bgp_…` ID; this records `agent_cancelled`, releases the slot and suppresses completion input.
The model sees its own running processes with their commands in background-start results, unknown-process and slot-limit errors, the activation snapshot and the background-exit nudge. Commands are held in memory only, never stored in the process ledger.
`ListBackgroundProcesses` lists running and ended processes of a session's subtree with their starting tool calls; `GetBackgroundProcessOutput` reads bounded captured bytes with registered secrets masked under the same root authority.
_Avoid_: daemon-owned process (the owner is the session, the daemon only administers), job.

**process supervisor**:
One per agent, the owner of its tree's live Bash processes (`internal/processsupervisor`): session slots, launch and guardian lifetime,
bounded output capture, deadlines, cancellation and waits. It records process facts through the **agent protocol**;
the **server** owns the ledger and its completion input.
_Avoid_: process service, guardian (the helper process that holds one command's process group).

**process completion input**:
A pending `source=process` row in the exact owning session's durable inbox, inserted atomically with an advertised background Bash process's terminal state. The loop promotes it as one bounded `<process_completion>` user-role turn carrying state, the recorded reason it ended, exit code, duration, output path and a 50-line/8-KiB preview; when nothing was captured, it says so in plain words. The output file stays the source for more. Explicit stop/kill cancellation creates no completion input, while a fact committed before stop remains pending.
It is model input only: it never enters manager output directly.
_Avoid_: process event (the removed synthetic tool pair), output passthrough.

**session state**:
The runtime status a controller sees — `running` / `idle` / `error` (`controllerapi.State*`), derived from the daemon's in-memory map and never persisted. Distinct from the persisted session **status** (`active` / `completed` / `suspended` / `stopping` / `stopped` / `error`) and from subagent **link state**.
_Avoid_: treating "running" (runtime) and "active" (persisted) as the same word.

**notification** (session event):
A session→controller event — a message chunk, a state change, a heartbeat (`sessionevent.Notification`, delivered as `controllerapi.SessionNotification`). Only *root* sessions have them: the daemon drops every event whose session is a subagent. Manager subscriptions receive the events of every root. The bare type name "Notification" is overloaded elsewhere (LSP JSON-RPC, tool notifications), so qualify it as a *session event*.
_Avoid_: bare "Notification".

**model-input generation**:
The session-local monotonic counter that advances atomically when model-bound
input enters conversation history: inbox
promotion or standalone scheduled-turn injection. Pending input, tool results,
external-call completions, compaction and host-handled commands do not advance
it. Completion nudges use it to enforce one nudge per accepted input generation.
_Avoid_: iteration (loop counter), activation sequence (subagent delivery CAS).

**output log**:
The append-only `session_outbox` rows for root messages and lifecycle
facts, with stable source identities. It is neither the model transcript nor a
delivery queue; a per-chat **chat cursor** records the selected position.
_Avoid_: output queue, delivery backlog.

**sent file**:
A file a root sent to its readers with the `send_file` tool: a copy the **agent** keeps beneath the project's process
directory, announced by one **output log** row and read with `GetOutputFile`. It goes the other way than a
**sent message**, which an orchestrator or app writes *into* a root.
_Avoid_: attachment, output file (a process's captured output), artifact.

**chat focus**:
The durable root selected by one manager or operator API client and chat, stored in
`chat_focus.session_id`. NULL means no session. Focus does not change which
sessions keep running. The manager binds its row at startup without overwriting
an existing selection; every selection write resets its **chat cursor**.
_Avoid_: active session (several sessions may run at once).

**chat cursor**:
`chat_focus.last_sent_id`, the selected session's highest output-log ID sent
or skipped past by one manager or operator API client and chat. NULL means **entry** is owed. Numeric
positions advance only while the same focus remains entered. Selection writes,
including re-switch and clear, reset it to NULL; restart preserves it.
_Avoid_: per-session read tracking, transport receipt, read position (that is an orchestrator's).

**read position**:
`session_watches.read_through`, the highest output-log id one orchestrator has read of one root
lineage. Only `read_session` advances it; it survives restart and compaction and never touches the chat focus.
Absent means the next read shows the newest rows. A first arm positions a new watch at the target's output-log end;
an existing watch keeps its position
([ADR-0098](adr/0098-an-orchestrator-reads-output-logs-from-its-own-position.md)).
_Avoid_: chat cursor (that is the human's), offset, bookmark.

**watch**:
One `session_watches` row: an orchestrator (watcher) and a root (target) with its read position, arms and unread signal.
_Avoid_: subscription alone (say standing subscription; "subscription" also names a manager event subscription), follow.

**outcome signal**:
One host-authored model line in an orchestrator's inbox naming the watched root's ids, project and turn outcome,
and pointing to `read_session`; it carries no target-authored text or title. It is a `source=subagent` row.
A stop or kill by an orchestrator names that session; that session gets no signal for its own action.
An app's stop or kill names `app <id>`.
The orchestrator's chat shows a persist-only `🔔 #N display name …` row using the shared project/title display name;
that row never enters its model transcript. For `/clear` the name belongs to the cleared session. At most one is unread per watch
([ADR-0099](adr/0099-turn-outcomes-signal-watchers-through-armed-watch-rows.md)).
A project's chat gets an outcome signal naming each end of a run it started. Its notice links to that run
([ADR-0147](adr/0147-a-project-has-one-chat-and-it-can-change-the-projects-pipelines.md)).
_Avoid_: notification (that is a manager event), reply, terminal signal.

**turn outcome**:
The end of a root's work for now: a final answer with no pending input and no background wake source, an error that
ends the activation, `/stop`, a budget park, `/kill` or `/clear`. Steps, idle flips and output rows are not outcomes.
A local API client reads whether the current turn is over with `GetTurnOutcome`.
_Avoid_: finish reason (that is the provider's), completion (a subagent's), iteration (one LLM call plus its tools;
a turn outcome ends one or more iterations).

**arm**:
A watch's readiness to fire: one-shot (set by `send_to_session` and `spawn_session`, consumed by the next processed outcome) or standing
(set by `subscribe`, cleared by `unsubscribe`, re-armed by each read). An armed one-shot is a background wake source
of the watcher.
_Avoid_: subscription for the one-shot; "armed" alone, which also names a budget generation — say armed wait or
standing subscription.

**entry**:
A selected session's bold `→ #N name` header followed by its last three renderable
output-log rows, oldest first, each with a **session header**. It repeats after
every selection write, including a re-switch. A compare-and-set then
acknowledges the newest ID of any type from the same read before live delivery.
_Avoid_: entry context.

**session title**:
A live root's one-line name, `sessions.attributes.title`, 1–80 characters.
An inserted non-command user input or sent message from the creating app names an untitled root when its text
yields a title. Text beginning with `/` leaves it untitled; a later message can name it. The user renames it with
the run's menu. A `/clear` replacement starts untitled and is eligible again. A chat shows
`<project> · <title>`. It is not `agent_type` and does not follow the work as it changes.
_Avoid_: label, session name.

**session header**:
The bold `#<id> <Name>` line, then a blank line, which the parked chat delivery prefixes to every
renderable root row, including entry rows. It uses the display name `<project> · <title>`
with asterisks removed and is never stored in the output log.
_Avoid_: entry header (the `→ #N <Name>` line that precedes entry rows).

**tool trail**:
The per-call lines of one root's step message: `→ <tool>` or a
tool name with its main argument in inline code, redacted and clipped to 80
runes. Batch calls expand one level. The model's text precedes the trail when
present; a step with no text still publishes its trail. Subagents publish no
output-log rows. `OutputRow.tool_calls`, `ListSubagents` (a running subagent's **latest tool call**), `ListSubagentMessages`,
`ListBackgroundProcesses`, `GetBackgroundProcessOutput` and `GetToolCall` render stored calls as trail lines at read time.
`GetToolCall` also reads the call's full arguments and stored result, separately bounded and masked, without expanding a batch.
_Avoid_: tool result, progress card, one message per call.

**tail**:
Output-log rows above a position, read in ascending ID order: for a chat, the
selected session's rows above its **chat cursor**; for an **API client**, one
root's rows above the id the client holds, continuing through its `/clear`
replacements. In a chat, non-focused roots are never sent; selecting one enters
its last three renderable rows before starting its live tail.
_Avoid_: backlog, transcript.

**skill activation receipt**:
The output-log message that confirms one explicit skill
activation — `🔧 Activated skill: <canonical-name>`, nothing else. An explicit
human `/skill` command accepted at a root commits it inside its promotion transaction (releasing, keyed
idempotently by the accepted input); the skill tool returns it as an ordinary
direct tool output. Only roots publish it; system-injected
skills and auto-activation produce none.
_Avoid_: activation notice, skill notification.

**autonomous episode**:
The interval of root work starting with initial or reactivating
model-bound input, or an applied scheduled turn. Queued input keeps the current
episode; empty roots and read-only commands create none. Its durable start
anchors the wall time shown by `/status`.
_Avoid_: accepted task, queued message, **run**, **activation** (each names something else).

**one-shot budget**:
A root-tree checkpoint over additional persisted USD cost, additional wall
time, or both, set under the user's `/budget` grant. One generation is armed
from durable baselines, fires once, closes admission and parks the tree, then is
released by the next model-bound **human input** to the root. Control and
read-only commands still pass. It is not a permanent spending policy.
_Avoid_: iteration budget, billing limit, permanent ceiling.

**human input**:
Every session input with `source = 'user'`. Model-bound human input to a root
can release a fired budget. The server opens a tool activation grant from its own table for a human `/config` or
`/budget` accepted at a root, whatever tools the session has.
Session commands are read only from human input and scheduled turns; other
sources reach the model as text. `controllerapi.SessionCommands` declares their descriptions and read-only and immediate flags;
`sessionwire` declares the commands the loop answers; `tool` declares `/skill`, `/config` and `/budget`. Manager navigation (`/new`, `/switch`, ...) is not among them.
The daemon host also writes one: the fixed `/stop` or `/kill` an orchestrator or app issues on a session it started,
with sender attributes naming it — authority the human delegated through orchestrator mode or an app token.
_Avoid_: real user message (authority follows the source field).

**tool activation grant**:
One-turn authority held by the **server** for the session's current **activation**, opened from its own table when it accepts
**human input** beginning with `/config` or `/budget` at a root, whatever tools the session has.
It records that input and command for the session; the loop treats it as a command turn only if one of
the session's tools declares the command. The first successful change spends it; it ends with that activation or a server restart. "Activation" in the name means switching a tool on.
The server checks and spends it inside its own calls (`ReadConfig` checks; `EditConfig`, `ChangeMcpServer` and `ChangeBudget` spend).
The change's receipt is keyed by the input that opened the grant; the agent neither chooses nor writes that key.
Prompt text is never authority.
_Avoid_: command text authorization, hidden tool.

**suspend** (`ErrSuspend`):
A sentinel error a `sleep` longer than `tool.InTurnWaitLimit` returns to checkpoint and exit the agent loop *without* recording a result; the timer's exact result is injected on resume. The persisted status is `suspended` until the last owed result enters the transcript. Standalone `schedule` creates future work but does not suspend the calling session. An **in-turn sleep** never suspends.

**session input**:
A user/agent action, scheduled turn, exact call result, process/subagent completion or outcome signal addressed to an
existing session and accepted into the durable `session_inbox` FIFO before any
consumer observes it. A normal message or bounded completion envelope is
promoted into the append-only transcript; a generic session command is
handled from the same ledger without entering the LLM. Manager-specific UI
actions such as project spawning, pickers and masked secret prompts remain with
the manager. The same input path handles a live, idle, suspended, or stopped
session; “steering” and “waking” are no longer separate data transports.
`source=subagent` carries a host-authored completion fact about another session, delivered to a session waiting on it.
`ListInputs` serves a root's sent inputs by inbox id, an id space separate from output-log ids.
_Avoid_: steering message, wake message, in-memory inbox.

**input file**:
A file given to a root with a **session input**, by `SendInput.file_paths`. The **agent** looks it up in its **box**.
For an app, the **server** checks names and the target before asking for one inspection of its
uploads. The server writes a note with names, sizes and paths after the sender's text, and the model opens them with
its tools. Bytes sent with `UploadFile` are kept by the agent beneath the project's process directory, where
commands in the box can change them.
_Avoid_: attachment (an image reference on a tool-result row), upload (that is the call), media.

**last ask**:
A root's newest pending or model-accepted human, app, orchestrator or scheduled input: whom its answer belongs to.
`ListSessions` serves its sender. Completion facts, outcome signals, call results, handled commands and dropped
input never ask.
_Avoid_: last input (completion facts are input too), requester.

**waiting projection**:
A structured `NotifyWaiting` session event projected from authoritative ledgers: pending sleep rows that own an exact `metadata.tool_call_id`, plus foreground subagent links. One-shot schedules without `tool_call_id` are future inputs, not waits. Managers render that projection; they never infer “sleeping” from a generic suspension or transcript text. Multiple foreground children currently form an all-wait set.
_Avoid_: synthetic sleep notice, polling message.

**pending sleep**:
A one-shot schedule carrying `metadata.tool_call_id`, and therefore owning the eventual result of one exact suspended `sleep` call. `PendingSleeps` is the only schedule-domain projection used for waiting UI and interruption. A one-shot without `tool_call_id` is standalone scheduled input and must survive `/stop` or interruption of a different sleep.
_Avoid_: one-shot wait (ambiguous), any one-shot is sleep.

**in-turn sleep**:
A `sleep` of at most `tool.InTurnWaitLimit` (10 s). It waits on a timer inside its own call and returns `Sleep completed (<duration>).` in the same turn: no schedule row, no suspension, never a **pending sleep**. Input that arrives meanwhile waits for the next step boundary. By name it is still a **pending external call** while it runs, so a restart in that window settles it through the boot orphan sweep, not as an **interrupted in-loop call**. The same limit is how long a foreground Bash command runs before it moves to the background. See [ADR-0102](adr/0102-a-sleep-within-the-in-turn-limit-waits-inside-the-turn.md).
_Avoid_: inline sleep, foreground sleep.

**wait guard**:
The rule that refuses every `sleep` and a foreground Bash
command whose leading `sleep` is longer than the in-turn limit while a subagent
or an advertised process of this session still owes a completion; a Bash call whose
own deadline ends below the limit still runs. A stopped subagent owes none.
The server answers whether a completion is owed; the built-in tool refuses with the guard's guidance.
_Avoid_: sleep guard, poll detector.

**schedule occurrence**:
One due one-shot or sleep, or one cron minute. A schedule of a **pipeline** starts a **run**;
one of a **session** brings it a turn. A pipeline occurrence is identified by its pipeline,
expression and minute; marking that minute and starting or skipping the run commit together.
A session occurrence's producer acknowledgement commits with its input: the row is deleted
or its last-fired time advances. An acknowledged retry returns `applied=false`.
Session cron uses one canonical minute for admission and payload.
_Avoid_: scheduled delivery identity (the retired delivery-key contract).

**scheduled root**:
A root with at least one schedule that is not a pending sleep. In the parked Telegram manager the `⏰` marker
appears in `/sessions` and in its entry header; individual delivered rows do not
repeat it.

**scheduled turn**:
New standalone work injected by a one-shot or cron schedule, rather than the
result of a pending external call. Only a root session may own a scheduled turn.
A due scheduled turn may reactivate a stopped root in the transaction that
acknowledges its producer and enqueues its input; an acknowledged retry leaves
that root stopped. A legacy scheduled occurrence addressed to a subagent is
acknowledged as an unapplied no-op.
_Avoid_: sleep wake, subagent wake.

**admission control**:
The daemon's concurrency governor — caps on total, child, and per-parent
sessions plus spawn depth, decided in the runner set together with
durable-aware FIFO overflow and runner registration.

**subagent link ledger** (`subagent.Store`):
The **server**'s durable record (`subagent_links` table) of parent↔child
relationships, serialized round state (`activation_seq`), and
parent-delivery state, plus the append-only round history (`subagent_rounds`) written in the same transactions. A stopped link preserves the child session for explicit
follow-up without making startup resume it.
`send_to_subagent`, `get_subagent_result` and `stop_subagent` reach only the caller's descendants (children,
grandchildren and deeper); any other id reads as unknown, and `stop_subagent` further stops only links the caller owns.
The agent's tools reach the ledger through the **agent protocol**.

**pending external call**:
A tool call whose outcome comes from outside the loop — a sleep timer or a subagent. The loop never re-executes one and never advances past it; transcript repair never stubs one. Exact call-result inbox rows and producer ledgers establish ownership; only that producer, stop or the boot orphan sweep resolves it.
_Avoid_: suspended call, blocked tool.

**interrupted in-loop call**:
A non-external tool call left pending in the transcript when the daemon restarts or the session's **agent** is lost. Recovery settles it as a typed failure before the session resumes, so the loop never re-executes an operation the model did not watch complete; the model retries explicitly. See [ADR-0059](adr/0059-pending-tool-calls-are-never-reexecuted-on-resume.md).
_Avoid_: orphaned call (the orphaned-call pass covers external calls only), re-executed call.

**stop boundary**:
The durable stop transition for an active root tree (`/stop`), or for one
subagent and its descendants when its parent calls `stop_subagent`. It fences producers,
cancels and joins runners, settles active unresolved calls, then marks the tree
stopped. The daemon owns the tree fence and transcript settlement,
then producer cancellation and the terminal manager output. Later root
input and explicit child follow-up are new work; neither replays pre-stop calls.
_Avoid_: cancellation alone, pause.

**tree ending**:
One operation that ends work in a session tree: a stop, a kill, a clear, a subagent's stop or a budget park. Endings of one tree run one after another under a lock of their own, taken before the tree fence and kept while they wait for the **agent**; the fence itself is never held across that wait.
A kill and a clear end every descendant still working, also below an ended subagent, which keeps its result.
_Avoid_: teardown, shutdown (that is the daemon's).

**pending apply**:
A config change that has been written and is waiting for the restart to confirm it. Its marker (`~/.coagent/pending-apply.json`)
carries the session to notify on rollback, the fallback backup and the intended file hash. A failed start restores the last
booted file when available; the hash tells boot whether the write landed. The web client saves without restarting and names
semantic differences from the file in use; the operator may apply or discard all of them.
_Avoid_: transaction, staged config (that is the pre-write `Staged`).

## Memory & persistence

**memory**:
The *curated* per-project long-term store (`CuratedStore` over the `memories`
table), edited via `memory_save` / `memory_delete`. A best-effort inventory is
persisted with project instructions in a fresh session's marked opening row and
remains frozen for that session; later opening turns read the updated store. It
is not the conversation transcript.
_Avoid_: history, context (those are the transcript, not memory).

**conversation history** (message store):
The append-only durable history of a session's message rows. The agent loop
derives the **provider transcript** from it; durable rows excluded by projection
remain history without becoming model input. Distinct from **memory**.
_Avoid_: memory, provider transcript (that is a projection of this history).

**provider transcript**:
The ordered message projection submitted to a model call. It is derived from
conversation history and may omit durable rows that are not valid model input.
_Avoid_: conversation history (that also includes rows outside the projection).

**model attempt**:
One completed provider call and its returned response, including normalized and
provider-native finish reasons, content, reasoning, tool calls and usage.
Acceptance into the provider transcript is a separate session decision; a
rejected attempt remains durable evidence.
_Avoid_: iteration (one loop iteration may include other durable transitions),
assistant message (only an accepted attempt has that transcript role).

**model finish reason**:
The provider-reported reason a model attempt stopped generating, preserved in
native form and normalized as `llmwire.FinishType` for response-integrity
routing. `stop` / `end_turn` means the response ended normally; it does not by
itself prove that the requested task is complete. Whether an accepted response
ends an activation is a separate agent-loop decision.
_Avoid_: task completion, final answer, terminal signal.

**background wake source**:
A durable process or subagent obligation or an armed one-shot wait for an outcome signal that will deliver model-bound input
after the current activation ends, including a completion already queued in the
session inbox. It is established from producer ledgers and inbox state, not from
prompt text or a process-local snapshot, and therefore survives daemon restart.
_Avoid_: unfinished todo, pending external call, background prompt snapshot.

**completion check**:
The session-wide second-look transition for a non-empty `stop` response with no
tool calls and no background wake source. The first response is a final
candidate, hidden from delivery, and a
host-authored model input asks the same agent to continue or confirm stopping.
The confirmation publishes the candidate's text, not the confirming response;
a durable pointer to the candidate row lets a subagent's parent receive the
same answer. A later external model-bound input or tool-bearing response
invalidates the check; an empty response remains subject to loop detection.
At most one nudge is issued per model-input generation: once the model continued
with tools after it, its next text stop is final and published as-is
([ADR-0068](adr/0068-one-completion-nudge-per-model-input.md)).
A root's Stop hook may block publication using the same nudge marker, bounded at
eight continuations per activation ([ADR-0111](adr/0111-operator-hooks-follow-the-claude-code-command-contract.md)).
_Avoid_: stop marker, magic acknowledgement, final-answer tool.

**background-exit nudge**:
The host-authored model input a subagent receives when it stops while its own
advertised background processes still run. It lists them and offers two exits:
cancel unneeded ones and answer, or end the turn and be resumed on completion;
either way the final answer replaces everything said before. It shares the completion check's one-nudge-per-generation marker.
A subagent's yield with live processes never becomes its parent's result
([ADR-0071](adr/0071-subagent-result-waits-for-its-own-background-work.md)).
_Avoid_: interim result, waiting marker.

**attachment** (referenced image attachment):
A disk reference stored on a tool-result row in `messages.attachments` — never
the pixels themselves. It records the file's real path, MIME and size. Produced
by `read` on a supported image; the agent loop reads a regular file at that path
again for every model request, ignoring roots recorded by older rows and gated
fail-closed on the catalog's input modalities, and the driver renders its
pixels, or an inline placeholder when it could not be read. An **input file** reaches the model through a note;
seeing its pixels takes a `read` roundtrip
([ADR-0034](adr/0034-vision-via-referenced-tool-result-attachments.md)).
_Avoid_: "image message", inline base64, upload-attached media.

## Configuration & isolation

**coagent home**:
`~/.coagent` — the daemon's own state directory: config, secrets, the web token, control socket, DB, caches and `projects/`. Resolved exclusively by `internal/coagenthome`, which also names everything inside it. Tests isolate resolution under `t.TempDir()` through `HOME`; test binaries reject the inherited user home and its descendants. Distinct from a task repo's project-level `.coagent/` context dir (`config.ProjectCoagentDir`) — same directory name, different scope.
_Avoid_: "config dir" for the whole directory; conflating it with the project-level `.coagent/`.

**LSP server**:
A user- or project-owned language-server executable discovered through the
project's activated shell PATH. Coagent neither downloads, installs, nor pins
it.
_Avoid_: managed LSP installation, PATH fallback.

**provider**:
A user-named entry in `config.yaml`'s `providers:` map — credentials, `base_url`, which **driver** to use, and an optional `catalog` key. It is the operator's label for one endpoint, not a vendor.
_Avoid_: using "provider" for the driver, or for the vendor behind an OpenAI-compatible endpoint.

**driver**:
The private `llm.driverProtocol` implementation that owns one kind of provider end to end: constructing clients (`NewClient`) and answering where its models' characteristics come from (`ListModels`). Four exist: `anthropic`, `openai`, `openrouter`, `google-sa`. A driver may speak more than one wire: `openai` uses the Responses API for a `base_url` host of `api.openai.com` and Chat Completions for every other endpoint ([ADR-0090](adr/0090-direct-openai-speaks-responses.md)). Adding one means implementing both halves — the compiler will not let a new driver skip its catalog.

**catalog** (models):
The external source of model metadata — display name, context window, max output tokens, pricing, reasoning capability. models.dev for the `anthropic` / `openai` / `google-sa` drivers (section selected by the provider's `catalog` key), OpenRouter's own `/api/v1/models` for `openrouter`. Fetched once at daemon startup, cached under `~/.coagent/cache/catalog`, and the **only** source for those fields — config carries none of them, and a model it does not know is a startup error ([ADR-0003](adr/0003-external-model-catalogs.md)) unless that model has a **last resolution**.
_Avoid_: "model config" for this data.

**last resolution**:
What a model's catalog last answered for it, kept per (model, origin) pair in `~/.coagent/cache/catalog/resolved-models.json`. It is the catalog's own past answer, not an override or a second source, and losing the file reinstates the startup error. A model its catalog no longer lists runs on its last resolution and is marked on the Models page and in `coagent status` ([ADR-0086](adr/0086-resolved-model-survives-catalog-drop.md)).
_Avoid_: "previous catalog", "cached body" (those are the whole catalog snapshots the fetcher keeps).

**model tag**:
A user-defined lowercase ASCII token on a configured model. Tags are hints with
no built-in routing meaning: they bound which configured models `task` and `spawn_session` may offer
for autonomous explicit selection, while the web client's model picker offers every
configured model.
_Avoid_: capability, model role.

**secrets**:
The in-memory credential map parsed from `~/.coagent/secrets`, deliberately kept out of the process environment (tool subprocesses inherit no credentials) and scrubbed from all log output.
The server masks registered values in every output row except the model's own text.
In a configuration document the agent sees a placeholder in place of each value the server recognises as a secret; what still shows is listed in [ADR-0128](adr/0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md).
In a **box**, commands and MCP servers get **virtual key**s in place of the values.

**shellenv**:
A per-session, per-cwd snapshot of a login+interactive shell (mise / asdf / nvm / direnv toolchain activation), captured lazily inside the
**box** and replayed for Bash / LSP / MCP subprocess spawns. It survives loop activations in the same work directory until a subagent's
terminal link; fingerprint validation and a 30-minute backstop keep it fresh ([ADR-0001](adr/0001-shellenv-fingerprint-invalidation.md)).
Resource retirement removes its snapshots. Capture and `type -P` lookup run in the box. Captures the box's `os.Environ()` only — never a secrets map.

**composition root**:
`cmd/coagent/main.go` — hand-wires every component in dependency order (no DI framework) and records a named stop closure per component, replayed in reverse on shutdown.

**service install**:
The one install layout ([ADR-0009](adr/0009-system-daemon-user-binary.md)): a
*system* systemd unit (`/etc/systemd/system`) that drops the daemon to the
login user, pointing at a binary in `~/.local/bin/coagent`. Root writes the
unit once; the binary stays user-owned so updates need none.
_Avoid_: install scope, user install, `--user` (there is no second mode — "scope" belongs to the MCP registry).

**escalation gate**:
`runDaemonVerb` — the single place that decides a `coagent <verb>` (install/uninstall/start/stop/restart) needs root and re-execs itself under `sudo`. Everything below it is privilege-blind. Before re-executing `install` it runs the `coagent web` step as the login user.
_Avoid_: sudo wrapper, privilege helper (nothing here is a persistent helper process).

---

## Flagged ambiguities

Naming conflicts this vocabulary resolves. "Resolved" means the winner above is the term to use going forward; where existing code or prose still uses a loser, fix it on touch rather than in a sweep.

- **controller vs manager** — *Resolved.* `controllerapi.Controller` is the private author-bound interface implemented by `managercontrol` over the daemon backend; a built-in front end is a **manager**. It does not name a public extension point. The public contract is the **local API**, served by `internal/localapi` over that same controller.
- **task (work-unit) vs `task` tool** — *Resolved.* "task" is prose for a submitted unit of work, realized as a session with no `Task` type; the only code symbol named `task` is the subagent-spawning tool. Qualify in code contexts.
- **state / status (three vocabularies)** — *Resolved.* Runtime **state** = `controllerapi.State*` (running/idle/error, in-memory); persisted **status** = active/completed/suspended/error; subagent **link state** = `sessionwire.SubagentState*`. Don't treat "running" and "active" as one word.
- **agent loop vs ReAct loop vs iteration** — *Resolved.* Canonical is **agent loop** (entered through `Run`); "ReAct loop" is an acceptable doc alias; **iteration** is one turn, not a synonym for the loop.
- **run vs activation vs root session** — *Resolved.* A **run** is one launch of a pipeline and has its own row.
  A **root** is not a run. Runs and sessions share one number space, so a number names one of them.
  An **activation** is one pass of a session's agent loop. `ARCHITECTURE.md`, `docs/local-api.md`, `docs/box.md`, `README.md`,
  comments in `coagent.proto`, command texts such as `/stop`'s, code names such as `RunResult` and ADRs before
  [ADR-0136](adr/0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md) still say run for an activation; ADRs keep it.
  Where `README.md` says that a fresh schedule resets the transcript on every run, it means every **schedule occurrence**.
  In **skill activation receipt** and **tool activation grant** the word means switching on a skill or a tool, so there it always stands with its noun.
- **clearing vs compaction** — *Resolved.* **Compaction** is the whole operation and the only automatic pressure response; clearing (dropping tool-result bodies) was removed with [ADR-0035](adr/0035-compaction-summarizes-a-bounded-head.md) — summarizer evidence is serialized, never erased. The old "context ladder" is retired.
- **Notification (overloaded type)** — *Resolved.* Use **session event** / `sessionevent.Notification` for live session→controller events; it collides with `lsp.Notification` (JSON-RPC). Durable session input is a `sessionstore.Input` inbox row.
- **memory vs conversation history** — *Resolved.* "memory" means the curated `CuratedStore` only; the transcript is **conversation history** / the message store.
- **loop (agent) vs loop (detection)** — *Resolved.* The **agent loop** is the execution cycle; **loop detection** is about repetitive-call *repetition*. Same word, unrelated meanings — always qualify.
- **project vs space/workspace/dialog (folders for non-code chats)** — *Resolved.* A folder for notes/blog-style dialogs is an ordinary **project** (daemon-provisioned ones default under `~/.coagent/projects/`); no separate container term. "workspace" stays unused (git connotation); a dialog is a session in a project, never the folder itself.
- **agent (process) vs agent type vs agent loop vs subagent vs `source=agent`** — *Resolved.* **agent** alone is the
  process that runs one session tree; **agent type** configures a session; **agent loop** is the cycle a session runs
  inside the agent; a **subagent** is a session; `source=agent` is a stored input source meaning another session or an
  app or run wrote it. Never say "the agent" for the model.
- **server vs daemon** — *Resolved.* **server** is the role and the process; **daemon** is the name the CLI, the
  service unit and user-visible text keep for that process, and the Go package that holds its runner code. An MCP
  server, an LSP server and the local API server are always qualified.
- **wall vs wall time** — *Resolved.* **the wall** is the server/agent boundary; wall time is elapsed time in budgets
  and `/status`. Always "the wall", never "wall" as an adjective.
- **environment vs environment variables vs `SessionEnvironment`** — *Resolved.* **environment** is the project's box plus
  the work directory. Say environment variables for variables; a captured shell environment is **shellenv**.
  `SessionEnvironment` keeps its name for the facts about a root that `coagent.v1` serves in **session status**.
- **box vs container vs sandbox** — *Resolved.* A **box** is where a project's agents run. Say container only for the Docker object.
  Sandbox names the removed confinement on the operator's machine and nothing else.
