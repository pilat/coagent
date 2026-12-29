import { Anchor, Group } from "@mantine/core";
import { hrefOf } from "../lib/route";
import type { Root } from "../lib/store";
import css from "../run/run.module.css";
import { NewRunButton } from "./NewRun";

/** Stands in the place of the message box of a run that takes no more messages, and offers the next step. */
export function RunEnd({ root, next }: { root: Root; next: bigint }) {
  if (next) {
    return (
      <div className={css.viewFoot}>
        This run was cleared. It continues in{" "}
        <Anchor inherit href={hrefOf({ page: "run", id: String(next), pane: null })}>run #{String(next)}</Anchor>.
      </div>
    );
  }
  return (
    <Group justify="space-between" className={css.viewFoot}>
      This run has ended.
      {root.projectDir ? (
        <NewRunButton label={`New run in ${root.project}`} place={{ kind: "project", value: root.projectDir }} />
      ) : null}
    </Group>
  );
}
