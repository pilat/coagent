import { Menu } from "@mantine/core";
import type { ReactNode } from "react";
import type { BlockKind } from "../gen/coagent/v1/coagent_pb";
import { kindName } from "../lib/pipeline";
import { KINDS, KindIcon } from "./kinds";
import css from "./editor.module.css";

type Props = {
  place: string;
  onAdd: (kind: BlockKind) => void;
  children: ReactNode;
};

export function AddBlock({ place, onAdd, children }: Props) {
  return (
    // The new block's name takes the focus, so the menu must not give it back to its button.
    <Menu position="bottom-start" width={300} returnFocus={false}>
      <Menu.Target>{children}</Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>{place}</Menu.Label>
        {KINDS.map(({ kind, about }) => (
          <Menu.Item
            key={kind}
            className={css.kindOption}
            leftSection={<KindIcon kind={kind} />}
            onClick={() => onAdd(kind)}
          >
            <span className={css.optionName}>{kindName(kind)}</span>
            <span className={css.optionAbout}>{about}</span>
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );
}
