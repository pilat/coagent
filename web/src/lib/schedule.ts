import type { PipelineSchedule } from "../gen/coagent/v1/coagent_pb";
import { dayWords } from "./format";
import { tsDate } from "./store";

export type Rhythm = "hour" | "day" | "weekdays" | "week" | "own";
export type Plan = { rhythm: Rhythm; time: string; day: string };

export const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

const HOURLY = "0 * * * *";
const READY = /^(0|[1-9]|[1-5]\d) (0|[1-9]|1\d|2[0-3]) \* \* ([0-6]|1-5|\*)$/;

export function planOf(cron: string): Plan {
  const first: Plan = { rhythm: "own", time: "09:00", day: "1" };
  if (cron === HOURLY) return { ...first, rhythm: "hour" };
  const [whole, minute, hour, day] = READY.exec(cron) ?? [];
  if (whole !== cron) return first;
  const time = `${hour.padStart(2, "0")}:${minute.padStart(2, "0")}`;
  if (day === "*") return { ...first, rhythm: "day", time };
  if (day === "1-5") return { ...first, rhythm: "weekdays", time };
  return { rhythm: "week", time, day };
}

export function cronOf({ rhythm, time, day }: Plan, cron: string): string {
  if (rhythm === "own") return cron;
  if (rhythm === "hour") return HOURLY;
  const [hour, minute] = time.split(":").map(Number);
  return `${minute} ${hour} * * ${{ day: "*", weekdays: "1-5", week: day }[rhythm]}`;
}

export function planWords({ rhythm, time, day }: Plan): string {
  if (rhythm === "own") return "Own expression";
  if (rhythm === "hour") return "Every hour";
  const days = { day: "Every day", weekdays: "Weekdays", week: `Every ${WEEKDAYS[Number(day)]}` };
  return `${days[rhythm]} at ${time}`;
}

export function nextWords(schedule: PipelineSchedule, stored?: PipelineSchedule): string {
  if (schedule.paused) return "";
  if (!stored || stored.cron !== schedule.cron || stored.timeZone !== schedule.timeZone || stored.paused) {
    return "Next start after Save";
  }
  const next = tsDate(stored.nextAt);
  return next ? `Next ${dayWords(next)}, your time` : "Next start not known yet";
}

export const scheduleKey = (cron: string) => cron.trim().split(/\s+/).join(" ");

export function namesSchedule(text: string, cron: string, same: string[]): boolean {
  return text.startsWith(`The schedule ${JSON.stringify(cron)} `) ||
    same.some((expression) => text === `There is more than one schedule ${JSON.stringify(expression)}.`);
}
