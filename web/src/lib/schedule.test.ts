import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { expect, it } from "vitest";
import { checkedChange } from "../test/pipeline";

it.each([
  ["0 * * * *", "Every hour"],
  ["0 0 * * *", "Every day at 00:00"],
  ["0 12 * * *", "Every day at 12:00"],
  ["30 2 * * *", "Every day at 02:30"],
  ["0 9 * * 1-5", "Weekdays at 09:00"],
  ["0 8 * * 1", "Every Monday at 08:00"],
  ["0 8 * * 0", "Every Sunday at 08:00"],
])("reads %s as a ready choice and writes it back", async (cron, words) => {
  const { cronOf, planOf, planWords } = await import("./schedule");
  expect(planWords(planOf(cron))).toBe(words);
  expect(cronOf(planOf(cron), "")).toBe(cron);
});

it.each(["*/15 * * * *", "0 9 1 * *", "15 * * * *", "0  9 * * 1-5", " 0 9 * * 1-5", "0 9 * * 1-5\n",
  "00 9 * * *", "0 09 * * *", "60 9 * * *", "0 24 * * *", "0 9 * * MON", "0 8 * * 7", "nonsense",
])("leaves %s to the operator", async (cron) => {
  const { cronOf, planOf } = await import("./schedule");
  expect(planOf(cron).rhythm).toBe("own");
  expect(cronOf(planOf(cron), cron)).toBe(cron);
});

it("says when a schedule starts next only as the server has worked it out", async () => {
  const { nextWords } = await import("./schedule");
  const [schedule] = checkedChange().schedules;
  const stored = { ...schedule, nextAt: timestampFromDate(new Date(Date.now() + 86_400_000)) };
  expect(nextWords(schedule)).toBe("Next start after Save");
  expect(nextWords(schedule, stored)).toContain("tomorrow");
  expect(nextWords({ ...schedule, inputs: { task: "Another task" } }, stored)).toContain("tomorrow");
  expect(nextWords({ ...schedule, paused: true }, stored)).toBe("");
  expect(nextWords({ ...schedule, cron: "0 8 * * *" }, stored)).toBe("Next start after Save");
  expect(nextWords({ ...schedule, timeZone: "Europe/Berlin" }, stored)).toBe("Next start after Save");
  expect(nextWords(schedule, { ...stored, paused: true })).toBe("Next start after Save");
  expect(nextWords(schedule, schedule)).toBe("Next start not known yet");
});

it("looks up stored schedule facts by the exact expression", async () => {
  const { storedSchedule, updateSchedule } = await import("./pipelineStart");
  const { nextWords } = await import("./schedule");
  const stored = checkedChange();
  const other = { ...stored.schedules[0], cron: "0 2 * * *", nextAt: timestampFromDate(new Date()) };
  stored.schedules.push(other);
  const [changed] = updateSchedule(stored, 0, { cron: other.cron }).schedules;
  expect(storedSchedule(stored, changed)).toBe(other);
  expect(nextWords(changed, storedSchedule(stored, changed))).toContain("your time");
  expect(storedSchedule(stored, { ...changed, cron: "0  2 * * *" })).toBeUndefined();
  expect(changed).not.toHaveProperty("originalCron");
});
