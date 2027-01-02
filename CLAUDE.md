# coagent

Coagent is a self-hosted headless coding agent. It runs as a daemon, receives tasks from its web client, from other `coagent.v1` clients or from schedules, executes them autonomously via a ReAct loop with tool calling and MCP support, and reports results back. Unlike interactive coding assistants (Claude Code, OpenCode, Roo Code), coagent is designed to work unattended — you send a task and get back the result. The local API server is the sole consumer of the daemon's private in-process `controllerapi.Controller` contract. The Telegram manager is parked: its code is kept and tested but linked into no binary (ADR-0139). The public contract is the `coagent.v1` local API (Protocol Buffers, ConnectRPC) on `~/.coagent/api.sock`, bound only when API clients are configured and requiring a bearer token on every call; coagent exposes no plugin API. The binary opens no inbound network listener until `api.listen` is set — by the operator, or to a loopback address by `coagent web` and `coagent install` — which binds one loopback TCP address serving the same token-guarded `coagent.v1` and the embedded web client for browsers. Besides the API socket and optional loopback listener, it listens on `~/.coagent/daemon.sock` (mode 0600), which serves only the tokenless `coagent.v1` `DaemonService.GetStatus` read behind `coagent status`. It also listens on `~/.coagent/runtime/agent.sock` (mode 0600), mounted read-only into every box and serving the private agent protocol over HTTP/1.1 with one tree token per agent, and `~/.coagent/runtime/egress.sock` (mode 0600), where relays introduce themselves with the same token, or with a command block's own that `agent.sock` refuses, before the proxy carries their traffic to public hosts.

Key differentiators:
- **Headless**: a daemon, not an interactive app: no TUI or IDE extension; the embedded web client is served only on the loopback listener
- **Multi-session**: each task runs in an isolated session with its own LLM client, tool registry, and conversation history
- **Admin client**: the embedded web client starts, watches and steers runs over the same `coagent.v1`
- **Local API**: programs outside the daemon create sessions, send keyed input and tail output over `coagent.v1`, resuming from the last output id after a disconnect
- **Pluggable LLM backends**: Anthropic, Google Gemini, OpenAI-compatible (including local models)
- **Unattended execution**: sessions persist to SQLite, survive crashes, and resume automatically
- **MCP-first**: each session stack owns its MCP clients and discovers their tools at startup
- **Docker boxes of a project's own**: every session of a project runs in its box for the default image, and a named pipeline image uses a separate box. Boxes are made when first needed or by Create box. A box sees the project's folder and nothing else of the host, and reaches only public hosts and the SSH names the operator lists, through the egress proxy. The rules are in ADR-0131, ADR-0132, ADR-0133, ADR-0142 and ADR-0150.

## Build & Development Commands

```bash
make build          # go build -o coagent ./cmd/coagent
make web            # build the embedded web client (node and pnpm from mise)
make test           # fast package suites; CI-owned packages excluded
make lint           # golangci-lint run ./...
make fmt            # golangci-lint fmt
make generate       # regenerate api/coagent/v1 from coagent.proto
pnpm --dir web gen  # after any .proto edit too: make all never checks web/src/gen; CI's make web.gen.check does
make tools          # online bootstrap for modules and pinned development tools
make all            # local handoff gate with architecture, Semgrep and fast tests
make verify-offline # run the everyday gate with Go/uv resolution disabled
make ratchet.record # rewrite scripts/ratchet.values; only in a PR that deliberately moves a number
make ci             # CI-only: static gates + full ordinary/integration tests
make mutation.nightly # nightly workflow only; never a commit or PR gate

# Run a single test
go test ./internal/session/ -run TestLoopDetect -v

```

The Go toolchain is managed by [`mise.toml`](mise.toml).

The complete suites for lifecycle, migrations, protocol stores, managers and
external-process packages run in CI/CD. During local work, run an exact test
from one of those packages with `-run`; never run its complete package suite.

## Commit Messages

Every commit must follow [Conventional Commits 1.0](https://www.conventionalcommits.org/):
`<type>[optional scope][!]: <description>`. Use the smallest accurate type
(`feat`, `fix`, `docs`, `refactor`, `test`, `build`, `ci`, `perf`, `chore`, or
`revert`), write the description in imperative lowercase without a trailing
period, and mark breaking changes with `!` plus a `BREAKING CHANGE:` footer.

**Never pipe a gate.** `make all 2>&1 | tail` reports the *pipe's* exit status, so a
failing lint/semgrep/test stage reads as success. Run gates bare, or with
`set -o pipefail`, and on any backgrounded run read the output for `make: ***`
before claiming the gate passed. A green exit you did not verify is not a green gate.

## Verification Cadence

Tests and static gates are intentionally comprehensive and expensive. Do not run
them after every edit or agent turn.

- During investigation and read-only work, run no verification gates.
- After each coherent behavior or package-level checkpoint, follow the focused
  verification cadence in [`docs/testing.md`](docs/testing.md#development-cadence).
- Run `make all` once after implementation is complete, immediately before the
  final handoff. If it fails, iterate with the specific failing target or focused
  test, then rerun `make all` once after the fix.
- Do not repeat a successful command unless a relevant input changed.
- `make ci`, secret scanning, integration, E2E, fuzz, race, stress, and mutation
  targets are CI-only. Never set `CI=true` locally to bypass their guard.

Mutation testing belongs exclusively to the sharded scheduled or manually
triggered `Nightly Mutation` workflow. It may run for hours and publishes
machine-readable reports. Agents must not run any mutation target locally or
add mutation to `all`, `ci`, branch protection, or another gate. The
nightly job is diagnostic: survivors are report data, while execution/tooling
failures still fail a shard.

## Reading Files and Logs

Never read files or logs one grep/sed slice at a time. Read in blocks of at
least 50 lines (`read` with offset/limit, or `tail -n 100` for the tail of a
long log), then work from the block. One-line pokes around a file are the most
expensive way to find anything — they cost a full tool round-trip each and
miss the context lines that actually explain the hit. Grep only to *locate*
what to read; then read the surrounding block.

## Agent Verification Discipline (implementation sessions)

During an implementation session run by a coding agent:

- Write code first; run tests selectively by target (`go test ./pkg/ -run TestX`)
  at each checkpoint. Do not run full package suites or linters until the end.
- Only at the very end: run `make test` (the full local suite) once and fix what
  it surfaces.
- Then hand the review to a subagent (same model as the session) as the skill
  prescribes; apply the fixes it returns.
- After all tasks: delegate `make lint` to a subagent (same model) and apply its
  fixes in that same subagent, not in the session.
- `make ci` never runs locally, not even inside a subagent: it is too heavy for
  a development machine. Once a PR exists, its `Verify (ubuntu-latest)` job is
  that gate, for the first push and for later fix-and-push cycles. Never open a
  PR just to get it.

## Merge Gate

Nothing merges without a cold review of the final diff: a reviewer with none of
the authoring context (a fresh same-model subagent or a human). This includes
CI, dependency, test-only and bot PRs. Grade findings P0 (critical), P1
(behavior, security or data-integrity failure) or P2 (smaller concrete defect);
nits don't block. A finding whose only trigger is an unlikely precondition (see
Proportionate Robustness) is a noted limitation, not a P0–P2, unless it is
observed, cheap to fix or irreversible in damage.
Confirm each finding in code, fix every confirmed P0–P2, and re-review whatever
changed after the review. A green CI run does not replace it.

## Proportionate Robustness

Do not build machinery for failures that need an unlikely precondition: a
non-crash storage error at one exact step, a sub-second race window, a crash
between two adjacent writes, a provider or OS misbehaving in a never-observed
way. Such machinery costs more in codebase complexity than the failures cost.
Add no lock, flag, callback, durable state, retry/replay path, settlement pass,
ADR or scenario test for it; note it in one line (the review report, or the
PR's "Architecture and security" section) and move on. Where `docs/testing.md`
asks for race, crash or reordering coverage, this rule sets the scope: cover
restart and the orderings ordinary use produces, not every window between two
adjacent writes.

This is not licence for sloppiness. The normal path and ordinary failures
(restart, `/stop`, a tool error, a provider 4xx/5xx, bad model output, user input
at any moment) stay correct and tested, and no existing guarantee or test is
weakened or removed under this rule. Promote a hypothetical case to real work
once it is observed, cheap to fix (a few lines, no new state or protocol), or
irreversible in damage (data loss, a destructive action repeated on the user's
machine, a security boundary). This bar fits the project's current stage and
will tighten later.

## Testing Strategy

Read **[docs/testing.md](docs/testing.md)** before designing tests for any change
involving lifecycle, durable state, queues/ledgers, retries/restart, concurrency,
asynchronous tools or subagents, cross-package event flow, or controller-visible
output. These are temporal protocols: unit tests alone are not sufficient.

## Architecture Documentation

- **[docs/glossary.md](docs/glossary.md)** — the project vocabulary: what each coagent term means and which synonyms to avoid. Read it first; everything else is written in these words.
- **[ARCHITECTURE.md](ARCHITECTURE.md)** — the single, bounded architecture document. Every production package appears exactly once in its grouped package map; only packages that own lifecycle, durable state, concurrency, trust boundaries or cross-package protocols receive a profile. Obey the anti-bloat contract at the top and never turn it into a file/member inventory, API reference, changelog or test plan.
- **After implementing changes**, run `/pilat:arch-sync` to catch drift between the code and this document before committing.
- Dependency tiers, package-map coverage, durable-protocol/trust headings, the architecture line budget, ADR links and numbering ([docs/adr/README.md](docs/adr/README.md)), the rot ratchet ([docs/coding-style.md](docs/coding-style.md#file-size-limits)) and production reachability (`scripts/check-reachability.sh` checks binary links and dead functions against `scripts/parked`, exempting `<pkg>test` helpers; see [docs/testing.md](docs/testing.md#test-only-code)) are mechanically enforced locally by `make arch`; project invariants by `make semgrep`. `make all` runs both.

## Decision Records

Whenever you make a significant or hard-to-reverse design decision (a tradeoff someone might question in six months), write an ADR at `docs/adr/<NNNN>-<slug>.md` (next free number). ADRs explain *why*; ARCHITECTURE.md explains *what*.

## Code Style

Follow the full code-level and architecture-level style guide in
[`docs/coding-style.md`](docs/coding-style.md).

## Database Migrations

Follow the [migration rules](docs/coding-style.md#migrations). **Never modify an
existing migration after it has been merged.** Put fixes in a new migration with
the next version number.
