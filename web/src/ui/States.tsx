import { Alert, Button, Loader, type AlertProps } from "@mantine/core";
import { IconAlertTriangle, type Icon } from "@tabler/icons-react";
import type { ReactNode } from "react";
import css from "./ui.module.css";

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
