import type { Block, Pipeline } from "../gen/coagent/v1/coagent_pb";
import { isAi } from "./pipeline";

export type Handed = { text: string; about: string };

export type HandedGroup = { title: string; items: Handed[] };

type Source = { reference: string; variable: string };

const upper = (name: string) => name.toUpperCase().replace(/[^A-Z0-9]/g, "_");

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

export function references(before: Block[]): HandedGroup[] {
  return before.map((block) => ({
    title: block.name,
    items: [
      ...namedOf(block).map(({ part, about }) => ({ text: `{{${block.name}${part}}}`, about })),
      { text: `{{${block.name}.json.${FIELD}}}`, about: "One field, when it is JSON" },
    ],
  }));
}

export function variables(before: Block[]): Handed[] {
  return before.flatMap((block) =>
    partsOf(block).map(({ suffix, about }) => ({
      text: blockSource(block.name).variable + suffix,
      about: suffix ? about : `${block.name}: ${about.toLowerCase()}`,
    })),
  );
}

export function rewritten(pipeline: Pipeline, old: Source, next: Source): Pipeline {
  const variable = new RegExp(`\\b${old.variable}(_ERRORS|_STATUS)?\\b`, "g");
  const inText = (text: string) =>
    text.replace(/\{\{([^{}]*)\}\}/g, (whole, body: string) => {
      const head = body.split(".")[0];
      if (old.reference === "input" || head.trim() !== old.reference) return whole;
      return `{{${head.replace(old.reference, next.reference)}${body.slice(head.length)}}}`;
    });
  return {
    ...pipeline,
    blocks: pipeline.blocks.map((block) => ({
      ...block,
      ai: block.ai && { ...block.ai, message: inText(block.ai.message) },
      script: block.script.replace(variable, (_, part = "") => next.variable + part),
    })),
    connections: pipeline.connections.map((connection) => ({
      ...connection,
      test: connection.test && { ...connection.test, value: inText(connection.test.value) },
    })),
  };
}
