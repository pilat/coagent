import { ActionIcon, Anchor, Button, Group, Menu } from "@mantine/core";
import { IconArrowBackUp, IconDots, IconKey, IconPencil, IconPlus, IconTrash } from "@tabler/icons-react";
import { useRef, useState } from "react";
import { secretRows, usedHosts, type SecretHost, type SecretRow } from "../lib/boxSecrets";
import { C, changeConfiguration, retryConfiguration, restarting, useConfigurationAct, useRowChange } from "../lib/configuration";
import { Change } from "../lib/differences";
import { Card } from "../ui/Card";
import { ConfirmDialog, DialogList } from "../ui/ConfirmDialog";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { PendingTag } from "../ui/PendingTag";
import { ReplaceValueHint } from "../ui/SecretNameSelect";
import { Empty, Loading, RowRefusal } from "../ui/States";
import { Tag } from "../ui/Values";
import css from "./pages.module.css";
import { SecretForm } from "./SecretForm";

type RowActs = Record<"onEdit" | "onRemove" | "onKeep", (name: string) => void>;

function SecretName({ row, onEdit }: { row: SecretRow } & Pick<RowActs, "onEdit">) {
  const gone = row.change === Change.REMOVED;
  return (
    <Group gap="sm">
      {gone ? (
        <span className={css.gone}>{row.name}</span>
      ) : (
        <Anchor component="button" type="button" c="var(--ui-text)" ff="monospace" size="sm" onClick={() => onEdit(row.name)}>
          {row.name}
        </Anchor>
      )}
      {row.change ? <PendingTag change={row.change} /> : null}
    </Group>
  );
}

function HostTag({ host, change }: SecretHost) {
  if (change === "added") return <PendingTag>{host}</PendingTag>;
  return <Tag>{change === "removed" ? <span className={css.gone}>{host}</span> : host}</Tag>;
}

function SecretMenu({ row, onEdit, onRemove, onKeep }: { row: SecretRow } & RowActs) {
  const button = useRef<HTMLButtonElement>(null);
  const ask = (act: (name: string) => void) => {
    button.current?.focus();
    act(row.name);
  };
  return (
    <Menu position="bottom-end">
      <Menu.Target>
        <ActionIcon ref={button} aria-label={`Actions on ${row.name}`} disabled={restarting()}>
          <IconDots size={16} stroke={1.5} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        {row.change === Change.REMOVED ? (
          <Menu.Item leftSection={<IconArrowBackUp size={14} stroke={1.5} />} onClick={() => onKeep(row.name)}>
            Keep it
          </Menu.Item>
        ) : (
          <>
            <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={() => ask(onEdit)}>
              Change hosts…
            </Menu.Item>
            <Menu.Item color="red" leftSection={<IconTrash size={14} stroke={1.5} />} onClick={() => ask(onRemove)}>
              Remove…
            </Menu.Item>
          </>
        )}
      </Menu.Dropdown>
    </Menu>
  );
}

type TableProps = RowActs & { rows: SecretRow[]; refused: { key: string; text: string }; onClear: () => void };

export function SecretTable({ rows, refused, onClear, ...acts }: TableProps) {
  return (
    <DataTable<SecretRow>
      rows={rows}
      rowKey={(row) => row.name}
      hold={{ view: "secrets", current: (row) => secretRows().find((now) => now.name === row.name) ?? row }}
      rowNote={(row) => (refused.text && refused.key === row.name ? <RowRefusal text={refused.text} onClose={onClear} /> : null)}
      columns={[
        { title: "Name", width: "38%", cell: (row) => <SecretName row={row} onEdit={acts.onEdit} /> },
        {
          title: "Sent only to",
          cell: ({ hosts }) => (
            <Group gap={6}>
              {hosts.map((entry) => (
                <HostTag key={entry.host} {...entry} />
              ))}
            </Group>
          ),
        },
        { title: "", right: true, width: 60, cell: (row) => <SecretMenu row={row} {...acts} /> },
      ]}
    />
  );
}

function RemoveSecret({ name, onClose }: { name: string; onClose: () => void }) {
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "removeBoxSecret", value: name }, revision),
    onClose,
  );
  return (
    <ConfirmDialog
      opened
      title={`Remove the secret ${name}?`}
      confirm="Remove secret"
      destructive
      busy={busy}
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      <DialogList label="Lost" strong items={[`Programs in the boxes can no longer use ${name}`]} />
      <DialogList label="Stays" items={["Its value in the secrets file on the server"]} />
      <div>{C.value?.inUse?.boxSecrets.some((secret) => secret.name === name) ? "Boxes can use it until the restart." : "This secret is not in use yet."}</div>
    </ConfirmDialog>
  );
}

export function SecretsPage() {
  const [edited, setEdited] = useState<{ name?: string } | null>(null);
  const [removed, setRemoved] = useState("");
  const { refused, change, clear } = useRowChange();
  const rows = secretRows();
  const add = (
    <Button leftSection={<IconPlus size={14} stroke={2} />} disabled={restarting()} onClick={() => setEdited({})}>
      Add secret
    </Button>
  );
  return (
    <Page
      title="Secrets"
      failed={C.error ? { what: "the secrets", reason: C.error, onRetry: retryConfiguration } : null}
      description="A program in a box gets a virtual key for each secret, never its value. The server puts the value into requests to the hosts listed here, and to no other host."
      actions={rows.length ? add : null}
    >
      {C.value ? (
        <Card flush>
          {rows.length ? (
            <SecretTable
              rows={rows}
              refused={refused}
              onClear={clear}
              onEdit={(name) => setEdited({ name })}
              onRemove={setRemoved}
              onKeep={(name) => void change(name, { case: "putBoxSecret", value: { name, hosts: usedHosts(name) } })}
            />
          ) : (
            <Empty icon={IconKey} action={add}>
              No secrets yet. Add one so that programs in the boxes can call a service with a key they never see.
            </Empty>
          )}
        </Card>
      ) : null}
      {!C.value && !C.error ? <Card flush><Loading /></Card> : null}
      {rows.length ? <div className={css.footnote}><ReplaceValueHint /></div> : null}
      {edited ? <SecretForm name={edited.name} onClose={() => setEdited(null)} /> : null}
      {removed ? <RemoveSecret name={removed} onClose={() => setRemoved("")} /> : null}
    </Page>
  );
}
