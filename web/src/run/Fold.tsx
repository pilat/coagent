import { Anchor, Group, Stack, Text } from "@mantine/core";
import { memo } from "react";
import type { OutputRow } from "../gen/coagent/v1/coagent_pb";
import { hrefOf, useRoute } from "../lib/route";
import { hhmm } from "../lib/store";
import { Disclosure } from "./Disclosure";
import { parseStep, rowDate, type Tool } from "./items";
import { Prose } from "./Prose";
import css from "./run.module.css";
import { useCallHref } from "./RunContext";
import { Time } from "./Time";

/** One model step: its text before the calls, and the calls. */
export type FoldStep = { key: string; at?: string; text: string; tools: Tool[] };

const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? "" : "s"}`;

/** The words of a closed fold; `errors` is "" when no call failed. */
export function foldWords(steps: FoldStep[], live: boolean) {
  const tools = steps.flatMap((s) => s.tools);
  const failed = tools.filter((t) => t.err).length;
  return {
    work: `${live ? "Working" : "Worked"} through ${count(steps.length, "step")} · ${count(tools.length, "tool")}`,
    errors: failed ? count(failed, "error") : "",
  };
}

/** A tool call's trail line, wrapped inside its link. */
export function ToolLine({ tool }: { tool: Tool }) {
  return (
    <Group gap="xs" wrap="nowrap" title={tool.arg ? `${tool.name}: ${tool.arg}` : tool.name}>
      <Text span size="xs" ff="monospace" maw="50%" className={css.plain}>
        {tool.name}
      </Text>
      <Text span size="xs" ff="monospace" c="dimmed" flex={1} className={css.plain}>
        {tool.arg}
      </Text>
      {tool.err ? (
        <Text span size="xs" c="red">
          error
        </Text>
      ) : null}
    </Group>
  );
}

function Call({ tool, href, open }: { tool: Tool; href: string; open: boolean }) {
  return (
    <div>
      <Anchor
        display="block"
        href={href}
        bg={open ? "var(--mantine-color-default-hover)" : undefined}
        aria-current={open || undefined}
      >
        <ToolLine tool={tool} />
      </Anchor>
      {tool.res ? (
        <Text size="xs" ff="monospace" c={tool.err ? "red" : "dimmed"} pl="md" lineClamp={4} className={css.plain}>
          {tool.res}
        </Text>
      ) : null}
    </div>
  );
}

function Steps({ steps, owner }: { steps: FoldStep[]; owner: bigint }) {
  const callHref = useCallHref();
  const here = hrefOf(useRoute());
  return (
    <Stack gap="sm" pl="md" py="xs">
      {steps.map((step, i) => (
        <div key={step.key}>
          <Time at={step.at === steps[i - 1]?.at ? "" : step.at} />
          {step.text ? <Prose text={step.text} /> : null}
          {step.tools.map((tool, j) => {
            const href = callHref(owner, tool.id);
            return <Call key={j} tool={tool} href={href} open={href === here} />;
          })}
        </div>
      ))}
    </Stack>
  );
}

/** A run of steps behind one line; while it is live, the line shows the latest call. `owner` is their session. */
export function FoldView({ steps, owner, live }: { steps: FoldStep[]; owner: bigint; live: boolean }) {
  const { work, errors } = foldWords(steps, live);
  const latest = live ? steps.at(-1)?.tools.at(-1) : undefined;
  const label = (
    <>
      {work}
      {errors ? (
        <Text span inherit c="red">
          {` · ${errors}`}
        </Text>
      ) : null}
    </>
  );
  return (
    <Disclosure label={label} closed={latest ? <ToolLine tool={latest} /> : null}>
      <Steps steps={steps} owner={owner} />
    </Disclosure>
  );
}

const stepOf = (row: OutputRow): FoldStep => ({ key: String(row.id), at: hhmm(rowDate(row)), ...parseStep(row) });

/** Step rows of the addressed run's log. */
export const Fold = memo(
  function Fold({ rows, live }: { rows: OutputRow[]; live: boolean }) {
    return <FoldView steps={rows.map(stepOf)} owner={rows[0].sessionId} live={live} />;
  },
  (a, b) => a.live === b.live && a.rows.length === b.rows.length && a.rows.every((row, i) => row === b.rows[i]),
);
