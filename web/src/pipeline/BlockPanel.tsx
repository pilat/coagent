import { Textarea } from "@mantine/core";
import type { ReactNode } from "react";
import type { Block, Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { isAi, kindName } from "../lib/pipeline";
import { variables, type Handed } from "../lib/pipelineData";
import { nameProblem } from "../lib/pipelineEdits";
import { scriptHint } from "../lib/pipelineNew";
import { blocksBefore } from "../lib/pipelineWays";
import { Copy } from "../ui/Values";
import { AiFields } from "./AiFields";
import css from "./editor.module.css";
import { NameField } from "./fields";
import { SettingsPanel } from "./SettingsPanel";

function VariableList({ list }: { list: Handed[] }) {
  return (
    <section>
      <h3 className={css.sectionTitle}>Environment variables this script gets</h3>
      <ul className={css.variables}>
        {list.map(({ text, about }) => (
          <li key={text} className={css.variable}>
            <code title={text}>{text}</code>
            <span title={about}>{about}</span>
            <Copy value={text} label={`Copy ${text}`} />
          </li>
        ))}
      </ul>
    </section>
  );
}

export type ChangeBlock = (change: Partial<Block>, kind?: string) => void;

export type FieldsProps = {
  block: Block;
  stored?: Block;
  inputs?: Pipeline["inputs"];
  before: Block[];
  onChange: ChangeBlock;
};

function ScriptField({ block, onChange }: Pick<FieldsProps, "block" | "onChange">) {
  return (
    <Textarea
      label="Script"
      description="Runs in the project's folder. Exit status 0 means success."
      placeholder={scriptHint(block.name)}
      classNames={{ input: css.script }}
      autosize
      minRows={7}
      maxRows={20}
      spellCheck={false}
      wrap="off"
      autoCapitalize="off"
      value={block.script}
      onChange={(e) => onChange({ script: e.currentTarget.value }, "script")}
    />
  );
}

type Props = {
  pipeline: Pipeline;
  block: Block;
  stored?: Block;
  problems: PipelineProblem[];
  fresh: boolean;
  onChange: ChangeBlock;
  onRename: (name: string) => void;
  onDelete: () => void;
  onClose: () => void;
  children: ReactNode;
};

export function BlockPanel(props: Props) {
  const { pipeline, block, stored, problems, fresh, onChange, onRename, onDelete, onClose, children } = props;
  const before = blocksBefore(pipeline, block.name);
  const others = pipeline.blocks.map(({ name }) => name).filter((name) => name !== block.name);
  return (
    <SettingsPanel
      title={`${kindName(block.kind)} block`}
      onClose={onClose}
      problems={problems}
      remove={{ label: "Delete block", onClick: onDelete }}
    >
      <NameField name={block.name} fresh={fresh} problemOf={(name) => nameProblem(name, others)} onRename={onRename} />
      {isAi(block) ? (
        <AiFields block={block} stored={stored} inputs={pipeline.inputs} before={before} onChange={onChange} />
      ) : (
        <ScriptField block={block} onChange={onChange} />
      )}
      {children}
      {isAi(block) ? null : <VariableList list={variables(before, pipeline.inputs)} />}
    </SettingsPanel>
  );
}
