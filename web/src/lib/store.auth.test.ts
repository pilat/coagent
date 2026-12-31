import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, expect, it, vi } from "vitest";
import {
  ListProjectsResponseSchema,
  ListPipelinesResponseSchema,
  ListSessionsResponseSchema,
} from "../gen/coagent/v1/coagent_pb";

let forget: (() => void) | undefined;

afterEach(async () => {
  forget?.();
  await vi.advanceTimersByTimeAsync(0);
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.resetModules();
  localStorage.clear();
});

async function page() {
  vi.useFakeTimers();
  vi.resetModules();
  const auth = await import("./token");
  auth.forgetToken();
  forget = auth.forgetToken;
  const api = await import("./client");
  const store = await import("./store");
  const projects = vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  vi.spyOn(api.pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
  const sessions = vi.spyOn(api.sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, title: "Ready" }],
  }));
  return { auth, store, projects, sessions };
}

it("does no list read in a signed-out minute", async () => {
  const { store, sessions, projects } = await page();
  await store.loadAll();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(sessions).not.toHaveBeenCalled();
  expect(projects).not.toHaveBeenCalled();
  expect(store.S.error).toBeNull();
});

it("discards an error arriving after sign-out instead of scheduling a retry", async () => {
  const { auth, store, sessions } = await page();
  let refuse!: (error: Error) => void;
  sessions.mockImplementationOnce(() => new Promise((_, reject) => { refuse = reject; }));
  auth.saveToken("present");
  const pending = store.loadAll();
  auth.forgetToken();
  refuse(new Error("too late"));
  await pending;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(store.S.error).toBeNull();
  expect(sessions).toHaveBeenCalledOnce();
});

it("does not reject a new sign-in when a former list read is refused", async () => {
  const { auth, store, sessions } = await page();
  let refuse!: (error: Error) => void;
  sessions.mockImplementationOnce(() => new Promise((_, reject) => { refuse = reject; }));
  auth.saveToken("first");
  const previous = store.loadAll();
  auth.forgetToken();
  auth.saveToken("second");
  const next = store.loadAll();
  refuse(new ConnectError("old refusal", Code.Unauthenticated));
  await previous;
  await next;
  expect(auth.getToken()).toBe("second");
  expect(store.S).toMatchObject({ loaded: true, error: null });
});

it("does not store or retry a refusal that removes the token", async () => {
  const { auth, store, sessions } = await page();
  sessions.mockRejectedValueOnce(new ConnectError("refused", Code.Unauthenticated));
  auth.saveToken("wrong");
  await store.loadAll();
  expect(auth.getToken()).toBeNull();
  expect(store.S.error).toBeNull();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(sessions).toHaveBeenCalledOnce();
  auth.saveToken("good");
  await store.loadAll();
  expect(store.S).toMatchObject({ loaded: true, error: null });
});

it("a scheduled retry does no read after sign-out", async () => {
  const { auth, store, sessions } = await page();
  sessions.mockRejectedValueOnce(new Error("offline"));
  auth.saveToken("first");
  await store.loadAll();
  expect(store.S.error).toBe("offline");
  auth.forgetToken();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(sessions).toHaveBeenCalledOnce();
  expect(vi.getTimerCount()).toBe(0);
  auth.saveToken("second");
  await store.loadAll();
  expect(sessions).toHaveBeenCalledTimes(2);
  expect(store.S.error).toBeNull();
});
