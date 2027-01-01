import { EdgeLabelRenderer, Position } from "@xyflow/react";
import type { ReactElement, ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { placed } from "../lib/pipelineLayout";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { ConnectionLine, labelSize } from "./ConnectionLine";
import { drawnConnections } from "./drawing";
import { focusCanvasItem } from "./focus";

vi.mock("./focus", () => ({ focusCanvasItem: vi.fn() }));
const layer = vi.hoisted(() => ({ children: null as ReactNode }));
vi.mock("@xyflow/react", async (original) => ({
  ...await original<typeof import("@xyflow/react")>(),
  EdgeLabelRenderer: vi.fn(({ children }: { children: ReactNode }) => {
    layer.children = children;
    return null;
  }),
}));

it("renders the unchanged SVG label in the library's layer above every line without another tab stop", () => {
  const edge = drawnConnections(placed(checkedChange()), "")[3];
  edge.data!.faulty = true;
  const html = render(
    <svg>
      <ConnectionLine
        id={edge.id}
        source={edge.source}
        target={edge.target}
        data={edge.data}
        type="connection"
        selected
        sourceX={0}
        sourceY={0}
        targetX={0}
        targetY={0}
        sourcePosition={Position.Bottom}
        targetPosition={Position.Top}
      />
    </svg>,
  );
  expect(EdgeLabelRenderer).toHaveBeenCalled();
  expect(html).not.toContain("On failure");
  const label = render(layer.children);
  const size = labelSize(edge.data!.connection);
  expect(label).toContain("On failure");
  expect(label).toContain("at most 3 times");
  expect(label).toContain(`width="${size.width}" height="${size.height}"`);
  expect(label).toContain("data-selected=\"true\"");
  expect(label).toContain("data-faulty=\"true\"");
  expect(label).toContain("pointer-events:all");
  expect(label).toContain("nopan");
  expect(label).not.toContain("tabindex");
  expect(label).not.toContain("<style>");
  // The line is what the Delete key asks for.
  (layer.children as ReactElement<{ onClick?: () => void }>).props.onClick?.();
  expect(focusCanvasItem).toHaveBeenCalledWith("Lint>Fix");
});
