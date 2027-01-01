import { IconPencil } from "@tabler/icons-react";
import { useState } from "react";
import css from "./editor.module.css";

type Props = { name: string; disabled?: boolean; onRename: (name: string) => void };

export function PipelineTitle({ name, disabled, onRename }: Props) {
  const [typed, setTyped] = useState(name);
  const [before, setBefore] = useState(name);
  // Undo and another tab change the name from outside.
  if (before !== name) {
    setBefore(name);
    setTyped(name);
  }
  const wanted = typed.trim();
  const commit = () => {
    if (!wanted) setTyped(name);
    else if (wanted !== name) onRename(wanted);
  };
  return (
    <h1 className={css.heading}>
      <label className={css.named}>
        <input
          className={css.title}
          aria-label="Name of the pipeline"
          title="Change the name"
          value={typed}
          disabled={disabled}
          onChange={(e) => setTyped(e.currentTarget.value)}
          onBlur={commit}
          onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
        />
        <IconPencil className={css.pencil} size={15} stroke={1.5} aria-hidden />
      </label>
    </h1>
  );
}
