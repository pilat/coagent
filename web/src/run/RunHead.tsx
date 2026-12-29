import { ActionIcon, Button, Group, Title } from "@mantine/core";
import { IconListTree, IconPlayerStopFilled } from "@tabler/icons-react";
import { BudgetState, type GetSessionStatusResponse, type OneShotBudget } from "../gen/coagent/v1/coagent_pb";
import { tokens, usd } from "../lib/format";
import { projectName } from "../lib/projects";
import { lastList } from "../lib/route";
import { runName } from "../lib/runs";
import type { Root, RootState } from "../lib/store";
import { BackLink } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { ErrorNote } from "../ui/States";
import { Figure, Tag } from "../ui/Values";
import { RunDialogs, RunMenu, stopRun, useRunQuestion, type Act } from "./RunActions";
import css from "./run.module.css";
import { StateBadge } from "./StateBadge";

/** Leads to the list this run was opened from. */
export function RunBack() {
  const route = lastList();
  if (route.page === "project") return <BackLink label={projectName(route.workDir)} route={route} />;
  return <BackLink label={route.page === "projects" ? "Projects" : "Runs"} route={route} />;
}

const spentOf = (budget: OneShotBudget) => `${usd(budget.costSpentUsd)} of ${usd(budget.costLimitUsd ?? 0)}`;

/** What the run and all its subagents have used so far. */
export function RunFigures({ status }: { status: GetSessionStatusResponse }) {
  const { budget } = status;
  const limited = budget?.costLimitUsd && (budget.state === BudgetState.ARMED || budget.state === BudgetState.FIRED);
  // A budget counts from the moment it was set, so it is the run's cost only when it was there from the start.
  const whole = limited && usd(budget.costSpentUsd) === usd(status.costUsd);
  return (
    <>
      <Figure label="Cost">{whole ? spentOf(budget) : usd(status.costUsd)}</Figure>
      {limited && !whole ? <Figure label="Budget">{spentOf(budget)}</Figure> : null}
      <Figure label="Tokens in">{tokens(Number(status.promptTokens))}</Figure>
      {status.cacheReadTokens ? <Figure label="Cached">{tokens(Number(status.cacheReadTokens))}</Figure> : null}
      <Figure label="Tokens out">{tokens(Number(status.completionTokens))}</Figure>
    </>
  );
}

type HeadProps = {
  root: Root;
  state: RootState | null;
  ended: boolean;
  status: GetSessionStatusResponse | null;
  act: Act;
  /** The last refused action on the run. */
  error: string;
  /** In a narrow window the tree is folded away behind a button. */
  treeOpened: boolean;
  onTree: () => void;
};

export function RunHead({ root, state, ended, status, act, error, treeOpened, onTree }: HeadProps) {
  const question = useRunQuestion();
  return (
    <div>
      <RunBack />
      <Group justify="space-between" gap="sm" wrap="nowrap" align="flex-start">
        <Group gap="sm" miw={0}>
          <Title order={1} className={css.plain}>
            {runName(root.key, root.title)}
          </Title>
          {state || ended ? <StateBadge state={state} /> : null}
          {root.orch ? <Tag>orchestrator</Tag> : null}
          {root.scheduled && state?.k !== "later" ? <Tag>scheduled</Tag> : null}
        </Group>
        <Group gap="sm" wrap="nowrap">
          <ActionIcon
            variant="default"
            size={30}
            hiddenFrom="md"
            aria-label="Tree of the run"
            aria-expanded={treeOpened}
            onClick={onTree}
          >
            <IconListTree size={16} stroke={1.5} />
          </ActionIcon>
          {state?.k === "working" ? (
            <Button
              color="red"
              variant="light"
              leftSection={<IconPlayerStopFilled size={13} />}
              onClick={() => void act(stopRun(root))}
            >
              Stop
            </Button>
          ) : null}
          {state ? (
            <>
              <RunMenu root={root} onAsk={question.ask} />
              <RunDialogs question={question} act={act} />
            </>
          ) : null}
        </Group>
      </Group>
      <Group gap="4px 20px" mt={4} mih={26}>
        {root.projectDir ? <ProjectLink workDir={root.projectDir} name={root.project} /> : null}
        {status ? <RunFigures status={status} /> : null}
      </Group>
      {error ? <ErrorNote mt="sm">{error}</ErrorNote> : null}
    </div>
  );
}
