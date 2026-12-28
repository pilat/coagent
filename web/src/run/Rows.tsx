import { Alert, Anchor, Button, Code, Divider, Group, Paper, Text } from "@mantine/core";
import { memo, useContext, type ReactNode } from "react";
import {
  InputSender,
  InputState,
  OutputKind,
  OutputType,
  type OutputRow,
  type SessionInput,
} from "../gen/coagent/v1/coagent_pb";
import { byteSize } from "../lib/format";
import { hrefOf } from "../lib/route";
import { dropLocal, retryLocal } from "../lib/send";
import { STATUS_HEAD } from "../lib/preview";
import { rootLabel, useStore, type LocalMsg } from "../lib/store";
import { Disclosure } from "./Disclosure";
import { FileRow } from "./FileRow";
import { Prose } from "./Prose";
import css from "./run.module.css";
import { RunContext } from "./RunContext";
import { Time } from "./Time";

const fileName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

/** A calendar boundary in the conversation. */
export function DayRow({ label }: { label: string }) {
  return <Divider label={label} className={css.plain} />;
}

/** Where the output this reader has not seen begins; the log finds it by its attribute. */
export function NewRow() {
  return <Divider label="New" color="teal" data-new />;
}

/** A link to another run under its present name, which may load or change after the row was drawn. */
function RunLink({ id, fallback, title }: { id: bigint; fallback?: string; title?: string }) {
  useStore();
  return (
    <Anchor inherit title={title} className={css.plain} href={hrefOf({ page: "run", id: String(id), pane: null })}>
      {rootLabel(id, fallback)}
    </Anchor>
  );
}

type MessageProps = {
  /** The operator's own words stand on the right. */
  mine: boolean;
  from: ReactNode;
  at: string;
  word?: string;
  text: string;
  files: { name: string; size: bigint }[];
  faded?: boolean;
  children?: ReactNode;
};

const isCommand = (text: string) => /^\/[A-Za-z][\w-]*(\s|$)/.test(text) && !text.includes("\n");

/** Something said to the run. Its text is shown as typed, never as Markdown. */
function Message({ mine, from, at, word, text, files, faded, children }: MessageProps) {
  return (
    <Paper
      withBorder
      className={css.plain}
      p="sm"
      w="fit-content"
      maw="85%"
      ml={mine ? "auto" : undefined}
      bg={mine ? "var(--mantine-color-default-hover)" : undefined}
      opacity={faded ? 0.6 : undefined}
    >
      <Group gap="xs">
        <Text size="sm" fw={600} className={css.plain}>
          {from}
        </Text>
        <Time at={at} />
        {word ? (
          <Text size="xs" c="dimmed">
            {word}
          </Text>
        ) : null}
      </Group>
      {isCommand(text) ? <Code className={css.plain}>{text}</Code> : <Text className={css.plain}>{text}</Text>}
      {files.map((file, i) => (
        <Text key={i} size="sm" c="dimmed" className={css.plain}>
          {file.name} · {byteSize(file.size)}
        </Text>
      ))}
      {children}
    </Paper>
  );
}

function NotSent({ m }: { m: LocalMsg }) {
  const { id, live } = useContext(RunContext);
  return (
    <Alert color="red" mt="xs" className={css.plain}>
      {m.error}
      <Group gap="xs" mt="xs">
        {live ? (
          <Button size="compact-sm" variant="light" onClick={() => void retryLocal(id, BigInt(id), m.ikey)}>
            Retry
          </Button>
        ) : null}
        <Button size="compact-sm" variant="subtle" color="gray" onClick={() => dropLocal(id, m.ikey)}>
          Discard
        </Button>
      </Group>
    </Alert>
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
  [InputState.PENDING]: "queued",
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

/** A quiet line of the daemon's between the voices. */
function Note({ at, children }: { at: string; children: ReactNode }) {
  return (
    <Group gap="xs">
      <Text size="sm" c="dimmed" className={css.plain}>
        {children}
      </Text>
      <Time at={at} />
    </Group>
  );
}

const LIFECYCLE: Partial<Record<OutputType, string>> = {
  [OutputType.SESSION_OPENED]: "Session opened",
  [OutputType.SESSION_REPLACED]: "Replaced by a new session",
  [OutputType.SESSION_CLOSED]: "Session closed",
};

/** One output that is not a step: a file, another run's signal, the daemon's own words, or the model's answer. */
export const OutRow = memo(function OutRow({ row, at }: { row: OutputRow; at: string }) {
  if (row.file) return <FileRow row={row} at={at} name={fileName(row.file.path)} />;
  if (row.signalSessionId) {
    return (
      <Note at={at}>
        ↩ <RunLink id={row.signalSessionId} title={row.content} />
      </Note>
    );
  }
  const lifecycle = LIFECYCLE[row.type];
  if (lifecycle) return <Note at={at}>{row.content ? `${lifecycle}: ${row.content}` : lifecycle}</Note>;
  if (row.kind === OutputKind.NOTICE) {
    if (!STATUS_HEAD.test(row.content.trimStart())) return <Note at={at}>Daemon: {row.content}</Note>;
    return (
      <Disclosure label={at ? `Status report ${at}` : "Status report"}>
        <Text size="sm" className={css.plain}>
          {row.content}
        </Text>
      </Disclosure>
    );
  }
  return (
    <div>
      <Time at={at} />
      <Prose text={row.content} />
    </div>
  );
});
