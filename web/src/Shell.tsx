import { ActionIcon, AppShell, Burger, Group, NavLink, Tooltip, UnstyledButton, useComputedColorScheme, useMantineColorScheme } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import {
  IconActivity,
  IconBox,
  IconFolders,
  IconKey,
  IconLogout,
  IconMoon,
  IconRoute,
  IconSun,
  IconTerminal2,
  type Icon,
} from "@tabler/icons-react";
import type { ReactNode } from "react";
import { hrefOf, parseRoute, type Route } from "./lib/route";
import { S, needs } from "./lib/store";
import { forgetToken } from "./lib/token";
import css from "./shell.module.css";
import { StatusBadge, type Status } from "./ui/StatusBadge";

type Section = { label: string; icon: Icon; route: Route; pages: Route["page"][] };

const GROUPS: { heading: string; sections: Section[] }[] = [
  {
    heading: "Work",
    sections: [
      { label: "Projects", icon: IconFolders, route: { page: "projects" }, pages: ["projects", "project"] },
      { label: "Runs", icon: IconActivity, route: { page: "runs" }, pages: ["runs", "run"] },
      { label: "Pipelines", icon: IconRoute, route: { page: "pipelines" }, pages: ["pipelines"] },
    ],
  },
  {
    heading: "Infrastructure",
    sections: [
      { label: "Environments", icon: IconBox, route: { page: "environments" }, pages: ["environments"] },
      { label: "Secrets", icon: IconKey, route: { page: "secrets" }, pages: ["secrets"] },
    ],
  },
];

const CONNECTION: Record<typeof S.conn, Status> = {
  connecting: { word: "Connecting…", tone: "busy" },
  live: { word: "Connected", tone: "ok" },
  retry: { word: "Reconnecting…", tone: "busy" },
};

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

export function Shell({ route, children }: { route: Route; children: ReactNode }) {
  const [opened, menu] = useDisclosure();
  const waiting = [...S.roots.values()].filter(needs).length;
  return (
    <AppShell
      header={{ height: 44 }}
      navbar={{ width: 220, breakpoint: "md", collapsed: { mobile: !opened } }}
      padding={20}
      classNames={{ header: css.header, navbar: css.navbar, main: css.main }}
    >
      <AppShell.Header>
        <Group h="100%" px={16} justify="space-between">
          <Group gap="sm">
            <Burger opened={opened} onClick={menu.toggle} hiddenFrom="md" size="sm" aria-label="Sections" />
            <UnstyledButton component="a" href={hrefOf(parseRoute(""))} aria-label="coagent, home">
              <Brand />
            </UnstyledButton>
          </Group>
          <Group gap="md">
            <StatusBadge {...CONNECTION[S.conn]} />
            <SchemeButton />
          </Group>
        </Group>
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
                  active={pages.includes(route.page)}
                  onClick={menu.close}
                  rightSection={label === "Runs" && waiting ? <span className={css.count}>{waiting}</span> : null}
                />
              ))}
            </div>
          ))}
        </AppShell.Section>
        <AppShell.Section className={css.foot}>
          <NavLink
            component="button"
            className={css.link}
            label="Sign out"
            leftSection={<IconLogout size={16} stroke={1.5} aria-hidden />}
            onClick={() => forgetToken()}
          />
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main>{children}</AppShell.Main>
    </AppShell>
  );
}
