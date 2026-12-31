import { create } from "@bufbuild/protobuf";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  InputSender,
  ListProjectsResponseSchema,
  ListPipelinesResponseSchema,
  ListSessionsResponseSchema,
  OutputKind,
  OutputType,
} from "../gen/coagent/v1/coagent_pb";
import { discovery, pipelines, sessions } from "./client";
import { markSeen } from "./readMarks";
import { loadAll, needs, S, stateOf } from "./store";
import { saveToken } from "./token";

beforeEach(() => {
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
});

afterEach(() => {
  S.roots.clear();
  localStorage.clear();
  vi.restoreAllMocks();
});

it.each([
  [OutputKind.ANSWER, false, "Replied"],
  [OutputKind.ANSWER, true, "Idle"],
  [OutputKind.STEP, false, "Idle"],
] as const)("keeps only an unread answer across Stop: kind %s, read %s", async (kind, read, word) => {
  markSeen("7", 9n);
  saveToken("present");
  vi.spyOn(discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  let latest: { id: bigint; type: OutputType; kind: OutputKind; preview: string } = {
    id: 10n, type: OutputType.MESSAGE, kind, preview: "The result",
  };
  vi.spyOn(sessions, "listSessions").mockImplementation(async () => create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, turnOver: true, latestOutput: latest }],
  }));
  await loadAll();
  if (read) markSeen("7", 10n);
  latest = { id: 11n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, preview: "⏸️ Session stopped" };
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe(word);
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe(word);
  markSeen("7", 11n);
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
});

it("forgets an earlier answer after a model step, and knows nothing after reloading", async () => {
  saveToken("present");
  markSeen("7", 9n);
  vi.spyOn(discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  let kind = OutputKind.ANSWER;
  vi.spyOn(sessions, "listSessions").mockImplementation(async () => create(ListSessionsResponseSchema, {
    sessions: [{
      id: 7n, turnOver: true,
      latestOutput: { id: 10n, type: OutputType.MESSAGE, kind, preview: "⏸️ Session stopped" },
    }],
  }));
  await loadAll();
  kind = OutputKind.STEP;
  await loadAll();
  kind = OutputKind.NOTICE;
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
  S.roots.clear();
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
});

it.each([InputSender.APP, InputSender.SESSION])("never lends a delegated answer to a later operator request: %s", async (sender) => {
  saveToken("present");
  markSeen("7", 9n);
  vi.spyOn(discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  let latest = { id: 10n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "Delegated answer" };
  let ask: InputSender = sender;
  let over = true;
  vi.spyOn(sessions, "listSessions").mockImplementation(async () => create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, turnOver: over, lastAskSender: ask, latestOutput: latest }],
  }));
  await loadAll();
  expect(needs(S.roots.get("7")!)).toBe(false);
  ask = InputSender.HUMAN;
  over = false;
  await loadAll();
  latest = { id: 11n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, preview: "⏸️ Session stopped" };
  over = true;
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
  expect(S.roots.get("7")!.answer).toBeUndefined();
  expect(needs(S.roots.get("7")!)).toBe(false);
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
});

it.each([InputSender.APP, InputSender.SESSION])("keeps the operator's unread answer behind Stop after a delegated request: %s", async (sender) => {
  saveToken("present");
  markSeen("7", 9n);
  vi.spyOn(discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  let latest = { id: 10n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "Operator's answer" };
  let ask: InputSender = InputSender.HUMAN;
  let over = true;
  vi.spyOn(sessions, "listSessions").mockImplementation(async () => create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, turnOver: over, lastAskSender: ask, latestOutput: latest }],
  }));
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Replied");
  ask = sender;
  over = false;
  await loadAll();
  expect(stateOf({ ...S.roots.get("7")!, over: true }).word).toBe("Idle");
  latest = { id: 11n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, preview: "⏸️ Session stopped" };
  over = true;
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Replied");
  expect(needs(S.roots.get("7")!)).toBe(true);
  await loadAll();
  expect(stateOf(S.roots.get("7")!).word).toBe("Replied");
  markSeen("7", 11n);
  expect(stateOf(S.roots.get("7")!).word).toBe("Idle");
  expect(needs(S.roots.get("7")!)).toBe(false);
});
