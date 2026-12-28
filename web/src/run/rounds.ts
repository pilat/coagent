import {
  SubagentRoundEnd as End,
  SubagentRoundStart as Start,
  type Subagent,
  type SubagentRound,
} from "../gen/coagent/v1/coagent_pb";
import { duration } from "../lib/format";
import { hhmm, tsDate } from "../lib/store";

const START_WORD: Partial<Record<Start, string>> = {
  [Start.SPAWN]: "spawned",
  [Start.FOLLOW_UP]: "follow-up",
  [Start.WAKE]: "woke on its own work",
  [Start.UNRECORDED]: "start not recorded",
};

const END_WORD: Partial<Record<End, string>> = {
  [End.OPEN]: "running",
  [End.COMPLETED]: "completed",
  [End.FAILED]: "failed",
  [End.STOPPED]: "stopped",
  [End.KILLED]: "killed",
};

export const subagentName = (subagent: Subagent) => subagent.description || subagent.agentType || "subagent";

export const startWord = (round: SubagentRound) => START_WORD[round.start] ?? "start unknown";

export function endWord(round: SubagentRound): string {
  const word = END_WORD[round.end] ?? "end not recorded";
  return round.incomplete ? `${word}, incomplete` : word;
}

/** A round's recorded times and duration, or its start followed by now while open; missing times are named. */
export function span(round: SubagentRound): string {
  const start = tsDate(round.startedAt);
  const end = tsDate(round.endedAt);
  const from = start ? hhmm(start) : "start time not recorded";
  if (round.end === End.OPEN) return `${from} → now`;
  const to = end ? hhmm(end) : "end time not recorded";
  const length = start && end ? ` · ${duration(end.getTime() - start.getTime())}` : "";
  return `${from} → ${to}${length}`;
}

export function roundLine(rounds: SubagentRound[], seq: bigint): string {
  const round = rounds.find((r) => r.seq === seq);
  if (!round) return `round ${seq}`;
  const mode = round.background ? "background" : "foreground";
  return [`round ${seq}`, mode, startWord(round), span(round), endWord(round)].join(" · ");
}

/** How long the round in progress has lasted; "" when none is or its start is unknown. */
export function elapsed(subagent: Subagent): string {
  const round = subagent.rounds.at(-1);
  const start = tsDate(round?.startedAt);
  return round?.end === End.OPEN && start ? duration(Date.now() - start.getTime()) : "";
}
