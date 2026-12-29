import { Button, Drawer } from "@mantine/core";
import type { FormEvent, ReactNode } from "react";
import { ErrorNote } from "./States";
import css from "./panel.module.css";

type PanelProps = {
  opened: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
};

export function SidePanel({ opened, onClose, title, children }: PanelProps) {
  return (
    <Drawer
      opened={opened}
      onClose={onClose}
      title={title}
      position="right"
      size="30rem"
      closeButtonProps={{ "aria-label": "Close" }}
      classNames={{ content: css.panelContent, body: css.panelBody }}
    >
      {children}
    </Drawer>
  );
}

type FormProps = PanelProps & {
  submitLabel: string;
  ready: boolean;
  busy: boolean;
  error: string;
  onSubmit: () => void;
};

/** A form in a side panel. The fields scroll, the buttons stay; the caller keeps what was typed. */
export function SidePanelForm({ submitLabel, ready, busy, error, onSubmit, children, ...panel }: FormProps) {
  const close = () => {
    if (!busy) panel.onClose();
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !busy) onSubmit();
  };
  return (
    <SidePanel {...panel} onClose={close}>
      <form className={css.form} onSubmit={submit}>
        <fieldset className={css.fields} disabled={busy}>
          {children}
          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </fieldset>
        <div className={css.formFoot}>
          <Button variant="default" disabled={busy} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" disabled={!ready} loading={busy}>
            {submitLabel}
          </Button>
        </div>
      </form>
    </SidePanel>
  );
}
