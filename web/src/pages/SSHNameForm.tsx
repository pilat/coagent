import { Text, TextInput } from "@mantine/core";
import { useState } from "react";
import { C, changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { CHECK_ANSWER, checkCommand } from "../lib/sshNames";
import { showRow } from "../ui/DataTable";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { MonoValue } from "../ui/Values";
import css from "./pages.module.css";

/** Adds a name; the server decides whether it is one. */
export function SSHNameForm({ onClose }: { onClose: () => void }) {
  const [text, setText] = useState("");
  const name = text.trim();
  const { busy, refusal, run, clear } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "addBoxSshName", value: name }, revision),
    () => {
      onClose();
      showRow(name);
    },
  );
  const listed = !!C.value?.saved?.boxSshNames.includes(name);
  const general = refusal?.stale || refusal?.general;
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title="Add an SSH name"
      submitLabel="Save"
      ready={!!name && !listed}
      dirty={!!name}
      busy={busy}
      error={general ? refusal.text : ""}
      note={SAVED_NOTE}
      onSubmit={() => void run()}
    >
      <TextInput
        label="Name"
        description="What you type after ssh on the server's machine: a Host of ~/.ssh/config or a host name, without a user or port."
        placeholder="nas"
        error={listed ? `${name} is already added.` : general ? undefined : refusal?.text}
        value={text}
        onChange={(e) => {
          setText(e.currentTarget.value);
          clear();
        }}
        data-autofocus
      />
      <Text size="sm">
        Programs in every box will be able to do whatever this account can do on that machine. Do not add the server's own
        machine.
      </Text>
      <div>
        <div className={css.fieldLabel}>Prepare on the server's machine</div>
        <ul className={css.needs}>
          <li>ssh finds the machine by this name.</li>
          <li>You have connected once and accepted its host key.</li>
          <li>The key works without a prompt or a touch.</li>
          <li>A Git host has User git in ~/.ssh/config.</li>
        </ul>
      </div>
      <div>
        <div className={css.fieldLabel}>To check, run this as the user coagent runs as:</div>
        <MonoValue copy="Copy command">{checkCommand(name)}</MonoValue>
        <Text size="xs" c="dimmed" mt={6}>
          {CHECK_ANSWER}
        </Text>
      </div>
    </SidePanelForm>
  );
}
