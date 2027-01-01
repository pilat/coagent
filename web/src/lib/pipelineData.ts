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

function inTemplate(text: string, source: Source, replace: (parts: string[], at: number) => string) {
  return text.replace(TEMPLATE, (whole, body: string) => {
    const parts = body.split(".");
    const head = parts[0].trim();
    if (source.input) {
      if (head !== "input" || parts.length < 2) return whole;
      const name = parts[1].trim();
      return `input.${name}` === source.reference ? replace(parts, 1) : whole;
    }
    return head !== "input" && head === source.reference ? replace(parts, 0) : whole;
  });
}

export function inputUsers({ blocks, connections }: Pipeline, name: string): string[] {
  const source = inputSource(name);
  const uses = (text: string) => inTemplate(text, source, () => "") !== text;
  const blockUses = ({ ai, script }: Block) =>
    uses(ai?.message ?? "") || uses(ai?.instructions ?? "") || inScript(source).test(script);
  const fields = blocks.filter(blockUses).map(({ name }) => name);
  const tests = connections.filter(({ test }) => test && uses(test.value)).map(({ from }) => from);
  return [...new Set([...fields, ...tests])];
}

export function missingInputs({ inputs, blocks, connections }: Pipeline): string[] {
  const declared = new Set(inputs.map(({ name }) => name));
  const missing = new Set<string>();
  const texts = [
    ...blocks.flatMap(({ ai }) => [ai?.message ?? "", ai?.instructions ?? ""]),
    ...connections.map(({ test }) => test?.value ?? ""),
  ];
  const placeholders = texts.flatMap((text) => [...text.matchAll(TEMPLATE)]);
  for (const [, body] of placeholders) {
    const [head, part] = body.split(".", 2);
    const name = part?.trim();
    if (head.trim() === "input" && name && !declared.has(name)) missing.add(name);
  }
  const covered = new Set([...declared, ...missing].map((name) => inputSource(name).variable));
  const variables = blocks.flatMap(({ script }) => [...script.matchAll(INPUT_VARIABLE)]);
  for (const [variable, name] of variables) {
    if (!covered.has(variable)) missing.add(name);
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
