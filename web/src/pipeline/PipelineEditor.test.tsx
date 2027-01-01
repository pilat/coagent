import { Children, isValidElement, type ComponentProps, type ReactElement, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { BlockKind, ConnectionOutcome } from "../gen/coagent/v1/coagent_pb";
import { updateBlock } from "../lib/pipelineEdits";
import { checkedChange } from "../test/pipeline";
import { draftHook } from "../test/draftHook";
import { Canvas } from "./Canvas";
import { ChosenPanel } from "./ChosenPanel";
import { EditorBar } from "./EditorBar";
import { focusCanvasItem } from "./focus";
import { PipelineEditor } from "./PipelineEditor";
import { PipelineTitle } from "./PipelineTitle";
import { usePipelineDraft, type PipelineDraft } from "./usePipelineDraft";

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: vi.fn(),
  useRef: vi.fn(),
  useMemo: vi.fn(),
  useEffect: vi.fn(),
}));
vi.mock("./usePipelineDraft", () => ({ usePipelineDraft: vi.fn() }));
vi.mock("./useLeaveGuard", () => ({
  useLeaveGuard: () => ({ asked: false, release: vi.fn(), stay: vi.fn(), leave: vi.fn() }),
}));
vi.mock("./focus", () => ({ focusCanvasItem: vi.fn() }));

const cleanups: (() => void)[] = [];

beforeEach(() => vi.stubGlobal("document", { body: {}, activeElement: {} }));

type Chosen = ComponentProps<typeof ChosenPanel>;

/** The editor over a pipeline whose changes count at once. */
function editing(chosen = "") {
  let draft = checkedChange();
  const undo = vi.fn();
  const change = (next: typeof draft) => {
    draft = next;
  };
  const view = draftHook(() => {
    vi.mocked(usePipelineDraft).mockReturnValue({
      draft,
      stored: draft,
      change,
      undo,
      problems: [],
    } as unknown as PipelineDraft);
    const back = { label: "Pipelines", route: { page: "pipelines" } } as const;
    return PipelineEditor({ pipeline: draft, chosen, back, onStored: vi.fn() });
  });
  cleanups.push(view.close);
  const drawn = () => elements(view.draw());
  const panel = () => drawn().find((node) => node.type === ChosenPanel)!.props as Chosen;
  const root = () => drawn().find((node) => node.type === "div")!.props as ComponentProps<"div">;
  return { panel, root, undo };
}

it("hands the focus to a new block's name for its first opening only", () => {
  const { panel } = editing();
  panel().onAdd(BlockKind.BASH, "Push", { on: ConnectionOutcome.SUCCESS, test: undefined });
  expect(panel()).toMatchObject({ selected: "Bash", fresh: true });
  expect(panel().fresh).toBe(true);
  panel().onSelect("");
  panel();
  panel().onSelect("Bash");
  expect(panel()).toMatchObject({ selected: "Bash", fresh: false });
});

it("closes an open list by Escape before the panel it stands in", () => {
  const { panel, root } = editing("Lint");
  const escape = (isListOpen: boolean) => {
    const target = {
      closest: (selector: string) => (selector === "aside" ? {} : null),
      getAttribute: (name: string) => (name === "data-mantine-stop-propagation" && isListOpen ? "true" : null),
    };
    root().onKeyDown?.({ key: "Escape", target } as never);
    return panel().selected;
  };
  expect(escape(true)).toBe("Lint");
  expect(escape(false)).toBe("");
});

it.each([
  { field: "a line of text", props: { type: "text" }, undoes: false },
  { field: "a script", props: { tagName: "TEXTAREA" }, undoes: false },
  { field: "a list to pick from", props: { type: "text", readOnly: true }, undoes: true },
  { field: "an outcome", props: { type: "radio" }, undoes: true },
  { field: "a switch", props: { type: "checkbox" }, undoes: true },
  { field: "a card", props: { tagName: "DIV" }, undoes: true },
])("undoes by Ctrl+Z with the focus on $field: $undoes", ({ props, undoes }) => {
  class Input {}
  class Textarea {}
  vi.stubGlobal("HTMLInputElement", Input);
  vi.stubGlobal("HTMLTextAreaElement", Textarea);
  const listen = vi.spyOn(window, "addEventListener");
  const { panel, undo } = editing();
  panel();
  const press = listen.mock.calls.find(([type]) => type === "keydown")![1] as (event: unknown) => void;
  const kind = props.tagName === "TEXTAREA" ? Textarea : props.tagName ? Object : Input;
  const target = Object.assign(new kind(), { readOnly: false }, props);
  press({ key: "z", code: "KeyZ", ctrlKey: true, target, preventDefault: vi.fn() });
  expect(undo).toHaveBeenCalledTimes(undoes ? 1 : 0);
  listen.mockRestore();
});

it.each([
  { layout: "a Cyrillic layout", key: "я" },
  { layout: "Caps Lock", key: "Z" },
])("undoes by Ctrl+Z on $layout", ({ key }) => {
  vi.stubGlobal("HTMLInputElement", class {});
  vi.stubGlobal("HTMLTextAreaElement", class {});
  const listen = vi.spyOn(window, "addEventListener");
  const { panel, undo } = editing();
  panel();
  const press = listen.mock.calls.find(([type]) => type === "keydown")![1] as (event: unknown) => void;
  press({ key, code: "KeyZ", ctrlKey: true, target: {}, preventDefault: vi.fn() });
  expect(undo).toHaveBeenCalledTimes(1);
  listen.mockRestore();
});

it("keeps distinct drags and keyboard moves separate in Undo", () => {
  const pipeline = checkedChange();
  const change = vi.fn();
  vi.mocked(usePipelineDraft).mockReturnValue({
    draft: pipeline,
    stored: pipeline,
    change,
    problems: [],
  } as unknown as PipelineDraft);
  const view = draftHook(() =>
    PipelineEditor({
      pipeline,
      back: { label: "Pipelines", route: { page: "pipelines" } },
      onStored: vi.fn(),
    }),
  );
  cleanups.push(view.close);
  const canvas = elements(view.draw()).find((node) => node.type === Canvas)!.props as ComponentProps<typeof Canvas>;
  const move = canvas.edits!.onMove as (name: string, x: number, y: number, gesture?: number) => void;
  move("Lint", 100, 200, 1);
  move("Lint", 110, 200, 1);
  move("Lint", 120, 200, 2);
  move("Lint", 130, 200);
  const kinds = change.mock.calls.map((call) => call[1]);
  expect(kinds[0]).toBe(kinds[1]);
  expect(kinds[2]).not.toBe(kinds[1]);
  expect(kinds[3]).toBeUndefined();
});

/** The editor over a draft that keeps its steps. */
async function drafting(chosen = "") {
  const pipeline = checkedChange();
  const actual = await vi.importActual<typeof import("./usePipelineDraft")>("./usePipelineDraft");
  const view = draftHook(() => {
    vi.mocked(usePipelineDraft).mockReturnValue(actual.usePipelineDraft(pipeline));
    return PipelineEditor({
      pipeline,
      chosen,
      back: { label: "Pipelines", route: { page: "pipelines" } },
      onStored: vi.fn(),
    });
  });
  cleanups.push(view.close);
  const bar = () =>
    elements(view.draw()).find((node) => node.type === EditorBar)!.props as ComponentProps<typeof EditorBar>;
  return { view, work: () => bar().work };
}

it("undoes each committed pipeline name in a separate step", async () => {
  const { view, work } = await drafting();
  const title = () => view.draw().props.heading as ReactElement<ComponentProps<typeof PipelineTitle>>;
  title().props.onRename("Two");
  title().props.onRename("Three");
  work().undo();
  expect(title().props.name).toBe("Two");
  work().undo();
  expect(title().props.name).toBe(checkedChange().name);
});

it("undoes what was typed in one stay in a field, not what was typed there before", async () => {
  const { view, work } = await drafting("Lint");
  const script = () => work().draft.blocks[1].script;
  const type = (text: string) => work().change(updateBlock(work().draft, "Lint", { script: text }), "script Lint");
  const leave = () => {
    const root = elements(view.draw()).find((node) => node.type === "div")!.props as ComponentProps<"div">;
    root.onBlur?.({} as never);
  };
  type("make");
  type("make check");
  leave();
  type("make checks");
  work().undo();
  expect(script()).toBe("make check");
  work().undo();
  expect(script()).toBe(checkedChange().blocks[1].script);
});

it.each([
  { active: "body", opened: "Lint>Fix", focused: 1 },
  { active: "card", opened: "Lint>Fix", focused: 0 },
  { active: "body", opened: "Lint", focused: 0 },
])("focuses the panel of $opened $focused times with the focus on the $active", ({ active, opened, focused }) => {
  const pipeline = checkedChange();
  vi.mocked(usePipelineDraft).mockReturnValue({
    draft: pipeline,
    stored: pipeline,
    problems: [],
  } as unknown as PipelineDraft);
  const focus = vi.fn();
  const body = {};
  vi.stubGlobal("document", { body, activeElement: active === "body" ? body : {} });
  const root = { querySelector: vi.fn(() => ({ focus })) };
  const view = draftHook(() => {
    const node = PipelineEditor({
      pipeline,
      chosen: "Lint",
      back: { label: "Pipelines", route: { page: "pipelines" } },
      onStored: vi.fn(),
    });
    const editor = elements(node).find((element) => element.type === "div")!;
    (editor.props as { ref: { current: unknown } }).ref.current = root;
    return node;
  });
  cleanups.push(view.close);
  const panel = elements(view.draw()).find((node) => node.type === ChosenPanel)!.props as Chosen;
  panel.onSelect(opened);
  view.draw();
  expect(focus).toHaveBeenCalledTimes(focused);
});

function elements(node: ReactNode): ReactElement<{ children?: ReactNode }>[] {
  return Children.toArray(node).flatMap((child) => {
    if (!isValidElement<{ children?: ReactNode }>(child)) return [];
    return [child, ...elements(child.props.children)];
  });
}

afterEach(() => {
  cleanups.splice(0).forEach((close) => close());
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

it.each([
  ["Fix", "key"],
  ["Fix", "button"],
  ["Lint>Fix", "key"],
  ["Lint>Fix", "button"],
])("clears selection and closes the panel after removing %s by %s while focusing its source", (id, via) => {
  const pipeline = checkedChange();
  const change = vi.fn();
  vi.mocked(usePipelineDraft).mockReturnValue({
    draft: pipeline,
    stored: pipeline,
    change,
    problems: [],
    dirty: false,
  } as unknown as PipelineDraft);
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => callback(0));
  const view = draftHook(() =>
    PipelineEditor({
      pipeline,
      chosen: id,
      back: { label: "Pipelines", route: { page: "pipelines" } },
      onStored: vi.fn(),
    }),
  );
  cleanups.push(view.close);
  const first = elements(view.draw());
  if (via === "key") {
    const canvas = first.find((node) => node.type === Canvas)!.props as ComponentProps<typeof Canvas>;
    canvas.edits!.onDelete(id);
  } else {
    const panel = first.find((node) => node.type === ChosenPanel)!.props as ComponentProps<typeof ChosenPanel>;
    panel.onRemove(id);
  }
  const after = elements(view.draw());
  expect((after.find((node) => node.type === Canvas)!.props as ComponentProps<typeof Canvas>).selected).toBe("");
  expect((after.find((node) => node.type === ChosenPanel)!.props as ComponentProps<typeof ChosenPanel>).selected).toBe(
    "",
  );
  expect(focusCanvasItem).toHaveBeenCalledWith("Lint", null);
  expect(change).toHaveBeenCalledOnce();
});
