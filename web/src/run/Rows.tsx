import { Anchor, Button, Code, Divider, Group, Text } from "@mantine/core";
import { IconPaperclip } from "@tabler/icons-react";
import { memo, useContext, type ReactNode } from "react";
import {
  InputSender,
  InputState,
  OutputKind,
  type OutputRow,
  type SessionInput,
} from "../gen/coagent/v1/coagent_pb";
import { byteSize } from "../lib/format";
import { hrefOf } from "../lib/route";
import { dropLocal, retryLocal } from "../lib/send";
import { LIFE_LINE, STATUS_HEAD } from "../lib/preview";
import { rootLabel } from "../lib/sessionRows";
import { useStore, type LocalMsg } from "../lib/store";
import { ErrorNote } from "../ui/States";
import { Copy } from "../ui/Values";
import { Disclosure } from "./Disclosure";
import { FileRow } from "./FileRow";
import { Prose } from "./Prose";
import css from "./run.module.css";
import { RunContext } from "./RunContext";
import { Time } from "./Time";

const fileName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

export function DayRow({ label }: { label: string }) {
  return <Divider label={label} className={css.day} data-no-anchor />;
}

/** Where the output this reader has not seen begins; the log finds it by its attribute. */
export function NewRow() {
  return <Divider label="New" classNames={{ root: css.new, label: css.newLabel }} data-new data-no-anchor />;
}

/** A link to another run under its present name, which may load or change after the row was drawn. */
function RunLink({ id, fallback, title }: { id: bigint; fallback?: string; title?: string }) {
  useStore();
  return (
    <Anchor inherit title={title} className={css.plain} href={hrefOf({ page: "session", id: String(id), pane: null })}>
      {rootLabel(id, fallback)}
    </Anchor>
  );
}

type SaidProps = {
  /** The operator's own words stand on the right. */
  mine?: boolean;
  from: ReactNode;
  at: string;
  word?: string;
  children: ReactNode;
};

/** Something said to an agent: who and when above, the words in a bubble. */
export function Said({ mine, from, at, word, children }: SaidProps) {
  return (
    <div className={css.said} data-mine={mine || undefined}>
      <Group gap={6} className={css.from}>
        <Text span inherit fw={500} c="dimmed" className={css.plain}>
          {from}
        </Text>
        <Time at={at} />
        {word ? <span>{word}</span> : null}
      </Group>
      <div className={css.bubble}>{children}</div>
    </div>
  );
}

type MessageProps = Omit<SaidProps, "children"> & {
  text: string;
  files: { name: string; size: bigint }[];
  faded?: boolean;
  children?: ReactNode;
};

const isCommand = (text: string) => /^\/[A-Za-z][\w-]*(\s|$)/.test(text) && !text.includes("\n");

/** A message's text is shown as typed, never as Markdown. */
function Message({ text, files, faded, children, ...said }: MessageProps) {
  return (
    <Said {...said}>
      <div className={faded ? css.faded : undefined}>
        {isCommand(text) ? <Code className={css.plain}>{text}</Code> : <div className={css.plain}>{text}</div>}
        {files.map((file, i) => (
          <Group key={i} gap={6} mt="xs" wrap="nowrap" className={css.attached}>
            <IconPaperclip size={13} stroke={1.5} aria-hidden />
            <span className={css.plain}>
              {file.name} · {byteSize(file.size)}
            </span>
          </Group>
        ))}
      </div>
      {children}
    </Said>
  );
}

function NotSent({ m }: { m: LocalMsg }) {
  const { id, live } = useContext(RunContext);
  return (
    <ErrorNote mt="sm">
      {m.error}
      <Group gap="sm" mt="sm">
        {live ? (
          <Button size="compact-sm" variant="light" onClick={() => void retryLocal(id, BigInt(id), m.ikey)}>
            Retry
          </Button>
        ) : null}
        <Button size="compact-sm" variant="subtle" color="gray" onClick={() => dropLocal(id, m.ikey)}>
          Discard
        </Button>
      </Group>
    </ErrorNote>
  );
}

const SEND_WORD: Record<LocalMsg["status"], string> = { sending: "sending…", failed: "not sent", sent: "" };

/** This browser's own send until the daemon shows it as an input. */
export const YouRow = memo(
  function YouRow({ m, at }: { m: LocalMsg; at: string }) {
    const files = (m.files ?? []).map((f) => ({ name: f.path ? fileName(f.path) : f.name, size: BigInt(f.size) }));
    return (
      <Message mine from="You" at={at} word={SEND_WORD[m.status]} text={m.text} files={files}>
        {m.status === "failed" ? <NotSent m={m} /> : null}
      </Message>
    );
  },
  // Sends are parsed anew from local storage, so the same send is never the same object.
  (a, b) => a.at === b.at && JSON.stringify(a.m) === JSON.stringify(b.m),
);

function senderOf(x: SessionInput, self: string): ReactNode {
  switch (x.sender) {
    case InputSender.APP:
      return x.senderName || `app ${x.senderId}`;
    case InputSender.SCHEDULE:
      return "Schedule";
    case InputSender.SESSION:
      if (x.senderSessionId === 0n) return "from a run";
      return (
        <>
          from <RunLink id={x.senderSessionId} fallback={x.senderName.split(" · ").pop()} />
        </>
      );
    default:
      // One operator: every human is "You". Another client is named after it, when the daemon recorded one.
      return x.senderId && x.senderId !== self ? `You · ${x.senderId}` : "You";
  }
}

const INPUT_WORD: Partial<Record<InputState, string>> = {
  [InputState.PENDING]: "queued for the next step",
  [InputState.REJECTED]: "rejected",
  [InputState.CANCELLED]: "cancelled",
};

/** An input the run received, from whoever sent it; `self` is this browser's client id. */
export const InRow = memo(
  function InRow({ x, at, self }: { x: SessionInput; at: string; self: string }) {
    const human = x.sender === InputSender.HUMAN || x.sender === InputSender.UNSPECIFIED;
    return (
      <Message
        mine={human}
        from={senderOf(x, self)}
        at={at}
        word={INPUT_WORD[x.state]}
        text={x.text}
        files={x.files.map((f) => ({ name: fileName(f.path), size: f.sizeBytes }))}
        faded={x.state === InputState.REJECTED || x.state === InputState.CANCELLED}
      />
    );
  },
  // Every read of the inputs brings new objects for the same ones.
  (a, b) => a.at === b.at && a.self === b.self && a.x.id === b.x.id && a.x.state === b.x.state && a.x.text === b.x.text,
);

function Note({ at, loud, children }: { at: string; loud?: boolean; children: ReactNode }) {
  return (
    <Group gap="sm">
      <Text size={loud ? "sm" : "xs"} c={loud ? undefined : "dimmed"} className={css.plain}>
        {children}
      </Text>
      <Time at={at} />
    </Group>
  );
}

/** What the agent answered, with its Markdown to copy. */
export function Answer({ at, text }: { at: string; text: string }) {
  return (
    <div>
      <Group gap={4}>
        <Time at={at} />
        <Copy value={text} label="Copy the answer" />
      </Group>
      <div className={css.answer}>
        <Prose text={text} />
      </div>
    </div>
  );
}

/** How the daemon marks why a run stopped, and what else it warns about. */
const FAILURE = /^(❌|⚠️ Session error)/;
const WARNING = /^(❌|⚠️)\s*/;
const BELL = /^🔔\s*/;

function Notice({ at, text }: { at: string; text: string }) {
  if (!WARNING.test(text)) return <Note at={at}>{text}</Note>;
  const words = text.replace(WARNING, "");
  if (!FAILURE.test(text)) return <Note at={at} loud>{words}</Note>;
  return (
    <div>
      <Time at={at} />
      <ErrorNote mt={4} className={css.plain}>{words}</ErrorNote>
    </div>
  );
}

/** What ended while the agent went on: another session, and in a project's chat a run that the chat started. */
function SignalRow({ row, at }: { row: OutputRow; at: string }) {
  const href = hrefOf({ page: "run", id: String(row.signalRunId), pane: null });
  return (
    <Note at={at}>
      ↩{" "}
      {row.signalRunId ? (
        <Anchor inherit href={href}>
          {row.content.replace(BELL, "")}
        </Anchor>
      ) : (
        <RunLink id={row.signalSessionId} title={row.content} />
      )}
    </Note>
  );
}

export const OutRow = memo(function OutRow({ row, at }: { row: OutputRow; at: string }) {
  if (row.file) return <FileRow row={row} at={at} name={fileName(row.file.path)} />;
  if (row.signalSessionId || row.signalRunId) return <SignalRow row={row} at={at} />;
  const lifecycle = LIFE_LINE[row.type];
  if (lifecycle) return <Note at={at}>{row.content ? `${lifecycle}: ${row.content}` : lifecycle}</Note>;
  if (row.kind === OutputKind.NOTICE) {
    if (!STATUS_HEAD.test(row.content.trimStart())) return <Notice at={at} text={row.content} />;
    return (
      <Disclosure label={at ? `Status report ${at}` : "Status report"}>
        <Text size="sm" className={css.plain}>
          {row.content}
        </Text>
      </Disclosure>
    );
  }
  return <Answer at={at} text={row.content} />;
});
