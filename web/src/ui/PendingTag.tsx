import type { ReactNode } from "react";
import { Change } from "../lib/differences";
import css from "./values.module.css";

const WORDS: Record<Change, string> = {
  [Change.UNSPECIFIED]: "After the restart",
  [Change.ADDED]: "After the restart",
  [Change.CHANGED]: "Changed, after the restart",
  [Change.REMOVED]: "In use until the restart",
};

/** Marks what the file and the server do not share. The same words and look on every page. */
export function PendingTag({ change = Change.ADDED, children }: { change?: Change; children?: ReactNode }) {
  return <span className={css.pending}>{children ?? WORDS[change]}</span>;
}
