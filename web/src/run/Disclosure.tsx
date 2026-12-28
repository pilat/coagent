import { UnstyledButton } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { ReactNode } from "react";
import css from "./run.module.css";

/** One quiet line that opens what is behind it; closed stands below the line until then. */
export function Disclosure({ label, closed, children }: { label: ReactNode; closed?: ReactNode; children: ReactNode }) {
  const [opened, { toggle }] = useDisclosure();
  return (
    <div>
      <UnstyledButton fz="sm" c="dimmed" className={css.plain} aria-expanded={opened} onClick={toggle}>
        {label} <span aria-hidden="true">{opened ? "▾" : "▸"}</span>
      </UnstyledButton>
      {opened ? children : closed}
    </div>
  );
}
