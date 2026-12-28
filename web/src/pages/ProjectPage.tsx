import { SegmentedControl, Text } from "@mantine/core";
import { useState } from "react";
import { projectList } from "../lib/projects";
import { listRuns, useDetails, type RunFilter } from "../lib/runs";
import { S } from "../lib/store";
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
  const ready = filter !== "ended" || details !== null;
  const runs = filter === "ended"
    ? ended.filter((run) => run.workDir === workDir)
    : listRuns(details ?? [], filter, workDir);
  // A project whose folder is gone is not listed, but its runs still name it.
  const name = projectList().find((p) => p.workDir === workDir)?.name ?? workDir.split("/").pop() ?? workDir;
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
      {ready ? <RunsTable key={filter} runs={runs} /> : null}
    </PageFrame>
  );
}
