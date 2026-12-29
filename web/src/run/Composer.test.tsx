import { create } from "@bufbuild/protobuf";
import { Textarea } from "@mantine/core";
import { Children, isValidElement, useEffect, useRef, useState, type ElementType, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { FileField } from "../FileField";
import { SendInputResponseSchema, UploadFileResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { files as apiFiles, sessions } from "../lib/client";
import { useCommands } from "../lib/commands";
import { retryLocal, sendLocal } from "../lib/send";
import * as sending from "../lib/send";
import { localMsgs, saveLocalMsgs, type LocalMsg } from "../lib/store";
import { carryUnsent, Composer } from "./Composer";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: vi.fn(react.useState), useRef: vi.fn(react.useRef) };
});
vi.mock("../lib/commands", async (original) => ({
  ...await original<typeof import("../lib/commands")>(), useCommands: vi.fn(() => ({ commands: [], skills: [] })),
}));

type Field = {
  value: string; disabled: boolean; placeholder: string;
  onFocus: () => void;
  onBlur: (event: { currentTarget: { disabled: boolean } }) => void;
  onChange: (event: { currentTarget: { value: string } }) => void;
  onKeyDown: (event: { nativeEvent: { key: string; shiftKey: boolean; isComposing: boolean }; preventDefault: () => void }) => void;
};
type Attachments = { files: File[]; disabled: boolean; onChange: (files: File[]) => void; children: (pick: ReactNode) => ReactNode };
let lastId = 100;
const nextId = () => String(++lastId);
const effects: { effect: () => void | (() => void); deps?: readonly unknown[] }[] = [];

function find<P>(node: ReactNode, type: ElementType): P | undefined {
  if (!isValidElement<{ children?: ReactNode }>(node)) return undefined;
  if (node.type === type) return node.props as P;
  for (const child of Children.toArray(node.props.children)) {
    const found = find<P>(child, type);
    if (found) return found;
  }
  return undefined;
}

function box(runId = nextId(), state = { live: true, ended: false }) {
  const slots: unknown[] = [];
  const cleanups: (() => void)[] = [];
  const dependencies: (readonly unknown[] | undefined)[] = [];
  const focus = vi.fn();
  const setSelectionRange = vi.fn();
  const draw = () => {
    for (let index = 0; index < 3; index++) {
      vi.mocked(useState).mockImplementationOnce((initial?: unknown) => {
        if (!(index in slots)) slots[index] = typeof initial === "function" ? initial() : initial;
        return [slots[index], (next: unknown) => { slots[index] = next; }];
      });
    }
    vi.mocked(useRef).mockReturnValueOnce({ current: {
      focus,
      get value() { return (slots[0] as { text: string })?.text ?? ""; },
      setSelectionRange,
    } });
    const node = Composer({ runId, newest: 10n, ...state });
    effects.splice(0).forEach(({ effect, deps }, index) => {
      if (deps && dependencies[index] && deps.every((value, i) => Object.is(value, dependencies[index]?.[i]))) return;
      cleanups[index]?.();
      dependencies[index] = deps;
      const cleanup = effect();
      cleanups[index] = cleanup ?? (() => {});
    });
    return node;
  };
  const attachments = () => find<Attachments>(draw(), FileField)!;
  const field = () => find<Field>(attachments().children(null), Textarea)!;
  const type = (value: string) => field().onChange({ currentTarget: { value } });
  const attach = (files: File[]) => attachments().onChange(files);
  const submit = () => draw()!.props.onSubmit({ preventDefault: vi.fn() });
  const dispose = () => cleanups.splice(0).forEach((cleanup) => cleanup());
  return { runId, draw, field, attachments, type, attach, submit, state, focus, setSelectionRange, dispose };
}

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  vi.mocked(useCommands).mockClear();
  vi.mocked(useEffect).mockImplementation((effect, deps) => { effects.push({ effect, deps }); });
});
afterEach(() => {
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  effects.length = 0;
  vi.restoreAllMocks();
});

it.each([
  { live: false, ended: true }, { live: true, ended: true },
])("disables a box and asks for no commands when its run ended: $live, $ended", (state) => {
  const view = box();
  view.type("unsent");
  Object.assign(view.state, state);
  const send = vi.spyOn(sending, "sendLocal").mockResolvedValue();
  expect(view.field().disabled).toBe(true);
  expect(view.attachments().disabled).toBe(true);
  expect(useCommands).toHaveBeenLastCalledWith(0n);
  view.submit();
  expect(send).not.toHaveBeenCalled();
  expect(view.field().value).toBe("unsent");
});

it("leaves the place of an ended run's box when nothing unsent is in it", () => {
  const view = box();
  expect(view.draw()).not.toBeNull();
  view.state.ended = true;
  expect(view.draw()).toBeNull();
});

it("sends with its one run id and clears the text and files at once", () => {
  const view = box();
  const file = new File(["body"], "notes.txt");
  view.type("  hello  ");
  view.attach([file]);
  const send = vi.spyOn(sending, "sendLocal").mockResolvedValue();
  view.submit();
  expect(send).toHaveBeenCalledExactlyOnceWith(view.runId, BigInt(view.runId), "hello", 10n, [file]);
  expect(useCommands).toHaveBeenLastCalledWith(BigInt(view.runId));
  expect(view.field().value).toBe("");
  expect(view.attachments().files).toEqual([]);
});

it("keeps an unlisted replacement's box enabled without asking for commands", () => {
  const view = box(nextId(), { live: false, ended: false });
  view.type("continue here");
  const send = vi.spyOn(sending, "sendLocal").mockResolvedValue();
  expect(view.field().disabled).toBe(false);
  expect(view.attachments().disabled).toBe(false);
  expect(view.field().placeholder).toBe("Message…");
  expect(useCommands).toHaveBeenLastCalledWith(0n);
  view.submit();
  expect(send).toHaveBeenCalledWith(view.runId, BigInt(view.runId), "continue here", 10n, []);
});

it.each([true, false])("carries keyboard focus only when the old box had it: %s", (focused) => {
  const source = box();
  source.type("draft");
  if (focused) source.field().onFocus();
  const targetId = nextId();
  expect(carryUnsent(source.runId, targetId)).toBe(true);
  source.dispose();
  const target = box(targetId, { live: false, ended: false });
  target.field();
  expect(target.focus).toHaveBeenCalledTimes(focused ? 1 : 0);
  if (focused) {
    expect(target.setSelectionRange).toHaveBeenCalledExactlyOnceWith(5, 5);
    expect(target.focus.mock.invocationCallOrder[0]).toBeLessThan(target.setSelectionRange.mock.invocationCallOrder[0]);
  } else expect(target.setSelectionRange).not.toHaveBeenCalled();
  target.field();
  expect(target.focus).toHaveBeenCalledTimes(focused ? 1 : 0);
});

it("keeps focus through disabling the old box while the clear send settles", () => {
  const source = box();
  source.type("draft");
  source.field().onFocus();
  source.state.ended = true;
  source.field().onBlur({ currentTarget: { disabled: true } });
  const targetId = nextId();
  expect(carryUnsent(source.runId, targetId)).toBe(true);
  const target = box(targetId, { live: false, ended: false });
  target.field();
  expect(target.focus).toHaveBeenCalledOnce();
});

it.each(["blur", "unmount"])("clears focus when the old box leaves by %s", (leave) => {
  const source = box();
  source.field().onFocus();
  if (leave === "blur") source.field().onBlur({ currentTarget: { disabled: false } });
  else source.dispose();
  const targetId = nextId();
  expect(carryUnsent(source.runId, targetId)).toBe(true);
  const target = box(targetId, { live: false, ended: false });
  target.field();
  expect(target.focus).not.toHaveBeenCalled();
});

it("waits until a focused replacement's box is enabled", () => {
  const source = box();
  source.type("draft");
  source.field().onFocus();
  const targetId = nextId();
  expect(carryUnsent(source.runId, targetId)).toBe(true);
  const target = box(targetId, { live: false, ended: true });
  target.field();
  expect(target.focus).not.toHaveBeenCalled();
  target.state.ended = false;
  target.field();
  expect(target.focus).toHaveBeenCalledOnce();
});

it("leaves Enter that ends composition to the browser", () => {
  const view = box();
  const send = vi.spyOn(sending, "sendLocal").mockResolvedValue();
  view.type("being composed");
  const preventDefault = vi.fn();
  view.field().onKeyDown({ nativeEvent: { key: "Enter", shiftKey: false, isComposing: true }, preventDefault });
  expect(preventDefault).not.toHaveBeenCalled();
  expect(send).not.toHaveBeenCalled();
});

it("keeps each run's text and file bytes when another run is opened", async () => {
  const first = box();
  const second = box();
  const file = new File([new Uint8Array([1, 2, 3])], "notes.bin");
  first.type("first draft");
  first.attach([file]);
  second.type("second draft");
  const reopened = box(first.runId);
  expect(reopened.field().value).toBe("first draft");
  expect(reopened.attachments().files[0]).toBe(file);
  expect(new Uint8Array(await reopened.attachments().files[0].arrayBuffer())).toEqual(new Uint8Array([1, 2, 3]));
  expect(box(second.runId).field().value).toBe("second draft");
});

it("carries failed sends in order with keys, files and bytes, and moves the draft", async () => {
  const source = box();
  const target = box();
  const upload = new File([new Uint8Array([4, 5, 6])], "failed.bin");
  const typed = new File(["typed bytes"], "typed.txt");
  source.type("typed text");
  source.attach([typed]);
  const read = vi.spyOn(apiFiles, "uploadFile").mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValue(create(UploadFileResponseSchema, { path: "/input/failed.bin" }));
  const send = vi.spyOn(sessions, "sendInput").mockResolvedValue(create(SendInputResponseSchema));
  await sendLocal(source.runId, BigInt(source.runId), "failed text", 10n, [upload]);
  const failed = localMsgs(source.runId)[0];
  const another: LocalMsg = {
    ikey: "second", text: "next failure", after: "10", at: failed.at + 2, status: "failed", error: "offline",
    files: [{ name: "ready.txt", size: 3, path: "/input/ready.txt" }],
  };
  const stored: LocalMsg = { ikey: "sent", text: "landed", after: "10", at: failed.at + 1, status: "sent" };
  saveLocalMsgs(source.runId, [failed, stored, another]);
  saveLocalMsgs(target.runId, [{ ...another, ikey: "existing" }]);
  expect(carryUnsent(source.runId, target.runId)).toBe(true);
  expect(localMsgs(source.runId)).toEqual([]);
  expect(localMsgs(target.runId)).toEqual([{ ...another, ikey: "existing" }, failed, another]);
  const moved = box(target.runId);
  expect(moved.field().value).toBe("typed text");
  expect(moved.attachments().files[0]).toBe(typed);
  expect(box(source.runId).field().value).toBe("");
  await retryLocal(target.runId, BigInt(target.runId), failed.ikey);
  expect(read).toHaveBeenLastCalledWith({ sessionId: BigInt(target.runId), name: "failed.bin", content: new Uint8Array([4, 5, 6]) });
  expect(send).toHaveBeenLastCalledWith({ sessionId: BigInt(target.runId), text: "failed text", idempotencyKey: failed.ikey, filePaths: ["/input/failed.bin"] });
});

it.each(["text", "files"])("keeps a replacement's existing %s and leaves the blocked draft on its original run", (occupied) => {
  const source = box();
  const target = box();
  source.type("source draft");
  source.attach([new File(["source"], "source.txt")]);
  if (occupied === "text") target.type("target draft");
  else target.attach([new File(["target"], "target.txt")]);
  expect(carryUnsent(source.runId, target.runId)).toBe(true);
  const kept = box(target.runId);
  expect(kept.field().value).toBe(occupied === "text" ? "target draft" : "");
  expect(kept.attachments().files.map((f) => f.name)).toEqual(occupied === "files" ? ["target.txt"] : []);
  expect(box(source.runId).field().value).toBe("source draft");
  expect(box(source.runId).attachments().files[0].name).toBe("source.txt");
});

it("moves nothing while an old message is still sending", () => {
  const source = box();
  const target = box();
  source.type("waiting draft");
  const messages: LocalMsg[] = [
    { ikey: "failed", text: "keep", status: "failed", at: 0, after: "10", error: "offline" },
    { ikey: "pending", text: "/clear", status: "sending", at: performance.timeOrigin, after: "10" },
  ];
  saveLocalMsgs(source.runId, messages);
  expect(carryUnsent(source.runId, target.runId)).toBe(false);
  expect(localMsgs(source.runId)).toEqual(messages);
  expect(localMsgs(target.runId)).toEqual([]);
  expect(box(source.runId).field().value).toBe("waiting draft");
  expect(box(target.runId).field().value).toBe("");
});

it("carries a send interrupted by closing the page as failed, in order with its files and key", () => {
  const source = box();
  const target = box();
  const interrupted: LocalMsg = {
    ikey: "interrupted", text: "Before reload", status: "sending", at: performance.timeOrigin - 1, after: "10",
    files: [{ name: "notes.txt", size: 5, path: "/input/notes.txt" }],
  };
  const failed: LocalMsg = {
    ikey: "failed", text: "Another failure", status: "failed", at: performance.timeOrigin + 1, after: "10", error: "Offline",
  };
  saveLocalMsgs(source.runId, [interrupted, failed]);
  expect(carryUnsent(source.runId, target.runId)).toBe(true);
  expect(localMsgs(source.runId)).toEqual([]);
  expect(localMsgs(target.runId)).toEqual([
    { ...interrupted, status: "failed", error: "The page was closed before the daemon confirmed this message." },
    failed,
  ]);
});
