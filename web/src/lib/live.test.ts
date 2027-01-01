import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, expect, it, vi } from "vitest";
import {
  ListModelsResponseSchema,
  ListSessionsResponseSchema,
  SessionEventType,
  StreamSessionEventsResponseSchema,
  type ListModelsResponse,
} from "../gen/coagent/v1/coagent_pb";
import { closeLivePage, livePage as page, ready, stopped } from "../test/live";

afterEach(closeLivePage);

it("makes no list, stream or model read in a signed-out minute", async () => {
  const { auth, store, mount, sessions, projects, models, stream } = await page();
  auth.saveToken("present");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  end();
  auth.forgetToken();
  vi.clearAllMocks();
  await store.loadAll();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(sessions).not.toHaveBeenCalled();
  expect(projects).not.toHaveBeenCalled();
  expect(models).not.toHaveBeenCalled();
  expect(stream).not.toHaveBeenCalled();
  expect(store.S.error).toBeNull();
  expect(vi.getTimerCount()).toBe(0);
});

it("reads a run created between the first list answer and the first stream event", async () => {
  const { auth, store, mount, sessions, projects, stream } = await page();
  let subscribed!: () => void;
  const subscription = new Promise<void>((done) => { subscribed = done; });
  stream.mockImplementation(async function* (_request, options) {
    await subscription;
    yield ready();
    await stopped(options?.signal);
  });
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(sessions).toHaveBeenCalledOnce();
  expect(store.S.roots.has("8")).toBe(false);
  sessions.mockResolvedValue(create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, title: "Ready" }, { id: 8n, title: "Between reads" }],
  }));
  subscribed();
  await vi.advanceTimersByTimeAsync(0);
  expect(store.S.roots.get("8")?.title).toBe("Between reads");
  expect(sessions).toHaveBeenCalledTimes(2);
  expect(projects).toHaveBeenCalledOnce();
});

it("adopts a pasted link and reads immediately without the old error", async () => {
  const { auth, store, mount, sessions, models, stream } = await page();
  store.S.error = "old read error";
  location.hash = "#token=fresh";
  expect(auth.adoptTokenFragment()).toBe(true);
  mount();
  expect(store.S.error).toBeNull();
  await vi.advanceTimersByTimeAsync(0);
  expect(sessions).toHaveBeenCalledTimes(2);
  expect(models).toHaveBeenCalledOnce();
  expect(stream).toHaveBeenCalledOnce();
  expect(store.S).toMatchObject({ loaded: true, error: null, conn: "live" });
});

it("leaves a refused token quiet and reads immediately after a good one", async () => {
  const { auth, store, mount, sessions, models } = await page();
  sessions.mockRejectedValueOnce(new ConnectError("refused", Code.Unauthenticated));
  models.mockRejectedValueOnce(new ConnectError("refused", Code.Unauthenticated));
  auth.saveToken("wrong");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(auth.getToken()).toBeNull();
  end();
  expect(store.S.error).toBeNull();
  const calls = sessions.mock.calls.length;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(sessions).toHaveBeenCalledTimes(calls);
  models.mockResolvedValue(create(ListModelsResponseSchema));
  auth.saveToken("good");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(sessions).toHaveBeenCalledTimes(calls + 2);
  expect(store.S).toMatchObject({ loaded: true, error: null });
  expect(store.S.roots.get("7")?.title).toBe("Ready");
  expect(auth.getToken()).toBe("good");
});

it("ignores the old stream and models after signing out and mounting again", async () => {
  const { auth, store, mount, models, stream } = await page();
  let refuse!: (error: Error) => void;
  let finish!: (value: ListModelsResponse) => void;
  const oldStream = new Promise<void>((_, reject) => { refuse = reject; });
  stream.mockImplementationOnce(async function* () { await oldStream; });
  models.mockImplementationOnce(() => new Promise((done) => { finish = done; }));
  auth.saveToken("first");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  const signal = stream.mock.calls[0][1]?.signal;
  expect(models.mock.calls[0][1]?.signal).toBe(signal);
  end();
  auth.forgetToken();
  expect(signal?.aborted).toBe(true);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(stream).toHaveBeenCalledOnce();
  expect(models).toHaveBeenCalledOnce();
  models.mockResolvedValue(create(ListModelsResponseSchema, { models: [{ id: "current" }] }));
  auth.saveToken("second");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  refuse(new ConnectError("old refusal", Code.Unauthenticated));
  finish(create(ListModelsResponseSchema, { models: [{ id: "obsolete" }] }));
  await vi.advanceTimersByTimeAsync(60_000);
  expect(stream).toHaveBeenCalledTimes(2);
  expect(models).toHaveBeenCalledTimes(2);
  expect(store.S.models.map((model) => model.id)).toEqual(["current"]);
  expect(store.S.conn).toBe("live");
  expect(auth.getToken()).toBe("second");
});

it("wakes both retrying loops at once after a new token", async () => {
  const { auth, mount, models, stream } = await page();
  models.mockRejectedValueOnce(new Error("offline"));
  stream.mockImplementationOnce(async function* () { throw new Error("offline"); });
  auth.saveToken("first");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(stream).toHaveBeenCalledOnce();
  expect(models).toHaveBeenCalledOnce();
  end();
  auth.forgetToken();
  await vi.advanceTimersByTimeAsync(0);
  expect(vi.getTimerCount()).toBe(0);
  await vi.advanceTimersByTimeAsync(60_000);
  auth.saveToken("second");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(stream).toHaveBeenCalledTimes(2);
  expect(models).toHaveBeenCalledTimes(2);
});

it("starts, ends and starts again for StrictMode without keeping an old interval", async () => {
  const { auth, mount, models, stream } = await page();
  auth.saveToken("present");
  const first = mount();
  first();
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(stream).toHaveBeenCalledTimes(2);
  expect(models).toHaveBeenCalledTimes(2);
  expect(stream.mock.calls[0][1]?.signal?.aborted).toBe(true);
  expect(vi.getTimerCount()).toBe(2);
  end();
  await vi.advanceTimersByTimeAsync(0);
  expect(vi.getTimerCount()).toBe(0);
});

it("re-reads the projects with the sessions", async () => {
  const { auth, store, mount, projects, pipelines, P, sessions } = await page();
  sessions.mockResolvedValue(create(ListSessionsResponseSchema, {
    sessions: [{ id: 1n, projectName: "api", projectWorkDir: "/srv/oss/api" }],
  }));
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(projects).toHaveBeenCalledTimes(1);
  expect(pipelines).toHaveBeenCalledTimes(1);
  expect(P.ready).toBe(true);
  expect(sessions).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(30_000);
  expect(projects).toHaveBeenCalledTimes(2);
  expect(pipelines).toHaveBeenCalledTimes(2);
  expect(sessions).toHaveBeenCalledTimes(3);
  expect(store.S.roots.get("1")?.projectDir).toBe("/srv/oss/api");
});

it("batches chat hints into pipeline reads four seconds apart, with a final read", async () => {
  const { auth, mount, pipelines, sessions, stream } = await page();
  sessions.mockResolvedValue(create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, projectChat: true }],
  }));
  let hint!: () => void;
  stream.mockImplementation(async function* (_request, options) {
    yield ready();
    while (!options?.signal?.aborted) {
      await new Promise<void>((done) => { hint = done; });
      yield create(StreamSessionEventsResponseSchema, { sessionId: 7n, type: SessionEventType.ACTIVITY });
    }
  });
  auth.saveToken("present");
  const end = mount();
  await vi.advanceTimersByTimeAsync(0);
  vi.clearAllMocks();

  for (let n = 0; n < 8; n++) {
    hint();
    await vi.advanceTimersByTimeAsync(500);
    expect(sessions).toHaveBeenCalledTimes(n + 1);
    expect(pipelines).toHaveBeenCalledTimes(n === 7 ? 1 : 0);
  }
  hint();
  await vi.advanceTimersByTimeAsync(3999);
  expect(pipelines).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(1);
  expect(pipelines).toHaveBeenCalledTimes(2);

  hint();
  await vi.advanceTimersByTimeAsync(0);
  end();
  hint();
  await vi.advanceTimersByTimeAsync(4000);
  expect(pipelines).toHaveBeenCalledTimes(2);
});

it("hints every subscriber once after reconnecting, never on the initial connection", async () => {
  const { auth, store, mount, stream, projects, sessions } = await page();
  let fail!: (error: Error) => void;
  const first = new Promise<void>((_, reject) => { fail = reject; });
  stream.mockImplementationOnce(async function* () {
    yield ready();
    await first;
  });
  const open = vi.fn();
  const other = vi.fn();
  store.S.hint.set("1", new Set([open]));
  store.S.hint.set("2", new Set([other]));
  store.S.loaded = true;
  auth.saveToken("present");
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(stream).toHaveBeenCalledTimes(1);
  expect(store.S.conn).toBe("live");
  expect(projects).toHaveBeenCalledOnce();
  expect(sessions).toHaveBeenCalledTimes(2);
  expect(open).not.toHaveBeenCalled();
  expect(other).not.toHaveBeenCalled();
  fail(new Error("the connection was lost"));
  await vi.advanceTimersByTimeAsync(0);
  expect(store.S.conn).toBe("retry");
  await vi.advanceTimersByTimeAsync(1000);
  expect(stream).toHaveBeenCalledTimes(2);
  expect(store.S.conn).toBe("live");
  expect(open.mock.calls).toEqual([[SessionEventType.ACTIVITY]]);
  expect(other.mock.calls).toEqual([[SessionEventType.ACTIVITY]]);
  expect(projects).toHaveBeenCalledTimes(2);
  expect(sessions).toHaveBeenCalledTimes(3);
});
