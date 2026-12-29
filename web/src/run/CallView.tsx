import { Text } from "@mantine/core";
import { useContext, useState } from "react";
import { ToolCallState, type GetToolCallResponse } from "../gen/coagent/v1/coagent_pb";
import { argumentsOf } from "../lib/callArguments";
import { sessions } from "../lib/client";
import { byteSize } from "../lib/format";
import { ErrorNote, Waiting } from "../ui/States";
import { Copy } from "../ui/Values";
import css from "./call.module.css";
import { LongText } from "./LongText";
import { RunContext } from "./RunContext";
import { SubagentBadge, SubagentLink } from "./SubagentLink";
import { useRunRead } from "./useRunRead";
import { spawnedBy } from "./useSubagents";

const MAX_BYTES = 256 * 1024;
const ONE_LINE = 80;

function Part({ name, text, omitted }: { name: string; text: string; omitted?: bigint }) {
  if (!omitted && text.length <= ONE_LINE && !text.includes("\n")) {
    return (
      <div className={css.fact}>
        <span className={css.label}>{name}</span>
        <code>{text}</code>
        <Copy value={text} label={`Copy ${name}`} className={css.copy} />
      </div>
    );
  }
  return (
    <div>
      <LongText name={name} text={text} />
      {omitted ? <Text size="xs" c="dimmed" mt="xs">The last {byteSize(omitted)} are not shown.</Text> : null}
    </div>
  );
}

function Arguments({ call }: { call: GetToolCallResponse }) {
  const args = argumentsOf(call.arguments);
  if (typeof args === "string") return <Part name="Arguments" text={args} omitted={call.omittedArgumentBytes} />;
  return args.map((arg) => <Part key={arg.name} name={arg.name} text={arg.text} />);
}

type Props = {
  owner: bigint;
  id: string;
  live: boolean;
  onState: (state: ToolCallState) => void;
};

/** One call's arguments and result; only a live run can still store a result, so only then is it read again. */
export function CallView({ owner, id, live, onState }: Props) {
  const { subagents } = useContext(RunContext);
  const [call, setCall] = useState<GetToolCallResponse | null>(null);
  const error = useRunRead(
    async (signal) => {
      const got = await sessions.getToolCall({ sessionId: owner, toolCallId: id, maxBytes: MAX_BYTES }, { signal });
      if (signal.aborted) return false;
      const state = got.toolCall?.state ?? ToolCallState.UNSPECIFIED;
      setCall(got);
      onState(state);
      return live && state === ToolCallState.PENDING;
    },
    [owner, id],
    live,
  );
  const started = spawnedBy(subagents, owner, id);
  const pending = call?.toolCall?.state === ToolCallState.PENDING;
  return (
    <div className={css.body}>
      {started ? (
        <div className={css.fact}>
          <span className={css.label}>Subagent</span>
          <SubagentLink subagent={started} />
          <SubagentBadge subagent={started} plain />
        </div>
      ) : null}
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {!call && !error ? <Waiting text="Loading the call…" /> : null}
      {call ? <Arguments call={call} /> : null}
      {call && !pending ? (
        call.result ? (
          <Part name="Result" text={call.result} omitted={call.omittedResultBytes} />
        ) : (
          <div>
            <Text size="xs" c="dimmed">It returned nothing.</Text>
            {call.omittedResultBytes ? (
              <Text size="xs" c="dimmed" mt="xs">The last {byteSize(call.omittedResultBytes)} are not shown.</Text>
            ) : null}
          </div>
        )
      ) : null}
      {pending ? <Text size="xs" c="dimmed">{live ? "No result yet." : "No result was stored."}</Text> : null}
    </div>
  );
}
