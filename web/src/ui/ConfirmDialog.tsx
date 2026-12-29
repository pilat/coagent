import { Button, Group, Modal } from "@mantine/core";
import type { ReactNode } from "react";
import { ErrorNote } from "./States";
import css from "./ui.module.css";

type Props = {
  opened: boolean;
  /** A question that names its object. */
  title: string;
  children: ReactNode;
  /** The act in words, on its button. */
  confirm: string;
  destructive?: boolean;
  /** The server has not answered yet; until then nothing closes the dialog. */
  busy?: boolean;
  /** Why the server refused. */
  error?: string;
  onConfirm: () => void;
  onClose: () => void;
};

/** Asks before an act and stays until the caller, who knows the answer, closes it. */
export function ConfirmDialog(props: Props) {
  const { opened, title, children, confirm, destructive, busy, error, onConfirm, onClose } = props;
  const close = () => {
    if (!busy) onClose();
  };
  const send = () => {
    if (!busy) onConfirm();
  };
  return (
    <Modal opened={opened} onClose={close} title={title} closeButtonProps={{ "aria-label": "Close" }}>
      <div className={css.dialogBody}>
        {children}
        {error ? <ErrorNote>{error}</ErrorNote> : null}
      </div>
      <Group justify="flex-end" gap="sm" mt="lg">
        <Button variant="default" data-autofocus disabled={busy} onClick={close}>
          Cancel
        </Button>
        <Button color={destructive ? "red.8" : undefined} loading={busy} onClick={send}>
          {confirm}
        </Button>
      </Group>
    </Modal>
  );
}
