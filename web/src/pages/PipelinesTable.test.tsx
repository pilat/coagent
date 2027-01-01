import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { afterEach, expect, it, vi } from "vitest";
import { RunState, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { P } from "../lib/pipelines";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import type { Column } from "../ui/DataTable";
import { holdRows } from "../ui/useHeldRows";
import { PipelinesTable } from "./PipelinesTable";
import css from "./pages.module.css";

afterEach(() => {
  P.pipelines = [];
});

it("sorts by the earliest active next start and shows skips, paused schedules and no next start", () => {
  const early = timestampFromDate(new Date("2027-01-02T08:00Z"));
  const later = timestampFromDate(new Date("2027-01-02T10:00Z"));
  const [schedule] = checkedChange().schedules;
  const earlyPipeline = { ...checkedChange(), schedules: [
    { ...schedule, nextAt: later, note: "skipped 2 Jan 09:00 (UTC): run #812 was still running" },
    { ...schedule, cron: "0 8 * * *", nextAt: early },
  ] };
  const latePipeline = { ...checkedChange(), id: 8n, schedules: [
    { ...schedule, nextAt: later }, { ...schedule, nextAt: early, paused: true },
  ] };
  const paused = { ...checkedChange(), id: 9n, schedules: [{ ...schedule, nextAt: early, paused: true }] };
  const unknown = { ...checkedChange(), id: 10n };
  const manual = { ...checkedChange(), id: 11n, schedules: [] };
  const props = {
    pipelines: [manual, paused, latePipeline, unknown, earlyPipeline],
    sort: { by: "Next start", desc: false },
    onSort: vi.fn(),
  };
  const { columns, rows } = PipelinesTable(props).props;
  expect(columns.find(({ title }: Column<Pipeline>) => title === "Next start")?.firstDesc).toBe(false);
  expect(rows.map(({ id }: Pipeline) => id)).toEqual([7n, 8n, 11n, 9n, 10n]);
  const descending = PipelinesTable({ ...props, sort: { ...props.sort, desc: true } }).props.rows;
  expect(descending.map(({ id }: Pipeline) => id)).toEqual([8n, 7n, 11n, 9n, 10n]);
  const html = render(<PipelinesTable {...props} />);
  expect(html).toMatch(/<small class="[^"]*timeZone[^"]*">your time<\/small>/);
  for (const text of [
    "Next start",
    "skipped 2 Jan 09:00 (UTC): run #812 was still running",
    "Paused",
    "Next start not known yet",
    "By hand",
  ]) {
    expect(html).toContain(text);
  }
});

it.each([true, false])("leaves at least 150 pixels for the pipeline name (project column: %s)", (withProject) => {
  const { columns, minWidth } = PipelinesTable({
    pipelines: [checkedChange()], withProject, sort: { by: "Pipeline", desc: false }, onSort: vi.fn(),
  }).props as { columns: Column<Pipeline>[]; minWidth: number };
  const width = (table: number, withBlocks: boolean) => table - columns
    .filter(({ title }) => withBlocks || title !== "Blocks")
    .reduce((total, { width }) => {
      const pixels = typeof width === "string" ? table * parseFloat(width) / 100 : width ?? 0;
      return total + pixels;
    }, 0);
  const blocks = columns.find(({ title }) => title === "Blocks");
  expect(blocks).not.toHaveProperty("wide");
  expect(blocks).toMatchObject({ className: css.pipelineBlocks });
  expect(width(minWidth, false)).toBeGreaterThanOrEqual(150);
  for (const table of [1080, 1200, 1320]) {
    expect(width(table, true), `pipeline name at ${table}px table width`).toBeGreaterThanOrEqual(150);
  }
});

it("shows the full server skip note without a tooltip or an added zone", () => {
  const pipeline = checkedChange();
  const local = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const other = local === "Asia/Tokyo" ? "Europe/Berlin" : "Asia/Tokyo";
  const note = `skipped 2 Jan 09:00 (${other}): run #812 was still running`;
  pipeline.schedules[0] = { ...pipeline.schedules[0], timeZone: other, note };
  const html = render(
    <PipelinesTable pipelines={[pipeline]} sort={{ by: "Pipeline", desc: false }} onSort={vi.fn()} />,
  );
  const [, attributes, text] = html.match(/<p([^>]*class="[^"]*skipped[^"]*"[^>]*)>([^<]*)<\/p>/) ?? [];
  expect(text).toBe(note);
  expect(attributes).not.toMatch(/data-truncate|title=/);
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
