import { Page } from "../ui/Page";
import { ReadError } from "../ui/States";
import { PlusButton } from "../ui/PlusButton";
import { useNewRun } from "../pipeline/run/NewRun";
import { RunsCard, useRunsCard } from "./RunsCard";

export function RunsPage() {
  const form = useNewRun();
  const read = useRunsCard();
  const button = <PlusButton label="New run" onClick={() => form.open()} />;
  const empty = read.view.filter === "all" && !read.view.text && read.runs?.length === 0;
  return (
    <Page
      title="Runs"
      description="Every launch of a pipeline, by hand, by the project's chat, by an app or by its schedule."
      failed={read.error ? { what: "the runs", reason: read.error, onRetry: read.retry } : null}
      actions={empty ? null : button}
    >
      <RunsCard {...read} newRun={button} />
      {form.form}
    </Page>
  );
}

export function ProjectRuns({ workDir, onStart }: { workDir: string; onStart: () => void }) {
  const read = useRunsCard(workDir);
  return (
    <>
      {read.error ? <ReadError onRetry={read.retry}>Cannot read the runs: {read.error}</ReadError> : null}
      <RunsCard {...read} newRun={<PlusButton label="New run" onClick={onStart} />} />
    </>
  );
}
