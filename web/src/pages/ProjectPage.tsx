import { SegmentedControl, Text } from "@mantine/core";
import { useState } from "react";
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
  const { details, error } = useDetails();
  const runs = listRuns(details, filter, workDir);
  // A project whose folder is gone is not listed, but its runs still name it.
  const name = S.projects.find((p) => p.workDir === workDir)?.name ?? workDir.split("/").pop() ?? workDir;
  return (
    <PageFrame
      title={name}
      error={S.error ?? error}
      loading={!S.loaded && !S.error}
      empty={runs.length ? null : "No runs here."}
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
      <RunsTable runs={runs} />
    </PageFrame>
  );
}
