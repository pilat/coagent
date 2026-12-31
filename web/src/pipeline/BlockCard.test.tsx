import { create } from "@bufbuild/protobuf";
import { ReactFlowProvider } from "@xyflow/react";
import { expect, it } from "vitest";
import { BlockKind, BlockSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BlockCard } from "./BlockCard";

it("shows Default model before the model list arrives", () => {
  const models = S.models;
  S.models = [];
  try {
    const block = create(BlockSchema, { name: "Implement", kind: BlockKind.AI, ai: { message: "Work" } });
    const html = render(
      <ReactFlowProvider>
        <BlockCard
          id={block.name}
          type="block"
          data={{ block }}
          selected={false}
          dragging={false}
          draggable={false}
          selectable
          deletable={false}
          isConnectable={false}
          zIndex={0}
          positionAbsoluteX={0}
          positionAbsoluteY={0}
        />
      </ReactFlowProvider>,
    );
    expect(html).toContain("Default model");
  } finally {
    S.models = models;
  }
});
