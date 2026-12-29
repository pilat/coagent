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
import { markSeen } from "./readMarks";
import { needs, saveLocalMsgs, stateOf, type Root } from "./store";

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

  it("blocks on an error, read or not, until the root works again", () => {
    for (const read of [9n, 10n]) {
      markSeen(KEY, read);
      expect(stateOf(root({ state: RuntimeState.ERROR }))).toEqual({ k: "blocked", word: "Error" });
    }
    expect(stateOf(root({ state: RuntimeState.ERROR, runtime: RuntimeState.RUNNING })).k).toBe("working");
  });

  it("says Stopping while the root's work is being stopped", () => {
    expect(stateOf(root({ status: "stopping", over: false }))).toEqual({ k: "working", word: "Stopping" });
  });

  it("does not call the notice of a stop unread", () => {
    markSeen(KEY, 9n);
    const stopped = (preview: string) => root({
      status: "stopped", latest: create(OutputPreviewSchema, { id: 10n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, preview }),
    });
    expect(stateOf(stopped("⏸️ Session stopped Cancelled background processes: 0"))).toEqual({ k: "quiet", word: "Idle" });
    // A budget parks a run in the same status, and that run waits for the operator.
    expect(stateOf(stopped("⏸ Budget checkpoint reached"))).toEqual({ k: "replied", word: "Replied" });
  });

  it.each([
    [OutputKind.ANSWER, true, "Replied"],
    [OutputKind.NOTICE, false, "Idle"],
  ] as const)("distinguishes an answer from a stop notice by kind %s", (kind, needed, word) => {
    markSeen(KEY, 9n);
    const latest = create(OutputPreviewSchema, {
      id: 10n,
      type: OutputType.MESSAGE,
      kind,
      preview: "⏸️ Session stopped — here is what happened.",
    });
    expect(needs(root({ latest }))).toBe(needed);
    expect(stateOf(root({ latest })).word).toBe(word);
  });

  it.each([OutputType.SESSION_OPENED, OutputType.SESSION_CLOSED])("does not count the life mark %s as unread", (type) => {
    markSeen(KEY, 9n);
    const latest = create(OutputPreviewSchema, { id: 10n, type, kind: OutputKind.NOTICE });
    expect(stateOf(root({ latest }))).toEqual({ k: "quiet", word: "Idle" });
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
  it("holds an unread reply and any error from the operator's own ask", () => {
    markSeen(KEY, 9n);
    expect(needs(root())).toBe(true);
    expect(needs(root({ state: RuntimeState.ERROR }))).toBe(true);
    markSeen(KEY, 10n);
    expect(needs(root())).toBe(false);
    expect(needs(root({ state: RuntimeState.ERROR }))).toBe(true);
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
