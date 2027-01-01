import { ActionIcon, Menu, TextInput } from "@mantine/core";
import { IconCircleX, IconDots, IconHierarchy2, IconPencil } from "@tabler/icons-react";
import { useRef, useState } from "react";
import { handleApiError, sessions } from "../lib/client";
import { sessionName } from "../lib/sessionRows";
import { refreshList, S, type Root } from "../lib/store";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { DialogForm, FormDialog } from "../ui/FormDialog";

export type Act = (call: () => Promise<unknown>) => Promise<boolean>;

/** Makes a call and reads the runs again; gives the refusal, empty when the server took it. */
async function attempt(call: () => Promise<unknown>): Promise<string> {
  try {
    await call();
    refreshList(0);
    return "";
  } catch (err) {
    return handleApiError(err);
  }
}

export function useAct(): { act: Act; error: string; busy: boolean } {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const act: Act = async (call) => {
    setError("");
    setBusy(true);
    const refusal = await attempt(call);
    setBusy(false);
    setError(refusal);
    return !refusal;
  };
  return { act, error, busy };
}

type Topic = "rename" | "orchestrator" | "kill";

type Asked = { root: Root; topic: Topic; opened: boolean; revision: number; busy: boolean; error: string };

/** What is asked about which run. A list holds it, not the row: a row can leave the list while the dialog is open. */
export function useRunQuestion() {
  const [asked, setAsked] = useState<Asked | null>(null);
  const ask = (root: Root, topic: Topic) => {
    setAsked((current) => ({
      root,
      topic,
      opened: true,
      revision: (current?.revision ?? 0) + 1,
      busy: false,
      error: "",
    }));
  };
  // An answer can arrive after another question was asked.
  const change = (facts: Partial<Asked>) => {
    setAsked((current) => (current && current.revision === asked?.revision ? { ...current, ...facts } : current));
  };
  const close = () => {
    if (!asked?.busy) change({ opened: false });
  };
  const send = async (call: () => Promise<unknown>) => {
    if (!asked?.opened || asked.busy || !S.roots.has(asked.root.key)) return;
    change({ busy: true, error: "" });
    const error = await attempt(call);
    change({ busy: false, error, opened: !!error });
  };
  const opened = asked ? asked.opened && S.roots.has(asked.root.key) : false;
  return { asked, opened, ask, close, send };
}

type Question = ReturnType<typeof useRunQuestion>;

export function RenameForm({ root, question }: { root: Root; question: Question }) {
  const [title, setTitle] = useState(root.title);
  const { asked, opened, close, send } = question;
  const busy = asked?.busy ?? false;
  const error = asked?.error ?? "";
  const save = () => {
    if (!opened || busy || !S.roots.has(root.key)) return;
    const name = title.trim();
    if (!name) {
      close();
      return;
    }
    void send(() => sessions.setSessionTitle({ sessionId: root.id, title: name }));
  };
  return (
    <DialogForm submitLabel="Save" busy={busy} error={error} onSubmit={save} onCancel={close}>
      <TextInput
        data-autofocus
        maxLength={80}
        aria-label="Name of the session"
        value={title}
        onChange={(e) => setTitle(e.currentTarget.value)}
        // Let the field handle Escape without the modal's window listener also closing it.
        data-mantine-stop-propagation
        onKeyDown={(e) => e.key === "Escape" && close()}
      />
    </DialogForm>
  );
}

type Action = { title: string; text: string; confirm: string; call: () => Promise<unknown> };

export function killOf(root: Root): Action {
  return {
    title: `Kill “${sessionName(root.key, root.title)}”?`,
    text: "The session ends for good. Its work, subagents and processes stop, and it takes no more messages. You can still read its output.",
    confirm: "Kill this session",
    call: () => sessions.killSession({ sessionId: root.id }),
  };
}

export function orchestratorOf(root: Root): Action {
  const name = sessionName(root.key, root.title);
  return {
    title: `Turn orchestrator mode ${root.orch ? "off" : "on"} for “${name}”?`,
    text: root.orch
      ? "The session will work only in its own project again."
      : "The session will be able to read, message and start sessions in other projects.",
    confirm: root.orch ? "Turn off" : "Turn on",
    call: () => sessions.setOrchestratorMode({ sessionId: root.id, on: !root.orch }),
  };
}

/** The dialogs behind a run's menu. Both stay mounted: only a dialog that sees itself open gives the focus back. */
export function RunDialogs({ question }: { question: Question }) {
  const { asked, opened, close, send } = question;
  const { root, topic } = asked ?? {};
  let action: Action | undefined;
  if (root && topic === "kill") action = killOf(root);
  if (root && topic === "orchestrator") action = orchestratorOf(root);
  const confirm = () => {
    // The button can still be clicked while the dialog fades out.
    if (opened && action) void send(action.call);
  };
  return (
    <>
      <FormDialog opened={opened && topic === "rename"} title="Rename the session" onClose={close}>
        {topic === "rename" && root ? (
          <RenameForm key={asked?.revision} root={root} question={question} />
        ) : null}
      </FormDialog>
      <ConfirmDialog
        opened={opened && !!action}
        title={action?.title ?? ""}
        confirm={action?.confirm ?? ""}
        destructive={topic === "kill"}
        busy={asked?.busy}
        error={asked?.error}
        onConfirm={confirm}
        onClose={close}
      >
        {action?.text}
      </ConfirmDialog>
    </>
  );
}

type MenuProps = {
  root: Root;
  onAsk: Question["ask"];
  inRow?: boolean;
};

export function RunMenu({ root, onAsk, inRow }: MenuProps) {
  const button = useRef<HTMLButtonElement>(null);
  const ask = (topic: Topic) => {
    // A dialog gives the focus back to what had it, and the menu's item is gone by then.
    button.current?.focus();
    onAsk(root, topic);
  };
  return (
    <Menu position="bottom-end">
      <Menu.Target>
        <ActionIcon
          ref={button}
          variant={inRow ? "subtle" : "default"}
          size={inRow ? 26 : 30}
          aria-label="Actions on the session"
        >
          <IconDots size={16} stroke={1.5} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        {root.runId ? null : (
          <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={() => ask("rename")}>
            Rename…
          </Menu.Item>
        )}
        <Menu.Item leftSection={<IconHierarchy2 size={14} stroke={1.5} />} onClick={() => ask("orchestrator")}>
          {root.orch ? "Turn orchestrator mode off…" : "Turn orchestrator mode on…"}
        </Menu.Item>
        {root.runId ? null : (
          <>
            <Menu.Divider />
            <Menu.Item color="var(--ui-tone-error)" leftSection={<IconCircleX size={14} stroke={1.5} />} onClick={() => ask("kill")}>
              Kill…
            </Menu.Item>
          </>
        )}
      </Menu.Dropdown>
    </Menu>
  );
}
