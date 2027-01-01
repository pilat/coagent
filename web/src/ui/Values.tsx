import { ActionIcon, CopyButton, Text } from "@mantine/core";
import { IconCheck, IconCopy, type Icon } from "@tabler/icons-react";
import { Fragment, type ReactNode } from "react";
import css from "./values.module.css";

/** A word about a thing that is not its state: temporary, orchestrator, a host. */
export function Tag({ icon: TagIcon, title, warning, children }: { icon?: Icon; title?: string; warning?: boolean; children: ReactNode }) {
  return (
    <span className={css.tag} title={title} data-warning={warning || undefined}>
      {TagIcon ? <TagIcon size={12} stroke={1.5} aria-hidden /> : null}
      {children}
    </span>
  );
}

/** Copies a text and says so for two seconds; `label` names what it copies. */
export function Copy({ value, label, className }: { value: string; label: string; className?: string }) {
  const look = className ? `${css.copyButton} ${className}` : css.copyButton;
  return (
    <CopyButton value={value} timeout={2000}>
      {({ copied, copy }) => (
        <ActionIcon size={20} className={look} title={label} aria-label={copied ? "Copied" : label} onClick={copy}>
          {copied ? <IconCheck size={13} stroke={1.5} /> : <IconCopy size={13} stroke={1.5} />}
        </ActionIcon>
      )}
    </CopyButton>
  );
}

export function Count({ title, children }: { title?: string; children: number }) {
  const named = title ? { title, role: "img", "aria-label": title } : {};
  return (
    <span className={css.count} {...named}>
      {children}
    </span>
  );
}

/** A folder loses its start because its end tells it from its neighbours. */
export function FolderPath({ children }: { children: string }) {
  return (
    <span className={css.path} title={children}>
      <bdi dir="ltr">{children}</bdi>
    </span>
  );
}

type MonoProps = { copy?: string; path?: boolean; quiet?: boolean; image?: boolean; children: string };

const IMAGE_PART = { display: "inline-block", maxWidth: "100%", overflowWrap: "anywhere" } as const;

export function MonoValue({ copy, path, quiet, image, children }: MonoProps) {
  const parts = image ? children.split(/(?<=[/:-])/) : [];
  const words = image ? parts.map((part, index) => (
    <Fragment key={index}>
      <span style={IMAGE_PART}>{part}</span>
      {index < parts.length - 1 ? <wbr /> : null}
    </Fragment>
  )) : children;
  const look = quiet ? css.quiet : css.mono;
  const imageQuiet = image && quiet ? ` ${css.imageQuiet}` : "";
  const value = <code className={`${look}${imageQuiet}`}>{path ? <FolderPath>{children}</FolderPath> : words}</code>;
  if (!copy) return value;
  return (
    <span className={css.copyable}>
      {value}
      <Copy value={children} label={copy} className={css.copy} />
    </span>
  );
}

export function Figure({ label, title, children }: { label: string; title?: string; children: ReactNode }) {
  return (
    <span className={css.figure} title={title}>
      {label}
      <span className={css.figureValue}>{children}</span>
    </span>
  );
}

export type Detail = { name: string; value?: ReactNode; warning?: boolean };

/** Keeps both ends of a long address visible. */
export function LongValue({ children }: { children: string }) {
  return <span className={css.long} title={children}><span>{children.slice(0, -16)}</span><span>{children.slice(-16)}</span></span>;
}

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
