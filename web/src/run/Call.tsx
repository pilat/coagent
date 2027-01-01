import { UnstyledButton } from "@mantine/core";
import { IconCheck, IconChevronRight, IconLink, IconTool } from "@tabler/icons-react";
import { useContext, useRef, useState, type KeyboardEvent } from "react";
import { ToolCallState } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { StatusBadge, type Status } from "../ui/StatusBadge";
import css from "./call.module.css";
import { CallView } from "./CallView";
import type { Tool } from "./items";
import { callKey, OpenCalls } from "./openCalls";
import { RunContext } from "./RunContext";
import { isActive } from "./useSubagents";

function statusOf(state: ToolCallState, ownerLive: boolean): Status {
  switch (state) {
    case ToolCallState.COMPLETED:
      return { word: "Done", tone: "ok" };
    case ToolCallState.FAILED:
      return { word: "Failed", tone: "error" };
    case ToolCallState.PENDING:
      return { word: "No result", tone: ownerLive ? "busy" : "idle" };
    default:
      return { word: "Unknown", tone: "idle" };
  }
}

/** A finished call is the usual case and gets a check mark; any other state is a word. */
function CallMark({ state, owner }: { state: ToolCallState; owner: bigint }) {
  const { id, live, subagents } = useContext(RunContext);
  const subagent = subagents.find((s) => s.sessionId === owner);
  const ownerLive = live && (String(owner) === id || (subagent !== undefined && isActive(subagent)));
  const status = statusOf(state, ownerLive);
  if (status.tone !== "ok") return <StatusBadge {...status} plain />;
  return <IconCheck size={14} stroke={2} className={css.done} role="img" aria-label={status.word} />;
}

function ToolLine({ tool }: { tool: Tool }) {
  return (
    <span className={css.line} title={tool.arg ? `${tool.name}: ${tool.arg}` : tool.name}>
      <IconTool size={14} stroke={1.5} aria-hidden />
      <span className={css.name}>{tool.name}</span>
      <span className={css.argument}>{tool.arg}</span>
    </span>
  );
}

/** The latest call of a closed fold: the row alone, because nothing opens inside a closed fold. */
export function LatestCall({ tool, owner }: { tool: Tool; owner: bigint }) {
  return (
    <div className={css.latest}>
      <ToolLine tool={tool} />
      <CallMark state={tool.state} owner={owner} />
    </div>
  );
}

/** One tool call that opens under its own row; the lines of a batch share one call. */
export function Call({ lines, owner }: { lines: Tool[]; owner: bigint }) {
  const { open, toggle } = useContext(OpenCalls);
  const { id: runId, live } = useContext(RunContext);
  const row = useRef<HTMLButtonElement>(null);
  // A stored result reaches an open call before the conversation is read again.
  const [seen, setSeen] = useState(ToolCallState.PENDING);
  const { id, state } = lines[0];
  const key = callKey(owner, id);
  const opened = open.has(key);
  const closeOnEscape = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || !opened) return;
    e.stopPropagation();
    // Focus scrolls to the row. The log takes that for the reader's place a frame later, and only then may it shrink.
    row.current?.focus();
    requestAnimationFrame(() => toggle(key));
  };
  return (
    <div className={css.call} data-call={key} data-opened={opened || undefined} tabIndex={-1} onKeyDown={closeOnEscape}>
      <div className={css.row}>
        <UnstyledButton ref={row} className={css.toggle} aria-expanded={opened} onClick={() => toggle(key)}>
          <IconChevronRight size={14} stroke={1.5} className={css.chevron} aria-hidden />
          <span className={css.lines}>
            {lines.map((tool, i) => (
              <ToolLine key={i} tool={tool} />
            ))}
          </span>
          <CallMark state={state === ToolCallState.PENDING ? seen : state} owner={owner} />
        </UnstyledButton>
        <a
          className={css.link}
          href={hrefOf({ page: "session", id: runId, pane: { kind: "call", owner: String(owner), id } })}
          title="Link to this call"
          aria-label="Link to this call"
        >
          <IconLink size={13} stroke={1.5} aria-hidden />
        </a>
      </div>
      {opened ? <CallView owner={owner} id={id} live={live} onState={setSeen} /> : null}
    </div>
  );
}
