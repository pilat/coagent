import type { Run } from "../gen/coagent/v1/coagent_pb";
import { runningScripts } from "../lib/workingRuns";
import { RunLink } from "../ui/RunLink";

export function workingRunLinks(runs: Run[], onFollow: () => void, restarting = false) {
  return runs.map((run) => (
    <div key={String(run.id)}>
      <RunLink run={run} withProject={restarting} onFollow={onFollow} />
      {runningScripts(run).map(({ id, block }) => (
        <div key={String(id)}>{restarting ? `The script of ${block} (run #${run.id}) is stopped and its block fails.` : `${block} is running`}</div>
      ))}
    </div>
  ));
}
