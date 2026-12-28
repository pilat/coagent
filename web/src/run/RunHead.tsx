import { ActionIcon, Alert, Anchor, Badge, Button, Group, Menu, Modal, Select, Stack, Text, TextInput, Title } from "@mantine/core";
import { useState } from "react";
import { handleApiError, sessions } from "../lib/client";
import { hrefOf } from "../lib/route";
import { runName } from "../lib/runs";
import { S, emit, refreshList, type Root, type RootState } from "../lib/store";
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
    const effort = model?.effortLevels.includes(root.effort) ? root.effort : (model?.defaultEffort ?? "");
    void change(id, effort);
  };
  return (
    <>
      <Select
        size="xs"
        aria-label="Model"
        placeholder={root.model || "Default model"}
        data={S.models.map((m) => ({ value: m.id, label: m.displayName || m.name || m.id }))}
        value={root.model || null}
        onChange={(id) => id && pickModel(id)}
      />
      {levels.length > 0 ? (
        <Select
          size="xs"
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
      <Group gap="xs">
        <TextInput
          autoFocus
          size="xs"
          maxLength={80}
          aria-label="Name of the run"
          value={title}
          onChange={(e) => setTitle(e.currentTarget.value)}
          // Escape ends the rename and not the drawer beside the conversation.
          data-mantine-stop-propagation
          onKeyDown={(e) => e.key === "Escape" && onDone()}
        />
        <Button type="submit" size="xs">
          Save
        </Button>
        <Button size="xs" variant="subtle" onClick={onDone}>
          Cancel
        </Button>
      </Group>
    </form>
  );
}

type Question = {
  title: string;
  text: string;
  call: () => Promise<unknown>;
};

function questionOf(root: Root, about: "kill" | "orchestrator"): Question {
  if (about === "kill") {
    return {
      title: "Kill this run",
      text: "It ends for good. Its output stays readable.",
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
          <ActionIcon variant="subtle" color="gray" aria-label="Actions on the run">
            ⋯
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown>
          <Menu.Item onClick={onRename}>Rename</Menu.Item>
          <Menu.Item onClick={() => setQuestion(questionOf(root, "orchestrator"))}>
            {root.orch ? "Turn orchestrator mode off…" : "Turn orchestrator mode on…"}
          </Menu.Item>
          <Menu.Item color="red" onClick={() => setQuestion(questionOf(root, "kill"))}>
            Kill…
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
      <Modal opened={!!question} onClose={() => setQuestion(null)} title={question?.title}>
        <Stack>
          <Text size="sm">{question?.text}</Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setQuestion(null)}>
              Not now
            </Button>
            <Button color="red" onClick={confirm}>
              {question?.title}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
}

type HeadProps = {
  root: Root;
  state: RootState | null;
  ended: boolean;
};

/** A run's name, project and state, and what the operator can do to a live one as a whole. */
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
    <Stack gap={4} className={css.plain}>
      <Group justify="space-between">
        <Group gap="xs" miw={0}>
          {renaming && state ? (
            <RenameForm root={root} act={act} onDone={() => setRenaming(false)} />
          ) : (
            <Title order={1} size="h3">
              {runName(root.key, root.title)}
            </Title>
          )}
          {state || ended ? <StateBadge state={state} /> : null}
          {root.orch ? <Badge variant="outline" color="violet">orchestrator</Badge> : null}
          {root.scheduled ? <Badge variant="outline" color="gray">scheduled</Badge> : null}
        </Group>
        {state ? (
          <Group gap="xs">
            <ModelSelect root={root} act={act} />
            {state.k === "working" ? (
              <Button size="xs" color="red" variant="light" onClick={() => void act(() => sessions.stopSession({ sessionId: root.id }))}>
                Stop
              </Button>
            ) : null}
            <RunMenu root={root} act={act} onRename={() => setRenaming(true)} />
          </Group>
        ) : null}
      </Group>
      {root.projectDir ? (
        <Anchor size="sm" w="fit-content" title={root.projectDir} href={hrefOf({ page: "project", workDir: root.projectDir })}>
          {root.project}
        </Anchor>
      ) : null}
      {error ? <Alert color="red">{error}</Alert> : null}
    </Stack>
  );
}
