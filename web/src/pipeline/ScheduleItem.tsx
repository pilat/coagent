import { defaultOptionsFilter, Select, Switch, Textarea, TextInput } from "@mantine/core";
import { useState } from "react";
import type { PipelineInput, PipelineSchedule } from "../gen/coagent/v1/coagent_pb";
import { cronOf, planOf, WEEKDAYS, type Plan, type Rhythm } from "../lib/schedule";
import { ErrorNote } from "../ui/States";
import { FoldItem } from "./FoldItem";
import { ScheduleFacts, ScheduleNote } from "./ScheduleFacts";
import css from "./start.module.css";

const RHYTHMS = [
  { value: "hour", label: "Every hour" },
  { value: "day", label: "Every day at" },
  { value: "weekdays", label: "Weekdays at" },
  { value: "week", label: "Every week on" },
  { value: "own", label: "Own expression" },
];
const DAYS = WEEKDAYS.map((label, day) => ({ value: String(day), label }));
const ZONES = ["UTC", ...Intl.supportedValuesOf("timeZone").filter((zone) => zone !== "UTC")];

type Change = (change: Partial<PipelineSchedule>, kind?: string) => void;
type Fields = { schedule: PipelineSchedule; onChange: Change };

function resolvedZone(timeZone: string): string | undefined {
  if (!timeZone || /^[+-]/.test(timeZone)) return undefined;
  try {
    return Intl.DateTimeFormat(undefined, { timeZone }).resolvedOptions().timeZone;
  } catch {
    return undefined;
  }
}

function ScheduleTime({ schedule: { cron, timeZone }, onChange }: Fields) {
  // An expression that matches a ready choice still needs to stay editable while it is being typed.
  const [own, setOwn] = useState<string | null>(null);
  const [search, searchZone] = useState("");
  const read = planOf(cron);
  const rhythm = own === cron ? "own" : read.rhythm;
  const zone = timeZone || "UTC";
  const choices = ZONES.includes(zone) ? ZONES : [zone, ...ZONES];
  const resolved = resolvedZone(search);
  const extra = resolved && !choices.includes(resolved) ? resolved : undefined;
  const alias = resolved && !resolved.toLowerCase().includes(search.trim().toLowerCase()) ? resolved : undefined;
  const set = (change: Partial<Plan>, kind?: string) => {
    const next = cronOf({ ...read, rhythm, ...change }, cron);
    if (next !== cron) onChange({ cron: next }, kind);
  };
  return (
    <>
      <div className={css.pair}>
        <Select
          label="Starts"
          allowDeselect={false}
          data={RHYTHMS}
          value={rhythm}
          onChange={(value) => {
            if (!value || value === rhythm) return;
            setOwn(value === "own" ? cron : null);
            set({ rhythm: value as Rhythm });
          }}
        />
        {rhythm === "week" ? (
          <Select
            label="Day"
            allowDeselect={false}
            data={DAYS}
            value={read.day}
            onChange={(day) => day && set({ day })}
          />
        ) : null}
        {rhythm !== "hour" && rhythm !== "own" ? (
          <TextInput
            label="Time"
            type="time"
            value={read.time}
            onChange={(e) => e.currentTarget.value && set({ time: e.currentTarget.value }, "time")}
          />
        ) : null}
      </div>
      {rhythm === "own" ? (
        <Textarea
          label="Cron expression"
          description="Five cron fields"
          classNames={{ input: css.expression }}
          autosize
          minRows={1}
          maxRows={4}
          value={cron}
          onChange={(e) => {
            setOwn(e.currentTarget.value);
            onChange({ cron: e.currentTarget.value }, "expression");
          }}
        />
      ) : null}
      <Select
        label="Time zone"
        searchable
        allowDeselect={false}
        limit={60}
        onSearchChange={searchZone}
        data={extra ? [extra, ...choices] : choices}
        filter={alias ? (args) => {
          const matches = defaultOptionsFilter(args) as typeof args.options;
          if (!args.search) return matches;
          return [{ value: alias, label: alias }, ...matches].slice(0, args.limit);
        } : undefined}
        value={zone}
        onChange={(value) => value && value !== zone && onChange({ timeZone: value })}
      />
    </>
  );
}

type Props = Fields & {
  stored?: PipelineSchedule;
  inputs: PipelineInput[];
  problems: string[];
  opened: boolean;
  onToggle: () => void;
  onRemove: () => void;
};

export function ScheduleItem({ schedule, stored, inputs, problems, opened, onToggle, onChange, onRemove }: Props) {
  const note = stored?.note;
  const missing = inputs.filter(({ name, required }) =>
    required && (!Object.hasOwn(schedule.inputs, name) || /^\p{White_Space}*$/u.test(schedule.inputs[name])),
  );
  return (
    <FoldItem
      label={`schedule ${schedule.cron || "without an expression"}`}
      summary={<ScheduleFacts schedule={schedule} stored={stored} />}
      note={note || problems.length || (!opened && missing.length) ? (
        <>
          <ScheduleNote note={note} />
          {problems.length ? <ErrorNote>{problems.join("\n")}</ErrorNote> : null}
          {!opened && missing.length ? (
            <span className={css.missing}>Missing text for {missing.map(({ name }) => name).join(", ")}</span>
          ) : null}
        </>
      ) : null}
      opened={opened}
      onToggle={onToggle}
      onRemove={onRemove}
    >
      <Switch
        label="Paused"
        checked={schedule.paused}
        onChange={(e) => onChange({ paused: e.currentTarget.checked })}
      />
      <ScheduleTime schedule={schedule} onChange={onChange} />
      {inputs.map(({ name, required, multiline, help }) => {
        const value = Object.hasOwn(schedule.inputs, name) ? schedule.inputs[name] : "";
        return (
          <Textarea
            key={name}
            label={required ? name : `${name} (optional)`}
            placeholder={help}
            autosize
            minRows={multiline ? 2 : 1}
            maxRows={6}
            error={missing.some((input) => input.name === name) ? "This schedule needs a text." : undefined}
            value={value}
            onChange={(e) => {
              onChange({ inputs: { ...schedule.inputs, [name]: e.currentTarget.value } }, `text ${name}`);
            }}
          />
        );
      })}
    </FoldItem>
  );
}
