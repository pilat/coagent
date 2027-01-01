import { useRef, useState, type ReactNode } from "react";
import { Autocomplete, Button, Text } from "@mantine/core";
import { IconPlus } from "@tabler/icons-react";
import type { Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { inputUsers, missingInputs } from "../lib/pipelineData";
import { addInput, addSchedule, removeSchedule, storedSchedule, updateSchedule } from "../lib/pipelineStart";
import { namesSchedule, scheduleKey } from "../lib/schedule";
import { InputItem } from "./InputItem";
import { ScheduleItem } from "./ScheduleItem";
import { SettingsPanel } from "./SettingsPanel";
import editor from "./editor.module.css";
import css from "./start.module.css";

type SectionProps = { title: string; about: string; add: string; onAdd: () => void; children: ReactNode };

function Section({ title, about, add, onAdd, children }: SectionProps) {
  return (
    <section>
      <div className={css.sectionHead}>
        <h3 className={editor.sectionTitle}>{title}</h3>
        <Button variant="subtle" size="compact-xs" leftSection={<IconPlus size={12} />} onClick={onAdd}>
          {add}
        </Button>
      </div>
      <Text size="xs" c="dimmed">{about}</Text>
      <ul className={css.items}>{children}</ul>
    </section>
  );
}

type Props = {
  pipeline: Pipeline;
  stored: Pipeline;
  images?: string[];
  onChange: (pipeline: Pipeline, kind?: string) => void;
  problems: PipelineProblem[];
  onClose: () => void;
  children: ReactNode;
};

function useOpenRow(count: number) {
  const [row, open] = useState<{ index: number; count: number } | null>(null);
  if (row && row.count !== count) open(null);
  const index = row?.count === count ? row.index : -1;
  return {
    index,
    toggle: (at: number) => open(at === index ? null : { index: at, count }),
    add: () => open({ index: count, count: count + 1 }),
    remove: (at: number) => open(index < 0 || at === index ? null : {
      index: at < index ? index - 1 : index,
      count: count - 1,
    }),
  };
}

export function StartPanel({ pipeline, stored, images = [], onChange, problems, onClose, children }: Props) {
  const picking = useRef(false);
  const { inputs, schedules } = pipeline;
  const input = useOpenRow(inputs.length);
  const schedule = useOpenRow(schedules.length);
  const rows = schedules.map((each) => {
    const key = scheduleKey(each.cron);
    const same = schedules.map(({ cron }) => cron).filter((cron) => scheduleKey(cron) === key);
    return {
      schedule: each,
      stored: same.length === 1 ? storedSchedule(stored, each) : undefined,
      problems: problems.filter(({ text }) => namesSchedule(text, each.cron, same)),
    };
  });
  const general = problems.filter((problem) => !rows.some((row) => row.problems.includes(problem)));
  return (
    <SettingsPanel title="Run starts" onClose={onClose} problems={general}>
      <Autocomplete
        label="Image"
        data={[...new Set([...P.pipelines.map(({ image }) => image), ...images].filter(Boolean))]}
        value={pipeline.image}
        placeholder={C.value?.inUse?.defaultBoxImage}
        description={
          pipeline.image
            ? "The first run downloads it if the server does not have it. It must have bash and git."
            : "Runs work in the default image."
        }
        onOptionSubmit={() => {
          picking.current = true;
        }}
        onChange={(image) => {
          onChange({ ...pipeline, image }, picking.current ? undefined : "image");
          picking.current = false;
        }}
      />
      <Section
        title="Inputs"
        about="The texts a run starts with."
        add="Add input"
        onAdd={() => {
          onChange(addInput(pipeline));
          input.add();
        }}
      >
        {inputs.map((each, i) => (
          <InputItem
            key={i}
            pipeline={pipeline}
            input={each}
            opened={i === input.index}
            onToggle={() => input.toggle(i)}
            onRemove={() => input.remove(i)}
            onChange={onChange}
          />
        ))}
        {missingInputs(pipeline).map((name) => (
          <Text component="li" key={name} size="xs" c="dimmed" px="xs" py={4}>
            {`No input ${name}. Still used by ${inputUsers(pipeline, name).join(", ")}.`}
          </Text>
        ))}
      </Section>
      <Section
        title="Schedules"
        about="When the server starts a run by itself."
        add="Add schedule"
        onAdd={() => {
          onChange(addSchedule(pipeline));
          schedule.add();
        }}
      >
        {rows.map((row, i) => (
          <ScheduleItem
            key={i}
            schedule={row.schedule}
            stored={row.stored}
            inputs={inputs}
            problems={row.problems.map(({ text }) => text)}
            opened={i === schedule.index}
            onToggle={() => schedule.toggle(i)}
            onChange={(change, kind) => onChange(updateSchedule(pipeline, i, change), kind && `schedule ${i} ${kind}`)}
            onRemove={() => {
              onChange(removeSchedule(pipeline, i));
              schedule.remove(i);
            }}
          />
        ))}
      </Section>
      {children}
    </SettingsPanel>
  );
}
