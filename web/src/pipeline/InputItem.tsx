import { Group, Switch, TextInput } from "@mantine/core";
import type { Pipeline, PipelineInput } from "../gen/coagent/v1/coagent_pb";
import { inputUsers } from "../lib/pipelineData";
import { nameProblem } from "../lib/pipelineEdits";
import { removeInput, renameInput, updateInput } from "../lib/pipelineStart";
import { NameField } from "./fields";
import { FoldItem } from "./FoldItem";
import css from "./start.module.css";

type Props = {
  pipeline: Pipeline;
  input: PipelineInput;
  opened: boolean;
  onToggle: () => void;
  onRemove: () => void;
  onChange: (pipeline: Pipeline, kind?: string) => void;
};

export function InputItem({ pipeline, input, opened, onToggle, onRemove, onChange }: Props) {
  const { name, required, multiline, help } = input;
  const set = (change: Partial<PipelineInput>, kind?: string) => onChange(updateInput(pipeline, name, change), kind);
  const others = pipeline.inputs.filter((other) => other !== input).map((other) => other.name);
  const used = inputUsers(pipeline, name);
  return (
    <FoldItem
      label={`input ${name}`}
      summary={
        <>
          <span title={name}>{name}</span>
          <span className={css.about}>
            {required ? "Required" : "Optional"}, {multiline ? "several lines" : "one line"}
          </span>
          {used.length ? <span className={css.about}>Used by {used.join(", ")}</span> : null}
        </>
      }
      opened={opened}
      onToggle={onToggle}
      onRemove={() => {
        onChange(removeInput(pipeline, name));
        onRemove();
      }}
    >
      <NameField
        name={name}
        problemOf={(next) => nameProblem(next, others, true)}
        onRename={(next) => onChange(renameInput(pipeline, name, next))}
      />
      <TextInput label="Help" value={help} onChange={(e) => set({ help: e.currentTarget.value }, `help ${name}`)} />
      <Group gap="md">
        <Switch label="Required" checked={required} onChange={(e) => set({ required: e.currentTarget.checked })} />
        <Switch
          label="Several lines"
          checked={multiline}
          onChange={(e) => set({ multiline: e.currentTarget.checked })}
        />
      </Group>
    </FoldItem>
  );
}
