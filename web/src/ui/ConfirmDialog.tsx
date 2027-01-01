import { Button, Checkbox, Group, Modal, Text } from "@mantine/core";
import { useState, type ReactNode } from "react";
import { restarting } from "../lib/configuration";
import { ReturnFocus } from "./ReturnFocus";
import { ErrorNote } from "./States";
import css from "./states.module.css";

/** The consequences of an act under one word. */
export function DialogList({ label, items, strong, foot }: { label: string; items: ReactNode[]; strong?: boolean; foot?: string }) {
  return (
    <div className={css.dialogList} data-strong={strong || undefined}>
      <div>{label}</div>
      <div>
        <ul>{items.map((item, index) => <li key={index}>{item}</li>)}</ul>
        {foot ? <div>{foot}</div> : null}
      </div>
    </div>
  );
}

type Props = {
  opened: boolean;
  /** A question that names its object. */
  title: string;
  children: ReactNode;
  /** The act in words, on its button. */
  confirm?: string;
  destructive?: boolean;
  /** Required acknowledgement for an act that cannot be undone. */
  tick?: string;
  /** The server has not answered yet; until then nothing closes the dialog. */
  busy?: boolean;
  /** The body explains why this act is unavailable. */
  blocked?: boolean;
  /** Why the server refused. */
  error?: string;
  /** Only forgetting this browser's token is available while the server restarts. */
  allowDuringRestart?: boolean;
  onConfirm?: () => void;
  onClose: () => void;
};

/** Asks before an act and stays until the caller, who knows the answer, closes it. */
export function ConfirmDialog(props: Props) {
  if (props.tick) return <TickedDialog {...props} />;
  return dialog(props, true);
}

function TickedDialog(props: Props) {
  const [ticked, setTicked] = useState(false);
  return dialog(props, ticked, setTicked);
}

function dialog(props: Props, ticked: boolean, onTick?: (ticked: boolean) => void) {
  const { opened, title, children, confirm, destructive, tick, busy, blocked, error, onConfirm, onClose } = props;
  const waiting = restarting() && !props.allowDuringRestart;
  const off = !!blocked || waiting || (!!tick && !ticked);
  const close = () => {
    if (!busy) onClose();
  };
  const send = () => {
    if (!busy && !off) onConfirm?.();
  };
  return (
    <Modal opened={opened} onClose={close} title={title} closeButtonProps={{ "aria-label": "Close" }} returnFocus={false}>
      <div className={css.dialogBody}>
        <ReturnFocus />
        {children}
        {tick ? <Checkbox label={tick} checked={ticked} disabled={busy} onChange={(e) => onTick?.(e.currentTarget.checked)} /> : null}
        {error ? <ErrorNote>{error}</ErrorNote> : null}
        {waiting ? <Text size="xs" c="dimmed">The server is restarting. Wait until it is available again.</Text> : null}
      </div>
      <Group justify="flex-end" gap="sm" mt="lg">
        <Button variant="default" data-autofocus disabled={busy} onClick={close}>
          {confirm ? "Cancel" : "Close"}
        </Button>
        {confirm ? <Button color={destructive ? "red.8" : undefined} loading={busy} disabled={off} onClick={send}>
          {confirm}
        </Button> : null}
      </Group>
    </Modal>
  );
}
