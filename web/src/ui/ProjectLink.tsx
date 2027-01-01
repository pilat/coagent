import { Anchor, Group } from "@mantine/core";
import { IconFolder } from "@tabler/icons-react";
import { hrefOf, type ProjectTab } from "../lib/route";
import css from "./ui.module.css";

type Props = {
  tab?: ProjectTab;
  workDir: string;
  name: string;
  /** The link that names its table row. */
  opensRow?: boolean;
  /** Beside the name of something else, it steps back. */
  quiet?: boolean;
};

/** A project's name, leading to its page. */
export function ProjectLink({ workDir, name, opensRow, quiet, tab = "pipelines" }: Props) {
  return (
    <Group gap="sm" wrap="nowrap" miw={0}>
      <IconFolder size={15} stroke={1.5} color="var(--ui-text-tertiary)" className={css.icon} aria-hidden />
      <Anchor
        href={hrefOf({ page: "project", workDir, tab })}
        title={`${name} · ${workDir}`}
        className={opensRow ? css.opensRow : undefined}
        c={quiet ? "var(--ui-text-secondary)" : "var(--ui-text)"}
        fw={quiet ? 400 : 500}
        size="sm"
        truncate
      >
        {name}
      </Anchor>
    </Group>
  );
}
