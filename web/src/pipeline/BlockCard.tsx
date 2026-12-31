import { IconFlag3 } from "@tabler/icons-react";
import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { BlockKind, type Block } from "../gen/coagent/v1/coagent_pb";
import { modelName } from "../lib/models";
import { isAi, kindName } from "../lib/pipeline";
import { S } from "../lib/store";
import css from "./drawing.module.css";
import { KindIcon } from "./kinds";

export type DrawnBlock = Node<{ block: Block }, "block">;

export type DrawnStart = Node<{ inputs: string[]; schedules: number; paused: number }, "start">;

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
  return <span className={css.substance} data-mono={!!line || undefined}>{line?.trim() ?? "No script yet"}</span>;
}

export function BlockCard({ data: { block }, selected }: NodeProps<DrawnBlock>) {
  return (
    <div className={css.block} data-selected={selected || undefined}>
      <Handle type="target" position={Position.Top} className={css.target} isConnectable={false} />
      <KindIcon kind={block.kind} />
      <span className={css.words}>
        <span className={css.name} title={block.name}>{block.name}</span>
        <Substance block={block} />
      </span>
      <Handle type="source" position={Position.Bottom} className={css.end} isConnectable={false} />
    </div>
  );
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;

/** Where a run begins: what it asks for, and when it begins by itself. */
export function StartMark({ data: { inputs, schedules, paused }, selected }: NodeProps<DrawnStart>) {
  const asks = inputs.join(", ") || "No inputs";
  let planned = schedules ? plural(schedules, "schedule") : "No schedule";
  if (paused) planned += paused === schedules ? ", paused" : `, ${paused} paused`;
  return (
    <div className={css.start} data-selected={selected || undefined}>
      <span className={css.startIcon}>
        <IconFlag3 size={15} stroke={1.6} aria-hidden />
      </span>
      <span className={css.words}>
        <span className={css.name}>Run starts</span>
        <span className={css.substance}>
          {paused ? (
            <span style={{ display: "flex" }}>
              <span title={asks} style={{ minWidth: 0, overflow: "hidden", textOverflow: "ellipsis" }}>{asks}</span>
              <span style={{ flex: "none" }}> · {planned}</span>
            </span>
          ) : `${asks} · ${planned}`}
        </span>
      </span>
      <Handle type="source" position={Position.Bottom} className={css.end} isConnectable={false} />
    </div>
  );
}
