import { Anchor, Button, Group } from "@mantine/core";
import { hrefOf } from "../lib/route";
import type { Root } from "../lib/store";
import css from "../run/run.module.css";
import { ChatLink } from "./ChatLink";

/** Stands in the place of the message box of a run that takes no more messages, and offers the next step. */
export function SessionEnd({ root, next, onNewChat }: { root: Root; next: bigint; onNewChat?: () => void }) {
  if (next) {
    return (
      <div className={css.viewFoot} data-no-anchor>
        This session was cleared. It continues in{" "}
        <Anchor inherit href={hrefOf({ page: "session", id: String(next), pane: null })}>session #{String(next)}</Anchor>.
      </div>
    );
  }
  if (onNewChat) {
    return (
      <Group justify="space-between" className={css.viewFoot} data-no-anchor>
        This chat has ended.
        <Button onClick={onNewChat}>Open a new chat</Button>
      </Group>
    );
  }
  return (
    <Group justify="space-between" className={css.viewFoot} data-no-anchor>
      This session has ended.
      {root.projectDir ? <ChatLink workDir={root.projectDir} /> : null}
    </Group>
  );
}
