import { ActionIcon, AppShell, Burger, Group, NavLink, Tooltip, UnstyledButton, useComputedColorScheme, useMantineColorScheme } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import {
  IconBox,
  IconCpu,
  IconFolders,
  IconKey,
  IconMessages,
  IconLogout,
  IconMoon,
  IconPlugConnected,
  IconPlayerPlay,
  IconRoute,
  IconServer,
  IconSun,
  IconTerminal2,
  type Icon,
} from "@tabler/icons-react";
import { useRef, type ReactNode } from "react";
import { BAR_HEIGHT, ConfigurationBar, barShown } from "./ConfigurationBar";
import { RollbackNote } from "./ConfigurationDialogs";
import { restarting } from "./lib/configuration";
import { chatsThatNeed } from "./lib/projectChat";
import { hrefOf, parseRoute, type Route } from "./lib/route";
import { runsThatNeed } from "./lib/runLists";
import { storedSession } from "./lib/sessionRows";
import { S, sessionsThatNeed } from "./lib/store";
import { forgetToken } from "./lib/token";
import { runOfSession } from "./pipeline/run/useRun";
import css from "./shell.module.css";
import { ConfirmDialog } from "./ui/ConfirmDialog";
import { StatusBadge, type Status } from "./ui/StatusBadge";
import { Count } from "./ui/Values";

type Section = { label: string; icon: Icon; route: Route; pages: Route["page"][] };

const GROUPS: { heading: string; sections: Section[] }[] = [
  {
    heading: "Work",
    sections: [
      { label: "Projects", icon: IconFolders, route: { page: "projects" }, pages: ["projects", "project", "pipeline"] },
      { label: "Runs", icon: IconPlayerPlay, route: { page: "runs" }, pages: ["runs", "run"] },
      { label: "Sessions", icon: IconMessages, route: { page: "sessions" }, pages: ["sessions", "session"] },
      { label: "Pipelines", icon: IconRoute, route: { page: "pipelines" }, pages: ["pipelines"] },
    ],
  },
  {
    heading: "Infrastructure",
    sections: [
      { label: "Environments", icon: IconBox, route: { page: "environments" }, pages: ["environments"] },
      { label: "Secrets", icon: IconKey, route: { page: "secrets" }, pages: ["secrets"] },
      { label: "SSH names", icon: IconServer, route: { page: "ssh" }, pages: ["ssh"] },
    ],
  },
  {
    heading: "Models",
    sections: [
      { label: "Providers", icon: IconPlugConnected, route: { page: "providers" }, pages: ["providers"] },
      { label: "Models", icon: IconCpu, route: { page: "models" }, pages: ["models"] },
    ],
  },
];

const CONNECTION: Record<typeof S.conn, Status> = {
  connecting: { word: "Connecting…", tone: "busy" },
  live: { word: "Connected", tone: "ok" },
  retry: { word: "Reconnecting…", tone: "busy" },
};

const RESTARTING: Status = { word: "Restarting…", tone: "busy" };

const HEADER_HEIGHT = 44;

export function Brand() {
  return (
    <span className={css.brand}>
      <span className={css.mark}>
        <IconTerminal2 size={14} stroke={1.8} aria-hidden />
      </span>
      coagent
    </span>
  );
}

/** Follows the browser until the first press; the choice then stays in this browser. */
export function SchemeButton() {
  const { setColorScheme } = useMantineColorScheme();
  const dark = useComputedColorScheme() === "dark";
  const label = dark ? "Light mode" : "Dark mode";
  return (
    <Tooltip label={label}>
      <ActionIcon aria-label={label} onClick={() => setColorScheme(dark ? "light" : "dark")}>
        {dark ? <IconSun size={16} stroke={1.5} /> : <IconMoon size={16} stroke={1.5} />}
      </ActionIcon>
    </Tooltip>
  );
}

/** Signing in again needs a command on the host, so leaving is asked first. */
function SignOut() {
  const [asked, question] = useDisclosure();
  return (
    <>
      <NavLink
        component="button"
        className={css.link}
        label="Sign out"
        leftSection={<IconLogout size={16} stroke={1.5} aria-hidden />}
        onClick={question.open}
      />
      <ConfirmDialog
        opened={asked}
        title="Sign out of this browser?"
        confirm="Sign out"
        allowDuringRestart
        onConfirm={() => forgetToken()}
        onClose={question.close}
      >
        This browser forgets the token. To sign in again, run coagent web on the host and open its link.
      </ConfirmDialog>
    </>
  );
}

const waitingText = (label: string, count: number) =>
  count === 1 ? `1 ${label.toLowerCase().slice(0, -1)} needs you` : `${count} ${label.toLowerCase()} need you`;

export function Shell({ route, children }: { route: Route; children: ReactNode }) {
  const [opened, menu] = useDisclosure();
  const main = useRef<HTMLElement>(null);
  const waiting: Record<string, number> = { Projects: chatsThatNeed(), Runs: runsThatNeed(), Sessions: sessionsThatNeed() };
  let page = route.page;
  if (route.page === "run" || route.page === "session") {
    const session = S.roots.get(route.id) ?? storedSession(route.id);
    if (session || route.page === "session") {
      page = session?.runId || runOfSession(route.id) ? "run" : "session";
    }
  }
  return (
    <AppShell
      header={{ height: barShown() ? HEADER_HEIGHT + BAR_HEIGHT : HEADER_HEIGHT }}
      navbar={{ width: 220, breakpoint: "md", collapsed: { mobile: !opened } }}
      padding={20}
      classNames={{ header: css.header, navbar: css.navbar, main: css.main }}
    >
      <UnstyledButton className={css.skip} onClick={() => main.current?.focus()}>
        Skip to the page
      </UnstyledButton>
      <AppShell.Header>
        <Group h={HEADER_HEIGHT} px={16} justify="space-between">
          <Group gap="sm">
            <Burger opened={opened} onClick={menu.toggle} hiddenFrom="md" size="sm" aria-label="Sections" />
            <UnstyledButton component="a" href={hrefOf(parseRoute(""))} aria-label="coagent, home">
              <Brand />
            </UnstyledButton>
          </Group>
          <Group gap="md">
            <StatusBadge {...(restarting() ? RESTARTING : CONNECTION[S.error ? "retry" : S.conn])} />
            <SchemeButton />
          </Group>
        </Group>
        {barShown() ? <ConfigurationBar /> : null}
      </AppShell.Header>
      <AppShell.Navbar p={8}>
        <AppShell.Section grow>
          {GROUPS.map(({ heading, sections }) => (
            <div key={heading}>
              <div className={css.heading}>{heading}</div>
              {sections.map(({ label, icon: SectionIcon, route: to, pages }) => (
                <NavLink
                  key={label}
                  className={css.link}
                  href={hrefOf(to)}
                  label={label}
                  leftSection={<SectionIcon size={16} stroke={1.5} aria-hidden />}
                  active={pages.includes(page)}
                  onClick={menu.close}
                  rightSection={waiting[label] ? <Count title={waitingText(label, waiting[label])}>{waiting[label]}</Count> : null}
                />
              ))}
            </div>
          ))}
        </AppShell.Section>
        <AppShell.Section className={css.foot}>
          <SignOut />
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main ref={main} tabIndex={-1}>
        <RollbackNote />
        {children}
      </AppShell.Main>
    </AppShell>
  );
}
