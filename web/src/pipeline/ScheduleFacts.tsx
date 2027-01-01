import { Text } from "@mantine/core";
import type { PipelineSchedule } from "../gen/coagent/v1/coagent_pb";
import { nextWords, planOf, planWords } from "../lib/schedule";
import { StatusBadge } from "../ui/StatusBadge";
import css from "./start.module.css";

export function ScheduleFacts({ schedule, stored }: { schedule: PipelineSchedule; stored?: PipelineSchedule }) {
  const plan = planOf(schedule.cron);
  const next = nextWords(schedule, stored);
  const lastRun = stored?.lastRunId;
  const zone = schedule.timeZone || "UTC";
  return (
    <>
      <span className={css.facts}>
        <StatusBadge word={schedule.paused ? "Paused" : "Active"} tone={schedule.paused ? "idle" : "ok"} plain />
        {next ? <span className={css.moment}>{next}</span> : null}
      </span>
      {plan.rhythm === "own" && schedule.cron ? (
        <>
          <code className={css.expression}>{schedule.cron}</code>
          {`, ${zone}`}
        </>
      ) : `${planWords(plan)}, ${zone}`}
      {lastRun ? <span className={css.about}>Last run #{lastRun}</span> : null}
    </>
  );
}

export function ScheduleNote({ note, truncate }: { note?: string; truncate?: boolean }) {
  return note ? (
    <Text size="xs" className={css.skipped} truncate={truncate} title={truncate ? note : undefined}>
      {note}
    </Text>
  ) : null;
}
