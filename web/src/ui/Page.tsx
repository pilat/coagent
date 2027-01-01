import { Group, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import type { ReactNode } from "react";
import { restarting } from "../lib/configuration";
import { hrefOf, type Route } from "../lib/route";
import { S } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { ErrorNote, ReadError } from "./States";
import css from "./ui.module.css";
import state from "./states.module.css";

type FailedRead = {
  /** What could not be read, as in "the runs". */
  what: string;
  reason: string;
  onRetry: () => void;
};

type Props = {
  title: string;
  heading?: ReactNode;
  tags?: ReactNode;
  /** The list this page was opened from. */
  back?: { label: string; route: Route };
  description?: ReactNode;
  actions?: ReactNode;
  error?: string | null;
  /** The page's own read, when it failed. */
  failed?: FailedRead | null;
  /** Takes the window's height; the drawing and its panel scroll inside it. */
  fill?: boolean;
  children?: ReactNode;
};

export function BackLink({ label, route }: { label: string; route: Route }) {
  return (
    <a className={css.back} href={hrefOf(route)}>
      <IconArrowLeft size={13} stroke={1.5} aria-hidden />
      {label}
    </a>
  );
}

/** A page's header with its actions, then its cards; an error stands above them. The browser's tab has its title. */
export function Page({ title, heading, tags, back, description, actions, error, failed, fill, children }: Props) {
  useTabTitle(`${title} · coagent`);
  return (
    <div className={css.page} data-fill={fill || undefined}>
      <div className={css.head}>
        <div>
          {back ? <BackLink {...back} /> : null}
          <Group gap="sm">
            {heading ?? <Title order={1}>{title}</Title>}
            {tags}
          </Group>
          {description ? <div className={css.description}>{description}</div> : null}
        </div>
        <Group gap="sm" wrap="nowrap">
          {actions}
        </Group>
      </div>
      {failed && !restarting() ? (
        <ReadError className={S.loaded ? state.floats : undefined} onRetry={failed.onRetry}>
          Cannot read {failed.what}: {failed.reason.replace(/\.$/, "")}. Trying again…
        </ReadError>
      ) : null}
      {error && !restarting() ? <ErrorNote>{error}</ErrorNote> : null}
      {children}
    </div>
  );
}
