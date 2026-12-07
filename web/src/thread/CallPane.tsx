import { useState } from "react";
import { ToolCallState, type GetToolCallResponse } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { S, closeCall, closeHelper, displayTitle } from "../lib/store";
import { useReread } from "../lib/useReread";
import { subagentsOf } from "../Subagents";
import { nameOf } from "./rounds";
import { outputSize } from "./Processes";

export function argumentsOf(raw: string): { name: string; text: string }[] | string {
  try {
    const value: unknown = JSON.parse(raw);
    if (!value || typeof value !== "object" || Array.isArray(value)) return raw;
    return Object.entries(value).map(([name, value]) => ({
      name,
      text: typeof value === "string" ? value : JSON.stringify(value, null, 2),
    }));
  } catch {
    return raw;
  }
}

export function CallPane({ phone }: { phone: boolean }) {
  const root = S.roots.get(S.open);
  const owner = S.helper || S.open;
  const id = S.call;
  const sub = subagentsOf(S.open).find((x) => String(x.sessionId) === owner);
  const [data, setData] = useState<GetToolCallResponse | null>(null);
  const error = useReread(async (signal) => {
    const got = await sessions.getToolCall(
      { sessionId: BigInt(owner), toolCallId: id, maxBytes: 256 * 1024 },
      { signal },
    );
    if (signal.aborted) return false;
    setData(got);
    return got.toolCall?.state === ToolCallState.PENDING;
  }, [owner, id]);
  const state = data?.toolCall?.state;
  const pending = state === ToolCallState.PENDING;
  const failed = state === ToolCallState.FAILED;
  const args = data ? argumentsOf(data.arguments) : [];
  return (
    <aside className={`hpn cl ${failed ? "hs-fail" : pending ? "hs-run" : "hs-done"}`} aria-label="Tool call">
      <div className="hpn-h">
        <button className="back" onClick={closeCall} aria-label="Close the tool call">
          {phone || sub ? "‹" : "×"}
        </button>
        <div className="crumb">
          <button onClick={closeHelper}>{root ? displayTitle(root) : "Session"}</button>
          {sub ? (
            <span>
              › <button onClick={closeCall}>{nameOf(sub)}</button>
            </span>
          ) : null}
        </div>
        <h2>{data?.toolCall?.name || "Tool call"}</h2>
        {data ? (
          <div className="hpn-s">
            <i className="lamp" />
            <b>{failed ? "Failed" : pending ? "No result yet" : "Done"}</b>
          </div>
        ) : null}
      </div>
      <div className="cl-b">
        {error ? <p className="err">{error}</p> : null}
        {!data && !error ? <p>Loading the call…</p> : null}
        {data ? (
          <>
            {typeof args === "string" ? (
              <section>
                <h3>Arguments</h3>
                <pre>{args}</pre>
              </section>
            ) : args.map(({ name, text }) => (
              <section key={name}>
                <h3>{name}</h3>
                <pre>{text}</pre>
              </section>
            ))}
            {data.omittedArgumentBytes ? <p>The last {outputSize(data.omittedArgumentBytes)} are not shown.</p> : null}
            {!pending ? (
              <section>
                <h3>Result</h3>
                {data.result ? <pre>{data.result}</pre> : <p>It returned nothing.</p>}
              </section>
            ) : null}
            {data.omittedResultBytes ? <p>The last {outputSize(data.omittedResultBytes)} are not shown.</p> : null}
          </>
        ) : null}
      </div>
    </aside>
  );
}
