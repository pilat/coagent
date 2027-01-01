import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { fullDate } from "../lib/format";
import { tsDate } from "../lib/store";
import { Details } from "../ui/Values";
import css from "./drawing.module.css";

const text = (value: string) => <pre className={css.text}>{value}</pre>;

export function StartFacts({ inputs, schedules }: Pipeline) {
  const asks = inputs.map(({ name, required, multiline, help }) => ({
    name: `Input ${name}`,
    value: text(
      [required ? "Required" : "Optional", multiline ? "Multiline" : "Single line", help].filter(Boolean).join("\n"),
    ),
  }));
  const planned = schedules.map(({ cron, timeZone, paused, inputs, nextAt, lastRunId, note }) => ({
    name: `Schedule ${cron}`,
    value: text(
      [
        timeZone || "UTC",
        paused ? "Paused" : "Active",
        ...Object.entries(inputs).map(([name, value]) => `${name}: ${value}`),
        nextAt ? `Next start (your time): ${fullDate(tsDate(nextAt)!)}` : "",
        lastRunId ? `Last run: #${lastRunId}` : "",
        note,
      ]
        .filter(Boolean)
        .join("\n"),
    ),
  }));
  return asks.length || planned.length ? <Details rows={[...asks, ...planned]} /> : null;
}
