import { Alert, Loader, type AlertProps } from "@mantine/core";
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

/** Fills a card that has nothing to show and says why. */
export function Empty({ icon: EmptyIcon, children }: { icon: Icon; children: ReactNode }) {
  return (
    <div className={css.state}>
      <div className={css.stateIcon}>
        <EmptyIcon size={20} stroke={1.5} aria-hidden />
      </div>
      {children}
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
