import { ActionIcon, Menu } from "@mantine/core";
import { IconArrowBackUp, IconDots, IconPencil, IconTrash } from "@tabler/icons-react";
import { useRef } from "react";
import { restarting } from "../lib/configuration";

type Props = {
  name: string;
  /** Gone from the file, but boxes can use it until the restart. */
  removed: boolean;
  /** Left out for an entry that is nothing but its name. */
  edit?: { label: string; onEdit: (name: string) => void };
  onRemove: (name: string) => void;
  onKeep: (name: string) => void;
};

/** What can be done with one entry of a list that the boxes use. */
export function EntryMenu({ name, removed, edit, onRemove, onKeep }: Props) {
  const button = useRef<HTMLButtonElement>(null);
  const ask = (act: (name: string) => void) => {
    button.current?.focus();
    act(name);
  };
  return (
    <Menu position="bottom-end">
      <Menu.Target>
        <ActionIcon ref={button} aria-label={`Actions on ${name}`} disabled={restarting()}>
          <IconDots size={16} stroke={1.5} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        {removed ? (
          <Menu.Item leftSection={<IconArrowBackUp size={14} stroke={1.5} />} onClick={() => onKeep(name)}>
            Keep it
          </Menu.Item>
        ) : (
          <>
            {edit ? (
              <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={() => ask(edit.onEdit)}>
                {edit.label}
              </Menu.Item>
            ) : null}
            <Menu.Item color="red" leftSection={<IconTrash size={14} stroke={1.5} />} onClick={() => ask(onRemove)}>
              Remove…
            </Menu.Item>
          </>
        )}
      </Menu.Dropdown>
    </Menu>
  );
}
