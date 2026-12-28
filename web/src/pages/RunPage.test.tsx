import { afterEach, expect, it, vi } from "vitest";
import { Drawer } from "@mantine/core";
import { create } from "@bufbuild/protobuf";
import { OutputRowSchema, RuntimeState, SessionDetailsSchema, type OutputRow } from "../gen/coagent/v1/coagent_pb";
import { go, type RunPane } from "../lib/route";
import { storedRoot, useDetails } from "../lib/runs";
import { S, saveLocalMsgs } from "../lib/store";
import { Composer } from "../run/Composer";
import { useRunStatus } from "../run/RunFacts";
import { useLog } from "../run/useLog";
import { useSubagents } from "../run/useSubagents";
import { SubagentView } from "../run/SubagentView";
import { render } from "../test/render";
import { RunPage } from "./RunPage";

vi.mock("@mantine/core", async (original) => ({
  ...await original<typeof import("@mantine/core")>(),
  Drawer: vi.fn(({ children }) => <div>{children}</div>),
}));
vi.mock("../lib/route", async (original) => ({
  ...await original<typeof import("../lib/route")>(), go: vi.fn(),
}));
vi.mock("../run/SubagentView", () => ({
  SubagentView: vi.fn(({ id }) => <div>Conversation {id}</div>),
}));
vi.mock("../run/CallView", () => ({ CallView: () => <div>Opened call</div> }));
vi.mock("../lib/runs", async (original) => ({
  ...await original<typeof import("../lib/runs")>(), useDetails: vi.fn(() => ({ details: [], ended: [], error: null })),
}));
vi.mock("../run/useLog", () => ({ useLog: vi.fn() }));
vi.mock("../run/useSubagents", async (original) => ({
  ...await original<typeof import("../run/useSubagents")>(), useSubagents: vi.fn(() => ({ subagents: [], error: "" })),
}));
vi.mock("../run/Composer", async (original) => ({
  ...await original<typeof import("../run/Composer")>(), Composer: vi.fn(() => null),
}));
vi.mock("../run/RunFacts", async (original) => ({
  ...await original<typeof import("../run/RunFacts")>(), useRunStatus: vi.fn(() => ({ status: null, error: "", busy: false })),
}));

function open(ended: boolean, next = 0n, error: string | null = null, pane: RunPane | null = null, rows: OutputRow[] = []) {
  vi.mocked(useLog).mockReturnValue({
    rows, inputs: [], loading: false, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended, error, next, loadEarlier: vi.fn(),
  });
  return render(<RunPage id="1" pane={pane} />);
}
afterEach(() => {
  S.roots.clear();
  localStorage.clear();
  vi.clearAllMocks();
});
it.each([
  { listed: false, ended: true, next: 0n, live: false },
  { listed: true, ended: false, next: 0n, live: true },
  { listed: true, ended: true, next: 2n, live: false },
])("asks the addressed run's agent only while live: $listed, $ended, $next", ({ listed, ended, next, live }) => {
  if (listed) S.roots.set("1", {
    id: 1n, key: "1", title: "Sample", project: "sample", projectDir: "/work/sample",
    model: "local", effort: "", scheduled: false, orch: false, temp: false, at: 0,
    over: true, state: RuntimeState.IDLE, ask: 0, status: "active",
  });
  open(ended, next);
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, live);
  expect(useSubagents).toHaveBeenCalledWith(1n, false, live, ended || !!next);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live, ended: ended || !!next });
});
it("does not label an unlisted run ended or wait on stored details for good", () => {
  vi.mocked(useDetails).mockReturnValueOnce({ details: null, ended: [], error: null });
  expect(open(false)).not.toContain("Ended");
  expect(open(true, 2n)).toContain('href="#/runs/2"');
});
it("shows a refused first read with no actions or further run readers", () => {
  const html = open(false, 0n, "No such run");
  expect(html).toContain("No such run");
  expect(html).not.toContain("Loading…");
  expect(html).not.toContain("Actions on the run");
  expect(Composer).not.toHaveBeenCalled();
  expect(useRunStatus).not.toHaveBeenCalled();
  expect(useSubagents).not.toHaveBeenCalled();
  expect(useDetails).not.toHaveBeenCalled();
});

it("keeps a listed run's head, figures, message box and local messages after a failed first read", () => {
  S.roots.set("1", { ...storedRoot(1n), title: "Listed sample" });
  saveLocalMsgs("1", [{
    ikey: "unsent", text: "Unsent local text", status: "failed", error: "Offline", after: "0", at: 0,
  }]);
  const html = open(false, 0n, "Daemon is restarting");
  expect(html).toContain("Listed sample");
  expect(html).toContain("Status");
  expect(html).toContain("Daemon is restarting");
  expect(html).toContain("Unsent local text");
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, true);
  expect(useSubagents).toHaveBeenCalledWith(1n, false, true, false);
  expect(useDetails).toHaveBeenCalled();
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live: true, ended: false });
});

it("waits for the first log read before mounting the other readers", () => {
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: true, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(),
  });
  expect(render(<RunPage id="1" />)).toContain("Loading the conversation…");
  expect(useDetails).not.toHaveBeenCalled();
  expect(useSubagents).not.toHaveBeenCalled();
  expect(useRunStatus).not.toHaveBeenCalled();
});

it("draws a listed run's head and usable box while the log is loading", () => {
  S.roots.set("1", { ...storedRoot(1n), title: "Listed while loading" });
  saveLocalMsgs("1", [{ ikey: "draft", text: "Own unsent message", status: "failed", error: "Offline", at: 0, after: "0" }]);
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: true, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(),
  });
  const html = render(<RunPage id="1" />);
  expect(html).toContain("Listed while loading");
  expect(html).toContain("Loading the conversation…");
  expect(html).toContain("Own unsent message");
  expect(vi.mocked(Composer).mock.calls.at(-1)![0]).toMatchObject({ live: true, ended: false });
});

it("ends a stored killed run even when the tail refuses its replacement chain", () => {
  vi.mocked(useDetails).mockReturnValueOnce({
    details: [create(SessionDetailsSchema, { id: 1n, title: "Old run", killed: true })], ended: [], error: null,
  });
  const html = open(false, 0n, "session replacement chain too deep", { kind: "process", id: "sample-process" }, [create(OutputRowSchema, { id: 1n, sessionId: 1n })]);
  expect(html).toContain("Old run");
  expect(html).toContain("Ended");
  expect(html).toContain("Read the output");
  expect(html).not.toContain("Loading…");
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, false);
  expect(vi.mocked(Composer).mock.calls.at(-1)![0]).toMatchObject({ ended: true, live: false });
});

it("keeps an ended address read-only even when its replacement is listed live", () => {
  S.roots.set("2", storedRoot(2n));
  open(true, 2n);
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, false);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live: false, ended: true });
});

it("keeps a subagent's conversation mounted and inert under its opened call", () => {
  const html = open(false, 0n, null, { kind: "call", owner: "12", id: "read" });
  expect(SubagentView).toHaveBeenCalledWith(expect.objectContaining({ id: "12" }), undefined);
  expect(html).toContain('inert=""');
  expect(html).toContain("Opened call");
});

it.each([
  { owner: "1", pane: null },
  { owner: "12", pane: { kind: "subagent", id: "12" } },
])("closes a call by its address even without a subagent list: $owner", ({ owner, pane }) => {
  open(false, 0n, null, { kind: "call", owner, id: "read" });
  vi.mocked(Drawer).mock.calls.at(-1)![0].onClose();
  expect(go).toHaveBeenCalledExactlyOnceWith({ page: "run", id: "1", pane });
});
