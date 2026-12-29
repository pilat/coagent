import { Button, Group, Select, Title } from "@mantine/core";
import { IconPlayerStopFilled } from "@tabler/icons-react";
import { sessions } from "../lib/client";
import { modelLabel } from "../lib/models";
import { runName } from "../lib/runs";
import { S, emit, type Root, type RootState } from "../lib/store";
import { BackLink } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { ErrorNote } from "../ui/States";
import { Tag } from "../ui/Values";
import { RunDialogs, RunMenu, stopRun, useAct, useRunQuestion, type Act } from "./RunActions";
import css from "./run.module.css";
import { StateBadge } from "./StateBadge";

function ModelSelect({ root, act }: { root: Root; act: Act }) {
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
        data={S.models.map((m) => ({ value: m.id, label: modelLabel(m) }))}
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

type HeadProps = {
  root: Root;
  state: RootState | null;
  ended: boolean;
};

export function RunHead({ root, state, ended }: HeadProps) {
  const { act, error } = useAct();
  const question = useRunQuestion();
  return (
    <div>
      <BackLink label="Runs" route={{ page: "runs" }} />
      <Group justify="space-between" gap="sm">
        <Group gap="sm" miw={0}>
          <Title order={1} className={css.plain}>
            {runName(root.key, root.title)}
          </Title>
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
                onClick={() => void act(stopRun(root))}
              >
                Stop
              </Button>
            ) : null}
            <RunMenu root={root} onAsk={question.ask} />
            <RunDialogs question={question} act={act} />
          </Group>
        ) : null}
      </Group>
      {error ? <ErrorNote mt="sm">{error}</ErrorNote> : null}
    </div>
  );
}
