import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { RenameForm, RunDialogs, useRunQuestion } from "./RunActions";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(),
}));
vi.mock("../lib/store", async (original) => ({
  ...await original<typeof import("../lib/store")>(), refreshList: vi.fn(),
}));

afterEach(() => {
  vi.mocked(useState).mockReset();
  vi.restoreAllMocks();
  S.roots.clear();
});

function questions() {
  let state: unknown = null;
  vi.mocked(useState).mockImplementation(() => [state, (next: unknown) => {
    state = typeof next === "function" ? next(state) : next;
  }] as never);
  return useRunQuestion;
}

it("keeps the requested run after rows move and ignores an earlier dialog's completion", () => {
  const current = questions();
  const first = storedRoot(7n);
  const second = { ...storedRoot(8n), title: "Second run" };
  S.roots.set(first.key, first);
  S.roots.set(second.key, second);
  current().ask(first, "rename");
  const previous = current();
  const rows = [first, second];
  rows.reverse().pop();
  expect(current().asked?.root.id).toBe(7n);
  expect(current().opened).toBe(true);
  current().ask(second, "kill");
  previous.close();
  expect(current()).toMatchObject({ opened: true, asked: { root: second, topic: "kill" } });
  current().close();
  current().ask(second, "rename");
  previous.close();
  expect(current()).toMatchObject({ opened: true, asked: { root: second, topic: "rename" } });
});

it("keeps a closed rename mounted and gives each run its own form", () => {
  const form = (id: bigint, opened: boolean) => {
    const root = storedRoot(id);
    S.roots.set(root.key, root);
    const question = { asked: { root, topic: "rename" as const, opened, revision: Number(id), busy: false, error: "" }, opened, ask: vi.fn(), close: vi.fn(), send: vi.fn() };
    return RunDialogs({ question }).props.children[0].props.children;
  };
  expect(form(7n, true).key).toBe("7");
  expect(form(8n, true).key).toBe("8");
  expect(form(7n, false)).not.toBeNull();
});

it.each(["rename", "kill", "orchestrator"] as const)("closes the %s question when its run is replaced", (topic) => {
  const current = questions();
  const root = storedRoot(7n);
  S.roots.set(root.key, root);
  current().ask(root, topic);
  expect(current().opened).toBe(true);
  S.roots.delete(root.key);
  S.roots.set("8", storedRoot(8n));
  expect(current().opened).toBe(false);
});

it.each([
  ["rename", "closed"], ["rename", "replaced"],
  ["kill", "closed"], ["kill", "replaced"],
  ["orchestrator", "closed"], ["orchestrator", "replaced"],
] as const)("does not send %s after its question is %s", async (topic, reason) => {
  const current = questions();
  const root = { ...storedRoot(7n), title: "Unsent name" };
  S.roots.set(root.key, root);
  const rename = vi.spyOn(sessions, "setSessionTitle").mockResolvedValue({} as never);
  const kill = vi.spyOn(sessions, "killSession").mockResolvedValue({} as never);
  const mode = vi.spyOn(sessions, "setOrchestratorMode").mockResolvedValue({} as never);
  current().ask(root, topic);
  expect(current().opened).toBe(true);
  if (reason === "closed") current().close();
  else {
    S.roots.delete(root.key);
    S.roots.set("8", storedRoot(8n));
  }
  const question = current();
  expect(question.opened).toBe(false);
  const dialogs = RunDialogs({ question }).props.children;
  if (topic === "rename") {
    const form = dialogs[0].props.children!;
    vi.mocked(useState).mockReturnValueOnce([root.title, vi.fn()]);
    RenameForm(form.props).props.onSubmit();
  } else dialogs[1].props.onConfirm();
  await Promise.resolve();
  expect(rename).not.toHaveBeenCalled();
  expect(kill).not.toHaveBeenCalled();
  expect(mode).not.toHaveBeenCalled();
});

it("keeps the closing rename form until its dialog content unmounts", () => {
  const current = questions();
  const root = storedRoot(7n);
  S.roots.set(root.key, root);
  current().ask(root, "rename");
  current().close();
  const dialog = RunDialogs({ question: current() }).props.children[0];
  expect(dialog.props.opened).toBe(false);
  expect(dialog.props.children).not.toBeNull();
});

it("starts a fresh form for every ask, even for the same run during its closing transition", () => {
  const current = questions();
  const root = storedRoot(7n);
  S.roots.set(root.key, root);
  current().ask(root, "rename");
  const first = RunDialogs({ question: current() }).props.children[0].props.children;
  current().close();
  root.title = "Current title";
  current().ask(root, "rename");
  const second = RunDialogs({ question: current() }).props.children[0].props.children;
  expect(second.key).not.toBe(first.key);
  expect(second.props.root.title).toBe("Current title");
});

it.each(["kill", "orchestrator"] as const)("keeps the %s question open until the server has answered", async (topic) => {
  const current = questions();
  const root = storedRoot(7n);
  S.roots.set(root.key, root);
  let answer!: { done: () => void; refuse: (reason: Error) => void };
  const call = () => new Promise<never>((done, refuse) => { answer = { done: done as () => void, refuse }; });
  vi.spyOn(sessions, topic === "kill" ? "killSession" : "setOrchestratorMode").mockImplementation(call);
  const dialog = () => RunDialogs({ question: current() }).props.children[1].props;
  current().ask(root, topic);
  dialog().onConfirm();
  expect(dialog()).toMatchObject({ opened: true, busy: true });
  answer.refuse(new Error("not now"));
  await vi.waitFor(() => expect(dialog()).toMatchObject({ opened: true, busy: false, error: "not now" }));
  dialog().onConfirm();
  expect(dialog()).toMatchObject({ busy: true, error: "" });
  answer.done();
  await vi.waitFor(() => expect(dialog().opened).toBe(false));
});

it("does not show a refusal in a question that was asked after it", async () => {
  const current = questions();
  const first = storedRoot(7n);
  const second = storedRoot(8n);
  S.roots.set(first.key, first);
  S.roots.set(second.key, second);
  current().ask(first, "kill");
  const sent = current().send(async () => { throw new Error("not now"); });
  current().ask(second, "kill");
  await sent;
  expect(current()).toMatchObject({ opened: true, asked: { root: second, busy: false, error: "" } });
});

it("sends a question only once across separate events while its answer is pending", async () => {
  const current = questions();
  const root = storedRoot(7n);
  S.roots.set(root.key, root);
  current().ask(root, "kill");
  let finish!: () => void;
  const call = vi.fn(() => new Promise<void>((done) => { finish = done; }));
  const sent = current().send(call);
  void current().send(call);
  current().close();
  expect(current()).toMatchObject({ opened: true, asked: { busy: true } });
  expect(call).toHaveBeenCalledOnce();
  finish();
  await sent;
  expect(current().opened).toBe(false);
});

it("closes a waiting question when its run ends and ignores its late refusal", async () => {
  const current = questions();
  const first = storedRoot(7n);
  const second = storedRoot(8n);
  S.roots.set(first.key, first);
  current().ask(first, "kill");
  let refuse!: (error: Error) => void;
  const sent = current().send(() => new Promise<void>((_, reject) => { refuse = reject; }));
  S.roots.delete(first.key);
  expect(current().opened).toBe(false);
  S.roots.set(second.key, second);
  current().ask(second, "orchestrator");
  refuse(new Error("ended"));
  await sent;
  expect(current()).toMatchObject({ opened: true, asked: { root: second, busy: false, error: "" } });
});
