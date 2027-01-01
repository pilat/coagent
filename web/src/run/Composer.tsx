import { Box, Button, Group, Textarea } from "@mantine/core";
import { IconArrowUp } from "@tabler/icons-react";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react";
import { FileField } from "../FileField";
import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";
import { suggest, useCommands } from "../lib/commands";
import { restarting } from "../lib/configuration";
import { sendLocal } from "../lib/send";
import { emit, localMsgs, saveLocalMsgs } from "../lib/store";
import { ErrorNote } from "../ui/States";
import { keyAction } from "./composerKeys";
import css from "./composer.module.css";
import { SUGGESTIONS_ID, Suggestions, suggestionId } from "./Suggestions";

type Draft = {
  text: string;
  files: File[];
};

type Props = {
  runId: string;
  newest: bigint;
  live: boolean;
  ended: boolean;
  working?: boolean;
  /** A refused change of the settings. */
  refusal?: string;
  /** What the next answer is made with: the model and its effort. */
  settings?: ReactNode;
  /** A ready question that takes the place of the text; each choice is a new object. */
  question?: { text: string };
  /** Nothing was asked yet: the box is left asleep until a command is typed. */
  untouched?: boolean;
};

const drafts = new Map<string, Draft>();
let focusedRun = "";

/** Moves failed sends and a free draft; only a send started in this page can still block the handover. */
export function carryUnsent(from: string, to: string): boolean {
  const messages = localMsgs(from);
  // Only sends started in this page still have a response handler.
  if (messages.some((message) => message.status === "sending" && message.at >= performance.timeOrigin)) return false;
  const failed = messages.filter((message) => message.status !== "sent");
  for (const message of failed) {
    if (message.status !== "sending") continue;
    message.status = "failed";
    message.error = "The page was closed before the daemon confirmed this message.";
  }
  // Upload bytes belong to message keys in send.ts; keeping those keys keeps Retry's bytes available.
  saveLocalMsgs(to, [...localMsgs(to), ...failed]);
  saveLocalMsgs(from, []);
  const draft = drafts.get(from);
  const target = drafts.get(to);
  if (draft && !target?.text && !target?.files.length) {
    drafts.set(to, draft);
    drafts.delete(from);
  }
  if (focusedRun === from) focusedRun = to;
  emit();
  return true;
}

export function Composer(props: Props) {
  const { runId, newest, live, ended, working, refusal, settings, question, untouched } = props;
  const [draft, setDraft] = useState<Draft>(() => drafts.get(runId) ?? { text: "", files: [] });
  const { text, files } = draft;
  const [highlighted, setHighlighted] = useState(0);
  // The text the list was closed for; any other text opens it again.
  const [closedFor, setClosedFor] = useState<string | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const disabled = ended;
  // Listing commands starts the project's box, so only a live run asks for them.
  const listed = live && !ended && (!untouched || text.startsWith("/"));
  const commands = useCommands(listed ? BigInt(runId) : 0n);

  useEffect(() => () => {
    if (focusedRun === runId) focusedRun = "";
  }, [runId]);

  useEffect(() => {
    const el = field.current;
    if (focusedRun !== runId || disabled || !el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, [runId, ended]);

  const groups = disabled || closedFor === text ? null : suggest(commands, text);
  const options = groups ? [...groups.commands, ...groups.skills] : [];
  const active = Math.min(highlighted, options.length - 1);
  const ready = !disabled && !restarting() && (!!text.trim() || files.length > 0);

  const remember = (next: Draft) => {
    drafts.set(runId, next);
    setDraft(next);
  };
  const change = (next: string, added = files) => {
    remember({ text: next, files: added });
    setHighlighted(0);
    setClosedFor(null);
  };
  useEffect(() => {
    if (!question) return;
    change(question.text);
    field.current?.focus();
  }, [question]);
  const accept = (command: SlashCommand) => {
    const next = command.text + (command.takesArguments ? " " : "");
    const after = suggest(commands, next);
    change(next);
    // "/skill " goes on to the list of skills; after any other command there is nothing left to choose.
    if (!after || after.commands.length + after.skills.length <= 1) setClosedFor(next);
    field.current?.focus();
  };
  const send = () => {
    if (!ready) return;
    change("", []);
    void sendLocal(runId, BigInt(runId), text.trim(), newest, files);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    const action = keyAction(e.nativeEvent, text, options, active);
    if (!action) return;
    e.preventDefault();
    switch (action.kind) {
      case "send":
        return send();
      case "accept":
        return accept(action.command);
      case "highlight":
        return setHighlighted(action.index);
      case "close":
        return setClosedFor(text);
    }
  };
  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    send();
  };

  // An ended run takes no message; only a draft that was not sent in time stays, to be copied.
  if (ended && !text && !files.length) return null;
  return (
    <Box component="form" className={css.composer} onSubmit={onSubmit}>
      {groups ? <Suggestions groups={groups} active={active} onHighlight={setHighlighted} onAccept={accept} /> : null}
      {refusal ? <ErrorNote mb="sm" data-no-anchor>{refusal}</ErrorNote> : null}
      <FileField files={files} onChange={(added) => remember({ text, files: added })} disabled={disabled}>
        {(pick) => (
          <div className={css.box} data-disabled={disabled || undefined}>
            <Textarea
              ref={field}
              variant="unstyled"
              autosize
              minRows={2}
              maxRows={10}
              classNames={{ input: css.field }}
              value={text}
              disabled={disabled}
              placeholder={working ? "Message… The agent reads it at its next step." : "Message…"}
              data-run-composer={runId}
              onFocus={() => {
                focusedRun = runId;
              }}
              onBlur={(e) => {
                // Disabling the box can blur it before its /clear response finishes.
                if (!e.currentTarget.disabled) focusedRun = "";
              }}
              aria-label="Message"
              role="combobox"
              aria-autocomplete="list"
              aria-expanded={!!groups}
              aria-controls={groups ? SUGGESTIONS_ID : undefined}
              aria-activedescendant={groups ? suggestionId(active) : undefined}
              onChange={(e) => change(e.currentTarget.value)}
              onKeyDown={onKeyDown}
            />
            <Group gap="sm" justify="space-between" wrap="nowrap">
              <Group gap={4} wrap="nowrap" flex="none">
                {pick}
                {settings}
              </Group>
              <Group gap="md" wrap="nowrap" justify="flex-end" flex={1} miw={0}>
                {disabled ? null : (
                  <div className={css.hint}>
                    <span>Enter to send</span>
                    <span>&nbsp;· Shift+Enter for a new line</span>
                    <span>&nbsp;· / for commands</span>
                  </div>
                )}
                <Button type="submit" flex="none" disabled={!ready} rightSection={<IconArrowUp size={14} stroke={2} />}>
                  Send
                </Button>
              </Group>
            </Group>
          </div>
        )}
      </FileField>
    </Box>
  );
}
