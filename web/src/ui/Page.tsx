import { Group, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import type { ReactNode } from "react";
import { hrefOf, type Route } from "../lib/route";
import { ErrorNote } from "./States";
import css from "./ui.module.css";

type Props = {
  title: string;
  /** The list this page was opened from. */
  back?: { label: string; route: Route };
  description?: ReactNode;
  actions?: ReactNode;
  error?: string | null;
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

/** A page's header with its actions, then its cards; an error stands above them. */
export function Page({ title, back, description, actions, error, children }: Props) {
  return (
    <div className={css.page}>
      <div className={css.head}>
        <div>
          {back ? <BackLink {...back} /> : null}
          <Title order={1}>{title}</Title>
          {description ? <div className={css.description}>{description}</div> : null}
        </div>
        <Group gap="sm" wrap="nowrap">
          {actions}
        </Group>
      </div>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {children}
    </div>
  );
}
