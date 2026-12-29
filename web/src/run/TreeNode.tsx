import type { Icon } from "@tabler/icons-react";
import { useContext, type ReactNode } from "react";
import { hrefOf, type RunPane } from "../lib/route";
import css from "./tree.module.css";
import { RunContext } from "./RunContext";

const INDENT = 16;

type NodeProps = {
  icon: Icon;
  name: string;
  /** What choosing it shows; null is the run's own conversation. */
  pane: RunPane | null;
  mono?: boolean;
  /** Levels below the first one of its section. */
  depth?: number;
  /** What it does at this moment. */
  now?: string;
  /** Its state and what is known about it, under the name. */
  children: ReactNode;
};

/** One thing of a run that has a view of its own: its conversation, a subagent or a process. */
export function TreeNode({ icon: NodeIcon, name, pane, mono, depth = 0, now, children }: NodeProps) {
  const { id, selected = null } = useContext(RunContext);
  const href = hrefOf({ page: "run", id, pane });
  return (
    <a
      className={css.node}
      href={href}
      aria-current={href === hrefOf({ page: "run", id, pane: selected }) ? "true" : undefined}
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
    </a>
  );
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
