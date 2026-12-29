import { Box, Button, Group, Text, Textarea } from "@mantine/core";
import { IconArrowUp } from "@tabler/icons-react";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { FileField } from "../FileField";
import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";
import { suggest, useCommands } from "../lib/commands";
import { sendLocal } from "../lib/send";
import { emit, localMsgs, saveLocalMsgs } from "../lib/store";
import { keyAction } from "./composerKeys";
import css from "./run.module.css";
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

export function Composer({ runId, newest, live, ended }: Props) {
  const [draft, setDraft] = useState<Draft>(() => drafts.get(runId) ?? { text: "", files: [] });
  const { text, files } = draft;
  const [highlighted, setHighlighted] = useState(0);
  // The text the list was closed for; any other text opens it again.
  const [closedFor, setClosedFor] = useState<string | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const disabled = ended;
  // Listing commands starts the project's box, so only a live run asks for them.
  const commands = useCommands(live && !ended ? BigInt(runId) : 0n);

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
  const ready = !disabled && (!!text.trim() || files.length > 0);

  const remember = (next: Draft) => {
    drafts.set(runId, next);
    setDraft(next);
  };
  const change = (next: string, added = files) => {
    remember({ text: next, files: added });
    setHighlighted(0);
    setClosedFor(null);
  };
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

  return (
    <Box component="form" className={css.composer} onSubmit={onSubmit}>
      {groups ? <Suggestions groups={groups} active={active} onHighlight={setHighlighted} onAccept={accept} /> : null}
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
              placeholder={ended ? "This run has ended" : "Message…"}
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
              // Escape closes the list and not the drawer beside the conversation.
              data-mantine-stop-propagation={groups ? true : undefined}
              onChange={(e) => change(e.currentTarget.value)}
              onKeyDown={onKeyDown}
            />
            <Group gap="sm" justify="space-between">
              {pick}
              <Group gap="md">
                {disabled ? null : (
                  <Text size="xs" c="var(--ui-text-tertiary)">
                    / for commands · Shift+Enter for a new line
                  </Text>
                )}
                <Button type="submit" disabled={!ready} rightSection={<IconArrowUp size={14} stroke={2} />}>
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
