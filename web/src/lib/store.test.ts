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
    worktree: "",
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

describe("the hash read at load", () => {
  // The store reads the hash once, when its module loads.
  const load = async (hash: string) => {
    location.hash = hash;
    vi.resetModules();
    return (await import("./store")).S;
  };

  afterEach(() => {
    location.hash = "";
  });

  it("opens a project by its directory", async () => {
    const s = await load("#/p/%2Fsrv%2Foss%2Fapi");
    expect([s.view, s.proj]).toEqual(["project", "/srv/oss/api"]);
  });

  it("opens a project named in the hash", async () => {
    const s = await load("#/p/my%20app");
    expect([s.view, s.proj]).toEqual(["project", "my app"]);
  });

  it("stays on Home for a malformed escape", async () => {
    const s = await load("#/p/%");
    expect([s.view, s.proj]).toEqual(["home", ""]);
  });

  it("opens a call of the root and a call of a subagent", async () => {
    const id = "call/one:1";
    for (const [suffix, helper, phone] of [["", "", "main"], ["/sub/13", "13", "helper"]]) {
      const s = await load(`#/s/12${suffix}/call/${encodeURIComponent(id)}`);
      expect([s.view, s.open, s.helper, s.call, s.phone]).toEqual(["thread", "12", helper, id, phone]);
    }
    expect((await load("#/s/12/call/%")).call).toBe("");
    const s = await load("#/s/12");
    const nav = await import("./store");
    const write = vi.spyOn(history, "replaceState");
    try {
      nav.openCall("12", id);
      expect([s.helper, s.call, s.phone]).toEqual(["", id, "main"]);
      expect(write).toHaveBeenLastCalledWith(null, "", "#/s/12/call/call%2Fone%3A1");
      nav.openCall("99", id);
      expect([s.helper, s.call, s.phone]).toEqual(["99", id, "main"]);
      expect(write).toHaveBeenLastCalledWith(null, "", "#/s/12/sub/99/call/call%2Fone%3A1");
    } finally {
      write.mockRestore();
    }
  });

  it("closing a subagent's call returns to the subagent", async () => {
    const s = await load("#/s/12/sub/13");
    const nav = await import("./store");
    const write = vi.spyOn(history, "replaceState");
    try {
      nav.openCall("13", "call");
      expect([s.helper, s.call, s.process, s.phone]).toEqual(["13", "call", "", "helper"]);
      nav.closeCall();
      expect([s.helper, s.call, s.phone]).toEqual(["13", "", "helper"]);
      expect(write).toHaveBeenLastCalledWith(null, "", "#/s/12/sub/13");
      nav.openProcess("process");
      nav.openCall("12", "call");
      expect([s.helper, s.call, s.process, s.phone]).toEqual(["", "call", "", "helper"]);
      for (const jump of [nav.openHome, () => nav.openProject("p"), () => nav.openThread("12"),
        () => nav.openHelper("13"), () => nav.openProcess("process"), nav.closeHelper]) {
        nav.openCall("12", "call");
        jump();
        expect(s.call).toBe("");
      }
    } finally {
      write.mockRestore();
    }
  });

  it("opens a background process named in the hash, never beside a subagent", async () => {
    const s = await load("#/s/12/process/bgp_123_1");
    expect([s.view, s.open, s.helper, s.process, s.phone]).toEqual(["thread", "12", "", "bgp_123_1", "helper"]);
    const nav = await import("./store");
    nav.openHelper("13");
    expect([s.helper, s.process]).toEqual(["13", ""]);
    nav.openProcess("bgp_456_2");
    expect([s.helper, s.process, s.phone]).toEqual(["", "bgp_456_2", "helper"]);
    nav.closeHelper();
    expect([s.helper, s.process, s.phone]).toEqual(["", "", "main"]);
    for (const jump of [() => nav.openThread("12"), () => nav.openProject("p"), nav.openHome]) {
      nav.openProcess("bgp_456_2");
      jump();
      expect([s.helper, s.process]).toEqual(["", ""]);
    }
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
    store.S.view = "thread";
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
