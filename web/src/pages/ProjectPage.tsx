import { SegmentedControl, Text } from "@mantine/core";
import { IconActivity, IconBox, IconRoute } from "@tabler/icons-react";
import { useState } from "react";
import { useBoxes } from "../lib/boxes";
import { projectList } from "../lib/projects";
import { listRuns, useDetails, type RunFilter } from "../lib/runs";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { ErrorNote, Loading } from "../ui/States";
import { MonoValue } from "../ui/Values";
import { BlockList } from "./BlockList";
import { BoxFacts } from "./BoxFacts";
import { NewRunButton } from "./NewRun";
import css from "./pages.module.css";
import { RunsTable } from "./RunsTable";

const FILTERS: { value: RunFilter; label: string }[] = [
  { value: "live", label: "Live" },
  { value: "ended", label: "Ended" },
];

function BoxCard({ workDir }: { workDir: string }) {
  const { boxes, error } = useBoxes();
  return (
    <Card title="Box" icon={IconBox}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {boxes ? (
        <BoxFacts box={boxes.boxes.find((box) => box.workDir === workDir)} newBoxImage={boxes.newBoxImage} />
      ) : null}
      {!boxes && !error ? (
        <Text size="sm" c="dimmed">
          Loading…
        </Text>
      ) : null}
    </Card>
  );
}

export function ProjectPage({ workDir }: { workDir: string }) {
  const [filter, setFilter] = useState<RunFilter>("live");
  const { details, ended, error: detailsError } = useDetails();
  const error = S.error ?? detailsError;
  const ready = filter !== "ended" || details !== null;
  const loading = !error && (filter === "ended" ? !ready : !S.loaded);
  const runs = filter === "ended"
    ? ended.filter((run) => run.workDir === workDir)
    : listRuns(details ?? [], filter, workDir);
  // A project whose folder is gone is not listed, but its runs still name it.
  const name = projectList().find((p) => p.workDir === workDir)?.name ?? workDir.split("/").pop() ?? workDir;
  const pipeline = S.projects.find((p) => p.workDir === workDir)?.pipeline;
  return (
    <Page
      title={name}
      back={{ label: "Projects", route: { page: "projects" } }}
      description={<MonoValue copy>{workDir}</MonoValue>}
      error={error}
      actions={<NewRunButton label="New run" place={{ kind: "project", value: workDir }} />}
    >
      <div className={css.pair}>
        {pipeline ? (
          <Card title="Pipeline" icon={IconRoute}>
            <BlockList pipeline={pipeline} />
          </Card>
        ) : null}
        <BoxCard workDir={workDir} />
      </div>
      <Card
        flush
        title="Runs"
        icon={IconActivity}
        actions={<SegmentedControl data={FILTERS} value={filter} onChange={(v) => setFilter(v as RunFilter)} />}
      >
        {ready ? <RunsTable key={filter} runs={runs} known={!loading && !error} /> : null}
        {loading ? <Loading /> : null}
      </Card>
    </Page>
  );
}
