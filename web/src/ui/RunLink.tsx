import { Anchor } from "@mantine/core";
import { hrefOf } from "../lib/route";
import { sessionName, type SessionRow } from "../lib/sessionRows";

/** A run by its title; a dialog that shows it closes when it is followed. */
export function RunLink({ run, withProject, onFollow }: { run: SessionRow; withProject?: boolean; onFollow: () => void }) {
  return (
    <>
      <Anchor href={hrefOf({ page: "run", id: run.id, pane: null })} size="sm" onClick={onFollow}>
        {sessionName(run.id, run.title)}
      </Anchor>
      {withProject ? ` in ${run.project}` : null}
    </>
  );
}
