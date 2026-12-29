import { Group, Paper, Text } from "@mantine/core";
import { useEffect } from "react";
import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";
import type { CommandList } from "../lib/commands";
import css from "./composer.module.css";

export const SUGGESTIONS_ID = "run-suggestions";
export const suggestionId = (index: number) => `${SUGGESTIONS_ID}-${index}`;

function Heading({ text }: { text: string }) {
  return (
    <Text size="xs" fw={500} c="var(--ui-text-tertiary)" px={10} py={4}>
      {text}
    </Text>
  );
}

type Props = {
  groups: CommandList;
  active: number;
  onHighlight: (index: number) => void;
  onAccept: (command: SlashCommand) => void;
};

/** The commands and skills that fit what is typed. Focus stays in the message box, which also handles the keys. */
export function Suggestions({ groups, active, onHighlight, onAccept }: Props) {
  useEffect(() => {
    document.getElementById(suggestionId(active))?.scrollIntoView({ block: "nearest" });
  }, [active]);
  const option = (command: SlashCommand, index: number) => (
    <Group
      key={command.text}
      id={suggestionId(index)}
      role="option"
      aria-selected={index === active}
      className={css.suggestion}
      gap="sm"
      wrap="nowrap"
      onMouseDown={(e) => e.preventDefault()}
      // Not onMouseEnter: scrolling with the arrows moves rows under a resting pointer.
      onMouseMove={() => index !== active && onHighlight(index)}
      onClick={() => onAccept(command)}
    >
      <Text
        size="sm"
        ff="monospace"
        truncate
        miw={0}
        flex="0 1 auto"
        maw="70%"
        title={[command.text, command.argumentHint].filter(Boolean).join(" ")}
      >
        {command.text}{" "}
        <Text span inherit c="dimmed">
          {command.argumentHint}
        </Text>
      </Text>
      <Text size="sm" c="dimmed" truncate miw={0} flex={1} title={command.description}>
        {command.description}
      </Text>
    </Group>
  );
  return (
    <Paper p={4} className={css.suggestions} id={SUGGESTIONS_ID} role="listbox" aria-label="Commands">
      {groups.commands.length > 0 ? <Heading text="Commands" /> : null}
      {groups.commands.map((command, i) => option(command, i))}
      {groups.skills.length > 0 ? <Heading text="Skills" /> : null}
      {groups.skills.map((command, i) => option(command, groups.commands.length + i))}
    </Paper>
  );
}
