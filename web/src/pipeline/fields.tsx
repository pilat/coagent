import { Button, Menu, TextInput } from "@mantine/core";
import { IconBraces } from "@tabler/icons-react";
import { useEffect, useRef, useState } from "react";
import type { HandedGroup } from "../lib/pipelineData";
import css from "./editor.module.css";

type NameProps = {
  name: string;
  problemOf: (name: string) => string;
  onRename: (name: string) => void;
  fresh?: boolean;
};

export function NameField({ name, problemOf, onRename, fresh }: NameProps) {
  const field = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState(name);
  const dropped = useRef(false);
  const wanted = typed.trim();
  const problem = wanted === name ? "" : problemOf(wanted);
  useEffect(() => {
    if (fresh) field.current?.select();
  }, [fresh]);
  useEffect(() => setTyped(name), [name]);
  const commit = () => {
    if (dropped.current || problem) return;
    setTyped(wanted);
    if (wanted !== name) onRename(wanted);
  };
  return (
    <TextInput
      ref={field}
      label="Name"
      value={typed}
      error={problem || undefined}
      onChange={(e) => setTyped(e.currentTarget.value)}
      onBlur={commit}
      onFocus={() => {
        dropped.current = false;
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter") commit();
        // Escape closes the panel, and the blur that comes with it must not keep half a name.
        if (e.key === "Escape") dropped.current = true;
      }}
    />
  );
}

export function InsertMenu({ groups, onInsert }: { groups: HandedGroup[]; onInsert: (text: string) => void }) {
  return (
    <div className={css.insertMenu}>
      <Menu position="bottom-end" width={320} returnFocus={false}>
        <Menu.Target>
          <Button
            variant="subtle"
            size="compact-xs"
            disabled={!groups.length}
            leftSection={<IconBraces size={13} stroke={1.6} />}
          >
            Insert
          </Button>
        </Menu.Target>
        <Menu.Dropdown className={css.insertList}>
          {groups.map(({ title, items }) => (
            <div key={title}>
              <Menu.Label>{title}</Menu.Label>
              {items.map(({ text, about }) => (
                <Menu.Item key={text} onClick={() => onInsert(text)}>
                  {about ? <span className={css.optionName}>{about}</span> : null}
                  <code className={css.reference}>{text}</code>
                </Menu.Item>
              ))}
            </div>
          ))}
        </Menu.Dropdown>
      </Menu>
    </div>
  );
}
