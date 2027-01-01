import { Button, Group, UnstyledButton } from "@mantine/core";
import { Panel } from "@xyflow/react";
import type { PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { connectionId } from "../lib/pipeline";
import { ErrorNote } from "../ui/States";
import { START_ID } from "./drawing";
import css from "./editor.module.css";

type ProblemProps = {
  problems: PipelineProblem[];
  old: boolean;
  onSelect: (id: string) => void;
};

function placeOf({ block, connectionTo }: PipelineProblem): string {
  return connectionTo ? connectionId({ from: block, to: connectionTo }) : block || START_ID;
}

function titleOf({ block, connectionTo }: PipelineProblem): string {
  return connectionTo ? `${block} to ${connectionTo}` : block || "Run starts";
}

export function ProblemList({ problems, old, onSelect }: ProblemProps) {
  const many = problems.length === 1 ? "1 problem" : `${problems.length} problems`;
  return (
    <ErrorNote className={css.note} title={`${old ? "At the last save" : "Not saved"}: ${many}`}>
      <ul className={css.problems}>
        {problems.map((problem) => (
          <li key={`${placeOf(problem)} ${problem.text}`}>
            <UnstyledButton className={css.problem} onClick={() => onSelect(placeOf(problem))}>
              <span className={css.problemPlace}>{titleOf(problem)}</span>
              {problem.text}
            </UnstyledButton>
          </li>
        ))}
      </ul>
    </ErrorNote>
  );
}

export function StaleNote({ byChat, onLoad, onKeep }: { byChat?: boolean; onLoad: () => void; onKeep: () => void }) {
  return (
    <ErrorNote className={css.note} title={byChat ? "Changed by the project's chat" : "Changed in another tab"}>
      Keep editing: Save then replaces that version with yours. Or load it and lose your changes.
      <Group gap="sm" mt={8}>
        <Button variant="default" onClick={onKeep}>
          Keep editing
        </Button>
        <Button variant="subtle" color="var(--ui-text-secondary)" onClick={onLoad}>
          Load it
        </Button>
      </Group>
    </ErrorNote>
  );
}

export function Invitation() {
  return (
    <Panel position="top-center" className={css.invitation}>
      <strong>Add the first block.</strong>
      An AI that works on the task, or a script that prepares the folder for it.
    </Panel>
  );
}
