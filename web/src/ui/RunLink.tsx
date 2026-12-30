import { Anchor } from "@mantine/core";
import { hrefOf } from "../lib/route";
import { runName, type Run } from "../lib/runs";

/** A run by its title; a dialog that shows it closes when it is followed. */
export function RunLink({ run, withProject, onFollow }: { run: Run; withProject?: boolean; onFollow: () => void }) {
  return (
    <>
      <Anchor href={hrefOf({ page: "run", id: run.id, pane: null })} size="sm" onClick={onFollow}>
        {runName(run.id, run.title)}
      </Anchor>
      {withProject ? ` in ${run.project}` : null}
    </>
  );
}
