import { ActionIcon, Button, Group, Menu, Select, TextInput, Title } from "@mantine/core";
import { IconDots, IconHierarchy2, IconPencil, IconPlayerStopFilled, IconTrash } from "@tabler/icons-react";
import { useState } from "react";
import { handleApiError, sessions } from "../lib/client";
import { runName } from "../lib/runs";
import { S, emit, refreshList, type Root, type RootState } from "../lib/store";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { BackLink } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { ErrorNote } from "../ui/States";
import { Tag } from "../ui/Values";
import css from "./run.module.css";
import { StateBadge } from "./StateBadge";

type Act = (call: () => Promise<unknown>) => Promise<boolean>;

type ActionProps = {
  root: Root;
  act: Act;
};

function ModelSelect({ root, act }: ActionProps) {
  const levels = S.models.find((m) => m.id === root.model)?.effortLevels ?? [];
  const change = (model: string, effort: string) =>
    act(async () => {
      await sessions.setSessionModel({ sessionId: root.id, model, effort });
      root.model = model;
      root.effort = effort;
      emit();
    });
  // A new model keeps the current effort when it accepts it, otherwise it starts on its own default.
  const pickModel = (id: string) => {
    const model = S.models.find((m) => m.id === id);
    let effort = model?.defaultEffort ?? "";
    if (model?.effortLevels.includes(root.effort)) effort = root.effort;
    void change(id, effort);
  };
  return (
    <>
      <Select
        w={200}
        aria-label="Model"
        placeholder={root.model || "Default model"}
        data={S.models.map((m) => ({ value: m.id, label: m.displayName || m.name || m.id }))}
        value={root.model || null}
        onChange={(id) => id && pickModel(id)}
      />
      {levels.length > 0 ? (
        <Select
          w={110}
          aria-label="Effort"
          data={levels}
          value={root.effort || null}
          onChange={(level) => level && void change(root.model, level)}
        />
      ) : null}
    </>
  );
}

function RenameForm({ root, act, onDone }: ActionProps & { onDone: () => void }) {
  const [title, setTitle] = useState(root.title);
  const save = async () => {
    const name = title.trim();
    const saved = !name || (await act(() => sessions.setSessionTitle({ sessionId: root.id, title: name })));
    if (saved) onDone();
  };
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <Group gap="sm">
        <TextInput
          autoFocus
          maxLength={80}
          aria-label="Name of the run"
          value={title}
          onChange={(e) => setTitle(e.currentTarget.value)}
          // Escape ends the rename and not the drawer beside the conversation.
          data-mantine-stop-propagation
          onKeyDown={(e) => e.key === "Escape" && onDone()}
        />
        <Button type="submit">
          Save
        </Button>
        <Button variant="default" onClick={onDone}>
          Cancel
        </Button>
      </Group>
    </form>
  );
}

type Question = {
  title: string;
  text: string;
  destructive?: boolean;
  call: () => Promise<unknown>;
};

function questionOf(root: Root, about: "kill" | "orchestrator"): Question {
  if (about === "kill") {
    return {
      title: "Kill this run",
      text: "It ends for good. Its output stays readable.",
      destructive: true,
      call: () => sessions.killSession({ sessionId: root.id }),
    };
  }
  return {
    title: root.orch ? "Turn orchestrator mode off" : "Turn orchestrator mode on",
    text: root.orch
      ? "It goes back to an ordinary session in its project."
      : "Its agent will be able to read, message and start sessions in other projects.",
    call: () => sessions.setOrchestratorMode({ sessionId: root.id, on: !root.orch }),
  };
}

function RunMenu({ root, act, onRename }: ActionProps & { onRename: () => void }) {
  const [question, setQuestion] = useState<Question | null>(null);
  const confirm = () => {
    if (question) void act(question.call);
    setQuestion(null);
  };
  return (
    <>
      <Menu position="bottom-end">
        <Menu.Target>
          <ActionIcon variant="default" size={30} aria-label="Actions on the run">
            <IconDots size={16} stroke={1.5} />
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown>
          <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={onRename}>
            Rename
          </Menu.Item>
          <Menu.Item
            leftSection={<IconHierarchy2 size={14} stroke={1.5} />}
            onClick={() => setQuestion(questionOf(root, "orchestrator"))}
          >
            {root.orch ? "Turn orchestrator mode off…" : "Turn orchestrator mode on…"}
          </Menu.Item>
          <Menu.Item
            color="red"
            leftSection={<IconTrash size={14} stroke={1.5} />}
            onClick={() => setQuestion(questionOf(root, "kill"))}
          >
            Kill…
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
      <ConfirmDialog
        opened={!!question}
        title={question?.title ?? ""}
        text={question?.text ?? ""}
        destructive={question?.destructive}
        onConfirm={confirm}
        onClose={() => setQuestion(null)}
      />
    </>
  );
}

type HeadProps = {
  root: Root;
  state: RootState | null;
  ended: boolean;
};

export function RunHead({ root, state, ended }: HeadProps) {
  const [renaming, setRenaming] = useState(false);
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
  return (
    <div>
      <BackLink label="Runs" route={{ page: "runs" }} />
      <Group justify="space-between" gap="sm">
        <Group gap="sm" miw={0}>
          {renaming && state ? (
            <RenameForm root={root} act={act} onDone={() => setRenaming(false)} />
          ) : (
            <Title order={1} className={css.plain}>
              {runName(root.key, root.title)}
            </Title>
          )}
          {state || ended ? <StateBadge state={state} /> : null}
          {root.orch ? <Tag>orchestrator</Tag> : null}
          {root.scheduled ? <Tag>scheduled</Tag> : null}
          {root.projectDir ? <ProjectLink workDir={root.projectDir} name={root.project} /> : null}
        </Group>
        {state ? (
          <Group gap="sm">
            <ModelSelect root={root} act={act} />
            {state.k === "working" ? (
              <Button
                color="red"
                variant="light"
                leftSection={<IconPlayerStopFilled size={13} />}
                onClick={() => void act(() => sessions.stopSession({ sessionId: root.id }))}
              >
                Stop
              </Button>
            ) : null}
            <RunMenu root={root} act={act} onRename={() => setRenaming(true)} />
          </Group>
        ) : null}
      </Group>
      {error ? <ErrorNote mt="sm">{error}</ErrorNote> : null}
    </div>
  );
}
