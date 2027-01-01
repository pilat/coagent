import { Anchor, Group } from "@mantine/core";
import { projectList } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { S, type Root } from "../lib/store";
import css from "../run/run.module.css";
import { NewSessionButton } from "./NewSession";

/** Stands in the place of the message box of a run that takes no more messages, and offers the next step. */
export function SessionEnd({ root, next }: { root: Root; next: bigint }) {
  const unlisted = S.loaded && !projectList().some((project) => project.workDir === root.projectDir);
  if (next) {
    return (
      <div className={css.viewFoot}>
        This session was cleared. It continues in{" "}
        <Anchor inherit href={hrefOf({ page: "session", id: String(next), pane: null })}>session #{String(next)}</Anchor>.
      </div>
    );
  }
  return (
    <Group justify="space-between" className={css.viewFoot}>
      This session has ended.
      {root.projectDir ? (
        <NewSessionButton
          label={`New session in ${root.project}`}
          name={root.project}
          place={{ kind: unlisted ? "folder" : "project", value: root.projectDir }}
        />
      ) : null}
    </Group>
  );
}
