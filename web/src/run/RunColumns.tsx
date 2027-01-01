import { useState, type ReactNode } from "react";
import { Card } from "../ui/Card";
import css from "./run.module.css";

type Props = {
  head: (opened: boolean, toggle: () => void) => ReactNode;
  tree: ReactNode;
  facts?: ReactNode;
  children: ReactNode;
};

/** Both views keep their tree in the same scroller while the work changes. */
export function RunColumns({ head, tree, facts, children }: Props) {
  const [opened, setOpened] = useState(false);
  return (
    <div className={css.page}>
      {head(opened, () => setOpened(!opened))}
      <div className={css.columns}>
        <div
          className={css.side}
          data-opened={opened || undefined}
          onClick={(event) => {
            if ((event.target as Element).closest("a")) setOpened(false);
          }}
        >
          <Card flush>
            <div className={css.treeOfRun}>{tree}</div>
            {facts ? <div className={css.facts}>{facts}</div> : null}
          </Card>
        </div>
        <Card flush className={css.views}>{children}</Card>
      </div>
    </div>
  );
}
