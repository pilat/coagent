import { ActionIcon, Button, Menu } from "@mantine/core";
import { IconDots, IconPlus, IconRefresh, IconTrash } from "@tabler/icons-react";
import { useRef } from "react";
import { boxWork, createBox } from "../lib/boxWork";
import type { ProjectBox } from "../lib/boxes";
import { C, restarting } from "../lib/configuration";
import css from "./pages.module.css";
import type { BoxAct } from "./BoxDialog";

export type AskedBox = { act: BoxAct; row: ProjectBox };

type Props = {
  row: ProjectBox;
  newBoxImage: string;
  /** What is shown is no longer fresh. */
  stale: boolean;
  /** A project's own page has room for the first act as a button. */
  wide?: boolean;
  onAsk: (asked: AskedBox) => void;
};

/** The saved image while another one is in use: a box made now does not get it. */
export const waitingImage = (newBoxImage: string) => {
  const saved = C.value?.saved?.newBoxImage;
  return saved && saved !== newBoxImage ? saved : "";
};

function RecreateLabel({ image }: { image: string }) {
  return (
    <>
      Recreate the box…
      <span className={css.menuHint}>from {image}</span>
    </>
  );
}

/** The button of a project without a box, or the menu of one that has it. The page keeps the dialog. */
export function BoxActions({ row, newBoxImage, stale, wide, onAsk }: Props) {
  const button = useRef<HTMLButtonElement>(null);
  const { workDir, name, box } = row;
  const off = !!boxWork(workDir)?.word || stale || restarting();
  const ask = (act: BoxAct) => {
    button.current?.focus();
    onAsk({ act, row });
  };
  if (!box) {
    return (
      <Button
        variant="default"
        leftSection={<IconPlus size={13} stroke={2} />}
        disabled={off}
        onClick={() => (waitingImage(newBoxImage) ? onAsk({ act: "create", row }) : void createBox(workDir))}
      >
        Create box
      </Button>
    );
  }
  const trash = <IconTrash size={14} stroke={1.5} />;
  return (
    <>
      {wide ? (
        <Button
          variant="default"
          leftSection={<IconRefresh size={13} stroke={1.5} />}
          disabled={off}
          onClick={() => onAsk({ act: "recreate", row })}
        >
          Recreate…
        </Button>
      ) : null}
      <Menu position="bottom-end">
        <Menu.Target>
          <ActionIcon
            ref={button}
            variant={wide ? "default" : undefined}
            size={wide ? 30 : undefined}
            aria-label={`Actions on the box of ${name}`}
            disabled={off}
          >
            <IconDots size={16} stroke={1.5} />
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown>
          {wide ? null : (
            <Menu.Item leftSection={<IconRefresh size={14} stroke={1.5} />} onClick={() => ask("recreate")}>
              <RecreateLabel image={newBoxImage} />
            </Menu.Item>
          )}
          <Menu.Item leftSection={trash} onClick={() => ask("remove")}>
            Remove the box…
          </Menu.Item>
          <Menu.Divider />
          <Menu.Item color="red" leftSection={trash} onClick={() => ask("removeAll")}>
            Remove with home files…
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </>
  );
}
