import { UnstyledButton } from "@mantine/core";
import { IconChevronRight } from "@tabler/icons-react";
import { useState, type ReactNode } from "react";
import css from "./run.module.css";

type Props = {
  label: ReactNode;
  closed?: ReactNode;
  startsOpened?: boolean;
  /** What the address names inside it; a new one opens it, also when the reader had closed it. */
  addressed?: string;
  children: ReactNode;
};

export function Disclosure({ label, closed, startsOpened = false, addressed = "", children }: Props) {
  const [opened, setOpened] = useState(startsOpened);
  const [openedFor, setOpenedFor] = useState(addressed);
  if (openedFor !== addressed) {
    setOpenedFor(addressed);
    if (addressed) setOpened(true);
  }
  return (
    <div>
      <UnstyledButton className={css.disclosure} aria-expanded={opened} onClick={() => setOpened(!opened)}>
        <IconChevronRight size={14} stroke={1.5} aria-hidden />
        <span className={css.plain}>{label}</span>
      </UnstyledButton>
      {opened ? <div className={css.disclosed}>{children}</div> : closed}
    </div>
  );
}
