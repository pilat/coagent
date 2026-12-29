import css from "./values.module.css";

/** States share five tones: ok is up or finished well, busy works now, attention waits for the operator,
 * error failed, idle is at rest. */
export type Tone = "ok" | "busy" | "attention" | "error" | "idle";

export type Status = { word: string; tone: Tone };

export function StatusBadge({ word, tone }: Status) {
  return (
    <span className={css.status} data-tone={tone}>
      {word}
    </span>
  );
}
