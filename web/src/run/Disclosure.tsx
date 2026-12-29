import { UnstyledButton } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconChevronRight } from "@tabler/icons-react";
import type { ReactNode } from "react";
import css from "./run.module.css";

export function Disclosure({ label, closed, children }: { label: ReactNode; closed?: ReactNode; children: ReactNode }) {
  const [opened, { toggle }] = useDisclosure();
  return (
    <div>
      <UnstyledButton className={css.disclosure} aria-expanded={opened} onClick={toggle}>
        <IconChevronRight size={14} stroke={1.5} aria-hidden />
        <span className={css.plain}>{label}</span>
      </UnstyledButton>
      {opened ? <div className={css.disclosed}>{children}</div> : closed}
    </div>
  );
}
