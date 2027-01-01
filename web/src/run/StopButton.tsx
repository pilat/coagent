import { ActionIcon, Button, Tooltip } from "@mantine/core";
import { IconPlayerStopFilled } from "@tabler/icons-react";
import { useEffect, useRef, useState } from "react";
import { pipelines, sessions } from "../lib/client";
import { restarting } from "../lib/configuration";
import type { Root } from "../lib/store";
import { useAct } from "./RunActions";
import css from "./run.module.css";

// A run that found new work at once is still Working; the button must then work again.
const PATIENCE_MS = 10_000;

type Props = { inRow?: boolean; label?: string; hint?: string; blocked?: boolean } & (
  { root: Root; runId?: never; onStopped?: never } |
  { runId: bigint; root?: never; onStopped: () => void }
);

/** Shown only while the run works, so its loader ends when the run has stopped. A refusal floats beside it. */
export function StopButton({ root, runId, inRow, onStopped, label = "Stop", hint, blocked }: Props) {
  const { act, error } = useAct();
  const [pressed, setPressed] = useState(false);
  const pending = useRef(false);
  useEffect(() => {
    if (!pressed) return;
    const timer = window.setTimeout(() => setPressed(false), PATIENCE_MS);
    return () => window.clearTimeout(timer);
  }, [pressed]);
  const stop = async () => {
    if (pending.current || pressed || blocked || restarting()) return;
    pending.current = true;
    setPressed(true);
    const stopped = await act(() => root
      ? sessions.stopSession({ sessionId: root.id })
      : pipelines.stopRun({ runId }));
    pending.current = false;
    if (stopped) onStopped?.();
    else setPressed(false);
  };
  const loading = pressed || root?.status === "stopping";
  return (
    <Tooltip
      multiline
      maw={320}
      c={error ? "var(--ui-tone-error)" : undefined}
      opened={error ? true : undefined}
      label={error ? `Not stopped: ${error}` : hint ?? (root
        ? "Stop the current work. The session stays open."
        : "Stop the run and its blocks.")}
    >
      {inRow ? (
        <ActionIcon
          className={css.rowStop}
          size={26}
          aria-label={label}
          loading={loading}
          disabled={blocked || restarting()}
          // The second click can hit the next run after the first leaves Working.
          onClick={(event) => event.detail <= 1 && void stop()}
        >
          <IconPlayerStopFilled size={14} />
        </ActionIcon>
      ) : (
        <Button
          color="red"
          variant="light"
          leftSection={<IconPlayerStopFilled size={13} />}
          loading={loading}
          disabled={blocked || restarting()}
          onClick={() => void stop()}
        >
          {label}
        </Button>
      )}
    </Tooltip>
  );
}
