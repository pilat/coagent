import { Anchor } from "@mantine/core";
import type { Run } from "../gen/coagent/v1/coagent_pb";
import { runTitle } from "../lib/pipelineRuns";
import { hrefOf } from "../lib/route";
import { sessionName, type SessionRow } from "../lib/sessionRows";

/** A run by its title; a dialog that shows it closes when it is followed. */
export function RunLink({ run, withProject, onFollow }: {
  run: Run | SessionRow;
  withProject?: boolean;
  onFollow: () => void;
}) {
  const pipelineRun = "pipelineName" in run;
  return (
    <>
      <Anchor href={hrefOf({ page: pipelineRun ? "run" : "session", id: String(run.id), pane: null })} size="sm" onClick={onFollow}>
        {pipelineRun ? runTitle(run) : sessionName(run.id, run.title)}
      </Anchor>
      {withProject ? ` in ${pipelineRun ? run.projectName : run.project}` : null}
    </>
  );
}
