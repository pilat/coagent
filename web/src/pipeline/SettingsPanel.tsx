import { Button } from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import type { ReactNode } from "react";
import type { PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { PanelBeside } from "../ui/SidePanel";
import { ErrorNote } from "../ui/States";

type Props = {
  title: string;
  problems: PipelineProblem[];
  onClose: () => void;
  remove?: { label: string; onClick: () => void };
  children: ReactNode;
};

export function SettingsPanel({ title, problems, onClose, remove, children }: Props) {
  return (
    <PanelBeside
      title={title}
      onClose={onClose}
      foot={
        remove ? (
          <Button
            variant="subtle"
            color="var(--ui-tone-error)"
            c="var(--ui-tone-error)"
            mr="auto"
            leftSection={<IconTrash size={14} stroke={1.5} />}
            onClick={remove.onClick}
          >
            {remove.label}
          </Button>
        ) : undefined
      }
    >
      {problems.length ? <ErrorNote>{problems.map(({ text }) => text).join("\n")}</ErrorNote> : null}
      {children}
    </PanelBeside>
  );
}
