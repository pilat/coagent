import { useEffect } from "react";
import { chatsThatNeed } from "./projectChat";
import { runsThatNeed } from "./runLists";
import { sessionsThatNeed } from "./store";
import { getToken } from "./token";

/** What the browser's tab says: how many runs need the operator, then the page. */
export const tabTitle = (page: string, waiting: number) => (waiting ? `(${waiting}) ${page}` : page);

/** Names the browser's tab after the page; null leaves the name to a component inside it. */
export function useTabTitle(page: string | null) {
  const title = page === null ? null : tabTitle(page, getToken() ? runsThatNeed() + sessionsThatNeed() + chatsThatNeed() : 0);
  useEffect(() => {
    if (title !== null) document.title = title;
  }, [title]);
}
