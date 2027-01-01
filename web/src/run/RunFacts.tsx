import { Progress, Stack, Text } from "@mantine/core";
import { useState } from "react";
import {
  BudgetState,
  type ContextUsage,
  type GetSessionStatusResponse,
  type OneShotBudget,
  type SessionDetails,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { duration, fullDate, percent, tokens, usd } from "../lib/format";
import { modelName } from "../lib/models";
import { tsDate } from "../lib/store";
import { useReread } from "../lib/useReread";
import { ErrorNote, Waiting } from "../ui/States";
import { Details } from "../ui/Values";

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

/** Text on one line, with what it stands for or its whole length in the title. */
const OneLine = ({ title, children }: { title: string; children: string }) => (
  <Text inherit truncate title={title}>
    {children}
  </Text>
);

const folderLine = (folder = "") => folder && <OneLine title={folder}>{folder}</OneLine>;

const modelLine = (model = "", effort = "") =>
  model && <OneLine title={model}>{[modelName(model), effort].filter(Boolean).join(", ")}</OneLine>;

function dateLine(at: SessionDetails["createdAt"]) {
  const date = tsDate(at);
  return date ? fullDate(date) : undefined;
}

/** A budget with a limit in money alone stands in the head until it is reached. */
function budgetText(budget?: OneShotBudget): string {
  const reached = budget?.state === BudgetState.FIRED;
  if (!budget || (!reached && (budget.state !== BudgetState.ARMED || !budget.durationLimitSeconds))) return "";
  const parts = reached ? ["reached"] : [];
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
  resting?: boolean;
  details?: SessionDetails | null;
};

/** Live figures or the daemon's stored facts for an ended run; an unclassified run shows neither. */
export function RunFacts({ status, error, live, ended, resting, details }: FactsProps) {
  if (!live) {
    if (ended && error && !details) return <ErrorNote>{error}</ErrorNote>;
    if ((!ended && !resting) || !details) return <Waiting />;
    const stored = [
      { name: "Folder", value: folderLine(details.workDir) },
      { name: "Model", value: modelLine(details.model, details.effort) },
      { name: "Started", value: dateLine(details.createdAt) ?? "Not recorded" },
      { name: "Ended", value: dateLine(details.killedAt) },
    ];
    return (
      <Stack gap={16}>
        <Details rows={stored} />
        <Text size="xs" c="dimmed">{resting ? "At rest; a message wakes it" : "Context and cost are not read for an ended session."}</Text>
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
    { name: "Folder", value: folderLine(environment?.workDir) },
    { name: "Orchestrator", value: environment?.orchestrator ? "yes" : "" },
    { name: "Branch", value: environment?.branch },
    { name: "Model", value: modelLine(environment?.model, environment?.effort) },
    { name: "Agent", value: environment?.agentType },
    { name: "MCP servers", value: environment?.mcpServers.join(", ") },
  ];
  return (
    <Stack gap={16}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      <Context usage={status.context} />
      <Details rows={facts} />
    </Stack>
  );
}
