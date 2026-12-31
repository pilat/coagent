import { afterEach, expect, it, vi } from "vitest";
import { RunState } from "../gen/coagent/v1/coagent_pb";
import { P } from "../lib/pipelines";
import { checkedChange } from "../test/pipeline";
import { holdRows } from "../ui/useHeldRows";
import { PipelinesTable } from "./PipelinesTable";

afterEach(() => {
  P.pipelines = [];
});

it("holds pipeline order under the pointer with the newest facts", () => {
  const first = checkedChange();
  const second = { ...checkedChange(), id: 8n, name: "Digest" };
  P.pipelines = [first, second];
  const props = { pipelines: P.pipelines, sort: { by: "Pipeline", desc: false }, onSort: vi.fn() };
  const table = PipelinesTable(props);
  expect(table.props.hold).toBeDefined();
  const newest = {
    ...first,
    name: "Zebra",
    lastRun: { $typeName: "coagent.v1.RunSummary" as const, id: 10n, state: RunState.FAILED },
  };
  P.pipelines = [second, newest];
  const held = holdRows(table.props.rows, P.pipelines, table.props.rowKey, table.props.hold!.current);
  expect(held.map((pipeline) => pipeline.id)).toEqual([7n, 8n]);
  expect(held[0].lastRun?.state).toBe(RunState.FAILED);
  expect(held[0].name).toBe("Zebra");
});
