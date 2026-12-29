import { Progress, SimpleGrid, Stack, Text } from "@mantine/core";
import { useState } from "react";
import {
  BudgetState,
  type ContextUsage,
  type GetSessionStatusResponse,
  type OneShotBudget,
  type SessionDetails,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { duration, percent, tokens, usd } from "../lib/format";
import { tsDate } from "../lib/store";
import { useReread } from "../lib/useReread";
import { ErrorNote, Waiting } from "../ui/States";
import { Details, StatTile } from "../ui/Values";

/** The run's figures while it is live; querying a non-live run would start its box. */
export function useRunStatus(sessionId: bigint, working: boolean, live: boolean) {
  const [status, setStatus] = useState<GetSessionStatusResponse | null>(null);
  const error = useReread(
    async (signal) => {
      if (!live) return false;
      const got = await sessions.getSessionStatus({ sessionId }, { signal });
      if (signal.aborted) return false;
      setStatus(got);
      return working || got.subagentsActive > 0 || got.backgroundProcesses.length > 0;
    },
    [sessionId, working, live],
  );
  const beside = !!status?.subagentsActive || !!status?.backgroundProcesses.length;
  // Figures of a run that has ended say nothing about now.
  if (!live) return { status: null, error: "", busy: false };
  return { status, error, busy: working || beside };
}

function Context({ usage }: { usage?: ContextUsage }) {
  if (!usage) return <Text size="sm">Context: nothing measured yet</Text>;
  const used = (usage.approximate ? "~" : "") + tokens(Number(usage.usedTokens));
  const window = Number(usage.windowTokens);
  if (!window) return <Text size="sm">Context: {used} tokens, window unknown</Text>;
  // The reserve for the answer is not free for the conversation.
  const taken = percent(Number(usage.usedTokens) + Number(usage.outputReserveTokens), window);
  return (
    <div>
      <Text size="sm" mb={6}>
        Context: {used} of {tokens(window)} tokens, {percent(Number(usage.usedTokens), window)}%
      </Text>
      <Progress
        value={percent(Number(usage.usedTokens), window)}
        size="sm"
        color={taken >= 85 ? "red" : "violet"}
        aria-label="Context used"
      />
    </div>
  );
}

function budgetText(budget?: OneShotBudget): string {
  if (budget?.state !== BudgetState.ARMED && budget?.state !== BudgetState.FIRED) return "";
  const parts = budget.state === BudgetState.FIRED ? ["reached"] : [];
  if (budget.costLimitUsd) parts.push(`${usd(budget.costSpentUsd)} of ${usd(budget.costLimitUsd)}`);
  if (budget.durationLimitSeconds) {
    const elapsed = Number(budget.elapsedSeconds ?? 0n) * 1000;
    parts.push(`${duration(elapsed)} of ${duration(Number(budget.durationLimitSeconds) * 1000)}`);
  }
  return parts.join(", ");
}

type FactsProps = {
  status: GetSessionStatusResponse | null;
  error: string;
  live: boolean;
  ended: boolean;
  details?: SessionDetails | null;
};

/** Live figures or the daemon's stored facts for an ended run; an unclassified run shows neither. */
export function RunFacts({ status, error, live, ended, details }: FactsProps) {
  if (!live) {
    if (ended && error && !details) return <ErrorNote>{error}</ErrorNote>;
    if (!ended || !details) return <Waiting />;
    const stored = [
      { name: "Folder", value: details.workDir },
      { name: "Model", value: [details.model, details.effort].filter(Boolean).join(", ") },
      { name: "Started", value: tsDate(details.createdAt)?.toLocaleString() ?? "Not recorded" },
      { name: "Ended", value: tsDate(details.killedAt)?.toLocaleString() },
    ];
    return (
      <Stack gap={16}>
        <Details rows={stored} />
        <Text size="xs" c="dimmed">Context and cost are not read for an ended run.</Text>
      </Stack>
    );
  }
  if (!status && error) {
    return <ErrorNote>{error}</ErrorNote>;
  }
  if (!status) {
    return <Waiting />;
  }
  const { environment } = status;
  const facts = [
    { name: "Budget", value: budgetText(status.budget), warning: status.budget?.state === BudgetState.FIRED },
    { name: "Folder", value: environment?.workDir },
    { name: "Model", value: [environment?.model, environment?.effort].filter(Boolean).join(", ") },
    { name: "Orchestrator", value: environment?.orchestrator ? "yes" : "" },
    { name: "Branch", value: environment?.branch },
    { name: "Agent", value: environment?.agentType },
    { name: "MCP servers", value: environment?.mcpServers.join(", ") },
  ];
  return (
    <Stack gap={16}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      <Context usage={status.context} />
      <SimpleGrid cols={2} spacing="sm">
        <StatTile label="Cost" value={usd(status.costUsd)} />
        {status.cacheReadTokens ? <StatTile label="Cached" value={tokens(Number(status.cacheReadTokens))} /> : null}
        <StatTile label="Tokens in" value={tokens(Number(status.promptTokens))} />
        <StatTile label="Tokens out" value={tokens(Number(status.completionTokens))} />
      </SimpleGrid>
      <Details rows={facts} />
    </Stack>
  );
}
