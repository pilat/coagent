import { Anchor, Group, Stack, Tabs } from "@mantine/core";
import { IconBox, IconMessageCircle, IconMessages, IconPlayerPlay, IconRoute, type Icon } from "@tabler/icons-react";
import { boxesOf, boxKey, useBoxes } from "../lib/boxes";
import { usePipelines } from "../lib/usePipelines";
import { projectList, workOfProject } from "../lib/projects";
import { chatOf } from "../lib/projectChat";
import { hrefOf, type ProjectTab, type Route, type RunPane } from "../lib/route";
import { useDetails } from "../lib/sessionRows";
import { S, loadAll, needs, tsDate } from "../lib/store";
import { Page } from "../ui/Page";
import { Figure, MonoValue, Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { BoxState } from "./BoxFacts";
import { BoxCard } from "./BoxCard";
import { useNewProject } from "./NewProject";
import { PlusButton } from "../ui/PlusButton";
import { ChatLink } from "./ChatLink";
import { useNewRun } from "../pipeline/run/NewRun";
import { ProjectRuns } from "./RunsPage";
import { ProjectChat } from "./ProjectChat";
import { ProjectState } from "./ProjectState";
import { ProjectPipelines } from "./ProjectPipelines";
import { SessionsCard, useSessionsView } from "./SessionsCard";
import css from "./chat.module.css";

const TABS: { value: ProjectTab; label: string; icon: Icon }[] = [
  { value: "pipelines", label: "Pipelines", icon: IconRoute },
  { value: "chat", label: "Chat", icon: IconMessageCircle },
  { value: "runs", label: "Runs", icon: IconPlayerPlay },
  { value: "sessions", label: "Sessions", icon: IconMessages },
  { value: "environment", label: "Environment", icon: IconBox },
];

const UNLISTED = "The server does not list this folder. It lists a temporary project only while it has a live session. " +
  "Another folder may have been moved, deleted or hidden.";

// The library's tab passes these on, although its types know only a button. A link opens in a new browser tab too.
const linkTo = (route: Route) => ({ component: "a", href: hrefOf(route) });

export function ProjectPage({ workDir, tab, pane = null, chatSession }: {
  workDir: string; tab: ProjectTab; pane?: RunPane | null; chatSession?: string;
}) {
  const stored = useDetails();
  const sessions = useSessionsView(workDir);
  const read = useBoxes();
  const pipelines = usePipelines(tab === "pipelines" || tab === "environment" ? [workDir] : []);
  const { boxes } = read;
  const project = projectList().find((p) => p.workDir === workDir);
  const runs = workOfProject(workDir);
  const chat = chatOf(workDir);
  const unread = tab !== "chat" && chat && needs(chat);
  // Stored runs still name a project that discovery no longer lists.
  const name = project?.name ?? workDir.split("/").pop() ?? workDir;
  const unlisted = S.loaded && !project;
  const rows = boxesOf(workDir, name, boxes?.boxes ?? [], pipelines.pipelines);
  const shown = rows.find((row) => row.box?.running) ?? rows.find((row) => row.box);
  const newProject = useNewProject();
  const newRun = useNewRun({ workDir });
  const reason = S.error || (tab === "sessions" ? stored.error : tab === "runs" ? "" : pipelines.error);
  return (
    <Page
      title={name}
      fill={tab === "chat"}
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
      actions={<PlusButton label="New run" onClick={() => newRun.open()} />}
    >
      <Tabs className={tab === "chat" ? css.fill : undefined} value={tab} activateTabWithKeyboard={false} keepMounted={false}>
        <Tabs.List>
          {TABS.map(({ value, label, icon: TabIcon }) => (
            <Tabs.Tab
              key={value}
              value={value}
              leftSection={<TabIcon size={15} stroke={1.5} />}
              rightSection={value === "chat" && unread ? <span className={css.unread} title="The chat needs you" /> : null}
              {...linkTo({ page: "project", workDir, tab: value })}
            >
              {label}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        <Tabs.Panel value="chat" pt="lg" className={tab === "chat" ? css.fill : undefined}>
          <ProjectChat workDir={workDir} pane={pane} chatSession={chatSession} onRegister={unlisted ? () => newProject.open(workDir) : undefined} />
        </Tabs.Panel>
        <Tabs.Panel value="runs" pt="lg">
          <ProjectRuns workDir={workDir} onStart={() => newRun.open()} />
        </Tabs.Panel>
        <Tabs.Panel value="sessions" pt="lg">
          <SessionsCard
            stored={stored}
            list={sessions}
            workDir={workDir}
            actions={unlisted
              ? <PlusButton variant="default" label="New project" onClick={() => newProject.open(workDir)} />
              : <ChatLink workDir={workDir} />}
          />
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
      {newProject.form}
      {newRun.form}
    </Page>
  );
}
