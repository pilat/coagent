import type { BoxesRead } from "../lib/boxes";
import { C, restarting } from "../lib/configuration";
import { S, hhmm } from "../lib/store";
import { Note } from "../ui/States";
import css from "./pages.module.css";

/** A known configuration problem must not be presented as a Docker outage. */
export function BoxReadNote({ read: { readAt, error } }: { read: BoxesRead }) {
  if (restarting() || C.error || S.error) return null;
  if (C.value?.problem) {
    return (
      <Note tone="error" title="Boxes could not be read">
        {readAt ? <div>Shown as of {hhmm(readAt)}.</div> : null}
        <div className={css.quoted}>{error}</div>
      </Note>
    );
  }
  return (
    <Note tone="error" title="Docker does not answer">
      <div>
        Runs cannot work until it does. Start Docker on the server; this page tries again by itself.
        {readAt ? ` Shown as of ${hhmm(readAt)}.` : ""}
      </div>
      <div className={css.quoted}>{error}</div>
    </Note>
  );
}
