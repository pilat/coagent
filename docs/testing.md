# Testing Strategy

This document defines **what evidence a change needs**, not how to spell an
assertion. Go test style, mocking conventions, and test libraries live in
[coding-style.md](coding-style.md).

Coagent is a durable, asynchronous system. Many important failures do not live
inside one function: they appear only after a sequence such as enqueue → yield →
complete → restart → redeliver → render. A large unit-test suite can therefore be
green while the first real conversation is wrong. Tests must cover the protocol
over time and the output visible to a controller, not only individual methods.

## Mandatory trigger

Before designing tests, read this document when a change touches any of:

- session, subagent, schedule, manager, or controller lifecycle;
- durable state transitions, queues, ledgers, migrations, replay, or recovery;
- goroutines, admission, cancellation, retries, deduplication, or event ordering;
- more than one runtime package on a request or notification path;
- user-visible CLI, Telegram, or other controller output derived from events;
- tool protocol: suspension, asynchronous completion, follow-up, or wake-up.

For such a change, unit tests alone are not sufficient. Select the additional
level from the evidence matrix below and state the invariant the test protects.

## Test levels

### 1. Unit tests

One function, type, or package-local state transition in isolation. These are the
fastest proof of local behavior and the right place for parsing, validation,
formatting, and narrow error paths.

Unit tests do **not** prove ordering across runners, persistence, PubSub, or a
manager renderer. Mocking those boundaries turns the behavior under test into an
assumption.

### 2. Model-based protocol tests

Use for a stateful protocol whose correctness depends on event order, retries,
duplicates, races, or restart. A small reference model defines legal states and
invariants independently of production implementation. A test driver applies the
same command sequence to the model and to the real protocol adapter, then compares
observable state. Deterministic traces come first; fuzzing generates and shrinks
additional traces.

Typical commands:

```text
user_message  spawn_foreground  spawn_background  send_followup
child_complete  duplicate_completion  stop  kill  crash  restart  timer_fire
```

Typical invariants:

- every accepted input is pending, handled, rejected, or cancelled — never lost;
- each child activation produces at most one parent completion;
- an event from an older activation cannot mutate or complete a newer one;
- unresolved tool calls remain paired and are never silently crossed;
- stop does not resume work; restart preserves the same observable obligations;
- historical output is state, not a new publication event.

Naming and placement:

- `harness_model_test.go`
- `TestHarnessModel_<Invariant>` for named deterministic traces
- `FuzzHarnessProtocol` for generated command sequences
- minimized fuzz failures remain in the Go fuzz corpus

A reference model tested only against itself is not evidence. It must be compared
with production behavior through a narrow adapter, or be used as the oracle for
the same generated trace.

### 3. Scenario integration tests

Use for a concrete workflow crossing production components or producing
controller-visible output. Run the real daemon/session loop, temporary migrated
SQLite, durable inbox/ledgers, PubSub, and real manager rendering. Replace only
irreducibly external boundaries: use a scripted LLM and a fake Telegram HTTP
transport (or an in-memory controller sink).

Assert the complete observable trace:

- messages and events appear in causal order;
- each user-visible result appears exactly once;
- no internal sleep/resume/polling chatter leaks into the conversation;
- stored transcript, durable ledger, and rendered output agree;
- restarting from the same temporary database does not add output or lose work.

Naming and placement:

- `harness_scenario_test.go`
- `TestHarnessScenario_<Workflow>`
- reusable traces/golden conversations under `internal/testdata/harness_scenarios/`:
  the daemon scenarios *record* the ordered controller trace there (regenerate
  with `go test ./internal/daemon -run TestHarnessScenario -update-traces`), and
  the telegram harness *consumes* the same files, replaying them through the
  production renderer against its own rendered golden (regenerate second:
  `go test ./internal/managers/telegram -run TestHarnessScenario -update-traces`).
  A new daemon scenario that records a trace therefore also requires
  regenerating the telegram golden — deliberate coupling, per the compositional
  rule above

When package boundaries deliberately prevent one test package from constructing
both the daemon and a concrete manager, prove the boundary compositionally:

1. the daemon scenario asserts the exact `SessionNotification` trace reaching a
   controller sink;
2. the manager scenario feeds that trace through the production renderer and
   asserts the exact external transport requests.

Neither half may replace the other. PubSub-only evidence cannot prove Telegram
rendering, and renderer-only evidence cannot prove that the daemon emits each
notification once.

These tests remain untagged and run in the complete CI suite. Packages dominated
by lifecycle, migration or protocol scenarios are omitted from the bounded local
`make test`; run one exact scenario with `-run` during local red/green work. Do
not add an `integration` build tag merely because several internal packages are
used. The tag is reserved for tests requiring installed programs, containers,
or other environment prerequisites. Canonical test targets do not call real
network services; use local servers and temporary local Git repositories.

### 4. End-to-end smoke tests

Reserve “E2E” for the compiled binary and its real process boundaries: control
socket, daemon process, migrated database, and fake external servers. E2E proves
wiring and packaging, not the combinatorial protocol state space. Keep it small.

## Evidence matrix

| Change | Required evidence |
|---|---|
| Pure computation, parser, formatter, validation | Unit |
| One store operation or migration | Unit with real temporary SQLite; fresh and prior-schema migration paths |
| Lifecycle, queue, ledger, retry, dedup, restart, or concurrency semantics | Unit + model-based protocol |
| Cross-package user workflow | Unit + scenario integration |
| Controller-visible output or event rendering | Scenario integration asserting the final conversation |
| Temporal protocol that is also user-visible | Unit + model-based protocol + scenario integration |
| Compiled-process/control-socket wiring | E2E smoke |
| External tool/container/network behavior | Tagged environment integration test |

When uncertain, classify by the failure being prevented. If the failure can be
described only as “after A, while B, then C”, it is temporal and needs more than a
unit test.

## Development cadence

Verification follows coherent checkpoints, not edits or agent turns. A
checkpoint completes one behavior or package-level change and leaves the working
tree internally consistent before work moves to another layer or independent
concern.

At each checkpoint, run the narrowest tests from the evidence matrix and lint
the affected packages with `make lint.paths LINT_PATHS=./path/to/package/...`.
Mutation is not part of local development or any handoff gate. The nightly
workflow owns it.

After all checkpoints are complete, run `make all` once. Diagnose failures with
the focused failing target and repeat the local gate only after the fix. `make all`
includes Semgrep. Secret scanning and `make ci` runs are owned by CI/CD and reject
local execution.

## Orthogonal test amplifiers

These strengthen an evidence level; they do not replace one:

- Run the race detector when the changed path uses goroutines, channels, locks,
  concurrent database writers, or asynchronous completion.
- Fuzz parsers and model-based protocols whose useful input space is larger than
  a reviewable table. Commit every minimized failure corpus. A fuzz failure in
  the reference model is still a real test defect and must be understood rather
  than deleted.
- Nightly mutation diagnostics target load-bearing guards, retry/dedup
  conditions, and error paths. Their reports distinguish killed, lived, and
  uncovered mutants; a shard that generates zero mutants is not a pass.

Coverage answers whether code ran. Mutation answers whether the assertions would
notice relevant code becoming wrong. Neither proves a cross-package observable
workflow; that remains the job of scenario or E2E evidence.

## CI/CD gates

`make ci` is the canonical pull-request and release gate. It runs the local
static checks, Semgrep, secret scanning, and the full ordinary plus build-tagged
integration suite. It does not invoke `make all`: the integration command
already includes the ordinary suites, so the fast local subset is not run twice.

Scheduled and manually dispatched CI composes `make ci` with compiled-process
harness E2E, long-running protocol fuzzing, the full race detector, and shuffled
repeated protocol scenarios. Mutation remains a separate scheduled diagnostic:
its runtime and survivor baseline make it unsuitable for merge evidence. The
Makefile is the source of truth for budgets and exact commands; this document
defines why those checks exist.

GitHub pull requests and main pushes run `make ci` on Linux plus one
compiled-harness smoke. Scheduled and manually dispatched CI runs the
same gate plus default-budget E2E, fuzz, race, and stress amplifiers once on
Linux. A separate nightly/manual workflow mutation-tests the production Go
module in named shards and publishes JSON reports; it never runs for pull
requests or main pushes and is not a branch-protection signal.
These targets require the `CI=true` environment supplied by the workflow and
must not be bypassed during local agent work. Only an unmodified default-budget
run may be reported as canonical CI.

Tests of the box against a real engine are tagged `integration` and need
`buildpack-deps:noble-scm`; the workflow fetches it, a test never does. With `CI`
set they fail without it.

The build-tagged environment integration uses locally installed programs such as
`git` and `gopls`. Git repositories are temporary local fixtures: the suite must
never clone a mutable network repository. Scheduled/manual CI adds repeated E2E,
fuzz, race, and stress evidence.

Budget overrides are for CI/CD diagnostics only. A shortened fuzz duration,
stress count, or E2E count must be reported as a smoke run, never as a passing
canonical CI run. The final gate uses the Makefile defaults.

## Test-only code

Production code must be reachable from a binary (`make arch` runs deadcode over
`cmd/coagent`, `cmd/releasebuilder` and `cmd/pathcalls`); test-only constructors
and helpers live in `_test.go` files of their package.
Parked code is the one exception: `scripts/parked` names it, and
`scripts/check-reachability.sh` fails when a package no binary links is missing
from that list, a listed package is linked or gone, a listed file has no unreachable
function, or an unreachable function is outside the listed file. An entry needs the owner's word
([ADR-0139](adr/0139-the-telegram-manager-is-parked.md)). Parked packages keep
their tests, which run where they ran before.
A test-only helper shared across packages lives in a `<pkg>test` package that no
binary imports (for example `internal/llm/llmtest`); a single-package one stays in
`_test.go`.

## Hermetic filesystem and network boundary

Tests must never read or write the invoking user's coagent home. Any test that
resolves a home-level coagent path must set `HOME` to `t.TempDir()` before
resolution. Test binaries fail closed when `coagenthome.UserHome` would return
the inherited home, an alias of it, or a path beneath it. Direct
`os.UserHomeDir()` calls are banned outside `internal/coagenthome`, including in
tests, so this guard cannot be bypassed accidentally.

Compiled-process tests must replace, not append, inherited `HOME`, `USERPROFILE`,
and every `XDG_*_HOME` directory hint. Use the shared isolated subprocess
environment helper and keep all replacements beneath the test-owned home;
duplicate `HOME` entries and an isolated `HOME` paired with a real XDG path are
both boundary violations. The `coagent-no-inherited-home-in-process-tests`
semgrep rule prevents compiled daemon tests from rebuilding an environment by
appending values directly to `os.Environ()`.

Tests must also not name or clone a real marketplace repository. Exercise parsing
with synthetic names, loader behavior with temporary directory fixtures, and Git
clone/pull behavior with an initialized repository under `t.TempDir()`. The
`coagent-no-real-marketplace-fixtures` semgrep rule protects the known regression;
the general rule remains that mutable upstream content is never a test oracle.

## Bug-fix workflow

1. Preserve the reported sequence as a failing deterministic scenario before
   changing production code. Assert the exact user-visible symptom.
2. Name the violated invariant. “This line is wrong” is not an invariant;
   “one completion per child activation” is.
3. If the bug represents a class of reorder/retry/restart failures, add the
   command and invariant to the model-based layer, not only one scenario fixture.
4. Make the smallest production change that restores the invariant.
5. Run the focused red→green test and package suite at the checkpoint. Leave
   the local `make all` run to the final handoff gate.

Every bug found in a real conversation becomes a permanent scenario fixture.
Sanitize content if necessary, but preserve event order, concurrency boundary,
and expected rendered transcript. A regression test that replaces the trace with
a direct helper call is insufficient unless a scenario already protects the
original observation path.

## Adversarial scripted models

Prompt instructions are usability guidance, not a correctness boundary. Scenario
tests must include scripted models that violate the advertised happy path:

- issue `task` and `sleep` together;
- issue `send_to_subagent` and `sleep` together in one parallel tool batch;
- issue `sleep` on the next iteration while a background child is still pending;
- poll a diagnostic tool;
- send follow-up at terminalization;
- repeat an old tool call after restart;
- return text together with a suspending tool;
- emit duplicate or delayed completion signals.

The harness must either process these sequences safely or reject them explicitly
before side effects. “The model was told not to do that” is never an acceptable
test argument.

## Review checklist

For every protocol or lifecycle change, verify:

- the test observes a public/durable boundary, not only a private flag;
- production SQLite and migrations are used instead of SQL mocks;
- synchronization uses conditions/channels, not arbitrary sleeps;
- duplicate, stale, and reordered delivery are covered where applicable;
- restart is tested at the persistence boundary when recovery semantics changed;
- user-visible assertions are made after the final renderer, not only at PubSub;
- no test encodes an accidental behavior merely because the current code does it.

## Current harness suite

These names are stable entry points. Extend them instead of inventing a parallel
testing convention:

- `internal/sessionstore/harness_model_test.go` — reference protocol model versus
  migrated SQLite for inbox acceptance/consumption, activation finalization,
  duplicate/stale delivery, crash windows, and restart;
- `internal/pipeline/next_test.go` and `judge_test.go` — joins after alternatives and loops, refusal through
  skipped blocks, inner rounds and the nearest way back; `TestNext_NeverGetsStuckAndAlwaysEnds` generates
  valid documents and checks termination;
- `TestNext_AgreesWithTheWrittenRules` independently walks generated documents using plain reachability,
  checks that a way back cannot set aside real work outside its loop, and asserts taken nested loops,
  joins, conditional connections, self loops and returns bounded elsewhere.
  Its settlement oracle restates the rule and cannot detect a block starting too late;
- `internal/pipelinestore/protocol_model_test.go` — `TestRunProtocolModel` and `FuzzRunProtocol` compare
  generated runs and command sequences with a reference model against migrated SQLite. The generators
  must exercise taken ways back, returns bounded elsewhere and joins, and assert that they did;
  naturally ended runs leave no unsettled or eligible unstarted block and no held way back. Store
  regressions prove atomic end/next-root/first-input commits, duplicate ends, one join start, shared ids,
  idempotent starts and fresh limits when running again. `long-fuzz` names the fuzz target explicitly;
- `TestChatSessions_LeavesOutSessionsOfRunsLongEnded` in `internal/sessionstore` — only the live list
  omits quiet old block sessions; pending or new input, working states, recent or running runs stay
  listed, while detailed reads, ordinary sessions and title setting keep their existing behavior;
- `internal/daemon/scenario_*_test.go` — one shared real daemon/session loop and
  controller-visible golden conversations, including adversarial tool batches,
  all-wait scatter/gather, sleep interruption, and restart after normal input was
  promoted either before an assistant response or after durable tool progress;
  daemon integration tests separately cover schedule ack-redelivery;
- Run scenarios in `internal/daemon/scenario_run*_test.go` use that same harness:
  `AnAnswerLeadsBackUntilTheLimitIsUsedUp`, `AnAnswerChoosesTheNextBlock`, `RunHandsAnAnswerOnAsData`,
  `RunSurvivesARestartDuringABlock`, `RestartDerivesABlocksEndFromStoredRows`, `ABlockEndsAfterItsBackgroundWork`,
  `AFailedBlockLeadsOnFailure`, `AParkedBlockGoesOnOrIsStopped`, `StoppingOrKillingABlocksSessionStopsItsBlock`,
  `StopRunLeavesTheOperatorsLaterTurnAlone`, `StopRunEndsEverySessionOfTheRun`,
  `StopRunLeavesTheOperatorsLaterPendingTurnAlone`, `RecoveredBlockSettlesUnderItsTreeFence`,
  `ClearIsRefusedInABlocksSession`, `CommandsInARunsTextAreOnlyText`,
  `ALostAgentsRecoveryAsksForTheBlocksEnd`, `AStatusCommandAsksForTheBlocksEnd` and `CreateSessionStartsNoRun`
  (each has the `TestHarnessScenario_` prefix). `ABlocksSessionRunsOnTheModelThatIsShown` compares the actual
  session model with the served choice, including a removed model; `ABlocksSessionWorksInTheImageOfItsRun`
  records tree images across edits, restart and later conversation and checks that independent sessions
  still use the default. These temporal tests stay untagged and run by exact name during local work;
- `StopEndsABlockBeforeItsPendingSchedule`, `StopEndsABlockWhileItsBudgetIsFired`,
  `RestartFinishesABlocksAcceptedStopBeforeItsSchedule`, `StopRunRepeatedWhileItsSessionIsEnding` and
  `RestartOfABudgetParkKeepsItsBlockRunning` (all prefixed `TestHarnessScenario_`) pin explicit stop order,
  restart, repeated stop admission and the distinction between an explicit stop and a budget park;
- `ABlocksAcceptedStopOutlivesItsCaller` and `AnOrdinaryAcceptedStopOutlivesItsCaller` keep accepted
  settlement, physical cleanup and the terminal receipt independent of a departing caller;
- `ABlocksStopJoinsItsRunnerBeforeTheRunGoesOn`, `ABlocksFailedEndStillStopsItsSession` and
  `ABlocksFailedEndAtBootDoesNotAbortStartup` (all prefixed `TestHarnessScenario_`) pin runner join before
  block settlement, stopped-session admission after a failed end, and startup continuing after a ledger error;
- `AStopOfAParkedBlockJoinsItsProcess` and `AParkedBlocksFailedCleanupCanBeStoppedAgain` pin preserved-process
  and agent join before a parked block's end, including `StopRun` and cleanup retry. `AParkedBlocksCleanupRefusesNewWork`
  keeps admission fenced through the process join. `AnOrdinaryParkedStopKeepsItsProcessAndAnswer`
  and `ALaterParkedTurnOfAnEndedBlockKeepsItsProcess` preserve ordinary stop behavior (all prefixed `TestHarnessScenario_`);
- `TestHarnessScenario_ClearIsStoredBeforeAnOrdinarySessionsFenceIsFree` and
  `TestHarnessScenario_ABlocksClearIsRefusedWhileItsFenceIsHeld` keep ordinary clear admission durable
  before its fence is free, even when the caller leaves, and block-session refusal independent of the fence;
- `TestPipelineService_RunsAndRefusals` and `TestAppRuns_StayInScope` exercise run calls and authority;
  API enum tests round-trip every run state, starter and execution state over the wire;
- `internal/managers/telegram/harness_scenario_test.go` — the parked Telegram manager's
  rendering and exact Bot API request trace;
- `cmd/coagent/harness_e2e_test.go` — compiled daemon, Unix control socket, fake
  model catalog/LLM server, real SQLite and CLI manager (`integration` tag);
- `TestHarnessE2E_ABlindServerServesItsProjects` and its control
  `TestHarnessE2E_TheBlindfoldHidesAProject` in `cmd/coagent` — the real server
  under a seccomp filter cannot access project contents, while its agent can
  (`integration && linux && amd64`). A refused call means the server or its own
  child tried an operation outside looking up the folder itself and making
  directories. Never add a name to make a refused call pass;
- `TestHarnessE2E_OrdinaryUseInARealBox` in `cmd/coagent` — one compiled server
  and `coagent.v1` walk skill scripts, uploaded and sent files, package installation
  shared across sessions, virtual keys and a refused metadata address, boxes and secret names with allowed hosts,
  subagents, MCP, stop, clear, background-process recovery across restart, schedule ticks
  and kill. It needs real Docker Engine and the prefetched `buildpack-deps:noble-scm`
  image (`integration && linux`), needs no internet and cleans up only its own
  labelled containers and volumes.

The model protocol also includes scheduled-delivery duplicate, conflict, fresh
reset and restart commands, and a `compact` command interleaving whole-transcript
compaction with deliveries, restarts and stale completions, failed starts that
end child rounds with their queued messages, and child-owned
process launch/completion commands that defer the child's one result. Nightly mutation
diagnostics cover the production Go module in bounded shards.

Useful focused commands:

```bash
go test ./internal/sessionstore -run 'TestHarnessModel|FuzzHarnessProtocol'
go test ./internal/daemon ./internal/managers/telegram -run TestHarnessScenario
```
