import { useState, type ReactNode } from "react";
import { Card } from "../ui/Card";
import css from "./run.module.css";

type Props = {
  head: (opened: boolean, toggle: () => void) => ReactNode;
  tree: ReactNode;
  facts?: ReactNode;
  inTab?: boolean;
  children: ReactNode;
};

/** Both views keep their tree in the same scroller while the work changes. */
export function RunColumns({ head, tree, facts, inTab, children }: Props) {
  const [opened, setOpened] = useState(false);
  const heading = head(opened, () => setOpened(!opened));
  return (
    <div className={inTab ? css.inTab : css.page}>
      {inTab ? null : heading}
      <div className={css.columns}>
        {tree ? <div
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
        </div> : null}
        <Card flush className={css.views}>
          {inTab ? heading : null}
          <div className={css.viewStack}>{children}</div>
        </Card>
      </div>
    </div>
  );
}
