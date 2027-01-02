import { ActionIcon, Button, Menu } from "@mantine/core";
import { IconDots, IconPlayerStopFilled, IconPlus, IconRefresh, IconTrash } from "@tabler/icons-react";
import { useRef } from "react";
import { boxWork, createBox, stopBox } from "../lib/boxWork";
import { boxKey, wantedImage, type ProjectBox } from "../lib/boxes";
import { C, restarting } from "../lib/configuration";
import { Kind } from "../lib/differences";
import { boxAtWork } from "../lib/workingRuns";
import css from "./pages.module.css";
import type { BoxAct } from "./BoxDialog";

export type AskedBox = { act: BoxAct; row: ProjectBox };

type Props = {
  row: ProjectBox;
  defaultBoxImage: string;
  /** What is shown is no longer fresh. */
  stale: boolean;
  /** A project's own page has room for the first act as a button. */
  wide?: boolean;
  onAsk: (asked: AskedBox) => void;
};

/** A box made now uses the image in use until the server restarts. */
export const waitingImage = () => !!C.value?.pending.some(({ kind }) => kind === Kind.DEFAULT_BOX_IMAGE);

function RecreateLabel({ image }: { image: string }) {
  return (
    <>
      Recreate the box…
      <span className={css.menuHint}>from {image}</span>
    </>
  );
}

/** The button of a project without a box, or the menu of one that has it. The page keeps the dialog. */
export function BoxActions({ row, defaultBoxImage, stale, wide, onAsk }: Props) {
  const button = useRef<HTMLButtonElement>(null);
  const { name, image, box } = row;
  const word = boxWork(boxKey(row))?.word;
  const off = !!word || stale || restarting();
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
        onClick={() => (!image && waitingImage() ? onAsk({ act: "create", row }) : void createBox(row))}
      >
        Create box
      </Button>
    );
  }
  const of = `the box of ${name}${image ? ` for ${image}` : ""}`;
  const stop = async () => {
    if (await boxAtWork(row.workDir, image)) ask("stop");
    else void stopBox(row);
  };
  const trash = <IconTrash size={14} stroke={1.5} />;
  return (
    <>
      {box.running || word === "Stopping…" ? (
        <Button
          variant="default"
          leftSection={<IconPlayerStopFilled size={12} color={off ? undefined : "var(--ui-tone-error)"} />}
          aria-label={`Stop ${of}`}
          disabled={off}
          onClick={() => void stop()}
        >
          Stop
        </Button>
      ) : null}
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
            aria-label={`Actions on ${of}`}
            disabled={off}
          >
            <IconDots size={16} stroke={1.5} />
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown>
          {wide ? null : (
            <Menu.Item leftSection={<IconRefresh size={14} stroke={1.5} />} onClick={() => ask("recreate")}>
              <RecreateLabel image={wantedImage(row, defaultBoxImage)} />
            </Menu.Item>
          )}
          <Menu.Item leftSection={trash} onClick={() => ask("remove")}>
            Remove the box…
          </Menu.Item>
          <Menu.Divider />
          <Menu.Item color="red" leftSection={trash} disabled={row.shared} onClick={() => ask("removeAll")}>
            Remove with home files…
            {row.shared ? <span className={css.menuHint}>the project's other boxes use them</span> : null}
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </>
  );
}
