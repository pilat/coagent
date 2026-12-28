import { create } from "@bufbuild/protobuf";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  InputSender,
  ListModelsResponseSchema,
  ListProjectsResponseSchema,
  ListSessionsResponseSchema,
  OutputKind,
  OutputPreviewSchema,
  OutputType,
  RuntimeState,
  SessionEventType,
  StreamSessionEventsResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import { markSeen, needs, saveLocalMsgs, stateOf, type Root } from "./store";

const KEY = "1";

function root(over: Partial<Root> = {}): Root {
  return {
    id: 1n,
    key: KEY,
    name: "",
    project: "p",
    projectDir: "/w",
    title: "t",
    scheduled: false,
    workDir: "/w",
    model: "",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    latest: create(OutputPreviewSchema, { id: 10n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "done" }),
    at: 0,
    state: RuntimeState.IDLE,
    ctx: 0,
    win: 0,
    ask: InputSender.HUMAN,
    askFrom: 0n,
    ...over,
  };
}

const failSend = () => saveLocalMsgs(KEY, [{ ikey: "a", text: "hi", at: 0, after: "0", status: "failed", error: "boom" }]);

beforeEach(() => {
  localStorage.clear();
});

describe("stateOf", () => {
  it("keeps a sent file notice working until the turn answers", () => {
    markSeen(KEY, 9n);
    const latest = create(OutputPreviewSchema, {
      id: 10n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, preview: "📎 report_.txt (10B) → /copy/report_.txt",
    });
    expect(needs(root({ latest, over: false }))).toBe(false);
    expect(stateOf(root({ latest, over: false })).k).toBe("working");
  });

  it("is working while the turn is open, the runtime runs or a heartbeat is fresh", () => {
    expect(stateOf(root({ over: false }))).toEqual({ k: "working", word: "Working" });
    expect(stateOf(root({ runtime: RuntimeState.RUNNING }))).toEqual({ k: "working", word: "Working" });
    expect(stateOf(root({ heartbeatAt: Date.now() }))).toEqual({ k: "working", word: "Working" });
    expect(stateOf(root({ heartbeatAt: Date.now() - 10_000 })).k).not.toBe("working");
  });

  it("prefers the open thread's runtime over the list's state", () => {
    expect(stateOf(root({ state: RuntimeState.RUNNING, runtime: RuntimeState.IDLE })).k).toBe("quiet");
  });

  it("reads Replied only past the read mark", () => {
    markSeen(KEY, 9n);
    expect(stateOf(root())).toEqual({ k: "replied", word: "Replied" });
    markSeen(KEY, 10n);
    expect(stateOf(root())).toEqual({ k: "quiet", word: "Idle" });
  });

  it("treats a root without a read mark as read", () => {
    expect(stateOf(root())).toEqual({ k: "quiet", word: "Idle" });
  });

  it("blocks on an error only while its output is unread", () => {
    markSeen(KEY, 9n);
    expect(stateOf(root({ state: RuntimeState.ERROR }))).toEqual({ k: "blocked", word: "Error" });
    markSeen(KEY, 10n);
    expect(stateOf(root({ state: RuntimeState.ERROR }))).toEqual({ k: "quiet", word: "Error" });
  });

  it("never reads an answer to a coordinator or an app as unread", () => {
    markSeen(KEY, 9n);
    for (const ask of [InputSender.SESSION, InputSender.APP]) {
      expect(stateOf(root({ ask }))).toEqual({ k: "quiet", word: "Idle" });
      expect(stateOf(root({ ask, state: RuntimeState.ERROR }))).toEqual({ k: "quiet", word: "Error" });
    }
  });

  it("says Not sent after a failed local send, unless the root works", () => {
    failSend();
    expect(stateOf(root())).toEqual({ k: "blocked", word: "Not sent" });
    expect(stateOf(root({ over: false })).k).toBe("working");
  });

  it("falls back to Ending, Scheduled and Idle on a read root", () => {
    markSeen(KEY, 10n);
    expect(stateOf(root({ status: "terminating" }))).toEqual({ k: "quiet", word: "Ending" });
    expect(stateOf(root({ scheduled: true }))).toEqual({ k: "later", word: "Scheduled" });
  });
});

describe("needs", () => {
  it("holds an unread reply or error from the operator's own ask", () => {
    markSeen(KEY, 9n);
    expect(needs(root())).toBe(true);
    expect(needs(root({ state: RuntimeState.ERROR }))).toBe(true);
    markSeen(KEY, 10n);
    expect(needs(root())).toBe(false);
    expect(needs(root({ state: RuntimeState.ERROR }))).toBe(false);
  });

  it("leaves out answers to a coordinator or an app", () => {
    markSeen(KEY, 9n);
    expect(needs(root({ ask: InputSender.SESSION }))).toBe(false);
    expect(needs(root({ ask: InputSender.APP, state: RuntimeState.ERROR }))).toBe(false);
  });

  it("holds a failed local send even while the root works", () => {
    failSend();
    expect(needs(root())).toBe(true);
    expect(needs(root({ over: false }))).toBe(true);
  });

  it("does not hold a working root", () => {
    markSeen(KEY, 9n);
    expect(needs(root({ over: false }))).toBe(false);
  });
});

describe("what the old conversation reads of the address", () => {
  const load = async (hash: string) => {
    location.hash = hash;
    vi.resetModules();
    return import("./store");
  };

  afterEach(() => {
    location.hash = "";
  });

  it("opens a call of the root and one of a subagent", async () => {
    const nav = await load("#/runs/12/call/12/call%2Fone%25");
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "", "", "call/one%"]);
    nav.openCall("13", "call/two%");
    expect(location.hash).toBe("#/runs/12/call/13/call%2Ftwo%25");
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "13", "", "call/two%"]);
  });

  it("closing a subagent's call returns to the subagent", async () => {
    const nav = await load("#/runs/12/call/13/call");
    nav.closeCall();
    expect(location.hash).toBe("#/runs/12/subagent/13");
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "13", "", ""]);
    nav.closeHelper();
    expect(location.hash).toBe("#/runs/12");
    nav.openCall("12", "call");
    nav.closeCall();
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "", "", ""]);
  });

  it("opens a background process, never beside a subagent", async () => {
    const nav = await load("#/runs/12/process/process%2Fone");
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "", "process/one", ""]);
    nav.openHelper("13");
    expect([nav.S.helper, nav.S.process, nav.S.call]).toEqual(["13", "", ""]);
    nav.openCall("13", "call");
    nav.openProcess("process/two");
    expect([nav.S.helper, nav.S.process, nav.S.call]).toEqual(["", "process/two", ""]);
    nav.closeHelper();
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["12", "", "", ""]);
  });

  it("clears all four fields on another page", async () => {
    const nav = await load("#/runs/12");
    for (const hash of ["#/projects", "#/projects/%2Fsrv%2Ftool", "#/runs"]) {
      nav.openThread("12");
      nav.openCall("13", "call");
      location.hash = hash;
      expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["", "", "", ""]);
    }
    nav.openThread("12");
    nav.openProcess("process");
    nav.openProject("/srv/tool");
    expect([nav.S.open, nav.S.helper, nav.S.process, nav.S.call]).toEqual(["", "", "", ""]);
  });
});

describe("the Status column", () => {
  const load = async () => {
    vi.resetModules();
    return import("./store");
  };

  it("is expanded in a new browser", async () => {
    expect((await load()).S.statusOpen).toBe(true);
  });

  it("stays collapsed, then expanded, across a reload", async () => {
    const first = await load();
    first.setStatusOpen(false);
    expect(first.S.statusOpen).toBe(false);
    expect(localStorage.getItem("coagent.status.column")).toBe("0");
    const second = await load();
    expect(second.S.statusOpen).toBe(false);
    second.setStatusOpen(true);
    expect(localStorage.getItem("coagent.status.column")).toBe("1");
    expect((await load()).S.statusOpen).toBe(true);
  });
});

describe("the live connection", () => {
  it("re-reads the projects with the sessions", async () => {
    vi.useFakeTimers();
    vi.resetModules();
    const api = await import("./client");
    const store = await import("./store");
    let finish!: () => void;
    const pending = new Promise<void>((resolve) => { finish = resolve; });
    vi.spyOn(api.output, "streamSessionEvents").mockImplementation(async function* () {
      yield create(StreamSessionEventsResponseSchema, { sessionId: 0n });
      await pending;
    });
    const projects = vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
    const sessions = vi.spyOn(api.sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema, {
      sessions: [{ id: 1n, projectName: "api", projectWorkDir: "/srv/oss/api" }],
    }));
    vi.spyOn(api.discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema));
    try {
      store.startLive();
      await vi.advanceTimersByTimeAsync(0);
      expect(projects).toHaveBeenCalledTimes(1);
      expect(sessions).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(30_000);
      expect(projects).toHaveBeenCalledTimes(2);
      expect(sessions).toHaveBeenCalledTimes(2);
      expect(store.S.roots.get("1")?.projectDir).toBe("/srv/oss/api");
    } finally {
      finish();
      await vi.advanceTimersByTimeAsync(0);
      vi.clearAllTimers();
      vi.useRealTimers();
      vi.restoreAllMocks();
      vi.resetModules();
    }
  });

  it("hints every subscriber once after reconnecting, never on the initial connection", async () => {
    vi.useFakeTimers();
    vi.resetModules();
    const api = await import("./client");
    const store = await import("./store");
    let failFirst!: (error: Error) => void;
    const first = new Promise<void>((_, reject) => {
      failFirst = reject;
    });
    let finishSecond!: () => void;
    const second = new Promise<void>((resolve) => {
      finishSecond = resolve;
    });
    const ready = create(StreamSessionEventsResponseSchema, { sessionId: 0n });
    const streams = vi.spyOn(api.output, "streamSessionEvents")
      .mockImplementationOnce(async function* () {
        yield ready;
        await first;
      })
      .mockImplementation(async function* () {
        yield ready;
        await second;
      });
    vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
    vi.spyOn(api.discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema));
    vi.spyOn(api.sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema, {
      sessions: [{ id: 1n, title: "Open thread", turnOver: true }],
    }));
    const open = vi.fn();
    const other = vi.fn();
    store.S.open = "1";
    store.S.hint.set("1", new Set([open]));
    store.S.hint.set("2", new Set([other]));
    try {
      store.startLive();
      await vi.advanceTimersByTimeAsync(0);
      expect(streams).toHaveBeenCalledTimes(1);
      expect(store.S.conn).toBe("live");
      expect(open).not.toHaveBeenCalled();
      expect(other).not.toHaveBeenCalled();

      failFirst(new Error("the connection was lost"));
      await vi.advanceTimersByTimeAsync(0);
      expect(store.S.conn).toBe("retry");
      await vi.advanceTimersByTimeAsync(1000);
      expect(streams).toHaveBeenCalledTimes(2);
      expect(store.S.conn).toBe("live");
      expect(open.mock.calls).toEqual([[SessionEventType.ACTIVITY]]);
      expect(other.mock.calls).toEqual([[SessionEventType.ACTIVITY]]);
    } finally {
      failFirst(new Error("the test finished"));
      finishSecond();
      await vi.advanceTimersByTimeAsync(0);
      vi.clearAllTimers();
      vi.useRealTimers();
      vi.restoreAllMocks();
      vi.resetModules();
    }
  });
});
