import { ActionIcon } from "@mantine/core";
import { IconAlertTriangle, IconFlag3, IconPlus } from "@tabler/icons-react";
import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { useContext } from "react";
import { BlockKind, type Block } from "../gen/coagent/v1/coagent_pb";
import { modelName } from "../lib/models";
import { isAi, kindName } from "../lib/pipeline";
import { S } from "../lib/store";
import { AddBlock } from "./AddBlock";
import { CanvasContext } from "./CanvasContext";
import css from "./drawing.module.css";
import { KindIcon } from "./kinds";
import { RunMarksContext } from "./run/RunMarks";

type Common = {
  problems?: string[];
  last?: boolean;
};
export type DrawnBlock = Node<Common & { block: Block }, "block">;

export type DrawnStart = Node<
  Common & {
    inputs: string[];
    schedules: number;
    paused: number;
  },
  "start"
>;

const PREAMBLE = /^\s*($|#|\/\/|set [-+]|import |from |cd )/;

/** The first line that says what a script does, before its first line at all. */
function tellingLine(script: string): string | undefined {
  const lines = script.split("\n").filter((line) => line.trim());
  return lines.find((line) => !PREAMBLE.test(line)) ?? lines[0];
}

function Substance({ block }: { block: Block }) {
  if (isAi(block)) {
    const own = block.ai?.model;
    const id = block.runningModel || own || S.models[0]?.id;
    const model = id ? modelName(id) : "";
    const byDefault = model ? `${model}, default` : "Default model";
    return <span className={css.substance}>{own ? model : byDefault}</span>;
  }
  if (![BlockKind.BASH, BlockKind.PYTHON, BlockKind.JAVASCRIPT].includes(block.kind)) {
    return <span className={css.substance}>{kindName(block.kind)}</span>;
  }
  const line = tellingLine(block.script);
  return (
    <span className={css.substance} data-mono={!!line || undefined}>
      {line?.trim() ?? "No script yet"}
    </span>
  );
}

function Fault({ problems }: { problems: string[] }) {
  if (!problems.length) return null;
  return (
    <span className={css.faulty} title={problems.join("\n")}>
      <IconAlertTriangle size={15} stroke={1.6} aria-hidden />
    </span>
  );
}

function After({ name }: { name: string }) {
  const adding = useContext(CanvasContext);
  if (!adding) return null;
  const place = name ? `After ${name}` : "At the start of the run";
  return (
    <span className={`${css.after} nodrag nopan nokey`}>
      <AddBlock place={place} onAdd={(kind) => adding.after(kind, name)}>
        <ActionIcon
          className={css.plus}
          variant="default"
          size={22}
          aria-label={name ? `Add a block after ${name}` : "Add the first block"}
          onKeyDown={(event) => event.stopPropagation()}
        >
          <IconPlus size={13} stroke={2} />
        </ActionIcon>
      </AddBlock>
    </span>
  );
}

export function BlockCard({ data: { block, problems = [], last }, selected, isConnectable }: NodeProps<DrawnBlock>) {
  const state = useContext(RunMarksContext)?.of(block.name);
  return (
    <div
      className={css.block}
      data-selected={selected || undefined}
      data-faulty={state?.failed || !!problems.length || undefined}
      data-quiet={state?.quiet || undefined}
    >
      <Handle type="target" position={Position.Top} className={css.target} isConnectable={isConnectable} />
      <KindIcon kind={block.kind} />
      <span className={css.words}>
        <span className={css.name} title={block.name}>
          {block.name}
        </span>
        {state?.shown ?? <Substance block={block} />}
      </span>
      <Fault problems={problems} />
      <Handle type="source" position={Position.Bottom} className={css.end} isConnectable={isConnectable} />
      {last ? <After name={block.name} /> : null}
    </div>
  );
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;

/** Where a run begins: what it asks for, and when it begins by itself. */
export function StartMark({
  data: { inputs, schedules, paused, problems = [], last },
  selected,
  isConnectable,
}: NodeProps<DrawnStart>) {
  const starter = useContext(RunMarksContext)?.start;
  const asks = inputs.length ? plural(inputs.length, "input") : "No inputs";
  const planned = schedules ? plural(schedules, "schedule") : "No schedule";
  return (
    <div className={css.start} data-selected={selected || undefined} data-faulty={!!problems.length || undefined}>
      <span className={css.startIcon}>
        <IconFlag3 size={15} stroke={1.6} aria-hidden />
      </span>
      <span className={css.words}>
        <span className={css.name}>{starter === undefined ? "Run starts" : "Run started"}</span>
        {starter === undefined ? (
          <>
            <span className={css.substance} title={inputs.join(", ") || undefined}>{asks}</span>
            <span className={css.substance}>{planned}{paused ? `, ${paused} paused` : ""}</span>
          </>
        ) : <span className={css.substance}>{starter}</span>}
      </span>
      <Fault problems={problems} />
      <Handle type="source" position={Position.Bottom} className={css.end} isConnectable={isConnectable} />
      {last ? <After name="" /> : null}
    </div>
  );
}
