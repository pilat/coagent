import { Button, Group, Modal } from "@mantine/core";
import type { FormEvent, ReactNode } from "react";
import { restarting } from "../lib/configuration";
import { ErrorNote } from "./States";

type DialogProps = {
  opened: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
};

/** A short form over the page; closing it gives the focus back to where it was. */
export function FormDialog({ opened, title, onClose, children }: DialogProps) {
  return (
    <Modal opened={opened} onClose={onClose} title={title} closeButtonProps={{ "aria-label": "Close" }}>
      {children}
    </Modal>
  );
}

type FormProps = {
  submitLabel: string;
  busy: boolean;
  ready?: boolean;
  error: string;
  onSubmit: () => void;
  onCancel: () => void;
  children: ReactNode;
};

export function DialogForm({ submitLabel, busy, ready = true, error, onSubmit, onCancel, children }: FormProps) {
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !busy && !restarting()) onSubmit();
  };
  return (
    <form onSubmit={submit}>
      {children}
      {error ? <ErrorNote mt="sm">{error}</ErrorNote> : null}
      <Group justify="flex-end" gap="sm" mt="lg">
        <Button variant="default" disabled={busy} onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" loading={busy} disabled={!ready || restarting()}>
          {submitLabel}
        </Button>
      </Group>
    </form>
  );
}
