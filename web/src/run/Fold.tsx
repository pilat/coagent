import { Stack, Text } from "@mantine/core";
import { memo, useContext } from "react";
import { ToolCallState, type OutputRow } from "../gen/coagent/v1/coagent_pb";
import { hhmm } from "../lib/store";
import { Call, LatestCall } from "./Call";
import css from "./call.module.css";
import { Disclosure } from "./Disclosure";
import { callsOf, parseStep, rowDate, type Tool } from "./items";
import { callKey, OpenCalls } from "./openCalls";
import { Prose } from "./Prose";
import { Time } from "./Time";

export type FoldStep = {
  key: string;
  at?: string;
  text: string;
  tools: Tool[];
};

const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? "" : "s"}`;

export function foldWords(steps: FoldStep[], live: boolean) {
  const calls = steps.flatMap((step) => callsOf(step.tools));
  const failed = calls.filter(([{ state }]) => state === ToolCallState.FAILED).length;
  return {
    work: `${live ? "Working: " : ""}${count(steps.length, "step")} · ${count(calls.length, "tool call")}`,
    errors: failed ? `${failed} failed` : "",
  };
}

function Steps({ steps, owner }: { steps: FoldStep[]; owner: bigint }) {
  return (
    <Stack gap="md">
      {steps.map((step, i) => (
        <div key={step.key}>
          <Time at={step.at === steps[i - 1]?.at ? "" : step.at} />
          {step.text ? <Prose text={step.text} /> : null}
          <div className={css.calls}>
            {callsOf(step.tools).map((lines, j) => (
              <Call key={j} lines={lines} owner={owner} />
            ))}
          </div>
        </div>
      ))}
    </Stack>
  );
}

/** The steps' session is `owner`; while live, the closed fold shows its latest call. */
export function FoldView({ steps, owner, live }: { steps: FoldStep[]; owner: bigint; live: boolean }) {
  const { open, addressed } = useContext(OpenCalls);
  const keys = steps.flatMap((step) => step.tools.map((tool) => callKey(owner, tool.id)));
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
    <Disclosure
      label={label}
      closed={latest ? <LatestCall tool={latest} owner={owner} /> : null}
      startsOpened={keys.some((key) => open.has(key))}
      addressed={keys.includes(addressed) ? addressed : ""}
    >
      <Steps steps={steps} owner={owner} />
    </Disclosure>
  );
}

const stepOf = (row: OutputRow): FoldStep => ({ key: String(row.id), at: hhmm(rowDate(row)), ...parseStep(row) });

export const Fold = memo(
  function Fold({ rows, live }: { rows: OutputRow[]; live: boolean }) {
    return <FoldView steps={rows.map(stepOf)} owner={rows[0].sessionId} live={live} />;
  },
  (a, b) => a.live === b.live && a.rows.length === b.rows.length && a.rows.every((row, i) => row === b.rows[i]),
);
