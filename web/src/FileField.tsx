import { ActionIcon, Pill, Stack } from "@mantine/core";
import { IconPaperclip } from "@tabler/icons-react";
import { useRef, useState, type ReactNode } from "react";
import { addFiles, pastedFiles } from "./lib/files";
import { byteSize } from "./lib/format";
import css from "./run/run.module.css";
import { ErrorNote } from "./ui/States";

type Props = {
  files: File[];
  onChange: (files: File[]) => void;
  disabled?: boolean;
  children: (pick: ReactNode) => ReactNode;
};

/** Wraps a message box: `children` draws the box and puts `pick`, the file button, before its send button. */
export function FileField({ files, onChange, disabled, children }: Props) {
  // An error belongs to the list it was found with, so any later change of the files hides it.
  const [error, setError] = useState({ files, text: "" });
  const input = useRef<HTMLInputElement>(null);
  const take = (added: File[]) => {
    if (!added.length) return false;
    const result = addFiles(added);
    const next = [...files, ...result.taken];
    onChange(next);
    setError({ files: next, text: result.error });
    return result.taken.length > 0;
  };
  const pick = (
    <ActionIcon
      size={30}
      disabled={disabled}
      aria-label="Add files"
      title="Add files"
      onClick={() => input.current?.click()}
    >
      <IconPaperclip size={16} stroke={1.5} aria-hidden />
    </ActionIcon>
  );
  return (
    <Stack
      gap="sm"
      onPaste={(e) => {
        if (!disabled && take(pastedFiles(e.clipboardData))) e.preventDefault();
      }}
    >
      {files.length > 0 ? (
        <Pill.Group>
          {files.map((file, i) => (
            <Pill
              key={i}
              title={file.name}
              classNames={{ root: css.picked, label: css.plain }}
              withRemoveButton
              onRemove={() => onChange(files.filter((_, n) => n !== i))}
              // Mantine hides this button from the keyboard and from screen readers.
              removeButtonProps={{ "aria-label": `Remove ${file.name}`, "aria-hidden": false, tabIndex: 0, disabled }}
            >
              {file.name} · {byteSize(BigInt(file.size))}
            </Pill>
          ))}
        </Pill.Group>
      ) : null}
      {error.files === files && error.text ? (
        <ErrorNote>{error.text}</ErrorNote>
      ) : null}
      {children(pick)}
      <input
        ref={input}
        type="file"
        multiple
        hidden
        disabled={disabled}
        onChange={(e) => {
          take(Array.from(e.target.files ?? []));
          e.target.value = "";
          // The picker leaves focus on the button, where Space and Enter would open it again.
          e.target.parentElement?.querySelector("textarea")?.focus();
        }}
      />
    </Stack>
  );
}
