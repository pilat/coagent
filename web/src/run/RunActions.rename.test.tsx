import { useState, type FormEvent } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { refreshList, S } from "../lib/store";
import { DialogForm, FormDialog } from "../ui/FormDialog";
import { RenameForm, RunDialogs, useRunQuestion } from "./RunActions";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(),
}));
vi.mock("../lib/store", async (original) => ({
  ...await original<typeof import("../lib/store")>(), refreshList: vi.fn(),
}));

afterEach(() => {
  vi.resetAllMocks();
  vi.restoreAllMocks();
  S.roots.clear();
});

function rename() {
  const root = { ...storedRoot(7n), title: "Fix the login" };
  S.roots.set(root.key, root);
  const state: unknown[] = [];
  let index = 0;
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const field = index++;
    if (!(field in state)) state[field] = initial;
    return [state[field], (next: unknown) => {
      state[field] = typeof next === "function" ? next(state[field]) : next;
    }] as never;
  });
  const question = () => {
    index = 0;
    return useRunQuestion();
  };
  const draw = () => {
    const current = question();
    const dialog = RunDialogs({ question: current }).props.children[0];
    const form = RenameForm(dialog.props.children!.props);
    const body = DialogForm(form.props);
    const buttons = body.props.children[2].props.children;
    return { question: current, dialog, form, body, buttons, input: form.props.children };
  };
  const submit = () => draw().body.props.onSubmit({ preventDefault: vi.fn() } as unknown as FormEvent);
  question().ask(root, "rename");
  return { draw, submit, question };
}

it.each(["Escape", "cross", "Cancel"])("keeps a pending rename open after %s and shows its refusal", async (via) => {
  let refuse!: (error: Error) => void;
  const set = vi.spyOn(sessions, "setSessionTitle").mockImplementation(() => new Promise((_, reject) => {
    refuse = reject;
  }));
  const current = rename();
  current.draw().input.props.onChange({ currentTarget: { value: "A typed name" } } as never);
  current.submit();
  const pending = current.draw();
  if (via === "Escape") pending.input.props.onKeyDown({ key: "Escape" } as never);
  if (via === "cross") FormDialog(pending.dialog.props).props.onClose();
  if (via === "Cancel") pending.buttons[0].props.onClick();
  expect(current.draw().question.opened).toBe(true);
  expect(current.draw().form.props.busy).toBe(true);
  expect(current.draw().buttons[0].props.disabled).toBe(true);
  expect(current.draw().buttons[1].props.loading).toBe(true);
  current.submit();
  expect(set).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, title: "A typed name" });
  refuse(new Error("rename refused"));
  await vi.waitFor(() => expect(current.draw().form.props.error).toBe("rename refused"));
  expect(current.draw().question.opened).toBe(true);
  expect(current.draw().body.props.children[1]).toMatchObject({ props: { children: "rename refused" } });
  expect(current.draw().input.props.value).toBe("A typed name");
  expect(current.draw().buttons[0].props.disabled).toBe(false);
  set.mockResolvedValueOnce({} as never);
  current.submit();
  await vi.waitFor(() => expect(current.question().opened).toBe(false));
  expect(refreshList).toHaveBeenCalledWith(0);
});

it("closes an empty rename without calling the server", () => {
  const set = vi.spyOn(sessions, "setSessionTitle");
  const current = rename();
  current.draw().input.props.onChange({ currentTarget: { value: "   " } } as never);
  current.submit();
  expect(current.question().opened).toBe(false);
  expect(set).not.toHaveBeenCalled();
});

it("closes a rename only once the server took it", async () => {
  let answer!: () => void;
  const set = vi.spyOn(sessions, "setSessionTitle").mockImplementation(() => new Promise((resolve) => {
    answer = () => resolve({} as never);
  }));
  const current = rename();
  current.submit();
  expect(current.question().opened).toBe(true);
  expect(set).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, title: "Fix the login" });
  answer();
  await vi.waitFor(() => expect(current.question().opened).toBe(false));
  expect(refreshList).toHaveBeenCalledWith(0);
});

it("keeps a later question free of an ended rename's late refusal", async () => {
  let refuse!: (error: Error) => void;
  vi.spyOn(sessions, "setSessionTitle").mockImplementation(() => new Promise((_, reject) => {
    refuse = reject;
  }));
  const current = rename();
  current.submit();
  S.roots.delete("7");
  expect(current.question().opened).toBe(false);
  const next = { ...storedRoot(8n), title: "Another run" };
  S.roots.set(next.key, next);
  current.question().ask(next, "orchestrator");
  refuse(new Error("the old rename was refused"));
  await new Promise((done) => setTimeout(done));
  expect(current.question()).toMatchObject({
    opened: true, asked: { root: next, topic: "orchestrator", busy: false, error: "" },
  });
});
