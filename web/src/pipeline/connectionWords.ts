import { ConnectionOutcome, TestOperator, type Connection, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { outcomeOf } from "../lib/pipeline";
import { START, waysOn } from "../lib/pipelineWays";

const { FAILURE, ALWAYS, SUCCESS } = ConnectionOutcome;
const LINE = 32;

export const OUTCOMES = [
  { value: String(SUCCESS), label: "On success" },
  { value: String(FAILURE), label: "On failure" },
  { value: String(ALWAYS), label: "Always" },
];

export const OPERATORS: { operator: TestOperator; words: string }[] = [
  { operator: TestOperator.CONTAINS, words: "contains" },
  { operator: TestOperator.CONTAINS_NOT, words: "does not contain" },
  { operator: TestOperator.IS, words: "is" },
  { operator: TestOperator.IS_NOT, words: "is not" },
  { operator: TestOperator.GREATER, words: "is greater than" },
  { operator: TestOperator.LESS, words: "is less than" },
];

const cut = (text: string, length: number) => (text.length > length ? `${text.slice(0, length - 1)}…` : text);

/** `{{Review.json.verdict}}` as "Review.verdict", `{{input.branch}}` as "branch". */
const plainReference = (value: string) =>
  value.replace(/\{\{\s*(?:input\.)?([^{}]*?)\s*\}\}/g, (_, name: string) => name.replace(".json.", "."));

function testWords({ test }: Connection, short: boolean): string {
  if (!test) return "";
  const operator = OPERATORS.find((o) => o.operator === test.operator)?.words ?? `unknown comparison ${test.operator}`;
  const value = short ? cut(plainReference(test.value), 16) : test.value;
  const against = short ? cut(test.against, 14) || '""' : JSON.stringify(test.against);
  return `if ${value} ${operator} ${against}`;
}

function limitWords(limit: number): string {
  if (!limit) return "";
  return limit === 1 ? "at most once" : `at most ${limit} times`;
}

function outcomeWords(connection: Connection): string {
  const outcome = outcomeOf(connection);
  if (outcome === FAILURE) return "on failure";
  if (outcome === ALWAYS) return "always";
  return outcome === SUCCESS ? "" : `unknown outcome ${outcome}`;
}

const upperFirst = (text: string) => text && text[0].toUpperCase() + text.slice(1);

const partsOf = (connection: Connection, short = false) =>
  [outcomeWords(connection), testWords(connection, short), limitWords(connection.limit)].filter(Boolean);

/** What a connection asks, in lines. Success alone is what everybody expects, so it says nothing. */
export function labelLines(connection: Connection): string[] {
  const lines: string[] = [];
  for (const part of partsOf(connection, true)) {
    const last = lines[lines.length - 1];
    if (last && last.length + part.length < LINE) lines[lines.length - 1] = `${last} · ${part}`;
    else lines.push(part);
  }
  return lines.map((line, i) => (i ? line : upperFirst(line)));
}

/** The settings name the outcome explicitly; the start has no block outcome. */
export function connectionWords(connection: Connection): string {
  if (!connection.from) return "When the run starts";
  const parts = partsOf(connection);
  if (outcomeOf(connection) === SUCCESS) parts.unshift("on success");
  return upperFirst(parts.join(", "));
}

export function joinWords(pipeline: Pipeline, name: string): string {
  const ways = waysOn(pipeline).filter(({ to }) => to === name);
  if (ways.length < 2) return "";
  const sources = ways.map(({ from }) => (from === START ? "the start of the run" : from));
  return [
    `${name} waits for ${sources.join(" and ")}.`,
    "It starts when one of them leads to it and none has ended without leading to it.",
    `A block that was skipped, or that took another way to ${name}, does not hold it back.`,
  ].join(" ");
}
