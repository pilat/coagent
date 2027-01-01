import { ActionIcon, UnstyledButton } from "@mantine/core";
import { IconChevronRight, IconTrash } from "@tabler/icons-react";
import type { ReactNode } from "react";
import css from "./start.module.css";

type Props = {
  label: string;
  summary: ReactNode;
  note?: ReactNode;
  opened: boolean;
  onToggle: () => void;
  onRemove: () => void;
  children: ReactNode;
};

export function FoldItem({ label, summary, note, opened, onToggle, onRemove, children }: Props) {
  return (
    <li className={css.item} data-opened={opened || undefined}>
      <div className={css.itemHead}>
        <UnstyledButton className={css.itemButton} aria-expanded={opened} onClick={onToggle}>
          <IconChevronRight className={css.chevron} size={14} stroke={1.8} aria-hidden />
          <span className={css.itemWords}>{summary}</span>
        </UnstyledButton>
        <ActionIcon size={24} aria-label={`Remove ${label}`} title={`Remove ${label}`} onClick={onRemove}>
          <IconTrash size={14} stroke={1.5} />
        </ActionIcon>
      </div>
      {note ? <div className={css.itemNote}>{note}</div> : null}
      {opened ? <div className={css.itemBody}>{children}</div> : null}
    </li>
  );
}
