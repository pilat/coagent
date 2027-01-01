import { Anchor, Group, Stack, Tabs } from "@mantine/core";
import { IconActivity, IconBox, IconRoute, type Icon } from "@tabler/icons-react";
import { boxesOf, boxKey, useBoxes } from "../lib/boxes";
import { usePipelines } from "../lib/usePipelines";
import { projectList, runsOfProject } from "../lib/projects";
import { hrefOf, type ProjectTab, type Route } from "../lib/route";
import { useDetails } from "../lib/sessionRows";
import { S, loadAll, tsDate } from "../lib/store";
import { Page } from "../ui/Page";
import { Figure, MonoValue, Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { BoxState } from "./BoxFacts";
import { BoxCard } from "./BoxCard";
import { PlusButton, useNewSession } from "./NewSession";
import { ProjectState } from "./ProjectState";
import { ProjectPipelines } from "./ProjectPipelines";
import { SessionsCard } from "./SessionsCard";

const TABS: { value: ProjectTab; label: string; icon: Icon }[] = [
  { value: "runs", label: "Runs", icon: IconActivity },
  { value: "pipelines", label: "Pipelines", icon: IconRoute },
  { value: "environment", label: "Environment", icon: IconBox },
];

const UNLISTED = "The server does not list this folder. It lists a temporary project only while it has a live run; " +
  "another folder may have been moved, deleted or hidden.";

// The library's tab passes these on, although its types know only a button. A link opens in a new browser tab too.
const linkTo = (route: Route) => ({ component: "a", href: hrefOf(route) });

export function ProjectPage({ workDir, tab }: { workDir: string; tab: ProjectTab }) {
  const stored = useDetails();
  const read = useBoxes();
  const pipelines = usePipelines(tab === "runs" ? [] : [workDir]);
  const { boxes } = read;
  const project = projectList().find((p) => p.workDir === workDir);
  const runs = runsOfProject(workDir);
  // Stored runs still name a project that discovery no longer lists.
  const name = project?.name ?? workDir.split("/").pop() ?? workDir;
  const unlisted = S.loaded && !project;
  const rows = boxesOf(workDir, name, boxes?.boxes ?? [], pipelines.pipelines);
  const shown = rows.find((row) => row.box?.running) ?? rows.find((row) => row.box);
  // The path stands in the form, where it can be corrected.
  const newSession = useNewSession({ kind: unlisted ? "folder" : "project", value: workDir }, name);
  const reason = S.error || (tab === "runs" ? stored.error : pipelines.error);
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
          {shown ? (
            <Figure label="Box">
              <Anchor inherit c="inherit" href={hrefOf({ page: "project", workDir, tab: "environment" })}>
                <BoxState row={shown} known={!!boxes} />
              </Anchor>
            </Figure>
          ) : null}
        </Group>
      }
      failed={reason ? {
        what: "the project",
        reason,
        onRetry: () => {
          void loadAll();
          pipelines.retry();
        },
      } : null}
      actions={<PlusButton label="New run" onClick={() => newSession.open()} />}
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
          {S.loaded || !S.error ? <SessionsCard stored={stored} workDir={workDir} onNewSession={() => newSession.open()} /> : null}
        </Tabs.Panel>
        <Tabs.Panel value="pipelines" pt="lg">
          <ProjectPipelines workDir={workDir} read={pipelines} />
        </Tabs.Panel>
        <Tabs.Panel value="environment" pt="lg">
          <Stack gap="lg">
            {rows.map((row) => <BoxCard key={boxKey(row)} row={row} read={read} pipelineRead={pipelines} />)}
          </Stack>
        </Tabs.Panel>
      </Tabs>
      {newSession.form}
    </Page>
  );
}
