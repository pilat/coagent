import { memo, useState } from "react";
import { InputSender, InputState, OutputKind, OutputType, type OutputRow, type SessionInput } from "../gen/coagent/v1/coagent_pb";
import { dropLocal, retryLocal, selfId } from "../lib/send";
import { S, STATUS_HEAD, hhmm, localMsgs, openThread, rootLabel, tsDate, useSlice, type LocalMsg, type RootState } from "../lib/store";
import { Md } from "../Md";
import { Rail, railStyle } from "./Rail";
import { outputSize } from "./Processes";
import { FileRow } from "./FileRow";

const pathName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

export const DayRow = memo(function DayRow({ label }: { label: string }) {
  return (
    <div className="row k-day" style={railStyle}>
      <Rail />
      <div className="bd">
        <span className="lbl">{label}</span>
      </div>
    </div>
  );
});

/** The operator's own send; its status and files are read from the store so only this row redraws when they change. */
export const YouRow = memo(function YouRow({ m, at, rootKey, sid }: { m: LocalMsg; at: string; rootKey: string; sid: bigint }) {
  const st = useSlice(() => {
    const x = localMsgs(rootKey).find((y) => y.ikey === m.ikey) ?? m;
    return JSON.stringify({ status: x.status, error: x.error, files: x.files });
  });
  const { status, error, files } = JSON.parse(st) as Pick<LocalMsg, "status" | "error" | "files">;
  return (
    <div className="row k-you local" data-from="you" style={railStyle}>
      <Rail mark="you" />
      <div className="bd">
        <div className="meta">
          <b>You</b>
          {at ? <time>{at}</time> : null}
          {status === "sending" || status === "failed" ? (
            <span className="loc">{status === "sending" ? "sending…" : "not sent"}</span>
          ) : null}
        </div>
        <div className="you-x">{m.text}</div>
        {files?.map((f, i) => (
          <div className="input-file" key={i}>{f.path ? pathName(f.path) : f.name} · {outputSize(BigInt(f.size))}</div>
        ))}
        {status === "failed" ? (
          <div className="you-f">
            <span>{error}</span>
            <button className="lnk" onClick={() => retryLocal(rootKey, sid, m.ikey)}>
              Retry
            </button>
            <button className="lnk" onClick={() => dropLocal(rootKey, m.ikey)}>
              Discard
            </button>
          </div>
        ) : null}
      </div>
    </div>
  );
}, (a, b) => a.m.ikey === b.m.ikey && a.at === b.at && a.rootKey === b.rootKey && a.sid === b.sid);

/** Who sent an input: a human (this browser or another surface) gets `.k-you`; a machine gets `.k-in`. */
type Sender = { kind: "you" | "human"; device: string } | { kind: "app" | "coordinator" | "schedule"; label: string };

/** `coord` is the sending coordinator's name, read from the tree so the row follows a rename or a late list. */
function senderOf(x: SessionInput, self: string, coord: string): Sender {
  switch (x.sender) {
    case InputSender.HUMAN: {
      // One operator: every human input is "You". The surface is named only when the daemon
      // recorded one and it is not this client (inputs before the delivery key have none).
      const id = x.senderId;
      if (!id || (self && id === self)) return { kind: "you", device: "" };
      return { kind: "human", device: id };
    }
    case InputSender.APP:
      return { kind: "app", label: x.senderName || `app ${x.senderId}` };
    case InputSender.SESSION:
      return { kind: "coordinator", label: coord };
    case InputSender.SCHEDULE:
      return { kind: "schedule", label: "Schedule" };
    default:
      return { kind: "human", device: "" };
  }
}

const coordName = (x: SessionInput) =>
  x.sender === InputSender.SESSION ? rootLabel(x.senderSessionId, x.senderName.split(" · ").pop()) : "";

const IN_STATE: Partial<Record<InputState, string>> = {
  [InputState.PENDING]: "queued",
  [InputState.REJECTED]: "rejected",
  [InputState.CANCELLED]: "cancelled",
};
const IN_STATE_ATTR: Record<InputState, string> = {
  [InputState.UNSPECIFIED]: "",
  [InputState.PENDING]: "pending",
  [InputState.ACCEPTED]: "accepted",
  [InputState.HANDLED]: "handled",
  [InputState.REJECTED]: "rejected",
  [InputState.CANCELLED]: "cancelled",
};

const isCommand = (t: string) => /^\/[A-Za-z][\w-]*(\s|$)/.test(t) && !t.includes("\n");

/** An input the root received, from whoever sent it; the daemon's record, so it redraws only when it changes. */
export const InRow = memo(
  function InRow({ x, at }: { x: SessionInput; at: string }) {
    const s = senderOf(x, useSlice(selfId), useSlice(() => coordName(x)));
    const word = IN_STATE[x.state];
    const quiet = x.state === InputState.REJECTED || x.state === InputState.CANCELLED;
    const cmd = isCommand(x.text);
    const human = s.kind === "you" || s.kind === "human";
    const cls = `row ${human ? "k-you" : "k-in"}${cmd ? " k-cmd" : ""}${quiet ? " in-quiet" : ""}`;
    return (
      <div
        className={cls}
        data-from={s.kind}
        data-sender-id={x.sender === InputSender.SESSION ? String(x.senderSessionId) : x.senderId || undefined}
        data-state={IN_STATE_ATTR[x.state] || undefined}
        style={railStyle}
      >
        <Rail mark="you" />
        <div className="bd">
          <div className="meta">
            {"device" in s ? (
              <>
                <b>You</b>
                {s.device ? <span className="dev">{s.device}</span> : null}
              </>
            ) : s.kind === "coordinator" ? (
              <span className="from">from {s.label}</span>
            ) : (
              <b>{s.label}</b>
            )}
            {at ? <time>{at}</time> : null}
            {word ? <span className="in-st">{word}</span> : null}
          </div>
          {cmd ? (
            <div className="you-x cmd">
              <code>{x.text}</code>
            </div>
          ) : (
            <div className="you-x">{x.text}</div>
          )}
          {x.files.map((f, i) => (
            <div className="input-file" key={i}>{pathName(f.path)} · {outputSize(f.sizeBytes)}</div>
          ))}
        </div>
      </div>
    );
  },
  (a, b) => a.at === b.at && a.x.id === b.x.id && a.x.state === b.x.state && a.x.text === b.x.text,
);

/** The daemon's /status reply: Telegram-shaped text, kept behind one quiet line until opened. */
export const isStatusReport = (row: OutputRow) =>
  row.type === OutputType.MESSAGE && row.kind === OutputKind.NOTICE && STATUS_HEAD.test(row.content.trimStart());

function StatusRow({ row, at }: { row: OutputRow; at: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className={`row k-life k-status${open ? " open" : ""}`} style={railStyle}>
      <Rail />
      <div className="bd">
        <button className="lbl st-rep" type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          Status report {open ? "▾" : "▸"}
          {at ? <time> {at}</time> : null}
        </button>
        {open ? (
          <div className="ans st-rep-b">{row.content}</div>
        ) : null}
      </div>
    </div>
  );
}

/** A coordinator's outcome signal: the root it drove, one click from that root's thread. */
function SignalRow({ row, at }: { row: OutputRow; at: string }) {
  const key = String(row.signalSessionId);
  const held = useSlice(() => S.roots.has(key));
  const name = useSlice(() => rootLabel(row.signalSessionId));
  return (
    <div className="row k-note k-sig" style={railStyle}>
      <Rail />
      <div className="bd">
        {held ? (
          <button className="lnk" type="button" title={row.content} onClick={() => openThread(key)}>
            ↩ {name}
          </button>
        ) : (
          <span className="nt-x" title={row.content}>
            ↩ {name}
          </span>
        )}
        {at ? <time>{at}</time> : null}
      </div>
    </div>
  );
}

const LIFE: Record<number, string> = {
  [OutputType.SESSION_OPENED]: "Session opened",
  [OutputType.SESSION_REPLACED]: "Replaced by a new session",
  [OutputType.SESSION_CLOSED]: "Session closed",
};

/** A lifecycle mark or a message the model meant for the operator. */
export const OutRow = memo(function OutRow({ row, at }: { row: OutputRow; at: string }) {
  if (row.file) return <FileRow row={row} at={at} name={pathName(row.file.path)} />;
  if (row.signalSessionId) return <SignalRow row={row} at={at} />;
  if (isStatusReport(row)) return <StatusRow row={row} at={at} />;
  const life = LIFE[row.type];
  if (life)
    return (
      <div className="row k-life" style={railStyle}>
        <Rail />
        <div className="bd">
          <span className="lbl">
            {life}
            {row.content ? `: ${row.content}` : ""}
            {at ? <time> {at}</time> : null}
          </span>
        </div>
      </div>
    );
  if (row.type === OutputType.MESSAGE && row.kind === OutputKind.NOTICE)
    return (
      <div className="row k-note" style={railStyle}>
        <Rail />
        <div className="bd">
          <span className="lbl">Daemon</span>
          <span className="nt-x">{row.content}</span>
          {at ? <time>{at}</time> : null}
        </div>
      </div>
    );
  const fin = row.kind === OutputKind.ANSWER || row.kind === OutputKind.UNSPECIFIED;
  return (
    <div className={`row k-ans${fin ? " fin" : ""}`} style={railStyle}>
      <Rail mark="ans" />
      <div className="bd">
        {at ? <time className="ans-t">{at}</time> : null}
        <div className="ans">
          <Md text={row.content} />
        </div>
      </div>
    </div>
  );
});

/** Where the replies this reader has not seen begin. */
export function NewRow() {
  return (
    <div className="row k-new" style={railStyle}>
      <Rail />
      <div className="bd">
        <span className="lbl">New</span>
      </div>
    </div>
  );
}

export function EndRow({ st, ended, last, rootKey }: { st: RootState; ended: boolean; last?: OutputRow; rootKey: string }) {
  if (st.k === "working" && !ended)
    return (
      <div className="row k-live k-main" style={railStyle}>
        <Rail term />
        <div className="bd">
          <div className="lv main">
            <span className="lv-n">Working</span>
            <span className="lv-w">
              <span className="lv-t">the turn is not over yet</span>
            </span>
            <span className="lv-e">live</span>
          </div>
        </div>
      </div>
    );
  const r = S.roots.get(rootKey);
  // An idle root whose last ask came from a coordinator answered that coordinator, not the operator.
  const to = !ended && st.word === "Idle" && r?.ask === InputSender.SESSION ? rootLabel(r.askFrom) : "";
  const at = last?.createdAt ? hhmm(tsDate(last.createdAt)!) : "";
  return (
    <div className="row k-end" style={railStyle}>
      <Rail term mark="end" />
      <div className="bd">
        <div className="endr">
          <i className="lamp" />
          <b>{ended ? "Ended" : to ? "Answered " + to : st.word}</b>
          <span>{ended ? "the session was killed" : to || !at ? at : "since " + at}</span>
        </div>
      </div>
    </div>
  );
}
