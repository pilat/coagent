import { ActionIcon, Group, Text, Title } from "@mantine/core";
import { IconListTree } from "@tabler/icons-react";
import { BudgetState, type GetSessionStatusResponse, type OneShotBudget } from "../gen/coagent/v1/coagent_pb";
import { tokens, usd } from "../lib/format";
import { projectName } from "../lib/projects";
import { lastList } from "../lib/route";
import type { Root, RootState } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { BackLink } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { Figure, Tag } from "../ui/Values";
import { RunDialogs, RunMenu, useRunQuestion } from "./RunActions";
import css from "./run.module.css";
import { StateBadge } from "./StateBadge";
import { StopButton } from "./StopButton";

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
  /** In a narrow window the tree is folded away behind a button. */
  treeOpened: boolean;
  onTree: () => void;
};

export function RunHead({ root, state, ended, status, treeOpened, onTree }: HeadProps) {
  const question = useRunQuestion();
  useTabTitle([root.title || `#${root.key}`, root.project || "coagent"].join(" · "));
  return (
    <div>
      <RunBack />
      <Group justify="space-between" gap="sm" wrap="nowrap" align="flex-start">
        <Group gap="sm" miw={0}>
          <Title order={1} className={css.plain}>
            {root.title || "Untitled"}
          </Title>
          <Text span c="dimmed">
            #{root.key}
          </Text>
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
          {state?.k === "working" ? <StopButton root={root} /> : null}
          {state ? (
            <>
              <RunMenu root={root} onAsk={question.ask} />
              <RunDialogs question={question} />
            </>
          ) : null}
        </Group>
      </Group>
      <Group gap="4px 20px" mt={4} mih={26}>
        {root.projectDir ? <ProjectLink workDir={root.projectDir} name={root.project} /> : null}
        {status ? <RunFigures status={status} /> : null}
      </Group>
    </div>
  );
}
