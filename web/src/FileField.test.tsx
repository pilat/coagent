import { ActionIcon, Pill } from "@mantine/core";
import { Children, isValidElement, useRef, useState, type ElementType, type ReactNode } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { FileField } from "./FileField";
import { MAX_FILE } from "./lib/files";
import { render } from "./test/render";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState), useRef: vi.fn(react.useRef) };
});

type PickButton = { title: string; disabled: boolean; onClick: () => void };
type Picked = { files: File[]; value: string; parentElement?: typeof root };
type Picker = { type: string; multiple: boolean; hidden: boolean; disabled: boolean; onChange: (e: { target: Picked }) => void };

let selected: File[] = [];
let error = { files: selected, text: "" };
const setError = (next: unknown) => {
  error = next as typeof error;
};
const onChange = vi.fn((next: File[]) => {
  selected = next;
});
const picker = { click: vi.fn() };
const field = { focus: vi.fn() };
// The outer element, as the picker's input and a paste reach it.
const root = { querySelector: vi.fn(() => field) };

function find<P>(node: ReactNode, type: ElementType, label?: string): P | undefined {
  if (!isValidElement<Record<string, unknown>>(node)) return undefined;
  if (node.type === type && (!label || node.props["aria-label"] === label)) return node.props as P;
  for (const child of Children.toArray(node.props.children as ReactNode)) {
    const found = find<P>(child, type, label);
    if (found) return found;
  }
  return undefined;
}

// Called as a function, with its own two hooks answered here; Mantine's parts keep the real ones.
function draw(disabled = false) {
  vi.mocked(useState).mockReturnValueOnce([error, setError]);
  vi.mocked(useRef).mockReturnValueOnce({ current: picker });
  return FileField({ files: selected, onChange, disabled, children: (pick) => <div className="box">{pick}</div> });
}
const pickButton = (disabled = false) => find<PickButton>(draw(disabled), ActionIcon, "Add files");
const pickerInput = (disabled = false) => find<Picker>(draw(disabled), "input");

const textOf = (html: string) => html.replace(/<style.*?<\/style>/gs, "").replace(/<[^>]*>/g, "");

beforeEach(() => {
  vi.clearAllMocks();
  selected = [];
  error = { files: selected, text: "" };
});

it("draws nothing above an empty box, and the file button inside it without text", () => {
  const html = render(draw());
  expect(html).toMatch(/<div class="box"><button [^>]*type="button"/);
  expect(html).not.toContain('role="alert"');
  expect(textOf(html)).toBe("");
  expect(pickButton()).toMatchObject({ title: "Add files", disabled: false });
  expect(pickerInput()).toMatchObject({ type: "file", multiple: true, hidden: true, disabled: false });
});

it("opens the picker from the file button, turns the picked files into chips above the box and gives focus to the text field", () => {
  pickButton()!.onClick();
  expect(picker.click).toHaveBeenCalledTimes(1);
  const file = new File([new Uint8Array(2048)], "a.png");
  const target = { files: [file], value: "C:\\fakepath\\a.png", parentElement: root };
  pickerInput()!.onChange({ target });
  expect(onChange).toHaveBeenCalledWith([file]);
  expect(target.value).toBe("");
  expect(root.querySelector).toHaveBeenCalledWith("textarea");
  expect(field.focus).toHaveBeenCalledTimes(1);
  const html = render(draw());
  expect(textOf(html)).toBe("a.png · 2 KB");
  expect(html).toMatch(/<button [^>]*aria-label="Remove a.png"/);
  expect(html.indexOf("a.png · 2 KB")).toBeLessThan(html.indexOf('<div class="box">'));
  find<{ onRemove: () => void }>(draw(), Pill)!.onRemove();
  expect(selected).toEqual([]);
});

it("draws the chips first, then the size refusal, then the box", () => {
  const taken = new File(["x"], "notes.txt");
  pickerInput()!.onChange({ target: { files: [taken, { name: "large.mov", size: MAX_FILE + 1 } as File], value: "" } });
  expect(onChange).toHaveBeenCalledWith([taken]);
  const html = render(draw());
  const chip = html.indexOf("notes.txt · 1 bytes");
  const alert = html.indexOf('role="alert"');
  const refusal = html.indexOf("large.mov is 8.0 MB");
  expect(chip).toBeGreaterThan(-1);
  expect(alert).toBeGreaterThan(chip);
  expect(refusal).toBeGreaterThan(alert);
  expect(html.indexOf('<div class="box">')).toBeGreaterThan(refusal);
  expect(html).not.toContain("Remove large.mov");
});

it("disables the file button and the picker with the box", () => {
  expect(pickButton(true)?.disabled).toBe(true);
  expect(pickerInput(true)?.disabled).toBe(true);
  const preventDefault = vi.fn();
  draw(true).props.onPaste({ clipboardData: { types: ["Files"], files: [new File(["x"], "a.png")] }, preventDefault });
  expect(onChange).not.toHaveBeenCalled();
  expect(preventDefault).not.toHaveBeenCalled();
});

it("takes a pasted file without moving focus", () => {
  const file = new File(["x"], "shot.png");
  const preventDefault = vi.fn();
  draw().props.onPaste({ clipboardData: { types: ["Files"], files: [file] }, target: root, currentTarget: root, preventDefault });
  expect(onChange).toHaveBeenCalledWith([file]);
  expect(preventDefault).toHaveBeenCalledTimes(1);
  expect(root.querySelector).not.toHaveBeenCalled();
  expect(field.focus).not.toHaveBeenCalled();
});

it("keeps the oversize error and selected files untouched on plain-text paste", () => {
  const preventDefault = vi.fn();
  draw().props.onPaste({
    clipboardData: { types: ["Files"], files: [{ name: "large.mov", size: MAX_FILE + 1 }] },
    preventDefault,
  });
  expect(render(draw())).toContain("large.mov is 8.0 MB");
  onChange.mockClear();
  draw().props.onPaste({ clipboardData: { types: ["text/plain"], files: [] }, preventDefault });
  expect.soft(onChange).not.toHaveBeenCalled();
  const html = render(draw());
  expect.soft(html).toContain("large.mov is 8.0 MB");
  expect.soft(html).not.toContain("Remove ");
  expect(preventDefault).not.toHaveBeenCalled();
});
