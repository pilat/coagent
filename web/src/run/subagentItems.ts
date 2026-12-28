import { equals } from "@bufbuild/protobuf";
import {
  SubagentMessageRole as Role,
  SubagentMessageSchema,
  SubagentRoundStart,
  type Subagent,
  type SubagentMessage,
} from "../gen/coagent/v1/coagent_pb";
import { hhmm, tsDate } from "../lib/store";
import type { FoldStep } from "./Fold";
import { dayLabel, toolOf, type Tool } from "./items";
import { roundLine } from "./rounds";

export type Page = { messages: SubagentMessage[]; hasMore: boolean };

/** One block of a subagent's conversation. `at` is "" when the block above already shows that minute. */
export type SubagentItem =
  | { k: "round" | "compaction" | "day"; key: string; text: string }
  | { k: "input"; key: string; at: string; from: string; text: string; clipped: boolean; compacted: boolean }
  | { k: "answer"; key: string; at: string; text: string; compacted: boolean }
  | { k: "summary"; key: string; at: string; text: string }
  | { k: "fold"; key: string; steps: FoldStep[]; compacted: boolean };

const isSame = (a: SubagentMessage, b: SubagentMessage) => equals(SubagentMessageSchema, a, b);

/** The newest page over what is held. Older pages stay unless messages are missing between them and the page. */
export function withNewest(held: Page | null, page: Page): Page {
  if (!held?.messages.length) return page;
  if (!page.messages.length) return held;
  const first = page.messages[0].id;
  const gap = page.hasMore && held.messages[held.messages.length - 1].id < first;
  const older = gap ? [] : held.messages.filter((m) => m.id < first);
  const messages = [...older, ...page.messages];
  // A read that brought nothing new must not redraw the log: that scrolls a reader at its end.
  if (messages.length === held.messages.length && messages.every((m, i) => isSame(m, held.messages[i]))) return held;
  return { messages, hasMore: older.length ? held.hasMore : page.hasMore };
}

/** An older page above what is held; dropped if a newer page replaced the messages it was asked for. */
export function withEarlier(held: Page | null, page: Page, before: bigint): Page | null {
  if (held?.messages[0]?.id !== before) return held;
  return { messages: [...page.messages, ...held.messages], hasMore: page.hasMore };
}

/** Calls with their results. The lines of a batch share one id, and its only result goes under the last of them. */
function toolsOf(message: SubagentMessage, results: Map<string, SubagentMessage>): Tool[] {
  return message.toolCalls.map((call, i) => {
    const last = message.toolCalls[i + 1]?.id !== call.id;
    return { ...toolOf(call), res: last ? results.get(call.id)?.text : undefined };
  });
}

/** A result whose call lies above the loaded messages is all that is known of that call. */
const loneResult = (message: SubagentMessage): Tool => ({
  id: message.toolCallId,
  name: message.toolName || "tool",
  arg: "",
  err: message.toolError,
  res: message.text,
});

function inputFrom(subagent: Subagent, seq: bigint, opensRound: boolean, parent: string): string {
  if (!opensRound) return "Input";
  if (seq <= 1n) return `Task from ${parent}`;
  const round = subagent.rounds.find((r) => r.seq === seq);
  return round?.start === SubagentRoundStart.FOLLOW_UP ? `Follow-up from ${parent}` : "Input";
}

/** The messages as blocks: answers as text, a run of tool steps behind one fold, a line where a round begins. */
export function buildSubagentItems({ messages, hasMore }: Page, subagent: Subagent, parent: string): SubagentItem[] {
  const items: SubagentItem[] = [];
  const results = new Map(messages.filter((m) => m.role === Role.TOOL).map((m) => [m.toolCallId, m]));
  const called = new Set(messages.flatMap((m) => m.toolCalls.map((call) => call.id)));
  let round = 0n;
  // With earlier messages not loaded, the first input here may be a later one of its round.
  let opensRound = !hasMore;
  let compacted = false;
  let day = "";
  let minute = "";

  const startDay = (date: Date) => {
    const next = date.toDateString();
    if (next === day) return;
    if (day) items.push({ k: "day", key: `d${next}`, text: dayLabel(date) });
    day = next;
    minute = "";
  };
  const startRound = (message: SubagentMessage) => {
    if (!message.round || message.round === round) return;
    if (round) opensRound = true;
    round = message.round;
    if (subagent.rounds.length < 2) return;
    items.push({ k: "round", key: `r${message.id}`, text: roundLine(subagent.rounds, round) });
  };
  const markCompaction = (message: SubagentMessage) => {
    if (message.compacted && !compacted) {
      const text = "compacted · the model no longer sees what follows";
      items.push({ k: "compaction", key: `c${message.id}`, text });
    }
    compacted = message.compacted;
  };
  const newMinute = (date: Date) => {
    const next = hhmm(date);
    if (next === minute) return "";
    minute = next;
    return next;
  };
  const addStep = (step: FoldStep) => {
    const last = items.at(-1);
    if (last?.k === "fold" && last.compacted === compacted) last.steps.push(step);
    else items.push({ k: "fold", key: `f${step.key}`, steps: [step], compacted });
  };

  for (const message of messages) {
    const key = String(message.id);
    const text = message.text;
    const isStep = message.toolCalls.length > 0 || message.role === Role.TOOL;
    if (message.role === Role.TOOL && called.has(message.toolCallId)) continue;
    if (message.role === Role.ASSISTANT && !isStep && !text.trim()) continue;

    const date = tsDate(message.createdAt) ?? new Date(0);
    startDay(date);
    startRound(message);
    markCompaction(message);
    if (message.role === Role.TOOL) {
      addStep({ key, at: hhmm(date), text: "", tools: [loneResult(message)] });
    } else if (isStep) {
      addStep({ key, at: hhmm(date), text: text.trim(), tools: toolsOf(message, results) });
    } else if (message.role === Role.USER) {
      const from = inputFrom(subagent, round, opensRound, parent);
      items.push({ k: "input", key, at: newMinute(date), from, text, clipped: message.clipped, compacted });
      opensRound = false;
    } else if (message.role === Role.SUMMARY) {
      items.push({ k: "summary", key, at: newMinute(date), text });
    } else if (message.role === Role.ASSISTANT) {
      items.push({ k: "answer", key, at: newMinute(date), text: message.clipped ? `${text}…` : text, compacted });
    }
  }
  return items;
}
