import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, expect, it, vi } from "vitest";
import { ListPipelinesResponseSchema, ListProjectsResponseSchema, ListSessionsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { closeLivePage, livePage as page } from "../test/live";

afterEach(closeLivePage);

it("resolves loadAll while pipelines are pending and handles their later failure", async () => {
  const { auth, store, pipelines, P } = await page();
  let refuse!: (error: Error) => void;
  pipelines.mockImplementationOnce(() => new Promise((_, reject) => { refuse = reject; }));
  auth.saveToken("present");
  let settled = false;
  const loaded = store.loadAll().then(() => { settled = true; });
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(store.S.loaded).toBe(true);
    expect(P.ready).toBe(false);
    expect(settled).toBe(true);
  } finally {
    refuse(new Error("Late pipeline failure"));
    await vi.advanceTimersByTimeAsync(0);
    await loaded;
  }
  expect(P.error).toBe("Late pipeline failure");
  expect(store.S.error).toBeNull();
});

it("drops a pipeline answer after the token changes", async () => {
  const { auth, store, pipelines, P } = await page();
  let answer!: (value: ReturnType<typeof create<typeof ListPipelinesResponseSchema>>) => void;
  pipelines.mockImplementationOnce(() => new Promise((done) => { answer = done; }));
  auth.saveToken("first");
  void store.loadAll();
  await vi.advanceTimersByTimeAsync(0);
  auth.saveToken("second");
  answer(create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Obsolete" }] }));
  await vi.advanceTimersByTimeAsync(0);
  expect(P.ready).toBe(false);
  expect(P.pipelines).toEqual([]);
});

it("keeps pipelines unread until the list answers and keeps its documents after a failure", async () => {
  const { auth, store, mount, pipelines, P } = await page();
  let answer!: (value: ReturnType<typeof create<typeof ListPipelinesResponseSchema>>) => void;
  pipelines.mockImplementationOnce(() => new Promise((done) => { answer = done; }));
  pipelines.mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Kept" }] }));
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(P.ready).toBe(false);
  answer(create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Kept" }] }));
  await vi.advanceTimersByTimeAsync(0);
  pipelines.mockRejectedValueOnce(new Error("offline"));
  await store.loadAll();
  await vi.waitFor(() => expect(P.error).toBe("offline"));
  expect(P.ready).toBe(true);
  expect(P.pipelines[0].name).toBe("Kept");
  expect(store.S.error).toBeNull();
  expect(P).toMatchObject({ error: "offline" });
});

it("ends pipeline reads with their mount and ignores a late answer", async () => {
  const { auth, mount, pipelines, P } = await page();
  let answer!: (value: ReturnType<typeof create<typeof ListPipelinesResponseSchema>>) => void;
  pipelines.mockImplementationOnce(() => new Promise((done) => { answer = done; }));
  auth.saveToken("present");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  const signal = pipelines.mock.calls[0]?.[1]?.signal;
  end();
  expect(signal?.aborted).toBe(true);
  answer(create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Obsolete" }] }));
  await vi.advanceTimersByTimeAsync(0);
  expect(P.ready).toBe(false);
  expect(P.pipelines).toEqual([]);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(pipelines).toHaveBeenCalledOnce();
});

it("keeps a failed pipeline refresh visible through session activity until pipelines recover", async () => {
  const { auth, store, mount, pipelines, P } = await page();
  let offline = false;
  let name = "Before";
  pipelines.mockImplementation(async () => {
    if (offline) throw new Error("Pipeline unavailable");
    return create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name }] });
  });
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  offline = true;
  await store.loadAll();
  await vi.waitFor(() => expect(P.error).toBe("Pipeline unavailable"));
  await store.loadRuns();
  expect(store.S.error).toBeNull();
  expect(P).toMatchObject({ error: "Pipeline unavailable" });
  expect(P.pipelines[0].name).toBe("Before");
  offline = false;
  name = "After";
  await vi.advanceTimersByTimeAsync(30_000);
  expect(store.S.error).toBeNull();
  expect(P).toMatchObject({ error: "" });
  expect(P.pipelines[0].name).toBe("After");
});

it("keeps projects and session refreshes independent of a failed pipeline read", async () => {
  const { auth, store, mount, projects, sessions, pipelines, P } = await page();
  projects.mockResolvedValue(create(ListProjectsResponseSchema, { projects: [{ name: "shop", workDir: "/work/shop" }] }));
  pipelines.mockRejectedValue(new Error("Pipelines offline"));
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(store.S.loaded).toBe(true);
  expect(store.S.projects[0]?.name).toBe("shop");
  expect(store.S.roots.get("7")?.title).toBe("Ready");
  expect(store.S.error).toBeNull();
  expect(P).toMatchObject({ ready: false, error: "Pipelines offline" });
  const reads = pipelines.mock.calls.length;
  sessions.mockResolvedValue(create(ListSessionsResponseSchema, { sessions: [{ id: 7n, title: "Working" }] }));
  await store.loadRuns();
  expect(store.S.roots.get("7")?.title).toBe("Working");
  expect(store.S.error).toBeNull();
  expect(pipelines).toHaveBeenCalledTimes(reads);
  expect(P).toMatchObject({ error: "Pipelines offline" });
});

it("takes projects and sessions while the pipeline answer is still pending", async () => {
  const { auth, store, mount, sessions, pipelines } = await page();
  let answer!: (value: ReturnType<typeof create<typeof ListPipelinesResponseSchema>>) => void;
  pipelines.mockImplementationOnce(() => new Promise((done) => { answer = done; }));
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(store.S.loaded).toBe(true);
  expect(store.S.roots.get("7")?.title).toBe("Ready");
  sessions.mockResolvedValue(create(ListSessionsResponseSchema, { sessions: [{ id: 7n, title: "New activity" }] }));
  const refreshed = store.loadRuns();
  await vi.advanceTimersByTimeAsync(0);
  expect(store.S.roots.get("7")?.title).toBe("New activity");
  answer(create(ListPipelinesResponseSchema));
  await refreshed;
});

it("keeps authentication handling when the pipeline service refuses the token", async () => {
  const { auth, mount, pipelines, P } = await page();
  pipelines.mockRejectedValue(new ConnectError("Token refused", Code.Unauthenticated));
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(auth.getToken()).toBeNull();
  expect(P.ready).toBe(false);
});

it("starts a new pipeline read after a synchronous live remount", async () => {
  const { auth, mount, pipelines, P } = await page();
  const pending: ((value: ReturnType<typeof create<typeof ListPipelinesResponseSchema>>) => void)[] = [];
  pipelines.mockImplementation(() => new Promise((done) => { pending.push(done); }));
  auth.saveToken("present");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  end();
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(pipelines).toHaveBeenCalledTimes(2);
  expect(pipelines.mock.calls[0][1]?.signal?.aborted).toBe(true);
  expect(pipelines.mock.calls[1][1]?.signal?.aborted).toBe(false);
  pending[0](create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Obsolete" }] }));
  await vi.advanceTimersByTimeAsync(0);
  expect(P.ready).toBe(false);
  pending[1](create(ListPipelinesResponseSchema, { pipelines: [{ id: 17n, name: "Current" }] }));
  await vi.advanceTimersByTimeAsync(0);
  expect(P.pipelines[0].name).toBe("Current");
});

