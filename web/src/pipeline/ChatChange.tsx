import { Anchor, Button, Group } from "@mantine/core";
import { IconArrowBackUp } from "@tabler/icons-react";
import { chatChange } from "../lib/pipelines";
import { hrefOf } from "../lib/route";
import type { PipelineDraft } from "./usePipelineDraft";

type Props = { work: PipelineDraft; change: NonNullable<ReturnType<typeof chatChange>> };

/** Says that the project's chat saved this pipeline last, and takes that back. */
export function ChatChange({ work, change }: Props) {
  const { stored, dirty, busy } = work;
  const chat = hrefOf({ page: "project", workDir: stored.workDir, tab: "chat" });
  return (
    <Group gap={10}>
      <span>
        {change.did} by{" "}
        <Anchor inherit href={chat}>
          the project's chat
        </Anchor>
        {change.when ? `, ${change.when}` : ""}
      </span>
      {stored.previous ? (
        <Button
          variant="default"
          size="compact-xs"
          leftSection={<IconArrowBackUp size={13} stroke={1.6} />}
          disabled={dirty || busy}
          title={dirty ? "Save or discard your own changes first" : "Restore the version you last saved"}
          onClick={() => void work.restore()}
        >
          Undo this change
        </Button>
      ) : null}
    </Group>
  );
}
