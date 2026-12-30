import { ActionIcon, Alert, Button, Loader, type AlertProps } from "@mantine/core";
import { IconAlertTriangle, IconX, type Icon } from "@tabler/icons-react";
import type { ReactNode } from "react";
import type { Tone } from "./StatusBadge";
import css from "./states.module.css";

/** Fills a card while its first answer is on the way. */
export function Loading({ text = "Loading…" }: { text?: string }) {
  return (
    <div className={css.state}>
      <Loader />
      {text}
    </div>
  );
}

/** One line of waiting inside a panel or a log. */
export function Waiting({ text = "Loading…" }: { text?: string }) {
  return (
    <div className={css.waiting}>
      <Loader size="xs" />
      {text}
    </div>
  );
}

type EmptyProps = {
  icon: Icon;
  /** A button that leads on from here. */
  action?: ReactNode;
  children: ReactNode;
};

/** Fills a card that has nothing to show, says why and offers the next step. */
export function Empty({ icon: EmptyIcon, action, children }: EmptyProps) {
  return (
    <div className={css.state}>
      <div className={css.stateIcon}>
        <EmptyIcon size={20} stroke={1.5} aria-hidden />
      </div>
      {children}
      {action ? <div className={css.stateAction}>{action}</div> : null}
    </div>
  );
}

export function ErrorNote(props: AlertProps) {
  return (
    <Alert
      color="red"
      icon={<IconAlertTriangle size={16} stroke={1.5} />}
      classNames={{ root: css.error, icon: css.errorIcon, message: css.errorText }}
      {...props}
    />
  );
}

type ReadErrorProps = AlertProps & {
  /** Asks at once instead of waiting for the next try; left out when a refusal is final. */
  onRetry?: () => void;
};

/** Says what could not be read and why. */
export function ReadError({ onRetry, children, ...note }: ReadErrorProps) {
  return (
    <ErrorNote {...note}>
      <span className={css.readError}>
        <span>{children}</span>
        {onRetry ? (
          <Button variant="default" size="compact-xs" onClick={onRetry}>
            Try again
          </Button>
        ) : null}
      </span>
    </ErrorNote>
  );
}

/** Why an act on a row was refused, beside the row. */
export function RowRefusal({ text, onClose, children }: { text: string; onClose: () => void; children?: ReactNode }) {
  return <ErrorNote withCloseButton closeButtonLabel="Close" onClose={onClose}>{text}{children}</ErrorNote>;
}

type NoteProps = { tone: Tone; title?: string; onClose?: () => void; children: ReactNode };

/** A consequence to know before acting, or a fact about the whole server. */
export function Note({ tone, title, onClose, children }: NoteProps) {
  return (
    <div className={css.note} data-tone={tone} role="status">
      <div className={css.noteText}>{title ? <div className={css.noteTitle}>{title}</div> : null}{children}</div>
      {onClose ? <ActionIcon aria-label="Close" onClick={onClose}><IconX size={14} stroke={1.5} /></ActionIcon> : null}
    </div>
  );
}
