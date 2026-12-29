import { Group, Tabs, Text } from "@mantine/core";
import { IconActivity, IconBox, IconRoute } from "@tabler/icons-react";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { useBoxes } from "../lib/boxes";
import { projectList, runsOfProject } from "../lib/projects";
import { go, type ProjectTab } from "../lib/route";
import { useDetails } from "../lib/runs";
import { S, tsDate } from "../lib/store";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { Empty, ErrorNote, Loading } from "../ui/States";
import { Figure, MonoValue, Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { BlockList } from "./BlockList";
import { BoxFacts } from "./BoxFacts";
import { NewRunButton } from "./NewRun";
import { ProjectState } from "./ProjectState";
import { RunsCard } from "./RunsCard";

const TABS = [
  { value: "runs", label: "Runs", icon: IconActivity },
  { value: "pipeline", label: "Pipeline", icon: IconRoute },
  { value: "environment", label: "Environment", icon: IconBox },
];

function PipelineCard({ pipeline }: { pipeline?: Pipeline }) {
  if (pipeline) {
    return (
      <Card title="Pipeline" icon={IconRoute}>
        <BlockList pipeline={pipeline} />
      </Card>
    );
  }
  if (S.error) return null;
  return <Card flush>{S.loaded ? <Empty icon={IconRoute}>No pipeline to show for this project.</Empty> : <Loading />}</Card>;
}

function BoxCard({ workDir, boxes, error }: { workDir: string } & ReturnType<typeof useBoxes>) {
  return (
    <Card title="Box" icon={IconBox}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {boxes ? (
        <BoxFacts box={boxes.boxes.find((box) => box.workDir === workDir)} newBoxImage={boxes.newBoxImage} />
      ) : null}
      {!boxes && !error && !S.error ? (
        <Text size="sm" c="dimmed">
          Loading…
        </Text>
      ) : null}
    </Card>
  );
}

export function ProjectPage({ workDir, tab }: { workDir: string; tab: ProjectTab }) {
  const stored = useDetails();
  const { boxes, error: boxError } = useBoxes();
  const project = projectList().find((p) => p.workDir === workDir);
  const box = boxes?.boxes.find((b) => b.workDir === workDir);
  const runs = runsOfProject(workDir);
  // A project whose folder is gone is not listed, but its runs still name it.
  const name = project?.name ?? workDir.split("/").pop() ?? workDir;
  return (
    <Page
      title={name}
      tags={
        <>
          {project?.temporary ? <Tag>temporary</Tag> : null}
          {S.loaded && !project ? <Tag>not listed</Tag> : null}
          <ProjectState runs={runs} />
        </>
      }
      back={{ label: "Projects", route: { page: "projects" } }}
      description={
        <Group gap="lg">
          <MonoValue copy="Copy folder">{workDir}</MonoValue>
          <Figure label="Live runs">{S.loaded ? runs.live : "–"}</Figure>
          <Figure label="Last activity">
            <Ago at={S.loaded ? tsDate(project?.lastActivity) : null} />
          </Figure>
          {box ? <Figure label="Box">{box.running ? "Running" : "Stopped"}</Figure> : null}
        </Group>
      }
      error={S.error ?? (tab === "runs" ? stored.error : null)}
      actions={<NewRunButton label="New run" place={{ kind: "project", value: workDir }} />}
    >
      <Tabs
        value={tab}
        onChange={(next) => go({ page: "project", workDir, tab: next as ProjectTab })}
        keepMounted={false}
      >
        <Tabs.List>
          {TABS.map(({ value, label, icon: TabIcon }) => (
            <Tabs.Tab key={value} value={value} leftSection={<TabIcon size={15} stroke={1.5} />}>
              {label}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        <Tabs.Panel value="runs" pt="lg">
          <RunsCard stored={stored} workDir={workDir} />
        </Tabs.Panel>
        <Tabs.Panel value="pipeline" pt="lg">
          <PipelineCard pipeline={project?.pipeline} />
        </Tabs.Panel>
        <Tabs.Panel value="environment" pt="lg">
          <BoxCard workDir={workDir} boxes={boxes} error={boxError} />
        </Tabs.Panel>
      </Tabs>
    </Page>
  );
}
