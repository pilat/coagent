import { ActionIcon, CopyButton, Text } from "@mantine/core";
import { IconCheck, IconCopy, type Icon } from "@tabler/icons-react";
import { Fragment, type ReactNode } from "react";
import css from "./values.module.css";

/** A word about a thing that is not its state: temporary, orchestrator, a host. */
export function Tag({ icon: TagIcon, children }: { icon?: Icon; children: ReactNode }) {
  return (
    <span className={css.tag}>
      {TagIcon ? <TagIcon size={12} stroke={1.5} aria-hidden /> : null}
      {children}
    </span>
  );
}

/** A path, an image, a model or a name from the configuration; `copy` adds a button to it. */
export function MonoValue({ copy, children }: { copy?: boolean | string; children: string }) {
  const value = <code className={css.mono}>{children}</code>;
  if (!copy) return value;
  const label = typeof copy === "string" ? copy : "Copy";
  return (
    <span className={css.copyable}>
      {value}
      <CopyButton value={children}>
        {({ copied, copy: write }) => (
          <ActionIcon size={20} className={css.copy} aria-label={copied ? "Copied" : label} onClick={write}>
            {copied ? <IconCheck size={13} stroke={1.5} /> : <IconCopy size={13} stroke={1.5} />}
          </ActionIcon>
        )}
      </CopyButton>
    </span>
  );
}

export function StatTile({ label, value }: { label: string; value: string }) {
  return (
    <div className={css.tile}>
      <div className={css.tileLabel}>{label}</div>
      <div className={css.tileValue}>{value}</div>
    </div>
  );
}

export function Figure({ label, children }: { label: string; children: ReactNode }) {
  return (
    <span className={css.figure}>
      {label}
      <span className={css.figureValue}>{children}</span>
    </span>
  );
}

export type Detail = { name: string; value?: ReactNode; warning?: boolean };

/** Names and values of one thing; a detail without a value is left out. */
export function Details({ rows }: { rows: Detail[] }) {
  return (
    <dl className={css.details}>
      {rows.map(({ name, value, warning }) =>
        value ? (
          <Fragment key={name}>
            <dt>{name}</dt>
            <dd>{warning ? <Text span inherit c="red">{value}</Text> : value}</dd>
          </Fragment>
        ) : null,
      )}
    </dl>
  );
}
