import { Button, Drawer } from "@mantine/core";
import type { FormEvent, ReactNode } from "react";
import { ErrorNote } from "./States";
import css from "./ui.module.css";

type PanelProps = {
  opened: boolean;
  onClose: () => void;
  title: string;
  /** Leaves the page beside it usable: no overlay, no focus trap. */
  beside?: boolean;
  children: ReactNode;
};

export function SidePanel({ opened, onClose, title, beside = false, children }: PanelProps) {
  return (
    <Drawer
      opened={opened}
      onClose={onClose}
      title={title}
      position="right"
      size="30rem"
      withOverlay={!beside}
      lockScroll={!beside}
      trapFocus={!beside}
      closeButtonProps={{ "aria-label": "Close" }}
      classNames={{ content: css.panelContent, body: css.panelBody }}
    >
      {children}
    </Drawer>
  );
}

type FormProps = Omit<PanelProps, "beside"> & {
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
        <div className={css.fields}>
          {children}
          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </div>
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
