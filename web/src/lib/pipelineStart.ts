import { create } from "@bufbuild/protobuf";
import {
  PipelineInputSchema,
  PipelineScheduleSchema,
  type Pipeline,
  type PipelineInput,
  type PipelineSchedule,
} from "../gen/coagent/v1/coagent_pb";
import { inputSource, rewritten } from "./pipelineData";
import { freeName } from "./pipelineEdits";
import { scheduleKey } from "./schedule";

export function storedSchedule(stored: Pipeline, draft: PipelineSchedule): PipelineSchedule | undefined {
  return stored.schedules.find(({ cron }) => cron === draft.cron);
}

export function addInput(pipeline: Pipeline): Pipeline {
  const others = pipeline.inputs.map(({ name }) => ({ name: name.replace(/[-_]/g, " ") }));
  const input = create(PipelineInputSchema, { name: freeName("input", others) });
  return { ...pipeline, inputs: [...pipeline.inputs, input] };
}

export function updateInput(pipeline: Pipeline, name: string, change: Partial<PipelineInput>): Pipeline {
  return {
    ...pipeline,
    inputs: pipeline.inputs.map((input) => (input.name === name ? { ...input, ...change } : input)),
  };
}

function withKey(schedules: PipelineSchedule[], name: string, next?: string): PipelineSchedule[] {
  return schedules.map((schedule) => {
    if (!Object.hasOwn(schedule.inputs, name)) return schedule;
    const { [name]: value, ...inputs } = schedule.inputs;
    return { ...schedule, inputs: next ? { ...inputs, [next]: value } : inputs };
  });
}

export function renameInput(pipeline: Pipeline, name: string, next: string): Pipeline {
  const renamed = updateInput(rewritten(pipeline, inputSource(name), inputSource(next)), name, { name: next });
  return { ...renamed, schedules: withKey(pipeline.schedules, name, next) };
}

export function removeInput(pipeline: Pipeline, name: string): Pipeline {
  return {
    ...pipeline,
    inputs: pipeline.inputs.filter((input) => input.name !== name),
    schedules: withKey(pipeline.schedules, name),
  };
}

export function addSchedule(pipeline: Pipeline): Pipeline {
  const taken = new Set(pipeline.schedules.map(({ cron }) => scheduleKey(cron)));
  let minute = 0;
  while (taken.has(`${minute} 9 * * 1-5`)) minute++;
  const cron = `${minute} 9 * * 1-5`;
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const schedule = create(PipelineScheduleSchema, { cron, timeZone });
  return { ...pipeline, schedules: [...pipeline.schedules, schedule] };
}

export function updateSchedule(pipeline: Pipeline, at: number, change: Partial<PipelineSchedule>): Pipeline {
  return {
    ...pipeline,
    schedules: pipeline.schedules.map((schedule, i) => (i === at ? { ...schedule, ...change } : schedule)),
  };
}

export function removeSchedule(pipeline: Pipeline, at: number): Pipeline {
  return { ...pipeline, schedules: pipeline.schedules.filter((_, i) => i !== at) };
}
