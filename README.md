# coagent

**Hand off a coding task. Close the terminal. Come back to the result — or a
precise blocker.**

coagent is a self-hosted, headless coding agent that runs as a long-lived
daemon. Give it work from its web client, or let a schedule wake it later. It can
inspect and edit code, run commands
and tests, delegate parts of the work to subagents, and report back when it
finishes or needs a decision.
Sessions run in the project's default Docker box; named pipeline images use separate boxes, made when first needed or by Create box, sharing its home volume, folder, process directory and read-only runtime directory.

Accepted input, conversations, schedules, and subagent links are persisted in
SQLite and recovered from durable boundaries after a restart. Local control and
the `coagent.v1` local API use same-user Unix sockets by default. There is no IDE extension, and no TCP listener
until `api.listen` is set (loopback only; it also serves the embedded web client). You set it, or
`coagent web` and `coagent install` set it to `127.0.0.1:7878`.

> Interactive agents are built for steering. coagent is built for handoff.

coagent is pre-1.0, single-operator software for Linux.

## Quick start

You need Git, Make, [mise](https://mise.jdx.dev/), and credentials for a
supported model provider. mise installs the pinned Go, Node and pnpm toolchains:

```bash
git clone https://github.com/pilat/coagent.git
cd coagent
mise install
mise exec -- go mod download
mise exec -- make web build
```

`make build` alone skips the web client: such a binary answers its page with a notice instead.

There is no first-run wizard. Author `~/.coagent/config.yaml` by hand — at minimum
one provider with a model — and keep credential values in
`~/.coagent/secrets`, referenced from the config as `${VAR}`. Then install and
start the daemon as a system service:

```bash
./coagent install   # sets up and starts the service; auto-escalates via sudo
./coagent status    # exit code 0 means running
```

`coagent install` ends by printing a link like `http://127.0.0.1:7878/#token=…`. Opening it signs the browser
into the web client; new tabs and bookmarks stay signed in. `coagent web` prints the link again, adding
`api.listen` and the `web` API client to `config.yaml` if they are missing; `coagent web --new-token` replaces
the token.
The web client is an admin client with Projects, Pipelines (drawings and schedules), Runs (pipeline launches
and their outcomes), Sessions (conversations with an agent), Environments (running or stopped boxes, their images
and the default image), Secrets (names and allowed hosts), SSH names (machines the boxes may log in to), and the Models menu group with Providers
and Models. Environments and a project's Environment
tab show copyable container ids and create, stop, recreate and remove boxes. Environments also filters them by project, state and image. Secrets
adds names, changes allowed hosts, removes entries and keeps removals that still wait. There is no field or form
for reading or writing a secrets-file entry's value. Providers edits services and key names and checks access
without a completion; the Google check proves the service account only. Models edits providers, tags and answer time limits. The first model in
the file is the default; Models can change it. Removed entries stay visible until restart and can be kept.
Images, names, hosts, addresses, account paths, catalog names, model ids and tags are shown as written.
An inline provider key is never shown and stays untouched by an edit until another key name is chosen.
Keeping a provider's current key name also keeps working when its value is shorter than new choices allow.
Saved settings wait for a restart; the bar below every page's header names them and offers Restart or Discard changes.
New run starts a saved pipeline with its declared inputs. Follow its blocks on the drawing, read a script's
output or an AI block's session, and continue a failed run from a block. Each project has one chat:
ask it for a pipeline or a change to one, or to start a run and tell you how it ended. The canvas offers Undo
for what the chat changed. New project takes a name, an existing folder or a temporary one and opens its chat.
Paste a screenshot or copied file into a session's message box, or use the file picker, to send files with a message.
The browser uses an 8 MiB request limit. Put a bigger file into the project's folder and write its path.

The binary stays user-owned under `~/.local/bin` and the systemd unit runs it as
your login user with no added capabilities. Beyond Git and a model provider, sessions
need Docker Engine; see [box requirements](docs/box.md#requirements).

Updating is a manual binary replace plus `coagent restart`.

Input files are kept in the project's process directory; the daemon adds their names, sizes and paths
after the message, and the model opens them with its own tools.

Ask the session to send a report, picture or archive with `send_file`. It keeps a copy taken during the call,
up to 50 MB. The run's page shows the name, size and a Download button for the exact bytes. API clients read the same
copy with [`GetOutputFile`](docs/local-api.md#calls), addressed by its output row.

`/config` in a run's message box authorizes reading the current document
and applying the complete candidate `config.yaml`; an
accepted edit restarts the daemon and rolls back if the configuration cannot
boot. The last configuration that started is kept as `config.yaml.booted`; a failed start restores it and
keeps the refused changes as `config.yaml.refused`, both beside `config.yaml` with mode 0600. A missing
booted copy falls back to the write's backup. The client reports which changes were refused.
Secrets stay in `~/.coagent/secrets`, maintained by hand outside the conversation — never paste a
credential into a chat. To replace a value, change its line there and restart the server; changing only
the secrets file does not create a pending configuration change in the client.

On Projects, choose New project, give the existing folder of your checkout and the task of its first run:

```text
Find why TestSettlement occasionally hangs. Reproduce it, fix the root cause,
run the relevant integration tests, and tell me what changed.
```

You can close the page after sending it. The daemon owns the run, not your terminal or
browser.

## Built for handoff

- **Durable work, not a disposable chat.** Accepted input, transcripts,
  schedules, and subagent relationships live in SQLite. After a restart,
  coagent rebuilds work from the last durable boundary instead of opening a new
  conversation.
- **Many tasks, one daemon.** Each session gets its own working directory,
  history, model client, tools, and project context. Admission control bounds
  concurrent sessions and child agents.
- **Waiting is a state, not a worker.** A session can suspend without holding a
  run slot while it waits for a timer, a blocking subagent, or a daemon restart.
- **Subagents are real sessions.** Children start with clean context and their
  own tool policy. They can run in the background and deliver their result back
  through a durable ledger.
- **Context has one lifecycle.** The transcript is append-only. When it grows too
  large, a single compaction path writes a structured brief and reattaches the
  active instructions instead of continuously rewriting history.
- **Autonomy has brakes.** Loop detection catches repeated calls and repeated
  failures, escalates warnings, and can force the model into a text-only exit.

The detailed invariants and recovery protocols live in
[ARCHITECTURE.md](ARCHITECTURE.md); the reasons behind durable design choices
live in [the ADRs](docs/adr/).

## How it works

```text
web client · other API clients       local CLI (`coagent status`)
            │                              │
            │ coagent.v1, token            │ same-user Unix socket
            └──────────────┬───────────────┘
                           ▼
daemon · sessions · schedules · SQLite · subagent ledger
                           ▼
per-task ReAct loop: model → tools → observation
                           ▼
built-in tools · MCP servers · skills · subagents
```

The daemon is the only process-wide owner. It creates isolated sessions, retains
their tool resources, persists lifecycle state, and keeps each run's results in
its output log, which clients read over `coagent.v1`. Coagent is an opinionated product, not an agent
framework with a public plugin API.

## What it can use

- **Models:** Anthropic, OpenRouter, Google service-account auth, and
  catalog-resolvable OpenAI-compatible endpoints. Model limits, pricing, and
  reasoning capability come from provider catalogs, so unknown model IDs fail
  at startup instead of running with guessed metadata.
- **Coding tools:** Bash, file operations, unified patches, search, LSP code
  intelligence, web fetch, parallel batches, todos, and persistent per-project
  memory. Language servers must be installed in the box and
  must be available on the activated project `PATH`.
- **MCP:** global and project-scoped servers stored in SQLite, changed only under
  your `/config` message. Each session keeps
  its own connections across replies and sleep/resume; configuration or
  shell activation changes replace them. Stop and shutdown close them.
- **Skills and subagents:** project and user `SKILL.md` files, project-defined
  agent types, opt-in git marketplaces, and skills served by enabled MCP servers
  (`<server>:<skill>`). Global and marketplace skills' supporting files are
  copied into the box on activation; their envelope names the folder
  ([details](docs/box.md#skills)). Tool restrictions are enforced by
  the registered tool set, but Bash can run arbitrary commands in the box.
- **Schedules:** cron expressions with `CRON_TZ` and one-shot wakes. Fresh
  schedules reset the transcript on every run while curated memory persists.
- **Telegram:** not in this version. The Telegram manager is parked: its code is kept and tested, but nothing starts it
  ([ADR-0139](docs/adr/0139-the-telegram-manager-is-parked.md)). A `managers:` section in `config.yaml` is
  accepted; unknown fields, wrong types and an id shared with an API client still fail. The server logs one warning
  when the section has entries.

## Security model

coagent is an autonomous program running as your user. Its boundaries are
deliberately narrow and explicit.

What is enforced:

- **No TCP listener until `api.listen` is set.** You set it, or `coagent web` and `coagent install` set it to a
  loopback address. Local operations use same-user
  Unix sockets created with mode `0600`: `~/.coagent/daemon.sock` for the tokenless `coagent status` read and,
  when API clients are configured, `~/.coagent/api.sock` for the local API, where
  every call carries a bearer token whose SHA-256 is in `config.yaml`.
  `~/.coagent/runtime/agent.sock` serves the private agent protocol, authenticated by one tree token per agent.
  `~/.coagent/runtime/egress.sock` admits each relay by that token before carrying its HTTP requests and tunnels.
  `api.listen` binds a loopback address for browsers with the same token on every
  call and an `Origin` allowlist; it also serves the web client's static files, which need no token.
  Every local user can connect, so the token is the boundary.
- **Coagent-managed credentials are not injected into tool subprocesses.** The
  secrets file is parsed into memory rather than loaded into the environment.
  An agent gets none of the daemon's environment variables. Names listed in
  `box.secrets` receive random virtual keys; the egress proxy exchanges them for
  real values only in HTTPS request headers to their listed hosts on port 443.
  Configured MCP environment variables are supplied separately, with `${NAME}`
  resolved against that tree's virtual keys. A server using an unlisted name or
  a literal registered secret is skipped with a warning.
- **Boxes per image.** A project's boxes share its home volume and show its own folder, its process
  directory and a read-only runtime directory containing the agent and egress sockets,
  server executable, time zone and Git settings, plus the public egress certificate
  when hosts are listed in `box.secrets`, and SSH client settings and the server's
  public host key (`ssh_config`, `ssh_known_hosts`) when `box.ssh` has names. Its
  home is a separate volume. Nothing
  above the project or in neighbouring projects is mounted.
- **Public hosts only.** HTTP requests and tunnels pass through the egress proxy,
  which refuses private, local, metadata and overlay addresses, the server's own
  addresses and its attached networks. Package installs, public Git over HTTPS,
  `curl`, `webfetch` and MCP servers that use proxy variables work in the box.
  `websearch` uses the server through the agent socket and can reach a search server on the LAN.
  A host Unix socket inside the project's folder remains reachable.
  A name in `box.ssh` lets every box act on that machine through the server, even
  when its address is private.
- **Unsafe project mounts are refused.** A missing folder, a path through a link,
  overlap with the coagent home or the box's own system paths prevents a start.
  Mounts are compared after every container start before an agent runs.
- **Configuration fails closed.** Unknown YAML keys, missing secret references outside the parked manager section,
  catalog-unknown models and malformed paths are errors rather than silent fallbacks.

What is not enforced:

- `.env` files, ignored files and credentials in the project's folder are in the
  box. Commands can change Git hooks, settings and build scripts you later run on the host.
- `sudo` in a box is root on the project's files too. It can read protected files,
  leave root-owned files and create setuid programs on the host's mounted folder.
- Sessions of one project share files and processes. They can read each other's
  tree tokens and change process output, uploads, sent copies and stored skill files.
- A container shares the host's kernel. Membership in the `docker` group gives
  the daemon root-equivalent authority on the host.
- Global and marketplace instruction sources remain trusted daemon inputs and
  are read outside the project boundary. A global source is read through at
  most one link of the operator's own. Project-local instructions, skills,
  subagent definitions and hook settings may not lead out of the project through
  a link.
- This is a single-operator system. It provides no multi-tenant isolation and
  should not accept tasks from people you would not trust with the daemon user's
  files.

What a session cannot do:

- Reach databases and services on localhost or the LAN, except through `ssh` to a machine that `box.ssh` names.
- Serve a page from the box to the host's browser.
- Use the host's browser profile and logins.
- Sign commits with the host's keys or use its SSH credentials directly. [`box.ssh`](docs/box.md#ssh) grants access to named machines through the server.
  Git SSH addresses of hosts listed in `box.secrets` are rewritten to HTTPS and
  use virtual keys instead. Commits use the operator's global name and email,
  unless the repository supplies its own.
- Run a global hook whose script exists only on the host. A blocking hook then
  lets the action through unless its settings say otherwise.
- Open a host file outside the project by path. Upload it or put it into the project.
- Use host folders, caches, shell aliases, exported variables or installed tools.
  The agent installs tools in the box through the proxy.
- Use Docker, or run a program that needs to create its own user namespaces.
- Use Git or files above a project that is not its repository's root, including
  a worktree or submodule whose Git directory lies elsewhere. Open the repository root instead.

Treat coagent like a capable contractor: give it scoped access, review its work,
and do not hand it production credentials on day one. See [SECURITY.md](SECURITY.md)
for vulnerability reporting.

## Configuration and project context

Configuration is a hand-edited `~/.coagent/config.yaml`, or a whole-document
`/config` apply from a selected root. The
underlying state is intentionally inspectable:

- `~/.coagent/config.yaml` — providers, models, marketplaces, and tool
  policy; YAML parsing is strict.
- `~/.coagent/secrets` — credential values referenced as `${VAR}` from the
  allowed secret-bearing fields, maintained by hand.
- `~/.coagent/daemon.db` — sessions, messages, schedules, memories, MCP registry,
  and delivery ledgers.
- `~/.coagent/cache` — model catalogs and marketplace checkouts.

MCP servers do not live in `config.yaml`. Ask for a change in a message that
begins with `/config` (for example `/config add the tavily MCP server to this
project`): the model adds, removes, enables or disables one server per such
message with `mcp_add`, `mcp_remove`, `mcp_enable` or `mcp_disable`, and you get
a receipt. Without `/config` it can only list them with `mcp_list`.

OpenRouter routing preferences are configured per model. Omitted fields are not
sent, so OpenRouter's account and request defaults remain authoritative:

```yaml
models:
  - id: example/model
    provider: openrouter
    openrouter_config:
      sort: latency # price, throughput, latency, or exacto; mutually exclusive with order
      preferred_max_latency: {p50: 5, p90: 20}
      preferred_min_throughput: 40 # scalar shorthand applies to p50
      allow_fallbacks: true
      require_parameters: true
      data_collection: deny
      zdr: true
      enforce_distillable_text: true
      only: [preferred-provider]
      ignore: [excluded-provider]
      quantizations: [fp8, bf16]
      max_price: {prompt: 1.5, completion: 4}
```

`order` accepts provider slugs in exact priority order as an alternative to
`sort`. Performance thresholds are preferences rather than hard filters.
`max_price` uses USD per million prompt/completion tokens, per request, or per
image/audio unit according to the selected field.

For each repository, coagent understands existing agent conventions instead of
requiring a proprietary project file. It loads `AGENTS.md`, `CLAUDE.md`, skills
from `.agents/`, `.coagent/`, and `.claude/`, and subagent definitions from
`.coagent/agents` and `.claude/agents`. Later, more local sources win when names
collide.

Project box image and credentials:

```yaml
box:
  image: buildpack-deps:noble-scm
  secrets:
    GITHUB_TOKEN: [github.com, api.github.com, uploads.github.com]
  ssh: [nas]
```

An empty or omitted image uses this default. A change applies to boxes created
after it, leaving existing boxes as they are. See [project boxes](docs/box.md)
for image requirements. An earlier `sandbox:` section is ignored with a warning.
`box.ssh` lists names that every box may open with `ssh`, as the host itself would; see [SSH](docs/box.md#ssh).
`box.secrets` names entries maintained in `~/.coagent/secrets` and the only hosts
each real value may reach. Every box gets these names as virtual keys; a key has
the real credential's permissions on its listed hosts. Names used for the box's
home, command lookup, locale, time zone, tree mark, proxies and trust settings,
and all `GIT_CONFIG*` names, are reserved. With no listed hosts, clients use the
image's live authority store. Git always reads a runtime system file with the
operator's public identity, which repository settings can override. Restart after changing
secrets or the operator's global Git identity. See [Secrets](docs/box.md#secrets)
for Git, `gh`, MCP servers and client limitations.

### Web search

Sessions have no search by default. Three ways to add it, in precedence order —
an explicit REST provider beats the native default, and an explicit disable
beats everything:

```yaml
tools:
  search:
    provider: tavily            # builtin websearch tool, needs api_key
    api_key: ${TAVILY_API_KEY}  # from ~/.coagent/secrets
    max_results: 5              # 1-10, default 5
```

```yaml
tools:
  search:
    provider: searxng           # builtin websearch tool, self-hosted
    base_url: https://searx.example.com
```

A SearXNG instance must allow JSON output — add `json` to `formats` under the
`search:` section of its settings.yml — or the tool reports the misconfiguration
instead of parsing garbage.

With no `tools.search` section at all, a model on an `openrouter`-driver
provider gets native search by default: OpenRouter executes searches
server-side inside the model turn (billed to your OpenRouter credits, capped at
5 searches per request). Explicitly disabling everything:

```yaml
tools:
  search:
    enabled: false
```

MCP search servers can reach public hosts if they use the box's proxy variables.
At most one *integrated* mechanism is active per session — the builtin REST tool
or the native injection — while configured MCP search tools coexist alongside it.

### Browser

Bind an existing MCP server to the built-in `browser` subagent in
`~/.coagent/config.yaml`:

```yaml
browser:
  mcp_name: playwright
```

The binding applies across projects where that server is enabled. Its tools are
available only to `browser`, which records task facts, keeps the latest frame,
and takes one action on that server per turn. Without the section, browser mode is disabled
and all MCP servers remain ordinary tools. A present section requires a non-empty
name without surrounding whitespace. MCP server instructions reach only sessions
that can see that server's tools.

Three optional keys tune the browser for every session:

```yaml
browser:
  mcp_name: playwright
  model: claude-sonnet-5-5   # an id from models:
  effort: low                # requires model
  tools: [read, write, glob]
```

- `model` pins every new browser child to that `models:` entry. A `model`
  argument the parent passes to `task` for browser is ignored. Without it, the
  child runs on the task's `model`, else the parent's model.
- `effort` is the child's reasoning level and requires `model`. A level the
  model does not accept, including any level on a model without an effort
  selector, fails daemon startup. The check runs against the live catalog on
  every start, so if a vendor later drops that level, the daemon will not start
  until you change `config.yaml` by hand
  ([ADR-0091](docs/adr/0091-browser-runs-on-a-fixed-model-with-granted-built-ins.md)).
- `tools` grants built-in tools on top of the bound server's. Nothing is granted
  by default. Accepted names: `read`, `write`, `edit`, `apply_patch`, `ls`,
  `glob`, `grep`, `bash`, `tail`, `cancel_process`, `webfetch`, `sleep`. Any other name,
  including `batch`, `lsp`, `skill`, `websearch`, `task` and MCP tools, is
  ignored without an error or a log line. Granted tools are not frames: they
  do not take `task_state` and do not count toward the one-action rule.
  Granting `bash` lets an agent that reads untrusted web content run arbitrary
  commands in the box.

## Know before you run

- Sessions require Docker Engine; see [Requirements](docs/box.md#requirements).
  A binary built for any other OS refuses to run before it starts.
- The first model-catalog lookup needs network access. Later starts try the
  network again but can fall back to the last valid disk snapshot. Arbitrary
  local model IDs need a matching catalog entry. A model that
  resolved before and later leaves its catalog keeps its last resolution: the daemon starts, warns, and
  marks it on the Models page and in `coagent status`.
- Shell environment activation is Bash-based. zsh and fish users can still run
  coagent, but do not get automatic per-directory mise/asdf/nvm/direnv capture.
- Language servers and other command-line tools must be installed in the box.
  Coagent discovers language servers through the project's activated shell PATH.
  The agent installs them in the box through the proxy.
- Config, storage schema, and internal contracts may still change before
  1.0. Database migrations are automatic and forward-only.

## Command surface

```text
coagent                 print command usage
coagent status          report daemon state
coagent web [--new-token]   print a signed-in link to the web client
coagent version         print the binary version
coagent install         install and start the service
coagent uninstall|start|stop|restart   manage the service
coagent daemon          run in the foreground
```

Commands typed into a run's message box:

| Command | Effect |
| --- | --- |
| `/stop`, `/kill` | Stop the run's work, or end the run |
| `/clear`, `/compact [focus]` | Replace a root or compact its context |
| `/status`, `/schedules` | Inspect status or list schedules |
| `/budget <request>` | Authorize a budget change |
| `/config <request>` | Authorize one configuration or MCP server change |
| `/skill <name> [args]` | Activate a skill |
| `/help` | Show command help |

## Development

```bash
make tools          # online bootstrap: modules and pinned development tools
make web            # build the embedded web client (node and pnpm from mise)
make test           # fast package suites; CI-owned packages excluded
make all            # local format + build + lint + architecture + Semgrep + fast tests
make verify-offline # prove a warmed checkout needs no dependency resolution
make ci             # CI-only: static gates + full ordinary/integration tests
```

Pull requests, main pushes, and releases run `make ci` on Linux, plus
a compiled-harness smoke. Scheduled/manual CI adds full E2E, fuzz, race, and
stress amplifiers. CI-only slow targets require the workflow-provided `CI=true`
environment and reject local execution. Start with
[CONTRIBUTING.md](CONTRIBUTING.md), then see [docs/testing.md](docs/testing.md)
for temporal-protocol test requirements and [ARCHITECTURE.md](ARCHITECTURE.md)
for dependency boundaries.

## Releases

Release artifacts target Linux on amd64 and arm64. Each
release carries checksums, a keyless Sigstore bundle, and GitHub build
provenance. The build rejects a dirty tree and requires the release tag at
`HEAD`; archives are normalized for deterministic output.

<details>
<summary>Verify a release</summary>

```bash
gh release download vX.Y.Z --repo pilat/coagent --dir coagent-release
cd coagent-release
sha256sum --check checksums.txt
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/pilat/coagent/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
gh attestation verify coagent_vX.Y.Z_linux-amd64.tar.gz \
  --repo pilat/coagent \
  --signer-workflow pilat/coagent/.github/workflows/release.yml
```

</details>

## License

[MIT](LICENSE) © 2026 Vladimir Urushev.
