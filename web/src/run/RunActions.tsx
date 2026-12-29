import { ActionIcon, Menu, TextInput } from "@mantine/core";
import { IconDots, IconHierarchy2, IconPencil, IconTrash } from "@tabler/icons-react";
import { useRef, useState } from "react";
import { handleApiError, sessions } from "../lib/client";
import { runName } from "../lib/runs";
import { refreshList, S, type Root } from "../lib/store";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { DialogForm, FormDialog } from "../ui/FormDialog";

export type Act = (call: () => Promise<unknown>) => Promise<boolean>;

export function useAct(): { act: Act; error: string } {
  const [error, setError] = useState("");
  const act: Act = async (call) => {
    try {
      await call();
      setError("");
      refreshList(0);
      return true;
    } catch (err) {
      setError(handleApiError(err));
      return false;
    }
  };
  return { act, error };
}

export const stopRun = (root: Root) => () => sessions.stopSession({ sessionId: root.id });

type Topic = "rename" | "orchestrator" | "kill";

/** What is asked about which run. A list holds it, not the row: a row can leave the list while the dialog is open. */
export function useRunQuestion() {
  const [asked, setAsked] = useState<{ root: Root; topic: Topic; opened: boolean; revision: number } | null>(null);
  const ask = (root: Root, topic: Topic) => {
    setAsked((current) => ({ root, topic, opened: true, revision: (current?.revision ?? 0) + 1 }));
  };
  const close = () => setAsked((current) => current && current === asked ? { ...current, opened: false } : current);
  const opened = asked ? asked.opened && S.roots.has(asked.root.key) : false;
  return { asked, opened, ask, close };
}

type Question = ReturnType<typeof useRunQuestion>;

export function RenameForm({ root, opened, onClose }: { root: Root; opened: boolean; onClose: () => void }) {
  const [title, setTitle] = useState(root.title);
  const { act, error } = useAct();
  const save = async () => {
    if (!opened) return;
    const name = title.trim();
    const saved = !name || (await act(() => sessions.setSessionTitle({ sessionId: root.id, title: name })));
    if (saved) onClose();
  };
  return (
    <DialogForm submitLabel="Save" error={error} onSubmit={() => void save()} onCancel={onClose}>
      <TextInput
        data-autofocus
        maxLength={80}
        aria-label="Name of the run"
        value={title}
        onChange={(e) => setTitle(e.currentTarget.value)}
        // Let the field handle Escape without the modal's window listener also closing it.
        data-mantine-stop-propagation
        onKeyDown={(e) => e.key === "Escape" && onClose()}
      />
    </DialogForm>
  );
}

type Action = { title: string; text: string; call: () => Promise<unknown> };

export function killOf(root: Root): Action {
  return {
    title: "Kill this run",
    text: `“${runName(root.key, root.title)}” ends for good. Its output stays readable.`,
    call: () => sessions.killSession({ sessionId: root.id }),
  };
}

export function orchestratorOf(root: Root): Action {
  const name = runName(root.key, root.title);
  return {
    title: root.orch ? "Turn orchestrator mode off" : "Turn orchestrator mode on",
    text: root.orch
      ? `“${name}” goes back to an ordinary session in its project.`
      : `The agent of “${name}” will be able to read, message and start sessions in other projects.`,
    call: () => sessions.setOrchestratorMode({ sessionId: root.id, on: !root.orch }),
  };
}

/** The dialogs behind a run's menu. Both stay mounted: only a dialog that sees itself open gives the focus back. */
export function RunDialogs({ question: { asked, opened, close }, act }: { question: Question; act: Act }) {
  const { root, topic } = asked ?? {};
  let action: Action | undefined;
  if (root && topic === "kill") action = killOf(root);
  if (root && topic === "orchestrator") action = orchestratorOf(root);
  const confirm = () => {
    // The button can still be clicked while the dialog fades out.
    if (opened && action) void act(action.call);
    close();
  };
  return (
    <>
      <FormDialog opened={opened && topic === "rename"} title="Rename the run" onClose={close}>
        {topic === "rename" && root ? <RenameForm key={asked?.revision} root={root} opened={opened} onClose={close} /> : null}
      </FormDialog>
      <ConfirmDialog
        opened={opened && !!action}
        title={action?.title ?? ""}
        text={action?.text ?? ""}
        destructive={topic === "kill"}
        onConfirm={confirm}
        onClose={close}
      />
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
          aria-label="Actions on the run"
        >
          <IconDots size={16} stroke={1.5} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={() => ask("rename")}>
          Rename…
        </Menu.Item>
        <Menu.Item leftSection={<IconHierarchy2 size={14} stroke={1.5} />} onClick={() => ask("orchestrator")}>
          {root.orch ? "Turn orchestrator mode off…" : "Turn orchestrator mode on…"}
        </Menu.Item>
        <Menu.Item
          color="red"
          leftSection={<IconTrash size={14} stroke={1.5} />}
          onClick={() => ask("kill")}
        >
          Kill…
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}
