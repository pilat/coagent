import { ReactFlow } from "@xyflow/react";
import { afterEach, expect, it, vi } from "vitest";
import { placed } from "../lib/pipelineLayout";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { Canvas } from "./Canvas";

vi.mock("@xyflow/react", async (original) => ({
  ...(await original<typeof import("@xyflow/react")>()),
  ReactFlow: vi.fn(() => null),
  useReactFlowStoreApi: () => ({ viewportStore: { getState: () => ({ width: 1180, height: 720 }) } }),
}));

afterEach(() => vi.unstubAllGlobals());

it.each([
  { focus: "nothing", removes: true },
  { focus: "the canvas", removes: true },
  { focus: "a button elsewhere", removes: false },
])("answers Delete with the focus on $focus: $removes", async ({ focus, removes }) => {
  const body = {};
  const active = { closest: () => (focus === "the canvas" ? {} : null) };
  vi.stubGlobal("document", { body, activeElement: focus === "nothing" ? body : active });
  const onDelete = vi.fn();
  const edits = { after: vi.fn(), into: vi.fn(), onConnect: vi.fn(), onDelete, onArrange: vi.fn(), onMove: vi.fn() };
  render(<Canvas pipeline={placed(checkedChange())} selected="Lint" onSelect={vi.fn()} edits={edits} />);
  const { onBeforeDelete } = vi.mocked(ReactFlow).mock.calls.at(-1)![0];
  expect(await onBeforeDelete?.({ nodes: [{ id: "Lint" }], edges: [] } as never)).toBe(false);
  expect(onDelete.mock.calls).toEqual(removes ? [["Lint"]] : []);
});

it("takes a click with a small movement for a click", () => {
  render(<Canvas pipeline={placed(checkedChange())} onSelect={vi.fn()} />);
  const { paneDragThreshold, nodeDragThreshold } = vi.mocked(ReactFlow).mock.calls.at(-1)![0];
  expect(paneDragThreshold).toBeGreaterThan(1);
  expect(nodeDragThreshold).toBe(paneDragThreshold);
});

it("groups mouse frames including release, while each keyboard move has no mouse gesture", () => {
  const onMove = vi.fn();
  render(
    <Canvas
      pipeline={placed(checkedChange())}
      onSelect={vi.fn()}
      edits={{
        after: vi.fn(),
        into: vi.fn(),
        onConnect: vi.fn(),
        onDelete: vi.fn(),
        onArrange: vi.fn(),
        onMove,
      }}
    />,
  );
  const props = vi.mocked(ReactFlow).mock.calls.at(-1)![0];
  const move = (dragging: boolean) =>
    props.onNodesChange?.({
      getForElement: (id: string) =>
        id === "Lint" ? [{ id, type: "position", position: { x: 100, y: 200 }, dragging }] : [],
    } as never);
  move(false);
  Reflect.apply(props.onNodeDragStart!, undefined, []);
  move(true);
  move(false);
  if (props.onNodeDragStop) Reflect.apply(props.onNodeDragStop, undefined, []);
  move(false);
  Reflect.apply(props.onNodeDragStart!, undefined, []);
  move(true);
  const gestures = onMove.mock.calls.map((call) => call[3]);
  expect(gestures[0]).toBeUndefined();
  expect(gestures[1]).toBeDefined();
  expect(gestures[2]).toBe(gestures[1]);
  expect(gestures[3]).toBeUndefined();
  expect(gestures[4]).not.toBe(gestures[1]);
});
