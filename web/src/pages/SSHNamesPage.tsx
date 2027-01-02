import { Button, Group, Text } from "@mantine/core";
import { IconPlus, IconServer } from "@tabler/icons-react";
import { useState } from "react";
import { C, changeConfiguration, restarting, retryConfiguration, useConfigurationAct, useRowChange } from "../lib/configuration";
import { Change } from "../lib/differences";
import { canUseSSHName, CHECK_ANSWER, checkCommand, sshNameRows, type SSHNameRow } from "../lib/sshNames";
import { Card } from "../ui/Card";
import { ConfirmDialog, DialogList } from "../ui/ConfirmDialog";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { PendingTag } from "../ui/PendingTag";
import { Empty, Loading, RowRefusal } from "../ui/States";
import { StatusBadge } from "../ui/StatusBadge";
import { MonoValue } from "../ui/Values";
import { EntryMenu } from "./EntryMenu";
import css from "./pages.module.css";
import { SSHNameForm } from "./SSHNameForm";

/** The server tries no login, so this never says that one works. */
function Login({ learnt, change }: Pick<SSHNameRow, "learnt" | "change">) {
  if (!learnt) {
    return (
      <Text size="sm" c="dimmed">
        Known after the restart
      </Text>
    );
  }
  if (learnt.problem) {
    return (
      <div className={css.sshProblem}>
        <StatusBadge word="Not usable in boxes" tone="error" />
        <div>When the server started, ssh could not read its settings:</div>
        <code>{learnt.problem}</code>
        {change !== Change.REMOVED ? <div>Correct this on the server's machine, then restart coagent.</div> : null}
      </div>
    );
  }
  return (
    <>
      <MonoValue>{learnt.user}</MonoValue> on port {learnt.port}
    </>
  );
}

function NameCell({ name, change, learnt }: SSHNameRow) {
  const removed = change === Change.REMOVED;
  const label = removed && !canUseSSHName(learnt) ? "Removed after the restart" : undefined;
  return (
    <Group gap="sm">
      <Text span size="sm" ff="monospace" className={removed ? `${css.sshName} ${css.gone}` : css.sshName}>
        {name}
      </Text>
      {change ? <PendingTag change={change}>{label}</PendingTag> : null}
    </Group>
  );
}

type TableProps = {
  rows: SSHNameRow[];
  refused: { key: string; text: string };
  onClear: () => void;
  onRemove: (name: string) => void;
  onKeep: (name: string) => void;
};

export function SSHNameTable({ rows, refused, onClear, onRemove, onKeep }: TableProps) {
  return (
    <DataTable<SSHNameRow>
      rows={rows}
      rowKey={(row) => row.name}
      hold={{ view: "ssh names", current: (row) => sshNameRows().find((now) => now.name === row.name) ?? row }}
      rowNote={(row) => (refused.text && refused.key === row.name ? <RowRefusal text={refused.text} onClose={onClear} /> : null)}
      columns={[
        {
          title: "Name",
          width: "38%",
          cell: (row) => <NameCell {...row} />,
        },
        { title: "Logs in as", cell: ({ learnt, change }) => <Login learnt={learnt} change={change} /> },
        {
          title: "",
          right: true,
          width: 60,
          cell: ({ name, change }) => (
            <EntryMenu name={name} removed={change === Change.REMOVED} onRemove={onRemove} onKeep={onKeep} />
          ),
        },
      ]}
    />
  );
}

function RemoveSSHName({ name, onClose }: { name: string; onClose: () => void }) {
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "removeBoxSshName", value: name }, revision),
    onClose,
  );
  const used = canUseSSHName(C.value?.sshNames.find((entry) => entry.name === name));
  return (
    <ConfirmDialog
      opened
      title={`Remove the SSH name ${name}?`}
      confirm="Remove SSH name"
      destructive
      busy={busy}
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      <DialogList
        label="Lost"
        strong
        items={[used ? "Programs in the boxes can no longer use it after the restart" : "Nothing yet: boxes do not use this name"]}
      />
      <DialogList label="Stays" items={["SSH settings and keys on the server's machine"]} />
    </ConfirmDialog>
  );
}

/** What the operator does on the server's machine; nothing here connects to another one. */
function CheckHint() {
  return (
    <div className={css.footnote}>
      <div>
        <b>Check a name on the server's machine.</b> Its host key must be known, and its key must work without a prompt. As the
        user coagent runs as, replace NAME and run:
      </div>
      <div className={css.command}>
        <MonoValue copy="Copy command">{checkCommand("NAME")}</MonoValue>
      </div>
      <div>
        {CHECK_ANSWER} After changing SSH settings, run{" "}
        <MonoValue copy="Copy command">coagent restart</MonoValue>
      </div>
    </div>
  );
}

export function SSHNamesPage() {
  const [adding, setAdding] = useState(false);
  const [removed, setRemoved] = useState("");
  const { refused, change, clear } = useRowChange();
  const rows = sshNameRows();
  const add = (
    <Button leftSection={<IconPlus size={14} stroke={2} />} disabled={restarting()} onClick={() => setAdding(true)}>
      Add SSH name
    </Button>
  );
  return (
    <Page
      title="SSH names"
      failed={C.error ? { what: "the SSH names", reason: C.error, onRetry: retryConfiguration } : null}
      description="Programs in a box reach these machines with plain ssh. The server logs in for them, so no key enters a box."
      actions={rows.length ? add : null}
    >
      {C.value ? (
        <Card flush>
          {rows.length ? (
            <SSHNameTable
              rows={rows}
              refused={refused}
              onClear={clear}
              onRemove={setRemoved}
              onKeep={(name) => void change(name, { case: "addBoxSshName", value: name })}
            />
          ) : (
            <Empty icon={IconServer} action={add}>
              No SSH names yet. Add a machine that this server can already log in to without a prompt.
            </Empty>
          )}
        </Card>
      ) : null}
      {!C.value && !C.error ? <Card flush><Loading /></Card> : null}
      {rows.length ? <CheckHint /> : null}
      {adding ? <SSHNameForm onClose={() => setAdding(false)} /> : null}
      {removed ? <RemoveSSHName name={removed} onClose={() => setRemoved("")} /> : null}
    </Page>
  );
}
