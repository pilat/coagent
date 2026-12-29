import { OutputKind, OutputType, ToolCallState, type OutputRow, type SessionInput, type ToolCall } from "../gen/coagent/v1/coagent_pb";
import { hhmm, tsDate, type LocalMsg } from "../lib/store";

export const rowDate = (row: OutputRow) => tsDate(row.createdAt) ?? new Date(0);

/** One timeline block. `at` is the time to print, or "" when the block above already shows that minute. */
export type Item =
  | { k: "row"; row: OutputRow; at: string; key: string }
  | { k: "fold"; steps: OutputRow[]; key: string }
  | { k: "you"; m: LocalMsg; at: string; key: string }
  | { k: "in"; x: SessionInput; at: string; key: string }
  | { k: "day"; label: string; key: string }
  | { k: "new"; key: string };

/** A tool call as its trail line shows it. */
export type Tool = { id: string; name: string; arg: string; state: ToolCallState };
export type Step = { text: string; tools: Tool[] };

export function toolOf(call: ToolCall): Tool {
  return { id: call.id, name: call.name, arg: call.argument, state: call.state };
}

/** The calls of a step with their lines: the lines of a batch share one id. */
export function callsOf(tools: Tool[]): Tool[][] {
  const calls: Tool[][] = [];
  for (const tool of tools) {
    const last = calls.at(-1);
    if (last?.[0].id === tool.id) last.push(tool);
    else calls.push([tool]);
  }
  return calls;
}

const TRAIL = /^→ /;

function trailStart(lines: string[]): number {
  let i = lines.length;
  while (i > 0 && lines[i - 1].trim() === "") i--;
  const end = i;
  while (i > 0 && TRAIL.test(lines[i - 1])) i--;
  return i < end ? i : -1;
}

export const isStep = (row: OutputRow) => row.type === OutputType.MESSAGE && row.kind === OutputKind.STEP;

export function parseStep(row: OutputRow): Step {
  const lines = row.content.split("\n");
  const i = trailStart(lines);
  return { text: (i < 0 ? row.content : lines.slice(0, i).join("\n")).trim(), tools: row.toolCalls.map(toolOf) };
}

export function dayLabel(d: Date): string {
  const t = new Date();
  if (d.toDateString() === t.toDateString()) return "Today";
  const y = new Date(t.getTime() - 86400_000);
  if (d.toDateString() === y.toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short" });
}

const inDate = (x: SessionInput) => tsDate(x.receivedAt) ?? new Date(0);

/**
 * Output rows and the root's inputs merged by time; this browser's unconfirmed sends are placed after the row
 * that was newest when they were sent. Runs of step rows fold into one block; a time prints where the minute changes.
 * Nothing older than `floor` is drawn, so a list loaded less far back never leaves a gap in the other.
 * The host's copy of a sent message is left out while the input it mirrors is drawn.
 */
export function buildItems(
  allRows: OutputRow[],
  allInputs: SessionInput[],
  mine: LocalMsg[],
  breaks: ReadonlySet<bigint>,
  floor: number,
  unreadAfter: bigint | null,
): Item[] {
  const inputs = allInputs.filter((x) => inDate(x).getTime() >= floor);
  const drawn = new Set(inputs.map((x) => x.id));
  const rows = allRows.filter((r) => rowDate(r).getTime() >= floor && !(r.inputId && drawn.has(r.inputId)));
  const out: Item[] = [];
  const queue = [...mine].sort((a, b) => {
    const x = BigInt(a.after),
      y = BigInt(b.after);
    return x === y ? a.at - b.at : x < y ? -1 : 1;
  });
  let lastDay = "";
  let lastTime = "";
  const day = (d: Date) => {
    const s = d.toDateString();
    if (s === lastDay) return;
    if (lastDay || out.length) out.push({ k: "day", label: dayLabel(d), key: "d" + s });
    lastDay = s;
    lastTime = "";
  };
  const stamp = (d: Date) => {
    const t = hhmm(d);
    if (t === lastTime) return "";
    lastTime = t;
    return t;
  };
  const flush = (upTo: bigint | null) => {
    while (queue.length && (upTo == null || BigInt(queue[0].after) < upTo)) {
      const m = queue.shift()!;
      const d = new Date(m.at);
      day(d);
      out.push({ k: "you", m, at: stamp(d), key: "y" + m.ikey });
    }
  };
  let ii = 0;
  const flushInputs = (upTo: number) => {
    while (ii < inputs.length && inDate(inputs[ii]).getTime() <= upTo) {
      const x = inputs[ii++];
      const d = inDate(x);
      day(d);
      out.push({ k: "in", x, at: stamp(d), key: "i" + x.id });
    }
  };
  for (const row of rows) {
    const d = rowDate(row);
    flushInputs(d.getTime());
    // A send waits for the first message after it; lifecycle marks do not push it down.
    if (row.type === OutputType.MESSAGE) flush(row.id);
    day(d);
    // One mark above the first row that arrived after the reader's last visit.
    if (unreadAfter != null && row.id > unreadAfter) {
      if (out.some((x) => x.k !== "day")) out.push({ k: "new", key: "new" });
      unreadAfter = null;
    }
    if (isStep(row)) {
      const last = out[out.length - 1];
      // A fold never spans a page boundary: the fold below keeps its key, and with it its place and open state.
      if (last?.k === "fold" && !breaks.has(row.id)) last.steps.push(row);
      else out.push({ k: "fold", steps: [row], key: "f" + row.id });
      continue;
    }
    out.push({ k: "row", row, at: stamp(d), key: "r" + row.id });
  }
  flushInputs(Infinity);
  flush(null);
  return out;
}
