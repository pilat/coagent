import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, type ComponentProps, type ReactNode } from "react";
import { expect, it, vi } from "vitest";
import type { Select } from "@mantine/core";
import { BlockSchema } from "../gen/coagent/v1/coagent_pb";
import { removeInput } from "../lib/pipelineStart";
import { draftHook } from "../test/draftHook";
import { checkedChange } from "../test/pipeline";
import { InputItem } from "./InputItem";
import { ScheduleItem } from "./ScheduleItem";
import { StartPanel } from "./StartPanel";

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: vi.fn(),
  useRef: vi.fn(),
  useMemo: vi.fn(),
  useEffect: vi.fn(),
}));

function elements(node: ReactNode): React.ReactElement<{ children?: ReactNode }>[] {
  return Children.toArray(node).flatMap((child) =>
    isValidElement<{ children?: ReactNode }>(child) ? [child, ...elements(child.props.children)] : [],
  );
}

function panel(stored = checkedChange()) {
  let pipeline = stored;
  const view = draftHook(() => StartPanel({
    pipeline,
    stored,
    problems: [],
    onChange: (next) => {
      pipeline = next;
    },
    onClose: vi.fn(),
    children: null,
  }));
  return {
    draw: view.draw,
    change: (next: typeof pipeline) => {
      pipeline = next;
    },
    inputs: () => elements(view.draw()).filter((node) => node.type === InputItem)
      .map((node) => node.props as ComponentProps<typeof InputItem>),
    schedules: () => elements(view.draw()).filter((node) => node.type === ScheduleItem)
      .map((node) => node.props as ComponentProps<typeof ScheduleItem>),
  };
}

it("names still-used removed inputs until their references go away or they are declared again", () => {
  const stored = checkedChange();
  stored.blocks[0].ai!.instructions = "{{input.task}}";
  stored.blocks[0].ai!.message = "";
  stored.blocks.unshift(create(BlockSchema, { name: "Prepare", script: 'echo "$COAGENT_INPUT_TASK"' }));
  const view = panel(stored);
  const [task] = view.inputs();
  const item = InputItem(task);
  item.props.onRemove();
  const notice = () => elements(view.draw())
    .map(({ props }) => props.children)
    .find((text) => typeof text === "string" && text.startsWith("No input "));
  expect(notice()).toBe("No input task. Still used by Prepare, Implement.");
  view.change(stored);
  expect(notice()).toBeUndefined();
  const withoutTask = removeInput(stored, "task");
  view.change({ ...withoutTask, blocks: checkedChange().blocks.slice(1) });
  expect(notice()).toBeUndefined();
});

it.each(["inputs", "schedules"] as const)("closes %s on an outside count change and keeps an open sibling", (list) => {
  const stored = checkedChange();
  stored.schedules.push({ ...stored.schedules[0], cron: "0 8 * * *" });
  const view = panel(stored);
  const rows = view[list];
  rows()[1].onToggle();
  expect(rows().map(({ opened }) => opened)).toEqual([false, true]);
  const first = rows()[0];
  if ("input" in first) InputItem(first).props.onRemove();
  else first.onRemove();
  expect(rows().map(({ opened }) => opened)).toEqual([true]);
  view.change(stored);
  expect(rows().map(({ opened }) => opened)).toEqual([false, false]);
  view.change({ ...stored, [list]: stored[list].slice(1) });
  expect(rows().map(({ opened }) => opened)).toEqual([false]);
});

it.each([
  ["Asia/Kolkata", "Asia/Kolkata"],
  ["Etc/GMT+5", "Etc/GMT+5"],
  ["europe/berlin", "Europe/Berlin"],
])("offers a selectable time zone for %s", (search, zone) => {
  const [schedule] = checkedChange().schedules;
  const onChange = vi.fn();
  const item = ScheduleItem({
    schedule, onChange, inputs: [], problems: [], opened: true, onToggle: vi.fn(), onRemove: vi.fn(),
  });
  const time = Children.toArray(item.props.children)[0] as React.ReactElement;
  const fields = draftHook(() => (time.type as (props: typeof time.props) => ReactNode)(time.props));
  const select = () => elements(fields.draw())
    .map(({ props }) => props as ComponentProps<typeof Select>)
    .find(({ label }) => label === "Time zone")!;
  select().onSearchChange?.(search);
  expect(select().data).toContain(zone);
  if (search !== zone) expect(select().data).not.toContain(search);
  expect(onChange).not.toHaveBeenCalled();
  select().onChange?.(zone, { value: zone, label: zone });
  expect(onChange).toHaveBeenCalledWith({ timeZone: zone });
  select().onSearchChange?.("No/such-zone");
  expect(select().data).not.toContain("No/such-zone");
});
