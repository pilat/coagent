import { Children, isValidElement, useRef, useState, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { FileField } from "./FileField";
import { MAX_FILE } from "./lib/files";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn(),
}));

type PickButton = { type: string; title: string; disabled: boolean; onClick: () => void };
type Picked = { files: File[]; value: string; parentElement?: typeof root };
type Picker = { type: string; multiple: boolean; hidden: boolean; disabled: boolean; onChange: (e: { target: Picked }) => void };

let selected: File[] = [];
const onChange = vi.fn();
const picker = { click: vi.fn() };
const field = { focus: vi.fn() };
// The .file-field element, as the picker's input and a paste reach it.
const root = { querySelector: vi.fn() };

function find<P>(node: ReactNode, type: string, label?: string): P | undefined {
  if (!isValidElement<Record<string, unknown>>(node)) return undefined;
  if (node.type === type && (!label || node.props["aria-label"] === label)) return node.props as P;
  for (const child of Children.toArray(node.props.children as ReactNode)) {
    const found = find<P>(child, type, label);
    if (found) return found;
  }
  return undefined;
}

const draw = (disabled = false) =>
  FileField({ files: selected, onChange, disabled, children: (pick) => <div className="box">{pick}</div> });
const pickButton = (disabled = false) => find<PickButton>(draw(disabled), "button", "Add files");
const pickerInput = (disabled = false) => find<Picker>(draw(disabled), "input");

beforeEach(() => {
  selected = [];
  onChange.mockImplementation((next: File[]) => { selected = next; });
  root.querySelector.mockReturnValue(field);
  const setError = vi.fn();
  setError.mockImplementation((next) => vi.mocked(useState).mockReturnValue([next, setError]));
  vi.mocked(useState).mockReturnValue([{ files: selected, text: "" }, setError]);
  vi.mocked(useRef).mockReturnValue({ current: picker });
});

afterEach(() => vi.resetAllMocks());

it("draws nothing above an empty box, and the file button inside it without text", () => {
  const html = renderToStaticMarkup(draw());
  expect(html.startsWith('<div class="file-field"><div class="box"><button ')).toBe(true);
  expect(html).not.toContain("input-files");
  expect(html.replace(/<[^>]*>/g, "")).toBe("");
  expect(pickButton()).toMatchObject({ type: "button", title: "Add files", disabled: false });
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
  const html = renderToStaticMarkup(draw());
  expect(html.startsWith('<div class="file-field"><div class="input-files"><span class="file-chip"><span>a.png · 2 KB</span>')).toBe(true);
  expect(html).toContain('aria-label="Remove a.png"');
  expect(html).toContain('</span></div><div class="box">');
});

it("draws the chips first, then the size refusal, then the box", () => {
  const taken = new File(["x"], "notes.txt");
  pickerInput()!.onChange({ target: { files: [taken, { name: "large.mov", size: MAX_FILE + 1 } as File], value: "" } });
  expect(onChange).toHaveBeenCalledWith([taken]);
  const html = renderToStaticMarkup(draw());
  const chips = html.indexOf('<div class="input-files">');
  const refusal = html.indexOf('<p class="cp-err" role="alert">large.mov is 8.0 MB');
  const box = html.indexOf('<div class="box">');
  expect(chips).toBe('<div class="file-field">'.length);
  expect(refusal).toBeGreaterThan(chips);
  expect(box).toBeGreaterThan(refusal);
  expect(html.slice(chips, refusal)).toContain("notes.txt · 1 bytes");
  expect(html.slice(chips, refusal)).not.toContain("large.mov");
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
  expect(renderToStaticMarkup(draw())).toContain("large.mov is 8.0 MB");
  onChange.mockClear();
  draw().props.onPaste({ clipboardData: { types: ["text/plain"], files: [] }, preventDefault });
  expect.soft(onChange).not.toHaveBeenCalled();
  expect.soft(renderToStaticMarkup(draw())).toContain("large.mov is 8.0 MB");
  expect.soft(renderToStaticMarkup(draw())).not.toContain("input-files");
  expect(preventDefault).not.toHaveBeenCalled();
});
