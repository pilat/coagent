import { Text } from "@mantine/core";
import { C, closeRollbackNote, discardChanges, restartServer, restarting, useConfigurationAct } from "./lib/configuration";
import { Kind, count, described, named } from "./lib/differences";
import { listedSessions } from "./lib/sessionRows";
import css from "./shell.module.css";
import { ConfirmDialog, DialogList } from "./ui/ConfirmDialog";
import { RunLink } from "./ui/RunLink";
import { Note } from "./ui/States";
import { MonoValue } from "./ui/Values";

const SHOWN_RUNS = 5;

export function RestartDialog({ onClose }: { onClose: () => void }) {
  const { busy, refusal, run: restart } = useConfigurationAct(restartServer, onClose);
  const pending = C.value?.pending ?? [];
  const working = listedSessions([], "working");
  const more = working.length - SHOWN_RUNS;
  return (
    <ConfirmDialog
      opened
      title="Restart the server?"
      confirm="Restart"
      busy={busy}
      error={refusal?.text}
      onConfirm={() => void restart()}
      onClose={onClose}
    >
      <DialogList
        label="Will take effect"
        items={pending.length ? pending.map(described) : ["what config.yaml says now"]}
      />
      {working.length ? (
        <DialogList
          label="Interrupted"
          items={[
            ...working.slice(0, SHOWN_RUNS).map((run) => <RunLink run={run} withProject onFollow={onClose} />),
            ...(more > 0 ? [`and ${more} more`] : []),
          ]}
        />
      ) : null}
      <div>
        {working.length ? "Each run repeats nothing and goes on by itself after the restart. " : "No run is working. "}
        Commands and background processes in the boxes stop. The server is away for up to a minute.
      </div>
    </ConfirmDialog>
  );
}

export function DiscardDialog({ onClose }: { onClose: () => void }) {
  const { busy, refusal, run } = useConfigurationAct(discardChanges, onClose);
  const pending = C.value?.pending ?? [];
  const broken = !!C.value?.problem;
  const byHand = broken || pending.some(({ kind }) => kind === Kind.OTHER);
  return (
    <ConfirmDialog
      opened
      title={broken ? "Discard everything changed since the last start?" : `Discard ${count(pending.length, "change")}?`}
      confirm="Discard changes"
      destructive
      busy={busy}
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      <div>config.yaml goes back to what the server uses now. Nothing restarts.</div>
      <DialogList label="Lost" strong items={broken ? ["every change of config.yaml since the server started"] : pending.map(described)} />
      <Text size="xs" c="dimmed">
        {byHand ? "This includes edits made by hand on the server. " : ""}
        The file as it is now stays beside it as config.yaml.bak with the time.
      </Text>
    </ConfirmDialog>
  );
}

/** After a start that refused the changes: they are gone from the file, and the operator must hear it. */
export function RollbackNote() {
  if (!C.value?.rolledBack || C.rollbackClosed || restarting()) return null;
  const refused = C.value.refused.map(named);
  return (
    <div className={css.rollback}>
      <Note
        tone="error"
        title="The restart failed. Your last changes are not in use and are no longer in config.yaml."
        onClose={closeRollbackNote}
      >
        {refused.length ? <div>Not applied: {refused.join(", ")}.</div> : null}
        <div>
          The server runs with the configuration it had before. Its log says why: <MonoValue>journalctl -u coagent</MonoValue>{" "}
          for a systemd service. Then make the changes again; the refused file is kept as{" "}
          <MonoValue>config.yaml.refused</MonoValue>.
        </div>
      </Note>
    </div>
  );
}
