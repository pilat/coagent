import { Anchor, Group, Tabs, Text } from "@mantine/core";
import { IconActivity, IconBox, IconRoute, type Icon } from "@tabler/icons-react";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { useBoxes } from "../lib/boxes";
import { projectList, runsOfProject } from "../lib/projects";
import { hrefOf, type ProjectTab, type Route } from "../lib/route";
import { useDetails } from "../lib/runs";
import { S, loadAll, tsDate } from "../lib/store";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { Empty, ErrorNote, Loading } from "../ui/States";
import { Figure, MonoValue, Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { BlockList } from "./BlockList";
import { BoxFacts } from "./BoxFacts";
import { PlusButton, useNewRun } from "./NewRun";
import { ProjectState } from "./ProjectState";
import { RunsCard } from "./RunsCard";

const TABS: { value: ProjectTab; label: string; icon: Icon }[] = [
  { value: "runs", label: "Runs", icon: IconActivity },
  { value: "pipeline", label: "Pipeline", icon: IconRoute },
  { value: "environment", label: "Environment", icon: IconBox },
];

const UNLISTED = "The server does not list this folder. It lists a temporary project only while it has a live run; " +
  "another folder may have been moved, deleted or hidden.";

// The library's tab passes these on, although its types know only a button. A link opens in a new browser tab too.
const linkTo = (route: Route) => ({ component: "a", href: hrefOf(route) });

function PipelineCard({ pipeline, unlisted }: { pipeline?: Pipeline; unlisted: boolean }) {
  if (pipeline) {
    return (
      <Card title="Pipeline" icon={IconRoute}>
        <BlockList pipeline={pipeline} />
      </Card>
    );
  }
  if (S.error) return null;
  const none = unlisted ? UNLISTED : "No pipeline to show for this project.";
  return <Card flush>{S.loaded ? <Empty icon={IconRoute}>{none}</Empty> : <Loading />}</Card>;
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
  // Stored runs still name a project that discovery no longer lists.
  const name = project?.name ?? workDir.split("/").pop() ?? workDir;
  const unlisted = S.loaded && !project;
  // The path stands in the form, where it can be corrected.
  const newRun = useNewRun({ kind: unlisted ? "folder" : "project", value: workDir }, name);
  const reason = S.error ?? (tab === "runs" ? stored.error : null);
  return (
    <Page
      title={name}
      tags={
        <>
          {project?.temporary ? <Tag>temporary</Tag> : null}
          {unlisted ? <Tag title={UNLISTED}>unlisted</Tag> : null}
          <ProjectState runs={runs} />
        </>
      }
      back={{ label: "Projects", route: { page: "projects" } }}
      description={
        <Group gap="lg">
          <MonoValue path copy="Copy the folder's path">
            {workDir}
          </MonoValue>
          <Figure label="Last activity">
            <Ago at={S.loaded ? tsDate(project?.lastActivity) : null} />
          </Figure>
          {box ? (
            <Figure label="Box">
              <Anchor inherit c="inherit" href={hrefOf({ page: "project", workDir, tab: "environment" })}>
                {box.running ? "Running" : "Stopped"}
              </Anchor>
            </Figure>
          ) : null}
        </Group>
      }
      failed={reason ? { what: "the project", reason, onRetry: () => void loadAll() } : null}
      actions={<PlusButton label="New run" onClick={() => newRun.open()} />}
    >
      <Tabs value={tab} activateTabWithKeyboard={false} keepMounted={false}>
        <Tabs.List>
          {TABS.map(({ value, label, icon: TabIcon }) => (
            <Tabs.Tab
              key={value}
              value={value}
              leftSection={<TabIcon size={15} stroke={1.5} />}
              {...linkTo({ page: "project", workDir, tab: value })}
            >
              {label}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        <Tabs.Panel value="runs" pt="lg">
          {S.loaded || !S.error ? <RunsCard stored={stored} workDir={workDir} onNewRun={() => newRun.open()} /> : null}
        </Tabs.Panel>
        <Tabs.Panel value="pipeline" pt="lg">
          <PipelineCard pipeline={project?.pipeline} unlisted={unlisted} />
        </Tabs.Panel>
        <Tabs.Panel value="environment" pt="lg">
          <BoxCard workDir={workDir} boxes={boxes} error={boxError} />
        </Tabs.Panel>
      </Tabs>
      {newRun.form}
    </Page>
  );
}
