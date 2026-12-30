import { ActionIcon, Button } from "@mantine/core";
import { IconX } from "@tabler/icons-react";
import { useState, type ReactNode } from "react";
import { DiscardDialog, RestartDialog } from "./ConfigurationDialogs";
import { C, closeRestartNote } from "./lib/configuration";
import { count, named, shortList } from "./lib/differences";
import css from "./shell.module.css";
import { clock, useElapsed } from "./ui/Elapsed";
import type { Tone } from "./ui/StatusBadge";

export const BAR_HEIGHT = 36;

export const barShown = () => C.restart.state !== "no" || !!C.value?.restartPending || !!C.value?.problem;

function Bar({ tone, actions, children }: { tone: Tone; actions?: ReactNode; children: ReactNode }) {
  return (
    <div className={css.bar} data-tone={tone} role="status" style={{ height: BAR_HEIGHT }}>
      <div className={css.barText}>{children}</div>
      {actions}
    </div>
  );
}

function RestartingBar() {
  const seconds = useElapsed(C.restart.since);
  if (seconds > 120) {
    return (
      <Bar tone="error">
        The server has not come back after two minutes. Look at its log on the server (journalctl -u coagent for a systemd service)
      </Bar>
    );
  }
  return (
    <Bar tone="busy">
      <span className={css.spinner} aria-hidden />
      <b>Restarting… {clock(seconds)}</b>
      <span>This takes up to a minute; the page goes on by itself.</span>
    </Bar>
  );
}

function PendingBar() {
  const [dialog, setDialog] = useState<"restart" | "discard" | null>(null);
  const names = (C.value?.pending ?? []).map(named);
  const discard = C.value?.inUse && C.value.restartPending ? (
    <Button size="compact-xs" variant="subtle" onClick={() => setDialog("discard")}>
      Discard changes
    </Button>
  ) : null;
  const discarding = dialog === "discard" ? <DiscardDialog onClose={() => setDialog(null)} /> : null;
  if (C.value?.problem) {
    return (
      <Bar tone="error" actions={discard}>
        <b>The server cannot start with config.yaml and the secrets file as they are:</b>
        <span title={C.value.problem}>{C.value.problem}</span>
        {discarding}
      </Bar>
    );
  }
  return (
    <Bar
      tone="attention"
      actions={
        <>
          {discard}
          <Button size="compact-xs" variant="default" onClick={() => setDialog("restart")}>
            Restart…
          </Button>
        </>
      }
    >
      <b>{names.length ? `${count(names.length, "change")} ${names.length === 1 ? "waits" : "wait"} for a restart:` : "Changes in config.yaml wait for a restart."}</b>
      <span title={names.join(", ")}>{shortList(names)}</span>
      {dialog === "restart" ? <RestartDialog onClose={() => setDialog(null)} /> : null}
      {discarding}
    </Bar>
  );
}

/** Stands under the header of every page while the saved configuration is not the one in use. */
export function ConfigurationBar() {
  if (!barShown()) return null;
  if (C.restart.state === "running") return <RestartingBar />;
  if (C.restart.state === "done") {
    const changes = C.restart.changes.length;
    return (
      <Bar
        tone="ok"
        actions={
          <ActionIcon size="sm" aria-label="Close" onClick={closeRestartNote}>
            <IconX size={14} stroke={1.5} />
          </ActionIcon>
        }
      >
        <b>Restarted.</b>
        <span>{changes ? `${count(changes, "change")} ${changes === 1 ? "is" : "are"} in use.` : "The changes are in use."}</span>
      </Bar>
    );
  }
  return <PendingBar />;
}
