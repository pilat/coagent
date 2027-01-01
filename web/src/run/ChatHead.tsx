import { ActionIcon } from "@mantine/core";
import { IconListTree } from "@tabler/icons-react";
import type { GetSessionStatusResponse } from "../gen/coagent/v1/coagent_pb";
import type { Root, RootState } from "../lib/store";
import { RunFigures } from "./RunHead";
import css from "./run.module.css";
import { StateBadge } from "./StateBadge";
import { StopButton } from "./StopButton";

type Props = {
  root: Root;
  state: RootState | null;
  status: GetSessionStatusResponse | null;
  treeOpened: boolean;
  onTree: () => void;
};

/** The chat's state and usage, in the same card as its conversation. */
export function ChatHead({ root, state, status, treeOpened, onTree }: Props) {
  return (
    <div className={css.chatHead} data-no-anchor>
      <StateBadge state={state} />
      {status ? <RunFigures status={status} /> : null}
      <span className={css.chatActions}>
        {state?.k === "working" ? <StopButton root={root} inRow /> : null}
        <ActionIcon
          variant="default" size={26} hiddenFrom="md" aria-label="Tree of the chat"
          aria-expanded={treeOpened} onClick={onTree}
        >
          <IconListTree size={15} stroke={1.5} />
        </ActionIcon>
      </span>
    </div>
  );
}
