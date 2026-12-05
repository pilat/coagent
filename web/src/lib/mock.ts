import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import {
  BudgetState,
  ContextPartKind,
  ContextPartSource,
  DiscoveryService,
  InputSender,
  InputState,
  OutputKind,
  OutputRowSchema,
  OutputService,
  OutputType,
  RuntimeState,
  SessionEventType,
  SessionService,
  SubagentRoundEnd,
  SubagentRoundStart,
  SubagentState,
  SessionInputSchema,
  SubagentMessageRole,
  SubagentMessageSchema,
  type OutputRow,
  type SessionInput,
} from "../gen/coagent/v1/coagent_pb";

// In-memory daemon for `?mock`: a little data shaped like the design demo, nothing persisted.

const MIN = 60_000;
const now = Date.now();
const ago = (m: number) => timestampFromDate(new Date(now - m * MIN));

type Root = {
  id: bigint;
  project: string;
  title: string;
  model: string;
  effort: string;
  scheduled?: boolean;
  orch?: boolean;
  running?: boolean;
  killed?: boolean;
  /** The runner failed: the list shows it blocked. */
  error?: boolean;
  /** Minutes ago of the last input sent to it. */
  input?: number;
};

const ROOTS: Root[] = [
  { id: 214n, project: "billing-api", title: "Fix login 500", model: "opus-5.5", effort: "high", running: true },
  { id: 218n, project: "billing-api", title: "Guard expired tokens", model: "opus-5.5", effort: "high" },
  { id: 215n, project: "billing-api", title: "Rate limiter load test", model: "sonnet-5.5", effort: "medium" },
  { id: 216n, project: "billing-api", title: "Auth error watch", model: "sonnet-5.5", effort: "medium", scheduled: true },
  { id: 201n, project: "billing-api", title: "Release train", model: "opus-5.5", effort: "high", orch: true },
  { id: 212n, project: "coagent", title: "Fix flaky TestSettlement", model: "opus-5.5", effort: "high" },
  { id: 188n, project: "coagent", title: "Review PR 188", model: "gpt-6.1-terra", effort: "" },
  { id: 230n, project: "home-lab", title: "", model: "gemini-3.8-flash", effort: "" },
  { id: 240n, project: "coagent", title: "Investigate why the settlement ledger replays the same idempotency key after a crash between two adjacent writes", model: "opus-5.5", effort: "high" },
  { id: 241n, project: "coagent", title: "", model: "sonnet-5.5", effort: "medium" },
  { id: 242n, project: "coagent", title: "Port the manager tests to the new chat store", model: "sonnet-5.5", effort: "medium" },
  { id: 243n, project: "coagent", title: "Docs: local API", model: "sonnet-5.5", effort: "low" },
  { id: 244n, project: "coagent", title: "", model: "gpt-6.1-terra", effort: "" },
  { id: 245n, project: "coagent", title: "Bump golangci-lint and fix the new findings", model: "sonnet-5.5", effort: "medium" },
  { id: 246n, project: "coagent", title: "Bash tool: kill on cancel", model: "opus-5.5", effort: "high" },
  { id: 247n, project: "coagent", title: "Subagent tree store", model: "opus-5.5", effort: "high" },
  { id: 248n, project: "coagent", title: "Why is TestResume flaky on CI only", model: "sonnet-5.5", effort: "medium" },
  { id: 249n, project: "coagent", title: "Rename the glossary entries", model: "sonnet-5.5", effort: "low" },
  { id: 250n, project: "coagent", title: "", model: "sonnet-5.5", effort: "medium" },
  { id: 251n, project: "coagent", title: "Telegram manager: long messages split", model: "sonnet-5.5", effort: "medium" },
  { id: 260n, project: "infra-terraform", title: "Bump Go to 1.26 in the builder image and check the runtime stdlib", model: "sonnet-5.5", effort: "medium" },
  { id: 261n, project: "infra-terraform", title: "", model: "sonnet-5.5", effort: "medium" },
  { id: 262n, project: "mobile-app", title: "Crash on cold start, Android 14", model: "opus-5.5", effort: "high", error: true },
  { id: 263n, project: "docs-site", title: "Rewrite the quickstart", model: "sonnet-5.5", effort: "low" },
  { id: 264n, project: "data-pipeline", title: "Backfill March", model: "sonnet-5.5", effort: "medium" },
  { id: 265n, project: "auth-service", title: "Rotate signing keys without logging everybody out", model: "opus-5.5", effort: "high" },
  { id: 266n, project: "auth-service", title: "", model: "sonnet-5.5", effort: "medium" },
  { id: 267n, project: "dotfiles", title: "Zsh startup time", model: "sonnet-5.5", effort: "low" },
  { id: 268n, project: "blog", title: "Draft: on headless agents", model: "sonnet-5.5", effort: "medium" },
  { id: 269n, project: "experiments", title: "pgvector vs qdrant", model: "sonnet-5.5", effort: "medium" },
  { id: 271n, project: "experiments", title: "Rhine and Zugspitze", model: "gemini-4-neon", effort: "", running: true },
  { id: 272n, project: "experiments", title: "Rhine and Zugspitze, done", model: "gemini-4-neon", effort: "" },
  { id: 270n, project: "tmp-1205-0912-a3f9", title: "Try the new pgx pool settings", model: "sonnet-5.5", effort: "medium" },
  { id: 202n, project: "tmp-1204-1810-77c1", title: "Coordinator", model: "opus-5.5", effort: "high", orch: true },
];

// Mirrors controllerapi.SessionCommands in the daemon.
const COMMANDS = [
  { text: "/status", description: "Show session status", readOnly: true, immediate: true },
  { text: "/stop", description: "Stop the current run", immediate: true },
  { text: "/clear", description: "Start a fresh session", immediate: true },
  { text: "/kill", description: "Close this session", immediate: true },
  { text: "/compact", argumentHint: "[focus]", description: "Compact the context", takesArguments: true, readOnly: true },
  { text: "/schedules", description: "List schedules", readOnly: true },
  { text: "/budget", argumentHint: "<request>", description: "Arm, inspect or clear a one-shot cost/wall-time checkpoint", takesArguments: true },
  { text: "/config", argumentHint: "<request>", description: "Change the daemon configuration or MCP servers", takesArguments: true },
  { text: "/skill", argumentHint: "<name> [args]", description: "Use a session skill", takesArguments: true },
  { text: "/help", description: "Show commands and skills", readOnly: true },
];

const SKILLS: [string, string][] = [
  ["code-review", "Review the current diff for correctness bugs"],
  ["commit", "Write a conventional commit for the staged change"],
  ["root-cause", "Find the root cause before patching a failure"],
  ["release-notes", "Draft release notes from merged PRs since the last tag"],
];

const PROJECTS: { name: string; last: number; temporary?: boolean }[] = [
  { name: "home-lab", last: 300 },
  { name: "finance", last: 0 },
  { name: "billing-api", last: 1 },
  { name: "infra-terraform", last: 1500 },
  { name: "coagent", last: 30 },
  { name: "mobile-app", last: 6000 },
  { name: "docs-site", last: 3000 },
  { name: "data-pipeline", last: 12000 },
  { name: "auth-service", last: 700 },
  { name: "dotfiles", last: 30000 },
  { name: "blog", last: 20000 },
  { name: "experiments", last: 2200 },
  { name: "tmp-1205-0912-a3f9", last: 45, temporary: true },
  { name: "tmp-1204-1810-77c1", last: 15, temporary: true },
  // No live root: ListProjects leaves it out.
  { name: "tmp-1203-1100-0b2e", last: 2000, temporary: true },
];
const isTemp = (project: string) => !!PROJECTS.find((p) => p.name === project)?.temporary;
const dirOf = (project: string) => `/home/user/projects/${isTemp(project) ? ".temporary/" : ""}${project}`;

const nameOf = (r: Root) => (r.title ? `${r.project} · ${r.title}` : r.project);
const findRoot = (id: bigint) => {
  const r = ROOTS.find((x) => x.id === id);
  if (!r) throw new ConnectError(`session ${id} not found`, Code.NotFound);
  return r;
};

let nextId = 9000n;
const LOG = new Map<bigint, OutputRow[]>();
/** Event streams listening for new rows, as the daemon's activity hints. */
const HINTS = new Set<(id: bigint) => void>();
const step = (text: string, ...tools: string[]) => (text ? text + "\n\n" : "") + tools.map((t) => "→ " + t).join("\n");
function add(sid: bigint, type: OutputType, content: string, minsAgo: number, kind?: OutputKind): bigint {
  const list = LOG.get(sid) ?? [];
  const id = nextId;
  list.push(
    create(OutputRowSchema, {
      id: nextId++,
      sessionId: sid,
      sessionName: nameOf(findRoot(sid)),
      type,
      content,
      createdAt: timestampFromDate(new Date(Date.now() - minsAgo * MIN)),
      kind: kind ?? (type === OutputType.MESSAGE ? OutputKind.ANSWER : OutputKind.NOTICE),
    }),
  );
  LOG.set(sid, list);
  HINTS.forEach((f) => f(sid));
  return id;
}
const addStep = (sid: bigint, content: string, minsAgo: number) => add(sid, OutputType.MESSAGE, content, minsAgo, OutputKind.STEP);

const M = OutputType.MESSAGE;
add(214n, OutputType.SESSION_OPENED, "", 300);
addStep(214n, step("", "bash: `kubectl -n staging logs deploy/billing-api --since=6h`", "grep: `status=500`"), 299.6);
addStep(214n, step("Staging is quiet. Looking at prod as well.", "bash: `kubectl -n prod logs deploy/billing-api --since=6h`", "grep: `panic:`"), 299.4);
addStep(214n, step("", "read: `internal/auth/refresh.go`", "mcp__github__search_issues: `repo:golang-jwt/jwt MapClaims nil ErrTokenExpired is:issue`"), 299.2);
addStep(214n, step("", "mcp__sentry__list_issue_events: `project:billing-api transaction:/auth/refresh level:error`"), 298.2);
add(214n, M, "Reproduced it: `POST /auth/refresh` with an expired token panics in `mw/auth.go:88` on a nil claims map.", 296);
add(
  214n,
  M,
  [
    "The panic comes from the jwt upgrade. Since v5.3 `MapClaims` stays nil when validation fails with `ErrTokenExpired`:",
    "",
    "```go",
    "claims := tok.Claims.(jwt.MapClaims)",
    "uid := claims[\"sub\"].(string) // nil map read, then a failed assertion",
    "```",
    "",
    "Three paths can see that map:",
    "",
    "| Caller | File | Sees nil? |",
    "|---|---|---|",
    "| Refresh | `mw/auth.go:88` | yes |",
    "| Logout | `mw/auth.go:131` | yes |",
    "| cache warmup | `mw/cache.go:31` | no, it copies |",
    "",
    "I'll guard the first two and add a regression test. Spawning helpers for the callers and the test.",
  ].join("\n"),
  240,
);
addStep(214n, step("The panic is in the jwt parse path. Checking what changed in the dependency.", "bash: `git log --oneline v2.40.0..v2.41.0`", "bash: `git diff v2.40.0 v2.41.0 -- go.mod`"), 252);
addStep(214n, step("", "task: `read golang-jwt changelog`", "task: `reproduce login on staging`"), 251.8);
addStep(214n, step("", "mcp__plugin_context7_context7__get-library-docs: `/golang-jwt/jwt/v5 MapClaims validation errors`", "grep: `claims\\[`", "lsp: `references MapClaims`"), 244.4);
addStep(214n, step("Both callers read the map directly; the cache copies it.", "read: `internal/http/mw/auth.go`", "read: `internal/http/mw/cache.go`"), 244.3);
addStep(214n, step("", "edit: `internal/http/mw/auth.go`"), 70.5);
addStep(214n, step("", "edit: `internal/http/mw/auth_expired_test.go`", "bash: `go test ./internal/auth/ -run TestRefreshExpired`"), 70.3);
addStep(214n, step("Green. Running the whole package with the race detector.", "bash: `go test -race ./internal/auth/...`"), 70.1);
add(214n, M, "Guard added to both paths. `go test ./internal/auth/ -run TestRefreshExpired` is green; running the package now.", 60);
add(
  214n,
  M,
  "Opened **PR #189** with the fix and the test. While the background helpers finish, I am checking the PR description against the diff.\n\n- [x] guard nil claims\n- [x] regression test\n- [ ] middleware tests (running)",
  12,
);
addStep(214n, step("", "task: `trace token refresh`", "task: `write middleware tests`"), 11.5);
addStep(214n, step("", "mcp__github__get_pull_request_status: `pilat/billing-api#189`"), 6.4);
addStep(214n, step("CI is still queued. Re-reading the description against the diff.", "bash: `gh pr view 189 --json body,files`", "bash: `gh pr diff 189`"), 6.2);
// Fix flaky TestSettlement is the long one: several hundred rows over two days, for paging.
(function longLog() {
  const tools = ["bash: `go test -count=50 -run TestSettlement ./internal/session/`", "read: `internal/session/settle.go`", "grep: `stopFence`", "edit: `internal/session/settle.go`", "lsp: `references settle`"];
  for (let i = 0; i < 480; i++) {
    const m = 2900 - i * 5.8;
    if (i % 12 === 11) add(212n, M, `Checkpoint ${(i + 1) / 12}: ${i * 3} runs so far, the race shows up about once in 180.`, m);
    else addStep(212n, step(i % 4 ? "" : `Pass ${i}: narrowing the window around the stop fence.`, tools[i % 5], tools[(i + 2) % 5]), m);
  }
})();
addStep(212n, step("Reproducing first.", "bash: `go test -count=400 -run TestSettlement ./internal/session/`"), 95);
addStep(212n, step("", "read: `internal/session/settle.go`", "grep: `stopFence`"), 94.8);
add(215n, OutputType.SESSION_OPENED, "", 200);
add(215n, M, "Budget reached: $5.01 of $5.00. Parked until you reply.", 150, OutputKind.NOTICE);
add(216n, M, "Guard is up, the service answers on :8091. Next check at the top of the hour.", 40);
add(201n, M, "Watching 3 sessions in 2 projects. Fix login 500 is still working; nothing needs you yet.", 8);
add(212n, M, "200/200 green with `-race` after the fix. The race was a timer firing after the stop fence.", 90);
add(188n, M, "Reviewed PR 188: two nits, one real bug in the retry loop (it never resets `attempt`). Comments are drafted.", 20);
add(230n, OutputType.SESSION_OPENED, "", 5);
[
  [240, 20], [241, 55], [242, 130], [243, 400], [244, 800], [245, 1500], [246, 2500], [247, 3000], [248, 4000], [249, 9000], [250, 12000], [251, 20000],
  [260, 1500], [261, 1800], [262, 6000], [263, 3000], [264, 12000], [265, 700], [266, 900], [267, 30000], [268, 20000], [269, 2200],
].forEach(([id, m]) => add(BigInt(id), M, `Last note from session ${id}: nothing left to do here until you reply.`, m));

add(214n, M, "Compacted the conversation: 151k tokens down to 42k.", 100, OutputKind.NOTICE);
add(262n, M, "Provider error: 529 overloaded after 5 retries. The turn stopped.", 6000 - 1, OutputKind.NOTICE);

add(270n, M, "Pool at 32 conns, p99 down from 41 ms to 18 ms. Want me to keep it?", 45);
add(202n, M, "Two sessions are mine: Fix login 500 and Rate limiter load test. Both quiet for now.", 15);
add(
  214n,
  OutputType.MESSAGE,
  [
    "## Session progress",
    "",
    "📊 **Session Status**",
    "",
    "🧠 Model: opus-5.5 (high)",
    "💬 Turns: 14 · 🔧 Tools: 52 calls",
    "💰 Cost: $3.12 of $10.00",
    "⏱ Running for 3h 45m",
    "🤖 Subagents: 47 (5 working)",
    "📁 /home/user/projects/billing-api",
  ].join("\n"),
  74.9,
  OutputKind.NOTICE,
);

// Rows were seeded out of time order; give each log its ids in time order, as the daemon does.
LOG.forEach((list) => {
  const ids = list.map((r) => r.id).sort((a, b) => (a < b ? -1 : 1));
  list.sort((a, b) => Number(a.createdAt!.seconds - b.createdAt!.seconds) || a.createdAt!.nanos - b.createdAt!.nanos);
  list.forEach((r, i) => (r.id = ids[i]));
});

/* What each root received; inbox ids are their own id space. */
let nextInput = 1n;
const INPUTS = new Map<bigint, SessionInput[]>();
type InSpec = { sender: InputSender; id?: string; from?: bigint; state?: InputState; name?: string };
const WEB: InSpec = { sender: InputSender.HUMAN, id: "web" };
const TG: InSpec = { sender: InputSender.HUMAN, id: "telegram" };
const SCHED: InSpec = { sender: InputSender.SCHEDULE };
const FROM_TRAIN: InSpec = { sender: InputSender.SESSION, from: 201n };
function input(sid: bigint, text: string, minsAgo: number, who: InSpec) {
  const list = INPUTS.get(sid) ?? [];
  const from = who.from != null ? ROOTS.find((r) => r.id === who.from) : undefined;
  list.push(
    create(SessionInputSchema, {
      id: nextInput++,
      sessionId: sid,
      text,
      receivedAt: timestampFromDate(new Date(Date.now() - minsAgo * MIN)),
      sender: who.sender,
      senderId: who.id ?? "",
      senderSessionId: who.from ?? 0n,
      senderName: from ? nameOf(from) : (who.name ?? ""),
      state: who.state ?? (text.startsWith("/") ? InputState.HANDLED : InputState.ACCEPTED),
    }),
  );
  INPUTS.set(sid, list);
}
input(214n, "Login returns 500 since this morning's deploy. Find out why and fix it.", 299.8, WEB);
input(214n, "Is it only prod, or staging too?", 299.5, TG);
input(214n, "Release train needs this fix by 16:00. Tell me if it slips.", 250, FROM_TRAIN);
input(214n, "/status", 75, WEB);
input(214n, "Hourly check: is the auth error rate back under 0.1%?", 65, SCHED);
input(214n, "CI on #189: 2 of 3 checks green, lint still running.", 9, { sender: InputSender.APP, id: "ci-bot", name: "CI bot" });
input(214n, "/model gpt-9", 30, { ...TG, state: InputState.REJECTED });
input(214n, "Also bump the changelog for 2.41.1.", 13, { ...FROM_TRAIN, state: InputState.CANCELLED });
input(214n, "Ping me on Telegram when CI is green.", 7, WEB);
input(214n, "Status of the fix? The train leaves in 40 minutes.", 2, { ...FROM_TRAIN, state: InputState.PENDING });
// Fix flaky TestSettlement: inputs denser than its rows, so both lists page.
for (let i = 0; i < 360; i++) {
  const who = [SCHED, FROM_TRAIN, WEB, TG][i % 4];
  input(212n, i % 4 === 2 ? `Run ${i}: keep going, report the rate.` : `Ping ${i}: still flaky?`, 2900 - i * 8, who);
}
input(212n, "/status", 96, WEB);
input(270n, "Try pool_max_conns=32 on the staging replica and measure p99.", 50, WEB);
input(202n, "Watch Fix login 500 and the rate limiter test; tell me when either needs me.", 16, TG);

type MockSub = {
  sessionId: bigint;
  parentId: bigint;
  depth: number;
  description: string;
  agentType: string;
  model: string;
  state: SubagentState;
  background: boolean;
  created: number;
  rounds: MockRound[];
  result: string;
};
/** Minutes ago for times; ids of the root's output rows for anchors. */
type MockRound = {
  start: SubagentRoundStart;
  end: SubagentRoundEnd;
  started?: number;
  ended?: number;
  background?: boolean;
  reconstructed?: boolean;
  incomplete?: boolean;
  from?: bigint;
  fromOut?: bigint;
  fromRound?: bigint;
  toOut?: bigint;
  toRound?: bigint;
};
const END_OF: Record<number, SubagentRoundEnd> = {
  [SubagentState.QUEUED]: SubagentRoundEnd.OPEN,
  [SubagentState.RUNNING]: SubagentRoundEnd.OPEN,
  [SubagentState.COMPLETED]: SubagentRoundEnd.COMPLETED,
  [SubagentState.FAILED]: SubagentRoundEnd.FAILED,
  [SubagentState.STOPPED]: SubagentRoundEnd.STOPPED,
  [SubagentState.KILLED]: SubagentRoundEnd.KILLED,
};
/** One spawn round with times and no anchors, for the subagents of the older demo sessions. */
const spawned = (state: SubagentState, created: number, finished?: number): MockRound[] => [
  { start: SubagentRoundStart.SPAWN, end: END_OF[state], started: created, ended: finished },
];
const SUBS: MockSub[] = [
  { sessionId: 300n, parentId: 214n, depth: 1, description: "read golang-jwt changelog", agentType: "explore", model: "sonnet-5.5", state: SubagentState.COMPLETED, background: false, created: 250, rounds: spawned(SubagentState.COMPLETED, 250, 249), result: "v5.3 no longer fills MapClaims when validation fails with ErrTokenExpired (#412)." },
  { sessionId: 301n, parentId: 214n, depth: 1, description: "reproduce login on staging", agentType: "browser", model: "gemini-3.8-flash", state: SubagentState.FAILED, background: false, created: 245, rounds: spawned(SubagentState.FAILED, 245, 244), result: "The staging gateway did not answer within 60 s: 504 Gateway Timeout." },
  { sessionId: 302n, parentId: 214n, depth: 1, description: "trace token refresh", agentType: "general", model: "sonnet-5.5", state: SubagentState.RUNNING, background: true, created: 19, rounds: spawned(SubagentState.RUNNING, 19), result: "" },
  { sessionId: 303n, parentId: 302n, depth: 2, description: "map callers of Refresh", agentType: "explore", model: "sonnet-5.5", state: SubagentState.RUNNING, background: false, created: 16, rounds: spawned(SubagentState.RUNNING, 16), result: "" },
  { sessionId: 304n, parentId: 214n, depth: 1, description: "write middleware tests", agentType: "general", model: "opus-5.5", state: SubagentState.RUNNING, background: true, created: 10, result: "",
    rounds: [
      { start: SubagentRoundStart.SPAWN, end: SubagentRoundEnd.COMPLETED, started: 10, ended: 8 },
      { start: SubagentRoundStart.FOLLOW_UP, end: SubagentRoundEnd.OPEN, started: 5 },
    ] },
  { sessionId: 305n, parentId: 201n, depth: 1, description: "check PR description links", agentType: "explore", model: "sonnet-5.5", state: SubagentState.COMPLETED, background: false, created: 30, rounds: spawned(SubagentState.COMPLETED, 30, 29), result: "All three links resolve; INC-2291 is referenced." },
];

// Fix login 500 gets 47 subagents three levels deep, five of them working.
(function moreSubs() {
  const names = ["scan auth middleware", "list jwt call sites", "check token TTL config", "grep panic logs", "read session store", "bisect v2.41.0", "audit refresh tests", "compare staging config", "check rate limiter", "review cache keys", "trace logout path", "diff go.sum", "inspect gateway logs", "verify INC-2291", "check metrics", "read admin impersonate"];
  let id = 310n;
  let n = 0;
  const mk = (parentId: bigint, depth: number, created: number, state = SubagentState.COMPLETED): bigint => {
    const run = state === SubagentState.RUNNING;
    SUBS.push({
      sessionId: id, parentId, depth, description: names[n % names.length], agentType: ["explore", "general", "browser"][n % 3],
      model: n % 2 ? "sonnet-5.5" : "opus-5.5", state, background: n % 3 === 0, created, rounds: spawned(state, created, run ? undefined : created - 1),
      result: run ? "" : state === SubagentState.FAILED ? "Exited with an error after 3 retries." : "Nothing unexpected; details in the transcript.",
    });
    n++;
    return id++;
  };
  for (let i = 0; i < 8; i++) {
    const p = mk(214n, 1, 290 - i * 6, i === 3 ? SubagentState.FAILED : SubagentState.COMPLETED);
    for (let j = 0; j < 3; j++) {
      const c = mk(p, 2, 289 - i * 6 - j);
      if (i % 2 === 0 && j === 0) [0, 1].forEach((k) => mk(c, 3, 288 - i * 6 - k));
    }
  }
  mk(303n, 3, 8, SubagentState.RUNNING);
  mk(304n, 2, 7, SubagentState.RUNNING);
})();

// Guard expired tokens: the rounds story for the spine. Seeded in time order after the id reshuffle, so ids hold.
(function roundsStory() {
  const R = 218n;
  const S_ = SubagentRoundStart;
  const E_ = SubagentRoundEnd;
  const o: Record<string, bigint> = {};
  // Older history than the first page: a background round handed out there returns inside the loaded page.
  add(R, OutputType.SESSION_OPENED, "", 402);
  for (let i = 0; i < 96; i++) {
    const t = 400 - i * 1.65;
    if (i % 8 === 7) add(R, M, `Schema pass ${(i + 1) / 8}: ${(i + 1) * 3} tables mapped, nothing unexpected yet.`, t);
    else o["h" + i] = addStep(R, step(i % 3 ? "" : `Mapping billing tables, pass ${i}.`, i === 4 ? "task: `index billing schemas`" : `read: \`migrations/00${10 + i}_billing.sql\``), t);
  }
  o.fa1 = addStep(R, step("", "bash: `kubectl -n prod logs deploy/billing-api --since=6h`", "grep: `status=500`"), 229.5);
  o.fa2 = addStep(R, step("The panic is somewhere in refresh. First, how the session store works.", "task: `read session store`"), 229);
  o.fa3 = addStep(R, step("", "read: `internal/auth/refresh.go`"), 228.5);
  o.fa4 = addStep(R, step("", "bash: `curl -s -XPOST localhost:8080/auth/refresh -H \"Authorization: Bearer $EXPIRED\"`"), 228);
  o.fa5 = addStep(R, step("Reproduced. Where the nil comes from is a job for a helper in the background.", "task: `trace token refresh`"), 227);
  add(R, M, "Reproduced it: `POST /auth/refresh` with an expired token panics in `mw/auth.go:88` on a nil claims map.\n\n**trace token refresh** is looking in the background for where the nil comes from. We can keep talking; its result comes back here.", 226.5);
  addStep(R, step("Checking staging over the same six hours.", "bash: `kubectl -n staging logs deploy/billing-api --since=6h`"), 223.8);
  addStep(R, step("", "read: `deploy/staging/values.yaml`", "read: `deploy/prod/values.yaml`"), 223.5);
  addStep(R, step("", "mcp__sentry__list_issue_events: `project:billing-api transaction:/auth/refresh`"), 223);
  add(R, M, "Only prod. Staging's access token lives 24 h, so an expired one never reaches the parser; on prod the TTL is 15 min.", 222.5);
  o.fc1 = addStep(R, step("trace token refresh is back: jwt v5.3 returns the token without claims on ErrTokenExpired.", "edit: `internal/http/mw/auth.go`", "bash: `go test ./internal/http/mw/`"), 219);
  addStep(R, step("", "bash: `gh pr create --title \"fix(auth): guard nil claims on expired token\"`"), 218.5);
  add(R, M, "Cause found: after the `golang-jwt` bump to v5.3 the parser returns a token without claims on `ErrTokenExpired`, and `mw/auth.go:88` writes `exp` into them. Guard and regression test are in **PR #189**.", 218);
  o.fd1 = addStep(R, step("", "send_to_subagent: `trace token refresh`"), 213.8);
  add(R, M, "Passed it to the same helper: **trace token refresh** continues with its own context, its second round. It called **read golang-jwt source** itself to check the parser.", 213.5);
  addStep(R, step("", "bash: `gh pr view 189 --json body`"), 209.8);
  addStep(R, step("", "bash: `gh pr edit 189 --body-file pr.md`"), 209.5);
  add(R, M, "Added the INC-2291 link to the PR #189 description.", 209.3);
  o.ff1 = addStep(R, step("Three more Refresh callers; two write into Claims unchecked.", "read: `internal/ws/handshake.go`"), 205.8);
  o.ff2 = addStep(R, step("Three independent jobs, handing them out in parallel.", "task: `fix ws handshake`", "task: `fix admin impersonate`", "task: `write middleware tests`"), 205);
  o.ff3 = addStep(R, step("", "task: `review cache keys`", "task: `reproduce on staging`"), 204.8);
  add(R, M, "Handed the work to five helpers, all in the background:\n\n- **fix ws handshake** and **fix admin impersonate**: the same guard in two places\n- **write middleware tests**: a table of expired-token cases\n- **review cache keys**: whether keys expire with the token\n- **reproduce on staging**: check the fix on a live environment", 204.5);
  o.fz1 = addStep(R, step("reproduce on staging failed: the service account cannot reach the staging namespace.", "todo: `staging repro blocked`"), 200.8);
  addStep(R, step("", "send_to_subagent: `stop review cache keys`"), 199.2);
  add(R, M, "Ok: staging is skipped and review cache keys is stopped. The other three keep working.", 199);
  o.fh1 = addStep(R, step("", "bash: `git fetch origin`", "bash: `git merge --ff-only helper/ws`"), 193.2);
  o.fh2 = addStep(R, step("", "bash: `git merge --ff-only helper/admin`", "bash: `git push`"), 191.2);
  addStep(R, step("", "bash: `gh pr checks 189`"), 190.8);
  add(R, M, "Two of three are in: both fixes are pushed to PR #189 and CI is green. **write middleware tests** is still working; when it returns I'll add its tests to the same PR.", 190.5);

  input(R, "Login returns 500 after this morning's deploy. Find out why and fix it.", 230, WEB);
  input(R, "Is it only prod, or staging too?", 224, TG);
  input(R, "Who else calls Refresh? Let the same agent check the other calls, it has the context.", 214, WEB);
  input(R, "And add the INC-2291 link to the PR.", 210, WEB);
  input(R, "Don't touch staging. And stop review cache keys.", 199.5, TG);

  const sub = (sessionId: bigint, description: string, agentType: string, model: string, state: SubagentState, background: boolean, rounds: MockRound[], result: string, parentId = R, depth = 1) =>
    SUBS.push({ sessionId, parentId, depth, description, agentType, model, state, background, created: rounds[0].started ?? 300, rounds, result });
  const C = SubagentState.COMPLETED;
  sub(410n, "index billing schemas", "explore", "sonnet-5.5", C, true, [{ start: S_.SPAWN, end: E_.COMPLETED, started: 393.4, ended: 231, fromOut: o.h4, toOut: o.fa1 }], "41 billing tables indexed; sessions and refresh tokens live outside the billing schema.");
  sub(401n, "read session store", "explore", "sonnet-5.5", C, false, [{ start: S_.SPAWN, end: E_.COMPLETED, started: 229, ended: 228.6, fromOut: o.fa2, toOut: o.fa3 }], "Sessions live in Redis under sess:{uid}; refresh reads the token from the cookie and calls mw.Refresh.");
  sub(402n, "trace token refresh", "general", "sonnet-5.5", C, true, [
    { start: S_.SPAWN, end: E_.COMPLETED, started: 227, ended: 219.5, fromOut: o.fa5, toOut: o.fc1 },
    { start: S_.FOLLOW_UP, end: E_.COMPLETED, started: 213.8, ended: 206, fromOut: o.fd1, toOut: o.ff1 },
  ], "Three more Refresh calls: cache.go is safe, ws/handshake.go and admin/impersonate.go write into Claims unchecked.");
  sub(403n, "read golang-jwt source", "explore", "sonnet-5.5", C, false, [{ start: S_.SPAWN, end: E_.COMPLETED, started: 213.6, ended: 209.9, from: 402n, fromRound: 2n, toRound: 2n }], "In v5.3 ParseWithClaims returns a token with Claims == nil on ErrTokenExpired.", 402n, 2);
  sub(404n, "fix ws handshake", "general", "opus-5.5", C, true, [{ start: S_.SPAWN, end: E_.COMPLETED, started: 205, ended: 193.5, fromOut: o.ff2, toOut: o.fh1 }], "Guard added in ws/handshake.go, package tests green.");
  sub(405n, "fix admin impersonate", "general", "opus-5.5", C, true, [{ start: S_.SPAWN, end: E_.COMPLETED, started: 205, ended: 191.5, fromOut: o.ff2, toOut: o.fh2 }], "Guard in admin/impersonate.go; removed a dead branch on the way.");
  sub(406n, "write middleware tests", "general", "opus-5.5", SubagentState.RUNNING, true, [{ start: S_.SPAWN, end: E_.OPEN, started: 205, fromOut: o.ff2 }], "");
  sub(407n, "review cache keys", "explore", "sonnet-5.5", SubagentState.STOPPED, true, [{ start: S_.SPAWN, end: E_.STOPPED, started: 204.8, ended: 199.1, fromOut: o.ff3, incomplete: true }], "");
  sub(408n, "reproduce on staging", "general", "sonnet-5.5", SubagentState.FAILED, true, [{ start: S_.SPAWN, end: E_.FAILED, started: 204.8, ended: 201, fromOut: o.ff3, toOut: o.fz1 }], "kubectl: forbidden. The service account has no access to namespace staging.");
  sub(409n, "check token TTL config", "explore", "sonnet-5.5", C, false, [{ start: S_.UNRECORDED, end: E_.COMPLETED, reconstructed: true }], "Access TTL is 15 min on prod, 24 h on staging.");
})();

// Two foreground subagents from one step, the first with a nested child: live in 271, finished in 272.
(function nestedStory() {
  const S_ = SubagentRoundStart;
  const E_ = SubagentRoundEnd;
  const C = SubagentState.COMPLETED;
  const W = SubagentState.RUNNING;
  const ask = "Find the height of the Zugspitze and the length of the Rhine. Use a subagent for each, and let the first spawn its own.";
  const sub = (sessionId: bigint, parentId: bigint, depth: number, description: string, state: SubagentState, round: MockRound, result = "") =>
    SUBS.push({ sessionId, parentId, depth, description, agentType: "general", model: "google/gemini-4-neon", state, background: false, created: round.started ?? 0, rounds: [round], result });
  input(272n, ask, 6.2, WEB);
  const f = addStep(272n, step("", "task: `Spawn nested subagent search`", "task: `Search Zugspitze height`"), 6);
  add(272n, M, "The Zugspitze is **2,962 m** high and the Rhine is about **1,233 km** long.", 3);
  sub(423n, 272n, 1, "Spawn nested subagent search", C, { start: S_.SPAWN, end: E_.COMPLETED, started: 5.9, ended: 3.4, fromOut: f, toOut: f }, "The Rhine is about 1,233 km long.");
  sub(424n, 272n, 1, "Search Zugspitze height", C, { start: S_.SPAWN, end: E_.COMPLETED, started: 5.9, ended: 4.6, fromOut: f, toOut: f }, "The Zugspitze is 2,962 m high.");
  sub(425n, 423n, 2, "Search length of Rhine", C, { start: S_.SPAWN, end: E_.COMPLETED, started: 5.5, ended: 3.6, from: 423n, fromRound: 1n, toRound: 1n }, "About 1,233 km.");
  input(271n, ask, 1.4, WEB);
  const g = addStep(271n, step("", "task: `Spawn nested subagent search`", "task: `Search Zugspitze height`"), 1.2);
  sub(420n, 271n, 1, "Spawn nested subagent search", W, { start: S_.SPAWN, end: E_.OPEN, started: 1.1, fromOut: g });
  sub(421n, 271n, 1, "Search Zugspitze height", W, { start: S_.SPAWN, end: E_.OPEN, started: 1.1, fromOut: g });
  sub(422n, 420n, 2, "Search length of Rhine", W, { start: S_.SPAWN, end: E_.OPEN, started: 0.8, from: 420n, fromRound: 1n });
})();

// Subagent conversations: what ListSubagentMessages serves. Minutes ago for times; ids ascend per subagent.
type MockMsg = {
  role: SubagentMessageRole;
  text?: string;
  calls?: [string, string][];
  tool?: string;
  err?: boolean;
  compacted?: boolean;
  round: number;
  at: number;
};
const CONV = new Map<bigint, MockMsg[]>();
const U = SubagentMessageRole.USER;
const A = SubagentMessageRole.ASSISTANT;
const T = SubagentMessageRole.TOOL;
/** One assistant step and the results of its calls: [name, argument, result, error?]. */
function said(out: MockMsg[], round: number, at: number, text: string, calls: [string, string, string, boolean?][], compacted?: boolean) {
  out.push({ role: A, text, calls: calls.map(([n, a]) => [n, a]), round, at, compacted });
  calls.forEach(([n, , res, err], i) => out.push({ role: T, tool: n, text: res, err, round, at: at - 0.05 * (i + 1), compacted }));
}

(function trace() {
  const m: MockMsg[] = [];
  m.push({ role: U, round: 1, at: 227, compacted: true, text: "Find where the nil claims map comes from on POST /auth/refresh with an expired token. The panic is at internal/http/mw/auth.go:88. Read the refresh path end to end, check what golang-jwt returns on ErrTokenExpired since the bump to v5.3 this morning, and report the exact cause with file and line. Do not edit anything." });
  said(m, 1, 226.8, "Starting from the panic site.", [["read", "internal/http/mw/auth.go", "80\tclaims := tok.Claims.(jwt.MapClaims)\n…\n88\tclaims[\"exp\"] = time.Now().Add(ttl).Unix()"]], true);
  said(m, 1, 226.4, "", [["grep", "ParseWithClaims", "internal/auth/refresh.go:41: tok, err := jwt.ParseWithClaims(raw, jwt.MapClaims{}, keyFunc)\ninternal/ws/handshake.go:63: …\ninternal/admin/impersonate.go:29: …"], ["read", "internal/auth/refresh.go", "38\tfunc Refresh(raw string) (*jwt.Token, error) {\n41\t\ttok, err := jwt.ParseWithClaims(raw, jwt.MapClaims{}, keyFunc)\n42\t\tif errors.Is(err, jwt.ErrTokenExpired) { return tok, nil }"]], true);
  said(m, 1, 225.9, "The expired branch returns the token as is. What does v5.3 put in it?", [["bash", "go doc github.com/golang-jwt/jwt/v5 ParseWithClaims", "go: cannot find module providing package github.com/golang-jwt/jwt/v5: GOFLAGS=-mod=vendor; vendor directory is out of date", true]], true);
  said(m, 1, 225.5, "", [["bash", "go mod vendor && go doc github.com/golang-jwt/jwt/v5 ParseWithClaims", "func ParseWithClaims(tokenString string, claims Claims, keyFunc Keyfunc, options ...ParserOption) (*Token, error)"]], true);
  m.push({ role: SubagentMessageRole.SUMMARY, round: 1, at: 224, text: "Refresh path read: `mw/auth.go:88` writes `exp` into `tok.Claims` asserted as `MapClaims`; `auth/refresh.go:42` returns the token unchanged on `ErrTokenExpired`. Vendor directory was stale and is refreshed. Still open: what v5.3 leaves in `Claims` on expiry." });
  said(m, 1, 223.6, "Checking the v5.3 changelog and parser.", [["webfetch", "https://github.com/golang-jwt/jwt/releases/tag/v5.3.0", "v5.3.0: ParseWithClaims no longer populates claims when validation fails (#412)."]]);
  said(m, 1, 222.4, "", [["bash", "go test ./internal/auth/ -run TestRefreshExpired", "--- FAIL: TestRefreshExpired (0.00s)\npanic: assignment to entry in nil map [recovered]\n\tinternal/http/mw/auth.go:88 +0x1c4\nFAIL\tbilling-api/internal/auth\t0.012s", true]]);
  m.push({ role: A, round: 1, at: 219.6, text: "**Cause:** since golang-jwt v5.3, `ParseWithClaims` returns the token with `Claims == nil` on `ErrTokenExpired` (#412). `internal/auth/refresh.go:42` passes that token on, and `internal/http/mw/auth.go:88` writes `exp` into the nil map.\n\nReproduced with `TestRefreshExpired`: it panics at the same line." });
  m.push({ role: U, round: 2, at: 213.8, text: "Who else calls Refresh or ParseWithClaims? Check each call for the same nil-claims write. You have the context; same rules, no edits." });
  said(m, 2, 213.6, "Three callers from the grep earlier. One subagent reads the upstream parser to confirm the nil case while I check the callers.", [["task", "read golang-jwt source", "Spawned subagent 403 in the foreground."]]);
  said(m, 2, 209.8, "", [["read", "internal/cache/cache.go", "112\tif claims, ok := tok.Claims.(jwt.MapClaims); ok { … }"], ["read", "internal/ws/handshake.go", "63\ttok, _ := jwt.ParseWithClaims(raw, jwt.MapClaims{}, keyFunc)\n66\ttok.Claims.(jwt.MapClaims)[\"sid\"] = sid"]]);
  said(m, 2, 208.9, "", [["read", "internal/admin/impersonate.go", "open internal/admin/impersonate.go: no such file or directory", true], ["glob", "internal/**/impersonat*.go", "internal/http/admin/impersonate.go"]]);
  said(m, 2, 208.2, "", [["read", "internal/http/admin/impersonate.go", "29\ttok, err := jwt.ParseWithClaims(…)\n31\ttok.Claims.(jwt.MapClaims)[\"act\"] = admin.ID"]]);
  m.push({ role: A, round: 2, at: 206.1, text: "Three more callers:\n\n- `internal/cache/cache.go:112` is safe: it checks the assertion.\n- `internal/ws/handshake.go:66` and `internal/http/admin/impersonate.go:31` write into `Claims` unchecked and panic the same way on an expired token.\n\n**read golang-jwt source** confirmed: in v5.3 `ParseWithClaims` returns `Claims == nil` on `ErrTokenExpired`." });
  CONV.set(402n, m);
})();

(function tests() {
  const m: MockMsg[] = [];
  m.push({ role: U, round: 1, at: 205, text: "Write table tests for the auth middleware covering expired, malformed and missing tokens, plus the nil-claims case from PR #189. Run them and report." });
  said(m, 1, 204.6, "Looking at the existing middleware tests first.", [["glob", "internal/http/mw/*_test.go", "internal/http/mw/auth_test.go\ninternal/http/mw/ratelimit_test.go"], ["read", "internal/http/mw/auth_test.go", "func TestAuthValid(t *testing.T) { … }"]]);
  said(m, 1, 203.8, "", [["write", "internal/http/mw/auth_expired_test.go", "wrote 74 lines"]]);
  said(m, 1, 203.1, "", [["bash", "go test ./internal/http/mw/ -run TestAuthExpired", "--- FAIL: TestAuthExpired/malformed (0.00s)\n    auth_expired_test.go:41: got 500, want 401", true]]);
  said(m, 1, 202.5, "Malformed tokens return 500: the middleware does not map ErrTokenMalformed. Adding that case to the guard's test table, not changing the handler.", [["edit", "internal/http/mw/auth_expired_test.go", "1 replacement"]]);
  m.push({ role: A, round: 1, at: 202, calls: [["bash", "go test ./internal/http/mw/ -run TestAuthExpired -count=1"]] });
  CONV.set(406n, m);
})();

/** The live subagent keeps working in the mock: a new step every few seconds, up to a few. */
const LIVE_SUB: [string, string, string, boolean?][] = [
  ["bash", "go test ./internal/http/mw/ -count=1", "ok  \tbilling-api/internal/http/mw\t0.031s"],
  ["read", "internal/http/mw/ratelimit_test.go", "func TestRateLimit(t *testing.T) { … }"],
  ["bash", "go vet ./internal/http/mw/", "internal/http/mw/auth_expired_test.go:12:2: unused variable cases", true],
  ["edit", "internal/http/mw/auth_expired_test.go", "1 replacement"],
];
let liveSubAt = Date.now();
function growLive(id: bigint) {
  const m = CONV.get(id);
  if (!m || id !== 406n || !LIVE_SUB.length || Date.now() - liveSubAt < 5000) return;
  liveSubAt = Date.now();
  const last = m[m.length - 1];
  if (last.role === A && last.calls) m.push({ role: T, tool: last.calls[0][0], text: "ok  \tbilling-api/internal/http/mw\t0.024s", round: 1, at: 0.05 });
  const [n, a] = LIVE_SUB.shift()!;
  m.push({ role: A, text: "", calls: [[n, a]], round: 1, at: 0.02 });
}

/** A short conversation for subagents with no written one: the task, a step, and the result if any. */
function convOf(s: MockSub): MockMsg[] {
  const have = CONV.get(s.sessionId);
  if (have) return have;
  const t = s.rounds[0]?.started ?? s.created;
  const m: MockMsg[] = [{ role: U, round: 1, at: t, text: s.description[0].toUpperCase() + s.description.slice(1) + "." }];
  said(m, 1, t - 0.2, "", [["grep", s.description.split(" ").pop() ?? "", "3 matches"]]);
  if (s.state === SubagentState.FAILED) said(m, 1, t - 0.4, "", [["bash", "kubectl get pods -n staging", s.result || "error", true]]);
  if (s.result && s.state !== SubagentState.FAILED) m.push({ role: A, round: 1, at: t - 0.6, text: s.result });
  if (s.state === SubagentState.RUNNING) m.push({ role: A, round: 1, at: t - 0.6, calls: [["read", "internal/auth/refresh.go"]] });
  CONV.set(s.sessionId, m);
  return m;
}

function convMessages(s: MockSub) {
  growLive(s.sessionId);
  let tc = 0;
  return convOf(s).map((x, i) => {
    const id = s.sessionId * 1000n + BigInt(i + 1);
    return create(SubagentMessageSchema, {
      id,
      createdAt: ago(x.at),
      role: x.role,
      text: x.text ?? "",
      toolCalls: (x.calls ?? []).map(([name, argument]) => ({ id: `c${s.sessionId}-${++tc}`, name, argument })),
      toolName: x.tool ?? "",
      toolCallId: x.role === T ? `c${s.sessionId}-${pairOf(convOf(s), i)}` : "",
      toolError: !!x.err,
      compacted: !!x.compacted,
      round: BigInt(x.round),
    });
  });
}

/** Which call (counted from 1 across the conversation) the tool result at i answers: results follow their step in order. */
function pairOf(m: MockMsg[], i: number): number {
  let calls = 0;
  let k = i;
  while (k > 0 && m[k - 1].role === T) k--;
  for (let j = 0; j < k; j++) calls += m[j].calls?.length ?? 0;
  return calls - (m[k - 1]?.calls?.length ?? 0) + (i - k) + 1;
}

function latestCall(s: MockSub) {
  if (s.state !== SubagentState.RUNNING) return undefined;
  const c = convOf(s).findLast((x) => x.calls?.length)?.calls?.at(-1);
  return c ? { id: "", name: c[0], argument: c[1] } : undefined;
}

const LIVE_LINES: [string, OutputKind][] = [
  [step("", "bash: `go test ./internal/http/mw/ -run TestAuthExpired`"), OutputKind.STEP],
  [step("Tests pass. Updating the PR body.", "mcp__github__update_pull_request: `pilat/billing-api#189 body`"), OutputKind.STEP],
  ["Middleware tests are in: 4 new cases, all green.", OutputKind.ANSWER],
  [step("", "bash: `gh pr checks 189`"), OutputKind.STEP],
  ["PR description now links INC-2291 and lists the two guarded paths.", OutputKind.ANSWER],
];

const MODELS = [
  { id: "opus-5.5", name: "opus-5.5", displayName: "Claude Opus 5.5", effortLevels: ["low", "medium", "high"], defaultEffort: "high" },
  { id: "sonnet-5.5", name: "sonnet-5.5", displayName: "Claude Sonnet 5.5", effortLevels: ["low", "medium", "high"], defaultEffort: "medium" },
  { id: "gpt-6.1-terra", name: "gpt-6.1-terra", displayName: "gpt-6.1-terra", effortLevels: [], defaultEffort: "" },
  { id: "gemini-3.8-flash", name: "gemini-3.8-flash", displayName: "gemini-3.8-flash", effortLevels: [], defaultEffort: "" },
];

function sleep(ms: number, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const t = setTimeout(resolve, ms);
    signal.addEventListener("abort", () => {
      clearTimeout(t);
      reject(new ConnectError("aborted", Code.Canceled));
    });
  });
}

function summary(r: Root) {
  const last = LOG.get(r.id)?.at(-1);
  const lastAt = last?.createdAt ? Number(last.createdAt.seconds) * 1000 : 0;
  const lastIn = INPUTS.get(r.id)?.at(-1)?.receivedAt;
  const inputAt = r.input != null ? now - r.input * MIN : lastIn ? Number(lastIn.seconds) * 1000 : 0;
  return {
    id: r.id,
    name: nameOf(r),
    scheduled: !!r.scheduled,
    projectName: r.project,
    title: r.title,
    workDir: dirOf(r.project),
    temporary: isTemp(r.project),
    model: r.model,
    effort: r.effort,
    status: "active",
    orchestrator: !!r.orch,
    lastActivity: timestampFromDate(new Date(Math.max(lastAt, inputAt))),
    latestOutput: last
      ? { id: last.id, type: last.type, kind: last.kind, preview: last.content.split("\n")[0].slice(0, 200), createdAt: last.createdAt }
      : undefined,
    state: r.error ? RuntimeState.ERROR : r.running ? RuntimeState.RUNNING : RuntimeState.IDLE,
    turnOver: !r.running,
    contextTokens: BigInt(CTX[String(r.id)]?.used ?? 0),
    contextWindow: BigInt(CTX[String(r.id)] ? 200_000 : 0),
  };
}

/* GetSessionStatus: 214 runs (live breakdown, budget, background); 212 and 201 are idle with remembered instructions and tools, 215 idle and never remembered (a remainder); the rest have none. */
const CTX: Record<string, { used: number; cost: number }> = {
  "214": { used: 124_300, cost: 3.12 },
  "212": { used: 88_400, cost: 0.94 },
  "215": { used: 171_200, cost: 5.01 },
  "201": { used: 41_000, cost: 0.37 },
};

function mockParts(r: Root, live: boolean, used: number) {
  const P = ContextPartKind;
  const S = ContextPartSource;
  const conv = [
    [P.SUMMARY, Math.round(used * 0.05)],
    [P.USER_MESSAGES, Math.round(used * 0.04)],
    [P.ASSISTANT_MESSAGES, Math.round(used * 0.18)],
    [P.TOOL_CALLS, Math.round(used * 0.08)],
    [P.TOOL_RESULTS, Math.round(used * 0.38)],
  ];
  if (live)
    return [[P.SYSTEM_PROMPT, 12_100], [P.TOOL_DEFINITIONS, 18_400], ...conv].map(([kind, tokens]) => ({ kind, tokens: BigInt(tokens), source: S.LIVE }));
  const parts = conv.map(([kind, tokens]) => ({ kind, tokens: BigInt(tokens), source: S.STORED, rememberedAt: undefined as ReturnType<typeof ago> | undefined }));
  if (r.id === 215n) {
    const rest = used - conv.reduce((n, [, t]) => n + t, 0);
    return [{ kind: P.UNMEASURED_OVERHEAD, tokens: BigInt(Math.max(0, rest)), source: S.REMAINDER, rememberedAt: undefined }, ...parts];
  }
  const at = ago(r.id === 212n ? 47 : 180);
  return [
    { kind: P.SYSTEM_PROMPT, tokens: 11_800n, source: S.REMEMBERED, rememberedAt: at },
    { kind: P.TOOL_DEFINITIONS, tokens: 17_900n, source: S.REMEMBERED, rememberedAt: at },
    ...parts,
  ];
}

function status(r: Root) {
  const c = CTX[String(r.id)];
  const live = !!r.running && !!c;
  const used = live ? c.used + Math.round(Math.random() * 900) : c?.used ?? 0;
  return {
    sessionId: r.id,
    context: c
      ? {
          usedTokens: BigInt(used),
          windowTokens: 200_000n,
          live,
          outputReserveTokens: 20_000n,
          compactionAtTokens: 160_000n,
          // A len/4 estimate: it does not add up to usedTokens.
          parts: mockParts(r, live, used),
        }
      : undefined,
    promptTokens: BigInt(Math.round((c?.cost ?? 0) * 390_000)),
    completionTokens: BigInt(Math.round((c?.cost ?? 0) * 15_000)),
    cacheReadTokens: BigInt(Math.round((c?.cost ?? 0) * 300_000)),
    costUsd: c?.cost ?? 0,
    budget:
      r.id === 214n
        ? { state: BudgetState.ARMED, generation: 1n, costLimitUsd: 10, costSpentUsd: 3.12, costRemainingUsd: 6.88 }
        : r.id === 215n
          ? { state: BudgetState.FIRED, generation: 1n, costLimitUsd: 5, costSpentUsd: 5.01, costRemainingUsd: 0, firedReason: "cost" }
          : undefined,
    backgroundProcesses:
      live
        ? [
            { id: "bg-7f3a", ownerSessionId: 214n, state: "running", startedAt: ago(12) },
            { id: "bg-81c0", ownerSessionId: 304n, state: "running", startedAt: ago(3) },
          ]
        : [],
    environment: {
      workDir: dirOf(r.project),
      branch: isTemp(r.project) ? "" : r.id === 214n ? "fix/retry-backoff" : "main",
      model: r.model,
      effort: r.effort,
      agentType: r.orch ? "coordinator" : "general",
      orchestrator: !!r.orch,
      sandboxEnabled: true,
      mcpServers: r.id === 214n ? ["github", "sentry", "context7", "tavily", "datadog", "linear", "postgres-readonly"] : ["github"],
    },
    observedAt: timestampFromDate(new Date()),
  };
}

/** `?mock&count`: counts calls per procedure and prints them at 5 s and after the first 30 s refresh. */
function counted(t: Transport): Transport {
  const n: Record<string, number> = {};
  const snap = (label: string) => {
    const total = Object.values(n).reduce((a, b) => a + b, 0);
    const txt = `${label} total=${total} ${JSON.stringify(n)}`;
    console.log("[calls] " + txt);
    let pre = document.getElementById("calls");
    if (!pre) {
      pre = document.createElement("pre");
      pre.id = "calls";
      pre.style.cssText = "position:fixed;z-index:99;left:0;bottom:0;margin:0;background:#fff;color:#000;font:12px monospace;white-space:pre-wrap";
      document.body.appendChild(pre);
    }
    pre.textContent += txt + "\n";
  };
  setTimeout(() => snap("load(5s)"), 5000);
  setTimeout(() => snap("load+refresh(36s)"), 36000);
  const tick = (name: string) => (n[name] = (n[name] ?? 0) + 1);
  return {
    unary: (m, ...a) => (tick(m.name), t.unary(m, ...a)),
    stream: (m, ...a) => (tick(m.name), t.stream(m, ...a)),
  };
}

export function mockTransport(): Transport {
  const t = router();
  return new URLSearchParams(window.location.search).has("count") ? counted(t) : t;
}

function router(): Transport {
  // Pretend this browser read Review PR 188 before its last reply, so one root shows Replied.
  try {
    if (!localStorage.getItem("coagent.seen.188")) localStorage.setItem("coagent.seen.188", "1");
    // As if this browser had already matched one of its sends; the real client learns its id that way.
    if (!localStorage.getItem("coagent.self")) localStorage.setItem("coagent.self", "web");
  } catch {
    // no storage, no Replied
  }
  return createRouterTransport((router) => {
    router.service(DiscoveryService, {
      listProjects: () => ({
        projects: PROJECTS.filter((p) => !p.temporary || ROOTS.some((r) => r.project === p.name && !r.killed)).map((p) => ({
          name: p.name,
          lastActivity: p.last ? ago(p.last) : undefined,
          temporary: !!p.temporary,
        })),
      }),
      listModels: () => ({ models: MODELS }),
      listCommands: (req) => {
        findRoot(req.sessionId);
        return { commands: COMMANDS, skills: SKILLS.map(([name, description]) => ({ text: `/skill ${name}`, argumentHint: "[args]", description, takesArguments: true })) };
      },
      listSpawnFavorites: () => ({ paths: [] }),
      createProject: (req) => {
        let name = req.name;
        if (req.temporary && !name) {
          const d = new Date();
          const p = (n: number) => String(n).padStart(2, "0");
          name = `tmp-${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}-${Math.random().toString(16).slice(2, 6)}`;
        }
        if (!name) throw new ConnectError("name is required", Code.InvalidArgument);
        if (!PROJECTS.some((p) => p.name === name)) PROJECTS.push({ name, last: 0, temporary: req.temporary });
        return { path: dirOf(name), name };
      },
    });
    router.service(SessionService, {
      listSessions: (req) => {
        const all = ROOTS.filter((r) => !r.killed)
          .map(summary)
          .sort((a, b) => Number((b.lastActivity?.seconds ?? 0n) - (a.lastActivity?.seconds ?? 0n)) || Number(b.id - a.id));
        let from = 0;
        if (req.beforeActivity) {
          const i = all.findIndex((x) => x.id === req.beforeId);
          from = i < 0 ? all.length : i + 1;
        }
        const page = req.limit ? all.slice(from, from + req.limit) : all.slice(from);
        return { sessions: page, hasMore: from + page.length < all.length };
      },
      setOrchestratorMode: (req) => {
        const r = findRoot(req.sessionId);
        const changed = !!r.orch !== req.on;
        r.orch = req.on;
        return { changed };
      },
      setSessionTitle: (req) => {
        findRoot(req.sessionId).title = req.title.trim();
        return {};
      },
      setSessionModel: (req) => {
        const r = findRoot(req.sessionId);
        r.model = req.model;
        r.effort = req.effort;
        return {};
      },
      sendInput: (req) => {
        const r = findRoot(req.sessionId);
        r.input = 0;
        input(r.id, req.text, 0, WEB);
        HINTS.forEach((f) => f(r.id));
        if (req.text.startsWith("/status")) {
          setTimeout(() => add(r.id, M, "## Session progress\n\n📊 **Session Status**\n\n🧠 Model: " + r.model + "\n💬 Turns: 1", 0, OutputKind.NOTICE), 300);
          return {};
        }
        r.running = true;
        setTimeout(() => {
          add(r.id, M, `Got it: "${req.text.slice(0, 80)}". (mock reply)`, 0);
          r.running = false;
        }, 2500);
        return {};
      },
      listInputs: (req) => {
        const all = INPUTS.get(req.sessionId) ?? [];
        const n = Math.min(Math.max(req.limit, 1), 100);
        const below = req.beforeId ? all.filter((x) => x.id < req.beforeId) : all;
        return { inputs: below.slice(-n), hasMore: below.length > n };
      },
      stopSession: (req) => {
        findRoot(req.sessionId).running = false;
        return { sessionId: req.sessionId };
      },
      killSession: (req) => {
        const r = findRoot(req.sessionId);
        r.killed = true;
        r.running = false;
        add(r.id, OutputType.SESSION_CLOSED, "", 0);
        return { sessionId: req.sessionId };
      },
      createSession: (req) => {
        const project = req.workDir.split("/").filter(Boolean).pop() ?? "project";
        if (project.startsWith("tmp-") && new URLSearchParams(window.location.search).has("failcreate"))
          throw new ConnectError("mock: session creation failed", Code.Unavailable);
        const id = nextId++;
        ROOTS.push({ id, project, title: "", model: req.model || "opus-5.5", effort: "high", input: 0 });
        const pj = PROJECTS.find((p) => p.name === project);
        if (pj) pj.last = 0.01;
        add(id, OutputType.SESSION_OPENED, "", 0);
        return { sessionId: id };
      },
      getSessionStatus: (req) => status(findRoot(req.sessionId)),
      listSubagents: (req) => ({
        subagents: SUBS.filter((s) => {
          let p = s.parentId;
          while (p !== req.sessionId) {
            const up = SUBS.find((x) => x.sessionId === p);
            if (!up) return false;
            p = up.parentId;
          }
          return true;
        }).map((s) => ({
          sessionId: s.sessionId,
          parentId: s.parentId,
          depth: s.depth,
          description: s.description,
          agentType: s.agentType,
          model: s.model,
          state: s.state,
          background: s.background,
          createdAt: ago(s.created),
          resultPreview: s.result,
          latestToolCall: latestCall(s),
          rounds: s.rounds.map((r, i) => ({
            seq: BigInt(i + 1),
            background: r.background ?? s.background,
            reconstructed: !!r.reconstructed,
            start: r.start,
            startedAt: r.started != null ? ago(r.started) : undefined,
            fromSessionId: r.from ?? (r.fromOut ? s.parentId : 0n),
            fromOutputId: r.fromOut ?? 0n,
            fromRound: r.fromRound ?? 0n,
            end: r.end,
            incomplete: !!r.incomplete,
            endedAt: r.ended != null ? ago(r.ended) : undefined,
            deliveredAt: r.toOut || r.toRound ? ago(r.ended ?? 0) : undefined,
            toOutputId: r.toOut ?? 0n,
            toRound: r.toRound ?? 0n,
          })),
        })),
      }),
      listSubagentMessages: (req) => {
        const sub = SUBS.find((x) => x.sessionId === req.subagentId);
        if (!sub) throw new ConnectError(`subagent ${req.subagentId} not found`, Code.FailedPrecondition);
        const all = convMessages(sub);
        const n = Math.min(Math.max(req.limit, 1), 100);
        const below = req.beforeId ? all.filter((m) => m.id < req.beforeId) : all;
        return { messages: below.slice(-n), hasMore: below.length > n };
      },
    });
    router.service(OutputService, {
      listOutput: (req) => {
        const all = LOG.get(req.sessionId) ?? [];
        const n = Math.min(Math.max(req.limit, 1), 100);
        if (req.newest || req.beforeId) {
          const below = req.beforeId ? all.filter((r) => r.id < req.beforeId) : all;
          return { rows: below.slice(-n), hasMore: below.length > n };
        }
        const above = all.filter((r) => r.id > req.afterId);
        return { rows: above.slice(0, n), hasMore: above.length > n };
      },
      tailOutput: async function* (req, ctx) {
        const r = findRoot(req.sessionId);
        let after = req.afterId;
        let sent = 0;
        let lastRunning: boolean | null = null;
        for (;;) {
          for (const x of (LOG.get(r.id) ?? []).filter((x) => x.id > after)) {
            after = x.id;
            yield { event: { case: "output" as const, value: x } };
          }
          if (lastRunning !== !!r.running) {
            lastRunning = !!r.running;
            yield {
              event: {
                case: "state" as const,
                value: { sessionId: r.id, state: r.running ? RuntimeState.RUNNING : RuntimeState.IDLE },
              },
            };
          }
          if (r.killed) return;
          await sleep(1000, ctx.signal);
          if (r.id === 214n && sent < LIVE_LINES.length && Math.random() < 0.12) {
            const [text, kind] = LIVE_LINES[sent++];
            add(r.id, M, text, 0, kind);
          }
        }
      },
      streamSessionEvents: async function* (_req, ctx) {
        const q: bigint[] = [];
        const f = (id: bigint) => q.push(id);
        HINTS.add(f);
        try {
          yield { sessionId: 0n, type: SessionEventType.ACTIVITY };
          for (;;) {
            await sleep(1000, ctx.signal);
            for (const id of q.splice(0)) yield { sessionId: id, type: SessionEventType.ACTIVITY };
            for (const r of ROOTS) if (r.running) yield { sessionId: r.id, type: SessionEventType.HEARTBEAT };
          }
        } finally {
          HINTS.delete(f);
        }
      },
    });
  });
}
