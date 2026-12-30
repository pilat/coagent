import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ChangeConfigurationResponseSchema, GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "./client";
import { C, changeConfiguration, readConfiguration, refusalText, restartServer } from "./configuration";

vi.mock("./token", () => ({ getToken: () => "test" }));

const answer = (revision: string, extra = {}) => create(GetConfigurationResponseSchema, { revision, ...extra });
const read = vi.spyOn(configuration, "getConfiguration");

beforeEach(async () => {
  read.mockResolvedValue(answer("one"));
  await readConfiguration();
});

afterEach(() => {
  Object.assign(C, { value: null, error: "", restart: { state: "no", since: 0, changes: [] } });
  sessionStorage.clear();
  vi.clearAllMocks();
});

it("sends a change with the revision it was made for", async () => {
  const send = vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
  expect(await changeConfiguration({ case: "newBoxImage", value: "image:new" })).toBeNull();
  expect(send).toHaveBeenCalledWith({ revision: "one", change: { case: "newBoxImage", value: "image:new" } });
});

it("makes a form's change for the file the form was opened with, not for the one read since", async () => {
  const send = vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
  const opened = C.value?.revision;
  read.mockResolvedValue(answer("two"));
  await readConfiguration();
  await changeConfiguration({ case: "removeBoxSecret", value: "FORGE" }, opened);
  expect(send).toHaveBeenCalledWith(expect.objectContaining({ revision: "one" }));
});

it("reads the file again after a refusal, so the next try is made for it", async () => {
  vi.spyOn(configuration, "changeConfiguration").mockRejectedValue(new ConnectError("the file has changed", Code.Aborted));
  read.mockResolvedValue(answer("two"));
  expect(await changeConfiguration({ case: "newBoxImage", value: "image:new" })).toEqual({ text: expect.stringContaining("changed by somebody else"), stale: true });
  expect(C.value?.revision).toBe("two");
});

it("does not call another refusal stale, so a form stays with the file it was opened with", async () => {
  vi.spyOn(configuration, "changeConfiguration").mockRejectedValue(new ConnectError("one change at a time", Code.FailedPrecondition));
  expect(await changeConfiguration({ case: "newBoxImage", value: "image:new" })).toEqual({ text: "One change at a time", stale: false });
});

it.each([
  { rolledBack: false, then: "done" },
  { rolledBack: true, then: "no" },
])("waits through the old server's last answers until the restart is over: rolled back $rolledBack", async ({ rolledBack, then }) => {
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  expect(await restartServer()).toBeNull();
  read.mockResolvedValue(answer("one", { restartPending: true }));
  await readConfiguration();
  expect(C.restart.state).toBe("running");
  read.mockResolvedValue(answer("one", { rolledBack }));
  await readConfiguration();
  expect(C.restart.state).toBe(then);
});

it("remembers the restart and its changes for a page that is loaded again", async () => {
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  read.mockResolvedValue(answer("one", { restartPending: true, pending: [{ kind: 2, name: "FORGE", change: 1 }] }));
  await readConfiguration();
  await restartServer();
  expect(JSON.parse(sessionStorage.getItem("coagent.restart") ?? "")).toMatchObject({ state: "running", changes: ["secret FORGE"] });
});

it("leaves the place in the file out of a refusal and starts it like a sentence", () => {
  expect(refusalText("box.secrets.FORGE: its value cannot be used")).toBe("Its value cannot be used");
  expect(refusalText("another change is being applied")).toBe("Another change is being applied");
});

it("gives the client back when the server answers long after a restart but the file differs again", async () => {
  C.restart = { state: "running", since: Date.now() - 130_000, changes: [] };
  read.mockResolvedValue(answer("three", { restartPending: true }));
  await readConfiguration();
  expect(C.restart.state).toBe("no");
});

it("shows what the server uses while the file is not valid", async () => {
  read.mockResolvedValue(answer("broken", { restartPending: true, problem: "no such field", inUse: { newBoxImage: "image:used" } }));
  await readConfiguration();
  expect(C.value?.saved?.newBoxImage).toBe("image:used");
  expect(C.error).toBe("");
});

it("shows new pending hand edits after the restart completion note", async () => {
  C.restart = { state: "done", since: Date.now(), changes: ["image for new boxes"] };
  read.mockResolvedValue(answer("later", { restartPending: true }));
  await readConfiguration();
  expect(C.restart.state).toBe("no");
  expect(C.value?.restartPending).toBe(true);
});

it("ignores a delayed configuration read that left before the applied save", async () => {
  let finish!: (value: ReturnType<typeof answer>) => void;
  read.mockImplementationOnce(() => new Promise((resolve) => { finish = resolve; }));
  const previous = readConfiguration();
  C.value = answer("applied", { restartPending: true });
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  await restartServer();
  finish(answer("before-save"));
  await previous;
  expect(C.restart.state).toBe("running");
  read.mockResolvedValue(answer("applied"));
  await readConfiguration();
  expect(C.restart.state).toBe("done");
});

it("gives the client back without claiming the applied changes when another revision starts", async () => {
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  await restartServer();
  read.mockResolvedValue(answer("another-file"));
  await readConfiguration();
  expect(C.restart.state).toBe("no");
});

it("ends a restart as rolled back even when a further change already waits", async () => {
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  await restartServer();
  read.mockResolvedValue(answer("restored", { rolledBack: true, restartPending: true }));
  await readConfiguration();
  expect(C.restart.state).toBe("no");
  expect(C.value?.rolledBack).toBe(true);
});

it("keeps a restart after an earlier rollback running while the old server drains", async () => {
  C.value = answer("applied", { rolledBack: true, restartPending: true });
  const apply = vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  await restartServer();
  expect(apply).toHaveBeenCalledWith({ revision: "applied" });
  read.mockResolvedValue(answer("applied", { rolledBack: false, restartPending: true }));
  await readConfiguration();
  expect(C.restart).toMatchObject({ state: "running", revision: "applied" });
  read.mockResolvedValue(answer("applied", { rolledBack: false, restartPending: false }));
  await readConfiguration();
  expect(C.restart).toMatchObject({ state: "done", revision: "applied" });
});

it("keeps the applied revision over a reload and waits for that revision to start", async () => {
  vi.spyOn(configuration, "applyConfiguration").mockResolvedValue({} as never);
  C.value = answer("applied", { restartPending: true });
  await restartServer();
  expect(JSON.parse(sessionStorage.getItem("coagent.restart") ?? "")).toMatchObject({ revision: "applied" });
  vi.resetModules();
  const next = await import("./configuration");
  const api = await import("./client");
  vi.spyOn(api.configuration, "getConfiguration").mockResolvedValue(answer("applied", { restartPending: true }));
  await next.readConfiguration();
  expect(next.C.restart).toMatchObject({ state: "running", revision: "applied" });
  vi.mocked(api.configuration.getConfiguration).mockResolvedValue(answer("applied"));
  await next.readConfiguration();
  expect(next.C.restart.state).toBe("done");
});
