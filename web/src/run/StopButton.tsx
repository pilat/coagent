import { ActionIcon, Button, Tooltip } from "@mantine/core";
import { IconPlayerStopFilled } from "@tabler/icons-react";
import { useEffect, useState } from "react";
import { sessions } from "../lib/client";
import { restarting } from "../lib/configuration";
import type { Root } from "../lib/store";
import { useAct } from "./RunActions";
import css from "./run.module.css";

// A run that found new work at once is still Working; the button must then work again.
const PATIENCE_MS = 10_000;

type Props = { root: Root; inRow?: boolean };

/** Shown only while the run works, so its loader ends when the run has stopped. A refusal floats beside it. */
export function StopButton({ root, inRow }: Props) {
  const { act, error } = useAct();
  const [pressed, setPressed] = useState(false);
  useEffect(() => {
    if (!pressed) return;
    const timer = window.setTimeout(() => setPressed(false), PATIENCE_MS);
    return () => window.clearTimeout(timer);
  }, [pressed]);
  const stop = async () => {
    if (restarting()) return;
    setPressed(true);
    if (!(await act(() => sessions.stopSession({ sessionId: root.id })))) setPressed(false);
  };
  const loading = pressed || root.status === "stopping";
  return (
    <Tooltip
      multiline
      maw={320}
      c={error ? "var(--ui-tone-error)" : undefined}
      opened={error ? true : undefined}
      label={error ? `Not stopped: ${error}` : "Stop the current work. The run stays open."}
    >
      {inRow ? (
        <ActionIcon
          className={css.rowStop}
          size={26}
          aria-label="Stop"
          loading={loading}
          disabled={restarting()}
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
          disabled={restarting()}
          onClick={() => void stop()}
        >
          Stop
        </Button>
      )}
    </Tooltip>
  );
}
