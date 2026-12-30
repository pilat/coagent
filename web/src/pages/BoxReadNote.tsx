import type { BoxesRead } from "../lib/boxes";
import { C, restarting } from "../lib/configuration";
import { S, hhmm } from "../lib/store";
import { Note } from "../ui/States";
import css from "./pages.module.css";

/** Says that Docker, and not the connection to the server, is why the boxes cannot be read. */
export function BoxReadNote({ read: { readAt, error } }: { read: BoxesRead }) {
  if (restarting() || C.error || S.error) return null;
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
