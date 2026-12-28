import { UnstyledButton } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { ReactNode } from "react";
import css from "./run.module.css";

/** `closed` is shown below the label until the disclosure opens. */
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
