import { create } from "@bufbuild/protobuf";
import { Select, Text, Textarea } from "@mantine/core";
import { useRef } from "react";
import { AISettingsSchema, type AISettings } from "../gen/coagent/v1/coagent_pb";
import { modelLabel, modelName } from "../lib/models";
import { configuredChoices } from "../lib/configuredModels";
import { C } from "../lib/configuration";
import { FIELD, references, type HandedGroup } from "../lib/pipelineData";
import type { FieldsProps } from "./BlockPanel";
import css from "./editor.module.css";
import { InsertMenu } from "./fields";

// Model ids are unrestricted; real choices occupy a separate namespace from inheritance.
const DEFAULT = "default";
const optionValue = (value: string) => `value:${value}`;
const settingValue = (value: string | null) => (value && value !== DEFAULT ? value.slice("value:".length) : "");

type SettingProps = { ai: AISettings; onSet: (change: Partial<AISettings>, kind?: string) => void };

const chosenModel = ({ model }: AISettings) => {
  const choices = configuredChoices();
  const id = model || C.value?.inUse?.defaultModel || choices[0]?.id;
  return choices.find((choice) => choice.id === id);
};

function offeredEffort(ai: AISettings): string {
  const model = chosenModel(ai);
  return !model || model.effortLevels.includes(ai.effort) ? ai.effort : "";
}

function ModelField({ ai, onSet }: SettingProps) {
  const choices = configuredChoices();
  const first = chosenModel({ ...ai, model: "" });
  const unlisted = !!ai.model && !chosenModel(ai);
  const pick = (value: string | null) => {
    const model = settingValue(value);
    onSet({ model, effort: offeredEffort({ ...ai, model }) });
  };
  return (
    <Select
      label="Model"
      allowDeselect={false}
      data={[
        { value: DEFAULT, label: first ? `Default (${modelLabel(first)})` : "Default" },
        ...choices.map((model) => ({ value: optionValue(model.id), label: modelLabel(model) })),
        ...(unlisted ? [{ value: optionValue(ai.model), label: ai.model }] : []),
      ]}
      value={ai.model ? optionValue(ai.model) : DEFAULT}
      placeholder="Choose a model"
      error={unlisted && choices.length ? `${ai.model} is not configured any more.` : undefined}
      onChange={pick}
    />
  );
}

function EffortField({ ai, onSet }: SettingProps) {
  const model = chosenModel(ai);
  const levels = model?.effortLevels ?? [];
  const own = levels.length ? `Its own (${model?.defaultEffort})` : "No choice";
  const unavailable =
    ai.effort && !levels.includes(ai.effort)
      ? [{ value: optionValue(ai.effort), label: `${ai.effort} (not available)` }]
      : [];
  return (
    <Select
      label="Effort"
      allowDeselect={false}
      disabled={!levels.length && !ai.effort}
      data={[
        { value: DEFAULT, label: own },
        ...levels.map((level) => ({ value: optionValue(level), label: level })),
        ...unavailable,
      ]}
      value={ai.effort ? optionValue(ai.effort) : DEFAULT}
      onChange={(value) => onSet({ effort: settingValue(value) })}
    />
  );
}

function MessageField({ ai, groups, onSet }: SettingProps & { groups: HandedGroup[] }) {
  const field = useRef<HTMLTextAreaElement>(null);
  // The menu takes the focus, but the field remembers where the caret was.
  const insert = (text: string) => {
    const { selectionStart: from = ai.message.length, selectionEnd: to = from } = field.current ?? {};
    onSet({ message: ai.message.slice(0, from) + text + ai.message.slice(to) });
    const word = text.indexOf(`.json.${FIELD}`);
    const start = word < 0 ? from + text.length : from + word + ".json.".length;
    const end = word < 0 ? start : start + FIELD.length;
    requestAnimationFrame(() => {
      field.current?.focus();
      field.current?.setSelectionRange(start, end);
    });
  };
  return (
    <div className={css.withInsert}>
      <Textarea
        ref={field}
        label="Message"
        description="What it is asked, with inputs and earlier output."
        autosize
        minRows={5}
        maxRows={14}
        value={ai.message}
        onChange={(e) => onSet({ message: e.currentTarget.value }, "message")}
      />
      <InsertMenu groups={groups} onInsert={insert} />
    </div>
  );
}

function FallbackModel({ block, stored }: Pick<FieldsProps, "block" | "stored">) {
  const chosen = stored?.ai?.model;
  const choices = configuredChoices();
  if (
    !stored ||
    !chosen ||
    !stored.runningModel ||
    stored.runningModel === chosen ||
    block.ai?.model !== chosen ||
    block.ai.effort !== stored.ai?.effort ||
    !choices.length ||
    choices.some(({ id }) => id === chosen)
  )
    return null;
  return (
    <Text size="xs" c="dimmed">
      Runs on: {[modelName(stored.runningModel), stored.runningEffort].filter(Boolean).join(", ")}
    </Text>
  );
}

export function AiFields({ block, stored, inputs = [], before, onChange }: FieldsProps) {
  const ai = block.ai ?? create(AISettingsSchema);
  const set = (change: Partial<AISettings>, kind?: string) => onChange({ ai: { ...ai, ...change } }, kind);
  return (
    <>
      <div className={css.settings}>
        <ModelField ai={ai} onSet={set} />
        <EffortField ai={ai} onSet={set} />
      </div>
      <FallbackModel block={block} stored={stored} />
      <MessageField ai={ai} groups={references(before, inputs)} onSet={set} />
      <Textarea
        label="Instructions"
        description="What it is told once, after the project's instruction files."
        placeholder="None"
        autosize
        minRows={3}
        maxRows={12}
        value={ai.instructions}
        onChange={(e) => set({ instructions: e.currentTarget.value }, "instructions")}
      />
    </>
  );
}
