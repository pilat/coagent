import { AppShell, Badge, Burger, Button, Group, NavLink, Text } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useEffect } from "react";
import { Gate } from "./Gate";
import { hrefOf, useRoute, type Route } from "./lib/route";
import { recoverInterruptedUploads } from "./lib/send";
import { S, needs, startLive, useStore } from "./lib/store";
import { forgetToken, useAuth } from "./lib/token";
import { EnvironmentsPage } from "./pages/EnvironmentsPage";
import { PipelinesPage } from "./pages/PipelinesPage";
import { ProjectPage } from "./pages/ProjectPage";
import { ProjectsPage } from "./pages/ProjectsPage";
import { RunPage } from "./pages/RunPage";
import { RunsPage } from "./pages/RunsPage";
import { SecretsPage } from "./pages/SecretsPage";

const SECTIONS: { label: string; route: Route; pages: Route["page"][] }[] = [
  { label: "Projects", route: { page: "projects" }, pages: ["projects", "project"] },
  { label: "Runs", route: { page: "runs" }, pages: ["runs", "run"] },
  { label: "Pipelines", route: { page: "pipelines" }, pages: ["pipelines"] },
  { label: "Environments", route: { page: "environments" }, pages: ["environments"] },
  { label: "Secrets", route: { page: "secrets" }, pages: ["secrets"] },
];

export function App() {
  const { token, notice } = useAuth();
  return token ? <Shell /> : <Gate notice={notice} />;
}

function Page({ route }: { route: Route }) {
  switch (route.page) {
    case "projects":
      return <ProjectsPage />;
    case "project":
      return <ProjectPage key={route.workDir} workDir={route.workDir} />;
    case "runs":
      return <RunsPage />;
    case "run":
      return <RunPage key={route.id} id={route.id} pane={route.pane} />;
    case "pipelines":
      return <PipelinesPage />;
    case "environments":
      return <EnvironmentsPage />;
    case "secrets":
      return <SecretsPage />;
  }
}

function Shell() {
  useStore();
  useEffect(() => {
    recoverInterruptedUploads();
    startLive();
  }, []);
  const route = useRoute();
  const [opened, menu] = useDisclosure();
  const waiting = [...S.roots.values()].filter(needs).length;
  return (
    <AppShell
      header={{ height: 48 }}
      navbar={{ width: 220, breakpoint: "md", collapsed: { mobile: !opened } }}
      padding="md"
    >
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Group gap="xs">
            <Burger opened={opened} onClick={menu.toggle} hiddenFrom="md" size="sm" aria-label="Sections" />
            <Text fw={600}>coagent</Text>
          </Group>
          {S.conn === "retry" ? <Badge color="yellow">Reconnecting…</Badge> : null}
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <AppShell.Section grow>
          {SECTIONS.map((section) => (
            <NavLink
              key={section.label}
              href={hrefOf(section.route)}
              label={section.label}
              active={section.pages.includes(route.page)}
              onClick={menu.close}
              rightSection={section.label === "Runs" && waiting ? <Badge size="sm">{waiting}</Badge> : null}
            />
          ))}
        </AppShell.Section>
        <AppShell.Section>
          <Button variant="subtle" color="gray" fullWidth onClick={() => forgetToken()}>
            Sign out
          </Button>
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main>
        <Page route={route} />
      </AppShell.Main>
    </AppShell>
  );
}
