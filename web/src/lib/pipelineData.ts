import type { Block, Pipeline, PipelineInput } from "../gen/coagent/v1/coagent_pb";
import { isAi } from "./pipeline";

export type Handed = { text: string; about: string };

export type HandedGroup = { title: string; items: Handed[] };

type Source = { reference: string; variable: string; input?: boolean };

const TEMPLATE = /\{\{([^{}]*)\}\}/g;
const INPUT_VARIABLE = /\bCOAGENT_INPUT_([A-Z0-9_]+)\b/g;

const upper = (name: string) => name.toUpperCase().replace(/[^A-Z0-9]/g, "_");

export const inputSource = (name: string): Source => ({
  reference: `input.${name}`,
  variable: `COAGENT_INPUT_${upper(name)}`,
  input: true,
});

export const blockSource = (name: string): Source => ({
  reference: name,
  variable: `COAGENT_BLOCK_${upper(name)}`,
});

const PARTS = [
  { part: "", suffix: "", about: "Output (stdout)" },
  { part: ".errors", suffix: "_ERRORS", about: "Error output (stderr)" },
  { part: ".status", suffix: "_STATUS", about: "Exit status" },
];

const ANSWER = [{ part: "", suffix: "", about: "Its answer" }];

const LOG = { part: ".log", about: "Everything it wrote" };

const partsOf = (block: Block) => (isAi(block) ? ANSWER : PARTS);
const namedOf = (block: Block) => (isAi(block) ? ANSWER : [LOG, ...PARTS]);

export const FIELD = "field";

export function references(before: Block[], inputs: PipelineInput[] = []): HandedGroup[] {
  const blocks = before.map((block) => ({
    title: block.name,
    items: [
      ...namedOf(block).map(({ part, about }) => ({ text: `{{${block.name}${part}}}`, about })),
      { text: `{{${block.name}.json.${FIELD}}}`, about: "One field, when it is JSON" },
    ],
  }));
  const items = inputs.map(({ name, help }) => ({ text: `{{${inputSource(name).reference}}}`, about: help }));
  return items.length ? [...blocks, { title: "Inputs of the run", items }] : blocks;
}

export function variables(before: Block[], inputs: PipelineInput[] = []): Handed[] {
  return [
    ...inputs.map(({ name }) => ({ text: inputSource(name).variable, about: "Input of the run" })),
    ...before.flatMap((block) =>
      partsOf(block).map(({ suffix, about }) => ({
        text: blockSource(block.name).variable + suffix,
        about: suffix ? about : `${block.name}: ${about.toLowerCase()}`,
      })),
    ),
  ];
}

function inScript({ variable, input }: Source) {
  const suffix = input ? "" : "(_ERRORS|_STATUS)?";
  return new RegExp(`\\b${variable}${suffix}\\b`, "g");
}

function inputName([head, part]: string[]) {
  return head.trim() === "input" ? part?.trim() : undefined;
}

function inTemplate(text: string, source: Source, replace: (parts: string[], at: number) => string) {
  return text.replace(TEMPLATE, (whole, body: string) => {
    const parts = body.split(".");
    const head = parts[0].trim();
    if (source.input) {
      const name = inputName(parts);
      return name !== undefined && `input.${name}` === source.reference ? replace(parts, 1) : whole;
    }
    return head !== "input" && head === source.reference ? replace(parts, 0) : whole;
  });
}

type InputUse = { user: string; name: string; variable?: string };

function inputUses({ blocks, connections }: Pipeline): InputUse[] {
  const templates = (user: string, text: string) => Array.from(text.matchAll(TEMPLATE)).flatMap(([, body]) => {
    const name = inputName(body.split(".", 2));
    return name ? [{ user, name }] : [];
  });
  return [
    ...blocks.flatMap(({ name: user, ai, script }) => [
      ...templates(user, ai?.message ?? ""),
      ...Array.from(script.matchAll(INPUT_VARIABLE), ([variable, name]) => ({ user, variable, name })),
    ]),
    ...connections.flatMap(({ from, test }) => templates(from, test?.value ?? "")),
  ];
}

export function inputUsers(pipeline: Pipeline, name: string): string[] {
  const { variable } = inputSource(name);
  const owner = pipeline.inputs.find((input) => inputSource(input.name).variable === variable);
  const users = inputUses(pipeline).filter((use) =>
    use.variable ? use.variable === variable && (!owner || owner.name === name) : use.name === name,
  );
  return [...new Set(users.map(({ user }) => user))];
}

export function missingInputs(pipeline: Pipeline): string[] {
  const declared = new Set(pipeline.inputs.map(({ name }) => name));
  const uses = inputUses(pipeline);
  const missing = new Set(uses
    .filter(({ name, variable }) => !variable && !declared.has(name))
    .map(({ name }) => name));
  const covered = new Set([...declared, ...missing].map((name) => inputSource(name).variable));
  for (const { variable, name } of uses) {
    if (variable && !covered.has(variable)) missing.add(name);
  }
  return [...missing];
}

export function rewritten(pipeline: Pipeline, old: Source, next: Source): Pipeline {
  const variable = inScript(old);
  const inText = (text: string) => inTemplate(text, old, (parts, at) => {
    parts[at] = parts[at].replace(parts[at].trim(), next.reference.split(".")[at]);
    return `{{${parts.join(".")}}}`;
  });
  return {
    ...pipeline,
    blocks: pipeline.blocks.map((block) => ({
      ...block,
      ai: block.ai && {
        ...block.ai,
        instructions: old.input ? inText(block.ai.instructions) : block.ai.instructions,
        message: inText(block.ai.message),
      },
      script: block.script.replace(variable, (match) => next.variable + match.slice(old.variable.length)),
    })),
    connections: pipeline.connections.map((connection) => ({
      ...connection,
      test: connection.test && { ...connection.test, value: inText(connection.test.value) },
    })),
  };
}
