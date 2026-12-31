import { RunState, type Run } from "../gen/coagent/v1/coagent_pb";
import type { Status } from "../ui/StatusBadge";

const RUN: Partial<Record<RunState, Status>> = {
  [RunState.RUNNING]: { word: "Running", tone: "busy" },
  [RunState.SUCCEEDED]: { word: "Succeeded", tone: "ok" },
  [RunState.FAILED]: { word: "Failed", tone: "error" },
  [RunState.STOPPED]: { word: "Stopped", tone: "idle" },
};

const UNKNOWN: Status = { word: "Unknown", tone: "idle" };

export const runStatus = ({ state }: Pick<Run, "state">): Status => RUN[state] ?? UNKNOWN;
