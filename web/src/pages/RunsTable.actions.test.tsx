import { Children, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot, type Run } from "../lib/runs";
import { S, type Root } from "../lib/store";
import { render } from "../test/render";
import { DataTable } from "../ui/DataTable";
import { RunsTable } from "./RunsTable";

vi.mock("../ui/DataTable", async (original) => ({
  ...await original<typeof import("../ui/DataTable")>(), DataTable: vi.fn(() => null),
}));
vi.mock("../run/RunActions", async (original) => ({
  ...await original<typeof import("../run/RunActions")>(),
  useAct: () => ({ act: async (call: () => Promise<unknown>) => { await call(); return true; }, error: "" }),
}));

type Node = ReactElement<{ children: ReactNode; onClick: (event: { detail: number }) => void }>;

function stopOf(root: Root): Node {
  const run: Run = { id: root.key, title: root.title, project: "shop", workDir: "/work/shop", model: "", started: null, last: null, root };
  render(<RunsTable runs={[run]} sort={{ by: "Last activity", desc: true }} onSort={() => {}} page={1} onPageChange={() => {}} />);
  const column = vi.mocked(DataTable).mock.calls.at(-1)![0].columns.find((item) => item.title === "Actions")!;
  const cell = column.cell(run) as ReactElement;
  const group = (cell.type as (props: typeof cell.props) => Node)(cell.props);
  const tooltip = Children.toArray(group.props.children)[0] as Node;
  return tooltip.props.children as Node;
}

afterEach(() => {
  S.roots.clear();
  vi.restoreAllMocks();
});

it.each([0, 1])("accepts a row Stop click with detail %s", (detail) => {
  const root = { ...storedRoot(7n), over: false };
  S.roots.set(root.key, root);
  const stop = vi.spyOn(sessions, "stopSession").mockResolvedValue({} as never);
  stopOf(root).props.onClick({ detail });
  expect(stop).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
});

it("does not stop the next row with the second click after Working loses a run", () => {
  const first = { ...storedRoot(7n), over: false };
  const second = { ...storedRoot(8n), over: false };
  S.roots.set(first.key, first);
  S.roots.set(second.key, second);
  const stop = vi.spyOn(sessions, "stopSession").mockResolvedValue({} as never);
  stopOf(first).props.onClick({ detail: 1 });
  S.roots.delete(first.key);
  stopOf(second).props.onClick({ detail: 2 });
  expect(stop).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
  stopOf(second).props.onClick({ detail: 0 });
  expect(stop.mock.calls).toEqual([[{ sessionId: 7n }], [{ sessionId: 8n }]]);
});
