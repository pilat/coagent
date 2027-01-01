import { create, equals } from "@bufbuild/protobuf";
import {
  AISettingsSchema,
  BlockKind,
  BlockSchema,
  ConnectionOutcome,
  ConnectionSchema,
  ConnectionTestSchema,
  PipelineInputSchema,
  PipelineProblemSchema,
  PipelineSchema,
  PipelineScheduleSchema,
  TestOperator,
  type Block,
  type Connection,
  type Pipeline,
  type PipelineProblem,
} from "../gen/coagent/v1/coagent_pb";
import { blockNamed, connectionId, kindName, outcomeOf } from "./pipeline";
import { blockSource, inputSource, rewritten } from "./pipelineData";
import { freeSpot, movedDown, nextFree, placed } from "./pipelineLayout";
import { canConnect, fromBlockOn, openCircle, START } from "./pipelineWays";

export type Asked = Pick<Connection, "on" | "test">;

const { CONTAINS, CONTAINS_NOT, GREATER, IS, IS_NOT, LESS, UNSPECIFIED } = TestOperator;

const OPPOSITE: Record<TestOperator, TestOperator> = {
  [UNSPECIFIED]: IS,
  [IS]: IS_NOT,
  [IS_NOT]: IS,
  [CONTAINS]: CONTAINS_NOT,
  [CONTAINS_NOT]: CONTAINS,
  [GREATER]: LESS,
  [LESS]: GREATER,
};

const FIRST_LIMIT = 3;

/** The word that a reference to an input begins with, in lower case only. */
const INPUTS = "input";

export function savedForm(pipeline: Pipeline): Pipeline {
  return create(PipelineSchema, {
    id: pipeline.id,
    name: pipeline.name,
    image: pipeline.image,
    revision: pipeline.revision,
    inputs: pipeline.inputs.map(({ name, required, multiline, help }) =>
      create(PipelineInputSchema, { name, required, multiline, help }),
    ),
    schedules: pipeline.schedules.map(({ cron, timeZone, inputs, paused }) =>
      create(PipelineScheduleSchema, { cron, timeZone, inputs, paused }),
    ),
    connections: pipeline.connections.map((connection) => ({ ...connection, on: outcomeOf(connection) })),
    blocks: pipeline.blocks.map(({ name, kind, ai, script, position }) => {
      const settings = kind === BlockKind.AI ? { ai: ai ?? create(AISettingsSchema) } : { script };
      return create(BlockSchema, { name, kind, position, ...settings });
    }),
  });
}

export function isSamePipeline(a: Pipeline, b: Pipeline): boolean {
  return equals(PipelineSchema, savedForm({ ...a, revision: 0n }), savedForm({ ...b, revision: 0n }));
}

export function freeName(plain: string, others: { name: string }[]): string {
  const taken = new Set(others.map(({ name }) => name.toLowerCase()));
  let name = plain;
  for (let i = 2; taken.has(name.toLowerCase()); i++) name = `${plain} ${i}`;
  return name;
}

export function nameProblem(name: string, others: string[], input = false): string {
  if (!/^[A-Za-z][A-Za-z0-9 _-]{0,39}$/.test(name)) {
    return "Start with a letter; then letters, digits, spaces, - and _, 40 at most.";
  }
  if (!input && name === INPUTS) return `"${INPUTS}" stands for the inputs of a run.`;
  const key = input ? (value: string) => inputSource(value).variable : (value: string) => value.toLowerCase();
  const taken = others.some((other) => key(other) === key(name));
  return taken ? "This name is taken." : "";
}

export function otherwise(pipeline: Pipeline, from: string): Asked {
  const there = pipeline.connections.filter((connection) => connection.from === from);
  const tested = there.filter(({ test }) => test);
  const [first] = tested;
  if (tested.length === 1 && first.test) {
    const operator = OPPOSITE[first.test.operator];
    return { on: first.on, test: create(ConnectionTestSchema, { ...first.test, operator }) };
  }
  const outcomes = there.filter(({ test }) => !test).map(outcomeOf);
  const onlySuccess = outcomes.includes(ConnectionOutcome.SUCCESS) && !outcomes.includes(ConnectionOutcome.FAILURE);
  const next = onlySuccess && from !== START ? ConnectionOutcome.FAILURE : ConnectionOutcome.SUCCESS;
  return { on: next, test: undefined };
}

export function updateConnection(pipeline: Pipeline, id: string, change: Partial<Connection>): Pipeline {
  return {
    ...pipeline,
    connections: pipeline.connections.map((c) => (connectionId(c) === id ? { ...c, ...change } : c)),
  };
}

function limitedAt(pipeline: Pipeline, closing: Connection): string {
  const circle = openCircle(pipeline, closing);
  if (!circle.length) return "";
  const onward = [...fromBlockOn(pipeline, START)];
  const asking = circle
    .filter((c) => c.test || outcomeOf(c) !== ConnectionOutcome.SUCCESS)
    .sort((a, b) => onward.indexOf(a.from) - onward.indexOf(b.from))[0];
  return connectionId(asking ?? closing);
}

function limitCircles(pipeline: Pipeline, closing: Connection): { pipeline: Pipeline; limited: string } {
  let limited = "";
  for (let at = limitedAt(pipeline, closing); at; at = limitedAt(pipeline, closing)) {
    limited ||= at;
    pipeline = updateConnection(pipeline, at, { limit: FIRST_LIMIT });
  }
  return { pipeline, limited };
}

export function connect(
  pipeline: Pipeline,
  from: string,
  to: string,
  asked = otherwise(pipeline, from),
): { pipeline: Pipeline; limited: string } {
  if (!canConnect(pipeline, from, to)) return { pipeline, limited: "" };
  const connection = create(ConnectionSchema, { from, to, ...asked });
  return limitCircles({ ...pipeline, connections: [...pipeline.connections, connection] }, connection);
}

export function disconnect(pipeline: Pipeline, id: string): Pipeline {
  return { ...pipeline, connections: pipeline.connections.filter((connection) => connectionId(connection) !== id) };
}

function newBlock({ blocks, inputs }: Pipeline, kind: BlockKind): Block {
  const message = inputs.length ? `{{${inputSource(inputs[0].name).reference}}}` : "";
  const ai = kind === BlockKind.AI ? { message } : undefined;
  return create(BlockSchema, { name: freeName(kindName(kind), blocks), kind, ai });
}

export function addBlock(
  pipeline: Pipeline,
  kind: BlockKind,
  after: string,
  asked?: Asked,
): { pipeline: Pipeline; name: string } {
  const block = { ...newBlock(pipeline, kind), position: freeSpot(placed(pipeline), after) };
  const added = { ...pipeline, blocks: [...pipeline.blocks, block] };
  return { name: block.name, pipeline: connect(added, after, block.name, asked).pipeline };
}

export function insertBlock(pipeline: Pipeline, kind: BlockKind, id: string): { pipeline: Pipeline; name: string } {
  const connection = pipeline.connections.find((c) => connectionId(c) === id);
  const next = blockNamed(pipeline, connection?.to ?? "");
  if (!connection || !next) return { pipeline, name: "" };
  // In a part that the start does not reach no way counts as leading back.
  const past = pipeline.connections.filter(({ to }) => to !== connection.from);
  const { blocks } = movedDown(pipeline, fromBlockOn({ ...pipeline, connections: past }, next.name));
  const position = next.position && nextFree({ ...pipeline, blocks }, next.position);
  const block = { ...newBlock(pipeline, kind), position };
  const into = updateConnection(pipeline, id, { to: block.name });
  const onward = create(ConnectionSchema, { from: block.name, to: next.name, on: ConnectionOutcome.SUCCESS });
  return {
    name: block.name,
    pipeline: { ...into, blocks: [...blocks, block], connections: [...into.connections, onward] },
  };
}

export function removeBlock(pipeline: Pipeline, name: string): Pipeline {
  const into = pipeline.connections.filter(({ from, to }) => to === name && from !== name);
  const [first] = into;
  const rest: Pipeline = {
    ...pipeline,
    blocks: pipeline.blocks.filter((block) => block.name !== name),
    connections: pipeline.connections.filter(({ from, to }) => from !== name && to !== name),
  };
  if (into.length !== 1) return rest;
  const onward = pipeline.connections.filter(({ from, to }) => from === name && to !== first.from && to !== name);
  return onward.reduce((joined, { to }) => {
    if (!canConnect(joined, first.from, to)) return joined;
    const connection = { ...first, to };
    return limitCircles({ ...joined, connections: [...joined.connections, connection] }, connection).pipeline;
  }, rest);
}

export function updateBlock(pipeline: Pipeline, name: string, change: Partial<Block>): Pipeline {
  return {
    ...pipeline,
    blocks: pipeline.blocks.map((block) => (block.name === name ? { ...block, ...change } : block)),
  };
}

export function renameBlock(pipeline: Pipeline, name: string, next: string): Pipeline {
  const renamed = (end: string) => (end === name ? next : end);
  const { blocks, connections } = rewritten(pipeline, blockSource(name), blockSource(next));
  return {
    ...pipeline,
    connections: connections.map((c) => ({ ...c, from: renamed(c.from), to: renamed(c.to) })),
    blocks: blocks.map((block) => ({ ...block, name: renamed(block.name) })),
  };
}

export function mistakes({ blocks, connections }: Pipeline): PipelineProblem[] {
  const empty = connections.filter(({ test }) => {
    const looksInside = test?.operator === CONTAINS || test?.operator === CONTAINS_NOT;
    return looksInside && !test.against.trim();
  });
  const unknown = blocks.filter(
    ({ kind }) => ![BlockKind.AI, BlockKind.BASH, BlockKind.PYTHON, BlockKind.JAVASCRIPT].includes(kind),
  );
  return [
    ...unknown.map(({ name, kind }) =>
      create(PipelineProblemSchema, {
        block: name,
        text: `Unknown block kind ${kind}. This client cannot save it; use a newer client.`,
      }),
    ),
    ...empty.map(({ from, to }) =>
      create(PipelineProblemSchema, {
        block: from,
        connectionTo: to,
        text: `The condition for ${to} has no text to look for.`,
      }),
    ),
  ];
}
