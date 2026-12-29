import { Anchor, Group } from "@mantine/core";
import { IconFolder } from "@tabler/icons-react";
import { hrefOf } from "../lib/route";

/** A project's name, leading to its page. */
export function ProjectLink({ workDir, name }: { workDir: string; name: string }) {
  return (
    <Group gap="sm" wrap="nowrap">
      <IconFolder size={15} stroke={1.5} color="var(--ui-text-tertiary)" aria-hidden />
      <Anchor href={hrefOf({ page: "project", workDir })} title={workDir} c="var(--ui-text)" fw={500} size="sm">
        {name}
      </Anchor>
    </Group>
  );
}
