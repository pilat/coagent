import { SegmentedControl, Text, Title } from "@mantine/core";
import { useState } from "react";
import { useBoxes } from "../lib/boxes";
import { projectList } from "../lib/projects";
import { listRuns, useDetails, type RunFilter } from "../lib/runs";
import { S } from "../lib/store";
import { BlockList } from "./BlockList";
import { BoxFacts } from "./BoxFacts";
import { NewRunButton } from "./NewRun";
import { PageFrame } from "./PageFrame";
import { RunsTable } from "./RunsTable";

const FILTERS: { value: RunFilter; label: string }[] = [
  { value: "live", label: "Live" },
  { value: "ended", label: "Ended" },
];

export function ProjectPage({ workDir }: { workDir: string }) {
  const [filter, setFilter] = useState<RunFilter>("live");
  const { details, ended, error } = useDetails();
  const { boxes, error: boxError } = useBoxes();
  const ready = filter !== "ended" || details !== null;
  const runs = filter === "ended"
    ? ended.filter((run) => run.workDir === workDir)
    : listRuns(details ?? [], filter, workDir);
  // A project whose folder is gone is not listed, but its runs still name it.
  const name = projectList().find((p) => p.workDir === workDir)?.name ?? workDir.split("/").pop() ?? workDir;
  const project = S.projects.find((p) => p.workDir === workDir);
  return (
    <PageFrame
      title={name}
      error={S.error ?? error}
      loading={filter === "ended" ? !ready && !error : !S.loaded && !S.error}
      empty={!ready || runs.length ? null : "No runs here."}
      actions={
        <>
          <SegmentedControl data={FILTERS} value={filter} onChange={(v) => setFilter(v as RunFilter)} />
          <NewRunButton label="New run" place={{ kind: "project", value: workDir }} />
        </>
      }
    >
      <Text ff="monospace" c="dimmed">
        {workDir}
      </Text>
      {project?.pipeline ? (
        <>
          <Title order={2} size="h4">
            Pipeline
          </Title>
          <BlockList pipeline={project.pipeline} />
        </>
      ) : null}
      <Title order={2} size="h4">
        Box
      </Title>
      {boxError ? <Text c="red">{boxError}</Text> : null}
      {boxes ? (
        <BoxFacts box={boxes.boxes.find((box) => box.workDir === workDir)} newBoxImage={boxes.newBoxImage} />
      ) : null}
      <Title order={2} size="h4">
        Runs
      </Title>
      {ready ? <RunsTable key={filter} runs={runs} /> : null}
    </PageFrame>
  );
}
