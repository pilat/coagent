import type { Icon } from "@tabler/icons-react";
import { useContext, type ReactNode } from "react";
import { hrefOf, type RunPane } from "../lib/route";
import css from "./tree.module.css";
import { RunContext } from "./RunContext";

const INDENT = 16;

type LinkProps = {
  icon: Icon;
  name: string;
  href?: string;
  current?: boolean;
  mono?: boolean;
  /** Levels below the first one of its section. */
  depth?: number;
  /** What it does at this moment. */
  now?: string;
  /** Its state and what is known about it, under the name. */
  children: ReactNode;
};

export function TreeLink({ icon: NodeIcon, name, href, current, mono, depth = 0, now, children }: LinkProps) {
  const Element = href ? "a" : "div";
  return (
    <Element
      className={css.node}
      href={href}
      aria-current={current ? "true" : undefined}
      style={{ marginLeft: depth * INDENT }}
    >
      <NodeIcon size={15} stroke={1.5} aria-hidden />
      <span className={css.words}>
        <span className={css.name} data-mono={mono || undefined} title={name}>
          {name}
        </span>
        <span className={css.about}>{children}</span>
        {now ? (
          <span className={css.now} title={now}>
            {now}
          </span>
        ) : null}
      </span>
    </Element>
  );
}

export function TreeNode({ pane, ...props }: Omit<LinkProps, "href" | "current"> & { pane: RunPane | null }) {
  const { id, selected = null } = useContext(RunContext);
  const href = hrefOf({ page: "session", id, pane });
  return <TreeLink {...props} href={href} current={href === hrefOf({ page: "session", id, pane: selected })} />;
}

/** The count of a section, and how many of them are at work. */
export function countOf(all: number, active: number, word: string): string {
  if (!all) return "none";
  return active ? `${active} of ${all} ${word}` : String(all);
}

type SectionProps = {
  title: string;
  count?: string;
  children?: ReactNode;
};

export function TreeSection({ title, count, children }: SectionProps) {
  return (
    <section className={css.section}>
      <div className={css.heading}>
        <span>{title}</span>
        <span className={css.count}>{count}</span>
      </div>
      {children}
    </section>
  );
}
