import { BlockKind, ConnectionOutcome, type Block, type Connection, type Pipeline } from "../gen/coagent/v1/coagent_pb";

const NAMES: Partial<Record<BlockKind, string>> = {
  [BlockKind.AI]: "AI",
  [BlockKind.BASH]: "Bash",
  [BlockKind.PYTHON]: "Python",
  [BlockKind.JAVASCRIPT]: "Node",
  [BlockKind.GROUP]: "Group",
};

export const isAi = (block: Block) => block.kind === BlockKind.AI;

export const kindName = (kind: BlockKind) => NAMES[kind] ?? `Unknown block ${kind}`;

export const connectionId = ({ from, to }: Pick<Connection, "from" | "to">) => `${from}>${to}`;

/** An outcome that was left out means success. */
export const outcomeOf = ({ on }: Pick<Connection, "on">) => on || ConnectionOutcome.SUCCESS;

/** Every block, those of a group right after it. */
export const allBlocks = (pipeline: Pipeline): Block[] =>
  pipeline.blocks.flatMap((block) => [block, ...(block.group?.blocks ?? [])]);

export const blockNamed = (pipeline: Pipeline, name: string) => pipeline.blocks.find((block) => block.name === name);
