import { Alert, DataList, Progress, Stack, Text } from "@mantine/core";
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
import css from "./run.module.css";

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
      <Text size="sm">
        Context: {used} of {tokens(window)} tokens, {percent(Number(usage.usedTokens), window)}%
      </Text>
      <Progress
        value={percent(Number(usage.usedTokens), window)}
        color={taken >= 85 ? "red" : "blue"}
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
    if (ended && error && !details) return <Alert color="red" className={css.plain}>{error}</Alert>;
    if (!ended || !details) return <Text size="sm" c="dimmed">Loading…</Text>;
    const stored = [
      ["Folder", details.workDir],
      ["Model", [details.model, details.effort].filter(Boolean).join(", ")],
      ["Started", tsDate(details.createdAt)?.toLocaleString() ?? "Not recorded"],
      ["Ended", tsDate(details.killedAt)?.toLocaleString()],
    ];
    return (
      <Stack gap="sm">
        <Fields rows={stored} />
        <Text size="sm" c="dimmed">Context and cost are not read for an ended run.</Text>
      </Stack>
    );
  }
  if (!status && error) {
    return <Alert color="red" className={css.plain}>{error}</Alert>;
  }
  if (!status) {
    return <Text size="sm" c="dimmed">Loading…</Text>;
  }
  const { environment } = status;
  const facts = [
    ["Cost", usd(status.costUsd)],
    ["Tokens in", tokens(Number(status.promptTokens))],
    ["Tokens out", tokens(Number(status.completionTokens))],
    ["Cached", status.cacheReadTokens ? tokens(Number(status.cacheReadTokens)) : ""],
    ["Budget", budgetText(status.budget)],
    ["Folder", environment?.workDir],
    ["Model", [environment?.model, environment?.effort].filter(Boolean).join(", ")],
    ["Orchestrator", environment?.orchestrator ? "yes" : ""],
    ["Branch", environment?.branch],
    ["Agent", environment?.agentType],
    ["MCP servers", environment?.mcpServers.join(", ")],
  ];
  return (
    <Stack gap="sm">
      {error ? <Alert color="red" className={css.plain}>{error}</Alert> : null}
      <Context usage={status.context} />
      <Fields rows={facts} warning={status.budget?.state === BudgetState.FIRED ? "Budget" : undefined} />
    </Stack>
  );
}

function Fields({ rows, warning }: {
  rows: (string | undefined)[][];
  warning?: string;
}) {
  return (
    <DataList labelWidth="90px">
      {rows.map(([name, value]) =>
        value ? (
          <DataList.Item key={name}>
            <DataList.ItemLabel>{name}</DataList.ItemLabel>
            <DataList.ItemValue className={css.plain} c={name === warning ? "red" : undefined}>
              {value}
            </DataList.ItemValue>
          </DataList.Item>
        ) : null,
      )}
    </DataList>
  );
}
