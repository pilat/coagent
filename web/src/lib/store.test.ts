import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";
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
    project: "p",
    projectDir: "/w",
    title: "t",
    scheduled: false,
    model: "",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    latest: create(OutputPreviewSchema, { id: 10n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "done" }),
    at: 0,
    state: RuntimeState.IDLE,
    ask: InputSender.HUMAN,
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

  it("never reads an answer to a orchestrator or an app as unread", () => {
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

  it("leaves out answers to a orchestrator or an app", () => {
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
    const projects = vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
    vi.spyOn(api.discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema));
    const sessions = vi.spyOn(api.sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema, {
      sessions: [{ id: 1n, title: "Open thread", turnOver: true }],
    }));
    const open = vi.fn();
    const other = vi.fn();
    store.S.hint.set("1", new Set([open]));
    store.S.hint.set("2", new Set([other]));
    store.S.loaded = true;
    try {
      store.startLive();
      await vi.advanceTimersByTimeAsync(0);
      expect(streams).toHaveBeenCalledTimes(1);
      expect(store.S.conn).toBe("live");
      expect(projects).not.toHaveBeenCalled();
      expect(sessions).toHaveBeenCalledTimes(1);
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
      expect(projects).toHaveBeenCalledTimes(1);
      expect(sessions).toHaveBeenCalledTimes(2);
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
