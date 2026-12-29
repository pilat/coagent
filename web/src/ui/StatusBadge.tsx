import css from "./values.module.css";

/** States share five tones: ok is up or finished well, busy works now, attention waits for the operator,
 * error failed, idle is at rest. */
export type Tone = "ok" | "busy" | "attention" | "error" | "idle";

export type Status = { word: string; tone: Tone };

/** `plain` leaves out the frame, for a line of small text. */
export function StatusBadge({ word, tone, plain }: Status & { plain?: boolean }) {
  return (
    <span className={css.status} data-tone={tone} data-plain={plain || undefined}>
      {word}
    </span>
  );
}
