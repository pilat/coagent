import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ListPipelinesResponseSchema, ListProjectsResponseSchema, ListSessionsResponseSchema, OutputType, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { markSeen } from "./readMarks";

beforeEach(() => localStorage.clear());

describe("what this browser has not read", () => {
  const listed = (...ids: bigint[]) => create(ListSessionsResponseSchema, {
    sessions: ids.map((id) => ({
      id, turnOver: true, state: RuntimeState.IDLE, latestOutput: { id: id * 10n, type: OutputType.MESSAGE },
    })),
  });

  // A fresh module is a page that was opened again.
  async function openPage(...ids: bigint[]) {
    vi.resetModules();
    const api = await import("./client");
    const store = await import("./store");
    (await import("./token")).saveToken("present");
    vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
    vi.spyOn(api.pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
    vi.spyOn(api.sessions, "listSessions").mockResolvedValue(listed(...ids));
    await store.loadAll();
    return [...store.S.roots.values()].filter(store.needs).map((r) => r.key);
  }

  it("counts what came while the browser was closed, but nothing on a first visit", async () => {
    expect(await openPage(1n, 2n)).toEqual([]);
    expect(await openPage(1n, 2n, 3n)).toEqual(["3"]);
  });

  it("takes an empty list for a first visit too", async () => {
    expect(await openPage()).toEqual([]);
    expect(await openPage(1n)).toEqual(["1"]);
  });

  it("knows a browser that has read marks from before", async () => {
    markSeen("1", 10n);
    expect(await openPage(1n, 2n)).toEqual(["2"]);
  });

  it("reads a list that failed again by itself", async () => {
    vi.useFakeTimers();
    try {
      vi.resetModules();
      const api = await import("./client");
      const store = await import("./store");
      (await import("./token")).saveToken("present");
      vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
      vi.spyOn(api.pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
      const read = vi.spyOn(api.sessions, "listSessions").mockRejectedValueOnce(new Error("restarting")).mockResolvedValue(listed(1n));
      await store.loadAll();
      expect(store.S.error).toBe("restarting");
      await vi.advanceTimersByTimeAsync(5000);
      expect(read).toHaveBeenCalledTimes(2);
      expect(store.S).toMatchObject({ error: null, loaded: true });
    } finally {
      vi.useRealTimers();
      vi.restoreAllMocks();
      vi.resetModules();
    }
  });

  it("cancels the scheduled retry when a manual read succeeds", async () => {
    vi.useFakeTimers();
    vi.resetModules();
    const api = await import("./client");
    const store = await import("./store");
    (await import("./token")).saveToken("present");
    vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
    vi.spyOn(api.pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
    const read = vi.spyOn(api.sessions, "listSessions")
      .mockRejectedValueOnce(new Error("restarting"))
      .mockResolvedValue(listed(1n));
    try {
      await store.loadAll();
      await store.loadAll();
      await vi.advanceTimersByTimeAsync(5000);
      expect(read).toHaveBeenCalledTimes(2);
      expect(store.S).toMatchObject({ error: null, loaded: true });
    } finally {
      vi.clearAllTimers();
      vi.useRealTimers();
      vi.restoreAllMocks();
      vi.resetModules();
    }
  });
});
