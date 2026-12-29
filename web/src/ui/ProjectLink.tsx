import { Anchor, Group } from "@mantine/core";
import { IconFolder } from "@tabler/icons-react";
import { hrefOf } from "../lib/route";
import css from "./ui.module.css";

/** A project's name, leading to its page. `opensRow` stretches its link over the table row. */
export function ProjectLink({ workDir, name, opensRow }: { workDir: string; name: string; opensRow?: boolean }) {
  return (
    <Group gap="sm" wrap="nowrap" miw={0}>
      <IconFolder size={15} stroke={1.5} color="var(--ui-text-tertiary)" className={css.icon} aria-hidden />
      <Anchor
        href={hrefOf({ page: "project", workDir, tab: "runs" })}
        title={`${name} · ${workDir}`}
        className={opensRow ? css.opensRow : undefined}
        c="var(--ui-text)"
        fw={500}
        size="sm"
        truncate
      >
        {name}
      </Anchor>
    </Group>
  );
}
