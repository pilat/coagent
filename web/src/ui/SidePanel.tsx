import { Button, CloseButton, Drawer } from "@mantine/core";
import { useState, type FormEvent, type ReactNode } from "react";
import { restarting } from "../lib/configuration";
import { ReturnFocus } from "./ReturnFocus";
import { ErrorNote } from "./States";
import css from "./panel.module.css";

/** For every form that changes config.yaml. */
export const SAVED_NOTE = "Saved to config.yaml. The server uses it after a restart.";

type PanelProps = {
  opened: boolean;
  onClose: () => void;
  title: string;
  /** A stray outside click must not throw away typed text. */
  keepOnClickOutside?: boolean;
  children: ReactNode;
};

/** Keeps the drawing usable beside the selected block's settings. */
export function PanelBeside({ onClose, title, foot, children }: Omit<PanelProps, "opened"> & { foot?: ReactNode }) {
  return (
    <aside className={css.beside} aria-label={title} tabIndex={-1}>
      <div className={css.besideHead}>
        <h2 className={css.besideTitle}>{title}</h2>
        <CloseButton aria-label="Close" onClick={onClose} />
      </div>
      <div className={css.fields}>{children}</div>
      {foot ? <div className={css.formFoot}>{foot}</div> : null}
    </aside>
  );
}

export function SidePanel({ opened, onClose, title, keepOnClickOutside, children }: PanelProps) {
  return (
    <Drawer
      opened={opened}
      onClose={onClose}
      title={title}
      position="right"
      size="30rem"
      closeOnClickOutside={!keepOnClickOutside}
      closeButtonProps={{ "aria-label": "Close" }}
      classNames={{ content: css.panelContent, body: css.panelBody }}
      returnFocus={false}
    >
      <ReturnFocus />
      {children}
    </Drawer>
  );
}

type FormProps = Omit<PanelProps, "keepOnClickOutside"> & {
  submitLabel?: string;
  ready: boolean;
  busy: boolean;
  error: string;
  /** Something was typed that closing loses; the form then asks first. */
  dirty?: boolean;
  /** One line above the buttons: when what is saved counts. */
  note?: string;
  /** An optional action before Cancel and Save. */
  footStart?: ReactNode;
  /** The answer of the form's secondary act, above the buttons. */
  status?: ReactNode;
  onSubmit: () => void;
};

type LeaveProps = { asking: boolean; onAsk: (asking: boolean) => void };

function LeaveQuestion({ onKeep, onDiscard }: { onKeep: () => void; onDiscard: () => void }) {
  return (
    <div className={css.formFoot} role="alertdialog" aria-label="Discard what you typed?">
      <span className={css.formQuestion}>Discard what you typed?</span>
      <Button variant="default" autoFocus onClick={onKeep}>
        Keep editing
      </Button>
      <Button color="red.8" onClick={onDiscard}>
        Discard
      </Button>
    </div>
  );
}

export function FormPanel({
  submitLabel, ready, busy, error, dirty, note, footStart, status, asking = false, onAsk = () => {}, onSubmit, children, ...panel
}: FormProps & LeaveProps) {
  const close = () => {
    if (busy) return;
    if (dirty) onAsk(true);
    else panel.onClose();
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !busy && !asking && !restarting()) onSubmit();
  };
  return (
    <SidePanel {...panel} onClose={close} keepOnClickOutside={dirty}>
      <form className={css.form} onSubmit={submit}>
        <fieldset className={css.fields} disabled={busy}>
          {children}
          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </fieldset>
        {status ? <div className={css.formStatus}>{status}</div> : null}
        {note ? <div className={css.formNote}>{note}</div> : null}
        {asking ? (
          <LeaveQuestion onKeep={() => onAsk(false)} onDiscard={panel.onClose} />
        ) : (
          <div className={css.formFoot}>
            {footStart ? <div className={css.footStart}>{footStart}</div> : null}
            <Button variant="default" disabled={busy} onClick={close}>Cancel</Button>
            {submitLabel ? (
              <Button type="submit" disabled={!ready || restarting()} loading={busy}>{submitLabel}</Button>
            ) : null}
          </div>
        )}
      </form>
    </SidePanel>
  );
}

/** A form in a side panel. The fields scroll, the buttons stay; the caller keeps what was typed. */
export function SidePanelForm(props: FormProps) {
  const [asking, setAsking] = useState(false);
  return <FormPanel {...props} asking={asking} onAsk={setAsking} />;
}
